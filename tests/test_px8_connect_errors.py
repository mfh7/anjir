"""F-S1: SO2a's `db.connect` raises `AnjirError` where PX8's runner, PM monitor and containment expected only
`sqlite3.Error`. One served ledger without a usable `config.db` must not stop the runner or the others."""
import contextlib
import io
import json
import os
import shutil
import signal
import socket
import sqlite3
import threading
import time
import unittest
from unittest import mock

from support import Base  # first: it puts the checkout on sys.path

import anjirlib.core.db as db
from anjirlib.core import seat_reports, seat_runner
from anjirlib.core.errors import AnjirError

DEAD_PID = 2 ** 22 - 3


class ConnectErrorsTest(Base):
    """The review's reproduction: ledger A is usable, ledger B is a byte copy of A's state.db with no
    `config.db` next to it, and both are listed in `runner/databases.json`."""

    def setUp(self):
        super().setUp()
        self.root = self.tmp.name
        self.user_home = os.path.join(self.root, "u")
        self.anjir_home = os.path.join(self.user_home, ".anjir")
        self.a = os.path.join(self.root, "a", "state.db")
        self.b = os.path.join(self.root, "b", "state.db")
        db.connect(self.a).close()
        os.makedirs(os.path.dirname(self.b))
        shutil.copyfile(self.a, self.b)
        self.assertFalse(os.path.exists(os.path.join(os.path.dirname(self.b), "config.db")))
        for ledger in (self.a, self.b):
            seat_reports.register_database(self.anjir_home, ledger)
        patches = [mock.patch.object(seat_runner, "_home", lambda: self.user_home),
                   mock.patch.object(seat_runner, "_log", self.logs.append)]
        for patch in patches:
            patch.start()
            self.addCleanup(patch.stop)
        self.addCleanup(seat_runner._stop_pm_monitors, 5)

    @property
    def logs(self):
        if not hasattr(self, "_logs"):
            self._logs = []
        return self._logs

    def unreadable(self, ledger):
        return [line for line in self.logs if ledger in line]

    def insert(self, run_id, *, kind, seat="dev", pid=None, started=None, ended=None):
        raw = sqlite3.connect(self.a)
        try:
            raw.execute("INSERT INTO seat_runs(id, slice, phase, seat, model, project_id, command, cwd, log,"
                        " started_at, ended_at, kind, host_platform, leader_pid, leader_started_at, run_area,"
                        " write_list_json, process_group) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                        (run_id, "so2", "dev", seat, "m", "p", "claude", self.root, "", time.time() - 60, ended,
                         kind, "linux", pid, started, os.path.join(self.root, "area"), "{}", pid))
            raw.commit()
        finally:
            raw.close()

    def test_active_rows_skip_the_ledger_without_config_db(self):
        self.insert("r-seat", kind="seat", pid=DEAD_PID, started=1.0)
        rows = seat_runner._active_rows()
        self.assertEqual([row["id"] for row in rows], ["r-seat"])
        self.assertTrue(self.unreadable(self.b), f"no diagnostic for the unusable ledger: {self.logs}")
        self.assertFalse(self.unreadable(self.a))

    def test_recover_pm_sessions_skips_the_ledger_without_config_db(self):
        self.insert("r-pm", kind=seat_runner.PM_KIND, seat="pm", pid=DEAD_PID, started=1.0)
        recovered = seat_runner.recover_pm_sessions(self.anjir_home)
        self.assertEqual(recovered, ["r-pm"])
        self.assertTrue(self.unreadable(self.b), f"no diagnostic for the unusable ledger: {self.logs}")
        conn = db.connect(self.a)
        try:
            self.assertIsNotNone(conn.execute("SELECT ended_at FROM seat_runs WHERE id='r-pm'").fetchone()[0])
        finally:
            conn.close()

    def test_pm_row_lookup_skips_the_ledger_without_config_db(self):
        self.insert("r-pm", kind=seat_runner.PM_KIND, seat="pm", pid=DEAD_PID, started=1.0)
        self.assertEqual(seat_runner._pm_row_ledger("r-pm"), self.a)

    def test_pm_row_lookup_reaches_the_unusable_ledger_first(self):
        # The scan order is the served list's: with the unusable ledger first, the scan must step over its
        # AnjirError to reach the usable one (removing the catch ends the PM monitor thread).
        self.insert("r-pm", kind=seat_runner.PM_KIND, seat="pm", pid=DEAD_PID, started=1.0)
        with mock.patch.object(seat_runner, "_served_databases", lambda: [self.b, self.a]):
            self.assertEqual(seat_runner._pm_row_ledger("r-pm"), self.a)

    def refusal_connection(self):
        refusals = []

        class Connection:
            def refuse(self, reason, run_id=None):
                refusals.append((reason, run_id))

        return Connection(), refusals

    def test_refusal_recorders_report_an_unusable_ledger(self):
        error = AnjirError("config.db missing or not migrated; run any anjir command outside the sandbox once", 2)
        payload = {"cwd": self.root}
        for name, call in (
                ("_record_preflight_refusal", lambda c: seat_runner._record_preflight_refusal(
                    self.b, payload, "r-0123456789ab", c)),
                ("_refuse_and_record", lambda c: seat_runner._refuse_and_record(
                    self.b, payload, "r-0123456789ab", "why", c))):
            with self.subTest(site=name):
                connection, refusals = self.refusal_connection()
                with mock.patch.object(db, "connect", side_effect=error):
                    call(connection)
                self.assertEqual(len(refusals), 1, refusals)
                self.assertTrue(refusals[0][0].startswith(f"{seat_runner.ORPHAN_REFUSAL}: "), refusals)
                self.assertIn("refusal not recorded", seat_runner.ORPHAN_REFUSAL)
                self.assertIn("config.db missing or not migrated", refusals[0][0])

    def test_pm_monitor_finish_path_survives_the_unusable_ledger(self):
        # `_finish_pm` runs on the monitor thread: an escaping AnjirError would end the thread, leave the row open.
        # A writable connect fails with SO2a's `state.db: not writable` on the unusable ledger only.
        real = db.connect

        def connect(path=None, *args, **kwargs):
            if path == self.b and not kwargs.get("readonly"):
                raise AnjirError("state.db: not writable: database is locked", 2)
            return real(path, *args, **kwargs)

        with mock.patch.object(db, "connect", connect):
            seat_runner._finish_pm("r-missing", self.b, "linux", self.anjir_home)
        self.assertTrue(any("cannot close its row" in line and "r-missing" in line for line in self.logs),
                        self.logs)
        self.assertTrue(any("pm-report-unavailable" in line for line in self.logs), self.logs)

    def test_runner_serves_a_connection_with_one_unusable_ledger(self):
        served = threading.Event()
        client, server = socket.socketpair()
        self.addCleanup(client.close)
        stop = threading.Event()

        def handler(connection):
            served.set()
            connection.finish({"run_id": None, "exit_code": 0, "status": 0, "verdict": "ok"})

        thread = threading.Thread(target=seat_runner._serve_connection, args=(server, handler, stop), daemon=True)
        thread.start()
        client.settimeout(10)
        seat_runner.send_frame(client, seat_runner.request_frame(
            "cancel", {"run_id": "r-0123456789ab", "signal": int(signal.SIGTERM)}))
        thread.join(10)
        self.assertTrue(served.is_set(), "the handler never ran: the connection was not served")
        self.assertFalse(any("refused connection" in line for line in self.logs),
                         f"the peer boundary refused over an unrelated ledger: {self.logs}")
        self.assertTrue(self.unreadable(self.b))

    def test_daemon_start_survives_the_unusable_ledger(self):
        order = []
        endpoint = os.path.join(self.root, "r.sock")
        with mock.patch.object(seat_runner, "serve", lambda *args, **kwargs: order.append("serve")):
            code = seat_runner.main(["--serve", endpoint, "--anjir-home", self.user_home])
        self.assertEqual((code, order), (0, ["serve"]))


