"""Focused probe for finding 4's new subcase: run only the regression scenario against ProcBase.

Run under the red fixture state (fixture pops removed) and under the fixed state, with a foreign
CLAUDE_CONFIG_DIR set, to show the new subcase itself detects the isolation defect.
"""
import json, os, sys, unittest
from unittest import mock

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__))))
ROOT = "/private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-pf-fix1"
sys.path.insert(0, os.path.join(ROOT, "tests"))
sys.path.insert(0, ROOT)

import pf_helpers  # noqa: E402
import test_seat_runs_process as t  # noqa: E402


class Probe(t.ProcBase):
    def test_probe(self):
        claude = pf_helpers.fake_harness(os.path.join(self.tmp.name, "valid bin"), "claude")
        foreign = os.path.join(self.tmp.name, "caller-profile")
        with mock.patch.dict(os.environ, {"CLAUDE_CONFIG_DIR": foreign}):
            r, log = self.seat([claude, "-p", "--model", t.CLAUDE_MODEL], model=t.CLAUDE_MODEL)
        row = self.rows()[-1]
        print("rc=", r.returncode, "kind=", row["kind"], "account=",
              json.loads(row["pf_json"] or "{}").get("account"), "stderr=", r.stderr.strip().splitlines()[:1])
        self.assertEqual(r.returncode, 0, r.stderr)


if __name__ == "__main__":
    suite = unittest.defaultTestLoader.loadTestsFromTestCase(Probe)
    result = unittest.TextTestRunner(verbosity=2).run(suite)
    sys.exit(0 if result.wasSuccessful() else 1)
