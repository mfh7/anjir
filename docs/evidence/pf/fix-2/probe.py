"""Bounded probe for cr-3 finding 8 (developer Fix 2 evidence).

Usage: probe.py [ignored]   -- the word `ignored` sets every recorder-forwarded signal to SIG_IGN first.

Runs the real wired verifier method `PFRecorderWiredTest.test_p3_owned_stdin_and_prompt` in its own
subprocess, so process-wide signal dispositions never leak into another test. Verbose output names each
subTest, so the all-ignored control's own result is visible.
"""
import os, signal, sys, unittest

REPO = os.environ["PF_REPO"]
sys.path.insert(0, os.path.join(REPO, "tests"))
sys.path.insert(0, REPO)

import anjirlib.core.seat_recorder as seat_recorder
import test_pf_recorder as mod

IGNORED = "ignored" in sys.argv[1:]
if IGNORED:
    for signum in seat_recorder._SIGNALS:
        signal.signal(signum, signal.SIG_IGN)


class Probe(mod.PFRecorderWiredTest):
    def runTest(self):
        pass


if __name__ == "__main__":
    suite = unittest.TestSuite([Probe("test_p3_owned_stdin_and_prompt")])
    result = unittest.TextTestRunner(stream=sys.stderr, verbosity=2).run(suite)
    sys.exit(0 if result.wasSuccessful() else 1)
