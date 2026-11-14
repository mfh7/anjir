"""Non-vacuity check for the ordering assertion inside the signal verifier.

Reconstructs the assertion pair the verifier applies (install set equality + install-before-start) and
feeds it one correct and one mis-ordered event list, so the record shows the ordering assertion can fail
rather than passing unconditionally.
"""
import signal, sys, unittest

REPO = sys.argv[1]
sys.path.insert(0, REPO)


class Probe(unittest.TestCase):
    def verify(self, order, expected):
        self.assertEqual([entry for entry in order if entry[0] == "install"],
                         [("install", signum) for signum in expected])
        self.assertIn(("start", None), order, "the start line is printed")
        if expected:
            self.assertLess(order.index(("install", expected[-1])),
                            order.index(("start", None)),
                            "handlers are installed before the start line")
        self.assertEqual([signum for kind, signum in order if kind == "restore"], expected)

    def test_ordered_passes(self):
        expected = [signal.SIGTERM, signal.SIGINT]
        # The recorder restores in its install order (dict insertion order in the `finally` block).
        order = [("install", signal.SIGTERM), ("install", signal.SIGINT), ("start", None),
                 ("restore", signal.SIGTERM), ("restore", signal.SIGINT)]
        self.verify(order, expected)

    def test_misordered_fails(self):
        expected = [signal.SIGTERM, signal.SIGINT]
        order = [("install", signal.SIGTERM), ("start", None), ("install", signal.SIGINT),
                 ("restore", signal.SIGINT), ("restore", signal.SIGTERM)]
        with self.assertRaises(AssertionError):
            self.verify(order, expected)

    def test_missing_start_fails(self):
        expected = [signal.SIGTERM]
        order = [("install", signal.SIGTERM), ("restore", signal.SIGTERM)]
        with self.assertRaises(AssertionError):
            self.verify(order, expected)

    def test_empty_expected_needs_no_ordering(self):
        self.verify([("start", None)], [])


result = unittest.TextTestRunner(stream=sys.stderr, verbosity=2).run(
    unittest.defaultTestLoader.loadTestsFromTestCase(Probe))
sys.exit(0 if result.wasSuccessful() else 1)
