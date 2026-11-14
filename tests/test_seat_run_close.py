"""ORPHAN-CLOSE: `anjir seat-run-close` closes one orphaned run as an error, or refuses without writing.

In-process only: the close function, the CLI entry point and the containment query run in this process against
this test's own temporary ledger (no runner, no child, no real `~/.anjir`).
"""
import io
import os
import signal
import subprocess
import sys
import time
from contextlib import redirect_stderr, redirect_stdout
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))  # `support` also under `-m unittest tests.NAME`
from support import Base

import anjirlib.core.seat_reports as seat_reports
import anjirlib.core.seat_runner as seat_runner
import anjirlib.core.seat_runs as seat_runs
from anjirlib.cli import main as cli_main

NOW = 1700000000.0  # 2023-11-14 22:13:20 UTC
OLD = NOW - 25 * 3600  # strictly older than RUN_WINDOW
PROJECT = "p1"
SLICE = "orphan"


def add_run(conn, run_id="r-orphan", *, started=OLD, ended=None, kind=None, runner_pid=None, leader_pid=None,
            process_group=None, leader_started_at=None, backend=None, host=None, self_test=None, actor=None,
            stack=None, tier=None, phase="develop", seat="code-writer", model="m1", exit_code=None):
    """One seat_runs row with only the columns a close or a containment query reads."""
    conn.execute(
        "INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,kind,"
        "runner_pid,leader_pid,process_group,leader_started_at,sandbox_backend,host_platform,self_test,actor,"
        "stack,tier,exit_code) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
        (run_id, SLICE, phase, seat, model, PROJECT, "claude", "/w", f"/w/{run_id}.log", started, ended, kind,
         runner_pid, leader_pid, process_group, leader_started_at, backend, host, self_test, actor, stack, tier,
         exit_code))


def row_dict(conn, run_id):
    row = conn.execute("SELECT * FROM seat_runs WHERE id=?", (run_id,)).fetchone()
    return {key: row[key] for key in row.keys()}


def dead_pid():
    """A pid that is certainly not alive, found without starting a process."""
    for pid in range(999999, 999000, -1):
        if not seat_runner._alive(pid):
            return pid
    raise AssertionError("no dead pid found")


