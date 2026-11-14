"""Coverage probe: prove the all-ignored control inside the signal verifier actually runs.

Runs the real wired method with `seat_recorder.run_seat` wrapped, so each launch is counted and the
process signal dispositions are recorded at the moment the recorder is entered. Exit 0 only when the
method ran two launches and the second one saw every forwarded signal inherited as SIG_IGN.
"""
import os, signal, sys, unittest
from unittest import mock

REPO = os.environ["PF_REPO"]
sys.path.insert(0, os.path.join(REPO, "tests"))
sys.path.insert(0, REPO)

import anjirlib.core.seat_recorder as seat_recorder
import test_pf_recorder as mod

SEEN = []
real = seat_recorder.run_seat


def spy(*args, **kwargs):
    SEEN.append({s: signal.getsignal(s) for s in seat_recorder._SIGNALS})
    return real(*args, **kwargs)


class Probe(mod.PFRecorderWiredTest):
    def runTest(self):
        pass


suite = unittest.TestSuite([Probe("test_p3_owned_stdin_and_prompt")])
with mock.patch.object(seat_recorder, "run_seat", side_effect=spy):
    result = unittest.TextTestRunner(stream=sys.stderr, verbosity=2).run(suite)

print(f"launches={len(SEEN)}")
for index, dispositions in enumerate(SEEN):
    print(f"launch[{index}] " + ", ".join(f"{s.name}={h}" for s, h in dispositions.items()))

# The signal case is the last subTest of the method, so its two launches are the final two entries.
tail = SEEN[-2:]
ignored = [d for d in tail if all(h is signal.SIG_IGN for h in d.values())]
print(f"tail launches={len(tail)} all-ignored in tail={len(ignored)}")
ok = (result.wasSuccessful() and len(tail) == 2 and len(ignored) == 1 and
      not all(h is signal.SIG_IGN for h in tail[0].values()))
print("CONTROL_REACHED" if ok else "CONTROL_NOT_REACHED")
sys.exit(0 if ok else 1)
