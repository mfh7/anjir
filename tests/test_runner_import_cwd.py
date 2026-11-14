"""Regression tests for the runner daemon import path."""
import os
import shutil
import signal
import sys
import tempfile
import time
from unittest import mock

from support import Base
import anjirlib.core.seat_runner as seat_runner


class RunnerImportCwdTest(Base):
    def setUp(self):
        super().setUp()
        self.root = tempfile.mkdtemp(prefix="", dir=os.environ["TMPDIR"])
        self.addCleanup(shutil.rmtree, self.root, True)
        self.home = os.path.join(self.root, "home")
        os.makedirs(self.home, mode=0o700)

    def _stop_runner(self, endpoint):
        record = seat_runner.read_runner_record(endpoint)
        if record and isinstance(record.get("pid"), int):
            try:
                os.kill(record["pid"], signal.SIGTERM)
            except ProcessLookupError:
                pass
            deadline = time.time() + 2
            while time.time() < deadline:
                try:
                    os.kill(record["pid"], 0)
                except ProcessLookupError:
                    break
                time.sleep(0.02)

    def _ensure_from(self, cwd, endpoint):
        old_cwd = os.getcwd()
        try:
            os.chdir(cwd)
            with mock.patch.object(seat_runner, "_ensure_recorder", lambda home: None):
                return seat_runner.ensure_runner(python=sys.executable, anjir_home=self.home, endpoint=endpoint)
        finally:
            os.chdir(old_cwd)

    def test_daemon_starts_when_caller_cwd_cannot_import_anjirlib(self):
        """The child must use its caller's imported package, not its cwd."""
        cwd = os.path.join(self.root, "empty")
        os.mkdir(cwd)
        endpoint = os.path.join(self.root, "empty.sock")
        self.addCleanup(self._stop_runner, endpoint)
        client = self._ensure_from(cwd, endpoint)
        try:
            self.assertEqual(seat_runner.read_runner_record(endpoint)["endpoint"], endpoint)
        finally:
            client.close()

    def test_daemon_ignores_a_decoy_anjirlib_in_caller_cwd(self):
        """A cwd package cannot replace the caller's imported runner module."""
        cwd = os.path.join(self.root, "decoy")
        decoy_core = os.path.join(cwd, "anjirlib", "core")
        os.makedirs(decoy_core)
        for path in (os.path.join(cwd, "anjirlib", "__init__.py"), os.path.join(decoy_core, "__init__.py")):
            open(path, "w", encoding="utf-8").close()
        with open(os.path.join(decoy_core, "seat_runner.py"), "w", encoding="utf-8") as handle:
            handle.write("raise SystemExit('decoy runner must never execute')\n")
        endpoint = os.path.join(self.root, "decoy.sock")
        self.addCleanup(self._stop_runner, endpoint)
        client = self._ensure_from(cwd, endpoint)
        try:
            self.assertEqual(seat_runner.read_runner_record(endpoint)["endpoint"], endpoint)
        finally:
            client.close()
