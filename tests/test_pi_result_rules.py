"""PI-N1 Task 3 (R5, R11): the pure, fail-closed Pi terminal-result evaluator.

In-process and pure: every row is synthetic bytes plus a child exit code, and every argv vector is a
list of strings. The 13 synthetic v3 shapes live in `pi_result_fixtures.V3_CASES` (Task 4 drives the
same table end to end); the extra rows below cover the spec §4 precedence edges the plan names.
"""
import os
import sys
import unittest

import support  # noqa: F401  the whole-suite import rule: repo root plus the per-test environment wrapper
from anjirlib.core import pi_results
from pi_result_fixtures import V3_CASES

_MESSAGE = ('{{"type": "message_end", "message": {{"role": "{role}", "stopReason": "{reason}", '
            '"content": {content}}}}}\n')
_SETTLED = '{"type": "agent_settled", "aborted": false}\n'
_TEXT_OK = '[{"type": "text", "text": "OK"}]'

# The review's three defects build on the shared successful fixture (V3_CASES[0]): its records already
# contain a valid assistant, so each new row proves that an earlier OK never survives the later malformed
# evidence (F1), that an explicit final error stop outranks its malformed content (F2), and that a
# non-JSON constant anywhere in a record invalidates the whole log (F3).
_OK_RUN = V3_CASES[0]["raw"]
_SETTLED_BYTES = _SETTLED.encode("utf-8")
_OK_PREFIX = _OK_RUN[: -len(_SETTLED_BYTES)]  # the shared fixture's records before its final settlement
_BROKEN_MESSAGE = b'{"type": "message_end", "message": "BROKEN"}\n'

