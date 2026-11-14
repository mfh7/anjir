"""PI-N1 Task 3/4 (R5): the shared, pure synthetic v3 log shapes.

Data only: no evaluator logic, no import of the supplied replay script, no absolute paths. Each row
names the raw bytes of a managed Pi `--mode json` child's stdout log, that child's exit code, whether
the run ended, and the exact `(classification, stored verdict, verdict_line)` the spec §4 precedence
must produce. Task 3's pure matrix (`tests/test_pi_result_rules.py`) and Task 4's managed-run subtests
(`tests/test_pi_json_verdict.py`) both consume this one table.
"""

# The three records of a settled, successful turn, exactly as the v3 fixture shapes spell them.
_AGENT_START = '{"type": "agent_start"}\n'
_TURN_START = '{"type": "turn_start"}\n'
_OK_MESSAGE = ('{"type": "message_end", "message": {"role": "assistant", "stopReason": "stop", '
               '"content": [{"type": "text", "text": "done\\n\\nOK"}]}}\n')
_SETTLED = '{"type": "agent_settled", "aborted": false}\n'
_BASE = _AGENT_START + _TURN_START + _OK_MESSAGE
_TOOL_MESSAGE = ('{"type": "message_end", "message": {"role": "assistant", "stopReason": "toolUse", '
                 '"content": [{"type": "text", "text": "done\\n\\nOK"}, '
                 '{"type": "toolCall", "name": "bash"}]}}\n')
_ERROR_MESSAGE = ('{"type": "message_end", "message": {"role": "assistant", "stopReason": "error", '
                  '"content": []}}\n')

V3_CASES = (
    {"name": "settled OK",
     "raw": (_BASE + _SETTLED).encode("utf-8"), "exit_code": 0, "ended": True,
     "classification": "complete", "verdict": "ok", "line": "OK"},
    {"name": "settled OK then truncated record",
     "raw": (_BASE + _SETTLED + '{"type":"agent_start"').encode("utf-8"), "exit_code": 0, "ended": True,
     "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
    {"name": "settled OK then malformed record",
     "raw": (_BASE + _SETTLED + '{"type":"agent_start",BROKEN}\n').encode("utf-8"), "exit_code": 0,
     "ended": True, "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
    {"name": "settled OK then new unfinished work",
     "raw": (_BASE + _SETTLED + _AGENT_START).encode("utf-8"), "exit_code": 0, "ended": True,
     "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
    {"name": "settle without aborted field",
     "raw": (_BASE + '{"type": "agent_settled"}\n').encode("utf-8"), "exit_code": 0, "ended": True,
     "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
    {"name": "settle with aborted as string",
     "raw": (_BASE + '{"type": "agent_settled", "aborted": "false"}\n').encode("utf-8"), "exit_code": 0,
     "ended": True, "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
    {"name": "no settle at all",
     "raw": _BASE.encode("utf-8"), "exit_code": 0, "ended": True,
     "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
    {"name": "OK text with tool call, settled",
     "raw": (_TOOL_MESSAGE + _SETTLED).encode("utf-8"), "exit_code": 0, "ended": True,
     "classification": "incomplete", "verdict": "none", "line": "incomplete"},
    {"name": "abort after apparent OK",
     "raw": (_BASE + '{"type": "agent_settled", "aborted": true}\n').encode("utf-8"), "exit_code": 0,
     "ended": True, "classification": "aborted", "verdict": "none", "line": "aborted"},
    {"name": "error stop after OK",
     "raw": (_BASE + _ERROR_MESSAGE + _SETTLED).encode("utf-8"), "exit_code": 0, "ended": True,
     "classification": "error(stop)", "verdict": "error", "line": "error(stop)"},
    {"name": "nonzero exit after settled OK",
     "raw": (_BASE + _SETTLED).encode("utf-8"), "exit_code": 1, "ended": True,
     "classification": "error(exit 1)", "verdict": "error", "line": "error(exit 1)"},
    {"name": "non-object JSON line",
     "raw": (_BASE + "[1,2]\n" + _SETTLED).encode("utf-8"), "exit_code": 0, "ended": True,
     "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
    {"name": "settled OK, final record without LF",
     "raw": (_BASE + _SETTLED.rstrip("\n")).encode("utf-8"), "exit_code": 0, "ended": True,
     "classification": "unevaluable", "verdict": "none", "line": "unevaluable"},
)