def start_group(test):
    """A real child in its own session, so its pid is a process group with a live member."""
    proc = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(60)"],
                            stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                            stderr=subprocess.DEVNULL, start_new_session=True)

    def stop():
        try:
            os.killpg(proc.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        except OSError:
            proc.kill()
        proc.wait(10)

    test.addCleanup(stop)
    return proc


class CloseTest(Base):
    def assert_refused(self, run_id, rule, reason="host crash", now=NOW):
        before = row_dict(self.conn, run_id) if self.conn.execute(
            "SELECT 1 FROM seat_runs WHERE id=?", (run_id,)).fetchone() else None
        code, out, err = seat_runs.close_orphan(self.conn, run_id, reason, now)
        self.assertEqual(code, 2, err)
        self.assertIsNone(out)
        self.assertIn(f"seat-run-close: {rule}:", err)
        self.assertEqual(err.count("\n"), 0, "one stderr line")
        after = row_dict(self.conn, run_id) if before is not None else None
        self.assertEqual(after, before, "a refusal leaves the row byte-identical")
        return err

    # ---------- C2: the five refusal rules, in order ----------
    def test_unknown_run_refuses(self):
        self.assert_refused("r-missing", "unknown-run")

    def test_already_ended_refuses(self):
        add_run(self.conn, ended=NOW - 60)
        self.assert_refused("r-orphan", "already-ended")

    def test_refused_row_refuses(self):
        add_run(self.conn, kind="refusal")
        self.assert_refused("r-orphan", "refused-row")

    def test_too_recent_23h59m_refuses(self):
        add_run(self.conn, started=NOW - (23 * 3600 + 59 * 60))
        self.assert_refused("r-orphan", "too-recent")

    def test_exactly_24h_is_too_recent(self):
        add_run(self.conn, started=NOW - seat_runs.RUN_WINDOW)
        self.assert_refused("r-orphan", "too-recent")

    def test_live_runner_pid_started_before_row_refuses(self):
        pid = os.getpid()
        live = seat_runner._start_epoch(pid)
        started = live + 30  # the runner wrote this row 30 s after it started
        add_run(self.conn, started=started, runner_pid=pid, leader_started_at=started + 2)
        self.assert_refused("r-orphan", "process-alive", now=started + 25 * 3600)

    def test_live_leader_pid_with_matching_start_refuses(self):
        pid = os.getpid()
        add_run(self.conn, leader_pid=pid, leader_started_at=seat_runner._start_epoch(pid))
        self.assert_refused("r-orphan", "process-alive")

    def test_live_pid_with_unreadable_start_refuses(self):
        add_run(self.conn, leader_pid=os.getpid(), leader_started_at=OLD)
        with mock.patch.object(seat_runner, "_start_epoch", side_effect=OSError("no start identity")):
            self.assert_refused("r-orphan", "process-alive")

    def test_live_pid_with_missing_stored_start_refuses(self):
        add_run(self.conn, leader_pid=os.getpid(), leader_started_at=None)
        self.assert_refused("r-orphan", "process-alive")

    # ---------- ORPHAN-CLOSE-LEADER C1: the leader's liveness decides ----------
    def live_runner(self):
        """This process's pid and a row start 30 s after it: a runner started before the row it wrote."""
        pid = os.getpid()
        return pid, seat_runner._start_epoch(pid) + 30

    def test_dead_leader_with_live_runner_started_before_row_closes(self):
        runner, started = self.live_runner()
        add_run(self.conn, started=started, runner_pid=runner, leader_pid=dead_pid(),
                leader_started_at=started - 10, exit_code=0)
        self.assert_closed(now=started + 3 * 3600)

    def test_dead_leader_at_59s_is_too_recent_naming_the_60s_bound(self):
        add_run(self.conn, started=NOW - 59, leader_pid=dead_pid(), leader_started_at=OLD)
        err = self.assert_refused("r-orphan", "too-recent")
        self.assertIn(f"{seat_runs.LEADER_GRACE} s", err)

    def test_dead_leader_at_exactly_60s_is_too_recent(self):
        add_run(self.conn, started=NOW - seat_runs.LEADER_GRACE, leader_pid=dead_pid(),
                leader_started_at=OLD)
        self.assert_refused("r-orphan", "too-recent")

    def test_dead_leader_at_61s_closes(self):
        add_run(self.conn, started=NOW - 61, leader_pid=dead_pid(), leader_started_at=OLD, exit_code=0)
        self.assert_closed()

    def test_live_leader_with_matching_start_refuses_at_any_age(self):
        pid = os.getpid()
        add_run(self.conn, started=NOW - 10, leader_pid=pid,
                leader_started_at=seat_runner._start_epoch(pid))
        self.assert_refused("r-orphan", "process-alive")

    def test_reused_leader_pid_with_different_start_closes_after_the_grace(self):
        pid = os.getpid()
        add_run(self.conn, started=NOW - 61, leader_pid=pid,
                leader_started_at=seat_runner._start_epoch(pid) - 100, exit_code=0)
        self.assert_closed()

    def test_live_leader_started_after_the_stored_start_closes(self):
        """Amendment 1 finding 2: the leader's start must match exactly, not be at or before the stored one."""
        pid = os.getpid()
        add_run(self.conn, started=NOW - 61, leader_pid=pid,
                leader_started_at=seat_runner._start_epoch(pid) + 100, exit_code=0)
        self.assert_closed()

    def test_live_process_group_refuses_process_alive(self):
        proc = start_group(self)
        add_run(self.conn, started=NOW - 61, leader_pid=dead_pid(), process_group=proc.pid,
                leader_started_at=OLD, exit_code=0)
        err = self.assert_refused("r-orphan", "process-alive")
        self.assertIn(f"process_group {proc.pid}", err)

    def test_gone_process_group_closes(self):
        proc = start_group(self)
        os.killpg(proc.pid, signal.SIGKILL)
        proc.wait(10)
        self.assertFalse(seat_runs._group_alive(proc.pid))
        add_run(self.conn, started=NOW - 61, leader_pid=dead_pid(), process_group=proc.pid,
                leader_started_at=OLD, exit_code=0)
        self.assert_closed()

    def test_null_process_group_follows_the_leader_rule_alone(self):
        with self.subTest(aspect="dead leader closes"):
            add_run(self.conn, "r-dead", started=NOW - 61, leader_pid=dead_pid(),
                    leader_started_at=OLD, exit_code=0)
            self.assert_closed("r-dead")
        with self.subTest(aspect="live leader refuses"):
            pid = os.getpid()
            add_run(self.conn, "r-live", leader_pid=pid,
                    leader_started_at=seat_runner._start_epoch(pid))
            self.assert_refused("r-live", "process-alive")

    # ---------- C1: the reason is refused before any write ----------
    def test_reason_problems_refuse_before_any_write(self):
        add_run(self.conn)
        for reason in (None, "", "   \t ", "x" * 201, "line one\nline two", "line one\rline two"):
            with self.subTest(reason=reason):
                self.assert_refused("r-orphan", "invalid-reason", reason=reason)

    def test_reason_is_stripped_and_stored(self):
        add_run(self.conn)
        code, out, err = seat_runs.close_orphan(self.conn, "r-orphan", "  host crash  ", NOW)
        self.assertEqual(code, 0, err)
        self.assertEqual(row_dict(self.conn, "r-orphan")["verdict_line"], "orphan closed: host crash")
        self.assertIn("reason=host crash", out)

    # ---------- C3: a dead or reused pid closes the row ----------
    def assert_closed(self, run_id="r-orphan", reason="host crash", now=NOW):
        before = row_dict(self.conn, run_id)
        code, out, err = seat_runs.close_orphan(self.conn, run_id, reason, now)
        self.assertEqual(code, 0, err)
        self.assertIsNone(err)
        after = row_dict(self.conn, run_id)
        changed = {key for key in before if before[key] != after[key]}
        self.assertEqual(changed, {"ended_at", "exit_code", "verdict", "verdict_line"})
        self.assertEqual(after["ended_at"], now)
        self.assertIsNone(after["exit_code"])
        self.assertEqual(after["verdict"], "error")
        self.assertEqual(after["verdict_line"], f"orphan closed: {reason}")
        started = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(before["started_at"]))
        self.assertEqual(out, f"seat-run {run_id} closed orphan started={started} reason={reason}")
        return out

    def test_dead_pid_closes(self):
        add_run(self.conn, runner_pid=dead_pid(), leader_pid=dead_pid(), leader_started_at=OLD, exit_code=0)
        self.assert_closed()

    def test_reused_pid_with_different_start_closes(self):
        pid = os.getpid()
        add_run(self.conn, leader_pid=pid, leader_started_at=seat_runner._start_epoch(pid) - 100, exit_code=0)
        self.assert_closed()

    def test_reused_runner_pid_started_after_row_closes(self):
        pid = os.getpid()
        started = seat_runner._start_epoch(pid) - 100  # this process started after the row was written
        add_run(self.conn, started=started, runner_pid=pid, exit_code=0)
        self.assert_closed(now=started + 25 * 3600)

    def test_cli_prints_the_one_line_and_exits_zero(self):
        add_run(self.conn, exit_code=0)
        out, err = io.StringIO(), io.StringIO()
        with redirect_stdout(out), redirect_stderr(err):
            code = cli_main.main(["seat-run-close", "r-orphan", "--reason", "host crash"])
        self.assertEqual(code, 0, err.getvalue())
        started = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(OLD))
        self.assertEqual(out.getvalue(), f"seat-run r-orphan closed orphan started={started} reason=host crash\n")
        self.assertEqual(err.getvalue(), "")

    def test_cli_refusal_names_the_rule_and_exits_two(self):
        out, err = io.StringIO(), io.StringIO()
        with redirect_stdout(out), redirect_stderr(err):
            code = cli_main.main(["seat-run-close", "r-missing", "--reason", "host crash"])
        self.assertEqual(code, 2)
        self.assertEqual(out.getvalue(), "")
        self.assertIn("seat-run-close: unknown-run:", err.getvalue())

    # ---------- C3: the normal run-close event ----------
    def test_close_writes_one_error_event(self):
        add_run(self.conn, actor="a-1", stack="py", tier="mid")
        code, out, err = seat_runs.close_orphan(self.conn, "r-orphan", "host crash", NOW)
        self.assertEqual(code, 0, err)
        events = [dict(row) for row in self.conn.execute(
            "SELECT * FROM competence_events WHERE seat_run=?", ("r-orphan",))]
        self.assertEqual(len(events), 1)
        self.assertEqual(events[0]["kind"], "run")
        self.assertEqual(events[0]["actor"], "a-1")
        self.assertEqual(events[0]["result"], "neutral")  # RUN_RESULTS['error']
        # A second close refuses, so the event is written once.
        self.assertEqual(seat_runs.close_orphan(self.conn, "r-orphan", "again", NOW)[0], 2)
        self.assertEqual(len([r for r in self.conn.execute(
            "SELECT 1 FROM competence_events WHERE seat_run=?", ("r-orphan",))]), 1)

    def test_normal_close_never_overwrites_an_orphan_close(self):
        """Amendment 1 C7: the conditional update keeps the four columns and the single event."""
        add_run(self.conn, actor="a-1", stack="py", tier="mid")
        code, out, err = seat_runs.close_orphan(self.conn, "r-orphan", "host crash", NOW)
        self.assertEqual(code, 0, err)
        before = row_dict(self.conn, "r-orphan")
        events_before = [dict(row) for row in self.conn.execute(
            "SELECT * FROM competence_events WHERE seat_run=?", ("r-orphan",))]
        self.assertEqual(len(events_before), 1)
        self.assertIsNone(seat_runner._close_run(self.conn, "r-orphan", NOW + 5, 0, "ok", "ok", None))
        self.assertEqual(row_dict(self.conn, "r-orphan"), before, "a normal end overwrote an orphan close")
        events_after = [dict(row) for row in self.conn.execute(
            "SELECT * FROM competence_events WHERE seat_run=?", ("r-orphan",))]
        self.assertEqual(events_after, events_before, "a normal end added another competence event")

    # ---------- C4: containment follows the existing precedence ----------
    def test_containment_error_before_and_pass_after(self):
        run_id = "r-982e596517c0"
        add_run(self.conn, run_id, started=OLD, backend="mac-seatbelt", host="darwin", self_test="pass")
        self.conn.execute(
            "INSERT INTO seat_write_reports(run_id,project_id,class,process,operation,path,at,late,count,"
            "source_key) VALUES(?,?,?,?,?,?,?,?,?,?)",
            (run_id, PROJECT, "denied", "claude", "open", "/etc/hosts", OLD + 10, 0, 1, "k-1"))
        since = OLD - 100
        with mock.patch.object(seat_reports, "_containment_platform", return_value="darwin"):
            code, text = seat_reports.containment(self.conn, project_id=PROJECT, slice=SLICE, since=since)
            self.assertEqual(code, 2, text)
            self.assertIn("result=error", text)
            self.assertEqual(seat_runs.close_orphan(self.conn, run_id, "host crash", NOW)[0], 0)
            code, text = seat_reports.containment(self.conn, project_id=PROJECT, slice=SLICE, since=since)
            self.assertEqual(code, 0, text)
            self.assertIn("result=pass", text)

    def test_containment_closes_a_run_the_pm_stopped_while_the_runner_lived(self):
        """ORPHAN-CLOSE-LEADER C4: the `r-688188288977` shape (dead leader, live shared runner)."""
        run_id = "r-688188288977"
        runner, started = self.live_runner()
        add_run(self.conn, run_id, started=started, backend="mac-seatbelt", host="darwin", self_test="pass",
                runner_pid=runner, leader_pid=dead_pid(), leader_started_at=started - 10)
        self.conn.execute(
            "INSERT INTO seat_write_reports(run_id,project_id,class,process,operation,path,at,late,count,"
            "source_key) VALUES(?,?,?,?,?,?,?,?,?,?)",
            (run_id, PROJECT, "denied", "claude", "open", "/etc/hosts", started + 10, 0, 1, "k-688"))
        since = started - 100
        now = started + 3 * 3600
        with mock.patch.object(seat_reports, "_containment_platform", return_value="darwin"):
            code, text = seat_reports.containment(self.conn, project_id=PROJECT, slice=SLICE, since=since)
            self.assertEqual(code, 2, text)
            self.assertIn("result=error", text)
            self.assertEqual(seat_runs.close_orphan(self.conn, run_id, "pm stopped the run", now)[0], 0)
            code, text = seat_reports.containment(self.conn, project_id=PROJECT, slice=SLICE, since=since)
            self.assertEqual(code, 0, text)
            self.assertIn("result=pass", text)


if __name__ == "__main__":
    import unittest
    unittest.main()