# The plan's additional §4 rows: missing/empty/blank logs, invalid UTF-8, settlement without an
# assistant, malformed message shapes, stop edges, the open run, and the prose-after-OK trap.
MORE_CASES = (
    {"name": "missing log", "raw": None, "exit_code": 0, "ended": True,
     "classification": "no-evidence", "verdict": "none", "line": "no-evidence"},
    {"name": "empty log", "raw": b"", "exit_code": 0, "ended": True,
     "classification": "no-evidence", "verdict": "none", "line": "no-evidence"},
    {"name": "blank lines only", "raw": b"\n\n   \n\t\n", "exit_code": 0, "ended": True,
     "classification": "no-evidence", "verdict": "none", "line": "no-evidence"},
    {"name": "blank line inside a valid log",
     "raw": (_MESSAGE.format(role="assistant", reason="stop", content=_TEXT_OK) + "\n" + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "complete", "verdict": "ok", "line": "OK"},
    {"name": "invalid UTF-8", "raw": b'{"type": "agent_start"}\n\xff\xfe\n', "exit_code": 0, "ended": True,
     "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
    {"name": "text instead of bytes", "raw": _SETTLED, "exit_code": 0, "ended": True,
     "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
    {"name": "completed settlement with no assistant", "raw": _SETTLED.encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "incomplete", "verdict": "none", "line": "incomplete"},
    {"name": "malformed message shape",
     "raw": ('{"type": "message_end", "message": "OK"}\n' + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "incomplete", "verdict": "none", "line": "incomplete"},
    {"name": "malformed content shape",
     "raw": (_MESSAGE.format(role="assistant", reason="stop", content='"OK"') + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "incomplete", "verdict": "none", "line": "incomplete"},
    {"name": "content block not an object",
     "raw": (_MESSAGE.format(role="assistant", reason="stop", content='["OK"]') + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "incomplete", "verdict": "none", "line": "incomplete"},
    {"name": "text block with non-string text",
     "raw": (_MESSAGE.format(role="assistant", reason="stop",
                             content='[{"type": "text", "text": 5}]') + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "incomplete", "verdict": "none", "line": "incomplete"},
    {"name": "non-text block before the text",
     "raw": (_MESSAGE.format(role="assistant", reason="stop",
                             content='[{"type": "thinking", "text": "ignored"}, '
                                     '{"type": "text", "text": "OK"}]') + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "complete", "verdict": "ok", "line": "OK"},
    {"name": "text block without a text key",
     "raw": (_MESSAGE.format(role="assistant", reason="stop", content='[{"type": "text"}]')
             + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "complete", "verdict": "none", "line": None},
    {"name": "keyless and multiple text blocks joined",
     "raw": (_MESSAGE.format(role="assistant", reason="stop",
                             content='[{"type": "text"}, {"type": "text", "text": "verdict:"}, '
                                     '{"type": "text", "text": " OK"}]') + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "complete", "verdict": "ok", "line": "OK"},
    {"name": "final stop without text",
     "raw": (_MESSAGE.format(role="assistant", reason="stop",
                             content='[{"type": "text", "text": ""}]') + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "complete", "verdict": "none", "line": None},
    {"name": "stop without a content key",
     "raw": ('{"type": "message_end", "message": {"role": "assistant", "stopReason": "stop"}}\n'
             + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "complete", "verdict": "none", "line": None},
    {"name": "final error stop",
     "raw": (_MESSAGE.format(role="assistant", reason="error", content=_TEXT_OK) + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "error(stop)", "verdict": "error", "line": "error(stop)"},
    {"name": "later assistant tool-call",
     "raw": (_MESSAGE.format(role="assistant", reason="stop",
                             content='[{"type": "text", "text": "OK"}, '
                                     '{"type": "toolCall", "name": "bash"}]') + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "incomplete", "verdict": "none", "line": "incomplete"},
    {"name": "stop reason not stop",
     "raw": (_MESSAGE.format(role="assistant", reason="length", content=_TEXT_OK) + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "incomplete", "verdict": "none", "line": "incomplete"},
    {"name": "non-assistant message_end after the assistant",
     "raw": (_MESSAGE.format(role="assistant", reason="stop", content=_TEXT_OK)
             + _MESSAGE.format(role="user", reason="stop", content=_TEXT_OK)
             + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "complete", "verdict": "ok", "line": "OK"},
    {"name": "last text prose following earlier OK",
     "raw": (_MESSAGE.format(role="assistant", reason="stop",
                             content='[{"type": "text", "text": "verdict: OK\\n\\nAll done, nothing to report."}]')
             + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": True, "classification": "complete", "verdict": "none", "line": None},
    {"name": "open with absent exit", "raw": (_MESSAGE.format(role="assistant", reason="stop",
                                                              content=_TEXT_OK) + _SETTLED).encode("utf-8"),
     "exit_code": None, "ended": True, "classification": "open", "verdict": "none", "line": "open"},
    {"name": "open with ended false", "raw": (_MESSAGE.format(role="assistant", reason="stop",
                                                              content=_TEXT_OK) + _SETTLED).encode("utf-8"),
     "exit_code": 0, "ended": False, "classification": "open", "verdict": "none", "line": "open"},
    {"name": "nonzero exit with missing log", "raw": None, "exit_code": 3, "ended": True,
     "classification": "error(exit 3)", "verdict": "error", "line": "error(exit 3)"},
    # F1 (blocking): a later `message_end` with a non-object message must not resurrect the earlier OK.
    {"name": "malformed message after an earlier OK",
     "raw": _OK_PREFIX + _BROKEN_MESSAGE + _SETTLED_BYTES,
     "exit_code": 0, "ended": True, "classification": "incomplete", "verdict": "none", "line": "incomplete"},
    {"name": "malformed latest assistant content after an earlier OK",
     "raw": (_OK_PREFIX + _MESSAGE.format(role="assistant", reason="stop", content='"BROKEN"').encode("utf-8")
             + _SETTLED_BYTES),
     "exit_code": 0, "ended": True, "classification": "incomplete", "verdict": "none", "line": "incomplete"},
    # F2 (major): the final error stop is classified before its content blocks are validated.
    {"name": "error stop with malformed content after an earlier OK",
     "raw": (_OK_PREFIX + _MESSAGE.format(role="assistant", reason="error", content='"BROKEN"').encode("utf-8")
             + _SETTLED_BYTES),
     "exit_code": 0, "ended": True, "classification": "error(stop)", "verdict": "error", "line": "error(stop)"},
    # F3 (major): NaN/Infinity/-Infinity are not JSON, at any depth.
    {"name": "NaN record before a settled OK", "raw": b'{"unused":NaN}\n' + _OK_RUN,
     "exit_code": 0, "ended": True, "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
    {"name": "Infinity record before a settled OK", "raw": b'{"unused":Infinity}\n' + _OK_RUN,
     "exit_code": 0, "ended": True, "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
    {"name": "-Infinity record before a settled OK", "raw": b'{"unused":-Infinity}\n' + _OK_RUN,
     "exit_code": 0, "ended": True, "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
    {"name": "nested non-JSON constants before a settled OK",
     "raw": b'{"unused": {"deep": [{"x": NaN}], "y": Infinity, "z": [-Infinity]}}\n' + _OK_RUN,
     "exit_code": 0, "ended": True, "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
)

_PF_PROMPT = "Read /w/.devrun/pi-n1/briefs/b.md and do exactly what it says. Work only in /w."

# Detection vectors: the plan's true forms, the recorded merged AC10 shapes, and the false forms that
# must never be classified as Pi JSON (wrappers are never given to this function in production, but the
# pure vector stays pure).
ARGV_CASES = (
    ("bare pi, separate mode", ["pi", "--mode", "json"], True),
    ("bare pi, inline mode", ["pi", "--mode=json"], True),
    ("absolute pi, separate mode", ["/x/pi", "--mode", "json"], True),
    ("absolute pi, inline mode", ["/x/pi", "--mode=json"], True),
    ("recorded AC10 shape, separate mode",
     ["pi", "-p", "--mode", "json", "--model", "M", "--exclude-tools", "mcp__*", _PF_PROMPT], True),
    ("recorded AC10 shape, inline mode", ["pi", "-p", "--mode=json", "--model", "M", _PF_PROMPT], True),
    ("sandbox-exec prefix", ["sandbox-exec", "-f", "/x/seat.sb", "--", "pi", "--mode", "json"], False),
    ("bwrap prefix", ["bwrap", "--ro-bind", "/", "/", "--", "pi", "--mode=json"], False),
    ("pi-profile wrapper", ["pi-profile", "--mode", "json"], False),
    ("claude stream-json", ["claude", "-p", "--output-format", "stream-json"], False),
    ("missing mode", ["pi", "-p", "--model", "M"], False),
    ("nonadjacent mode value", ["pi", "--mode", "text", "json"], False),
    ("nonadjacent mode token", ["pi", "json", "--mode"], False),
    ("empty argv", [], False),
    ("non-string executable", [None, "--mode", "json"], False),
)


class TestPiResultRules(unittest.TestCase):
    def test_terminal_matrix(self):
        for case in V3_CASES + MORE_CASES:
            with self.subTest(case=case["name"]):
                got = pi_results.terminal_result(case["raw"], case["exit_code"], case["ended"])
                self.assertEqual(got, (case["classification"], case["verdict"], case["line"]))
                if case["classification"] != "complete":
                    self.assertNotIn(case["verdict"], ("ok", "blocking", "blocked"))
        for name, argv, expected in ARGV_CASES:
            with self.subTest(argv=name):
                self.assertIs(pi_results.is_pi_json(argv), expected)
        with self.subTest(case="ended defaults to true"):
            raw = (_MESSAGE.format(role="assistant", reason="stop", content=_TEXT_OK)
                   + _SETTLED).encode("utf-8")
            self.assertEqual(pi_results.terminal_result(raw, 0), ("complete", "ok", "OK"))


if __name__ == "__main__":
    unittest.main()