class ContainmentConnectErrorsTest(Base):
    def run_containment(self):
        stamp = os.path.join(self.tmp.name, "stamp")
        with open(stamp, "w", encoding="utf-8"):
            pass
        out, err = io.StringIO(), io.StringIO()
        with mock.patch.object(seat_reports, "_resolve_project", lambda root: "p"), \
             contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = seat_reports.containment_main(root=self.tmp.name, slice="so2", stamp=stamp)
        return code, out.getvalue(), err.getvalue()

    def assert_exit2_one_line(self, result, needle):
        code, out, err = result
        self.assertEqual(code, 2, result)
        self.assertEqual(out, "")
        self.assertEqual(len(err.strip().splitlines()), 1, err)
        self.assertTrue(err.startswith("anjir: containment: "), err)
        self.assertIn(needle, err)
        self.assertNotIn("Traceback", err)

    def test_malformed_bootstrap_is_exit_2(self):
        path = os.path.join(os.path.expanduser("~"), ".config", "anjir", "bootstrap.toml")
        os.makedirs(os.path.dirname(path))
        with open(path, "w", encoding="utf-8") as handle:
            handle.write("home = [\n")
        self.assert_exit2_one_line(self.run_containment(), "bootstrap.toml")

    def test_config_db_error_is_exit_2(self):
        error = AnjirError("config.db missing or not migrated; run any anjir command outside the sandbox once", 2)
        with mock.patch.object(db, "connect", side_effect=error):
            self.assert_exit2_one_line(self.run_containment(), "config.db missing or not migrated")


if __name__ == "__main__":
    unittest.main()
