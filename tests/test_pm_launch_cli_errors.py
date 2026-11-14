"""CLI error handling for pm-launch."""
import contextlib
import gc
import io
import os
import tempfile
import warnings

from unittest import mock

from support import Base
import anjir
import anjirlib.core.pm_launcher as pm_launcher


class PmLaunchCliErrorTest(Base):
    def test_permission_mode_refusal_uses_the_standard_cli_error_handler(self):
        with tempfile.TemporaryDirectory(dir=os.environ["TMPDIR"]) as root:
            worktrees = os.path.join(root, "worktrees")
            os.mkdir(worktrees)
            stderr = io.StringIO()
            gc.collect()
            # Let the real launcher reach its harness validator; only bypass the unrelated git fixture setup.
            with mock.patch.object(pm_launcher, "_check_project", return_value=("project", root, worktrees)), \
                 mock.patch.object(pm_launcher, "_env_for_pm", return_value={}), \
                 contextlib.redirect_stderr(stderr), \
                 warnings.catch_warnings():
                warnings.simplefilter("ignore", ResourceWarning)
                code = anjir.main(["pm-launch", "--project-root", root, "--worktrees-root", worktrees,
                                   "--model", "claude-test", "--", "claude"])
        lines = stderr.getvalue().splitlines()
        self.assertEqual(code, 2)
        self.assertEqual(len(lines), 1)
        self.assertTrue(lines[0].startswith("anjir: claude needs an explicit --permission-mode value"), lines)
        self.assertNotIn("Traceback", stderr.getvalue())
