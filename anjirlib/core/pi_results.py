"""PI-N1 R5/R11: the pure, fail-closed terminal-result evaluator for one managed Pi `--mode json` run.

This is the spec §4 precedence and nothing else: a run with no end/exit is `open`; a nonzero child exit is
`error(exit N)`; a missing/empty log is `no-evidence`; every nonblank line must be an LF-terminated strict JSON
object (the `NaN`/`Infinity`/`-Infinity` decoder extensions are refused) and the final record an `agent_settled`
with a boolean `aborted`, else `unevaluable`; `aborted` true is `aborted`; no usable assistant `message_end`
(absent, or a `message_end` whose `message` is not an object) is `incomplete`; a final `stopReason: error` is
`error(stop)` before its content is validated; any other final stop reason or a `toolCall` block is `incomplete`;
only then is the run `complete`, and its final assistant text line is handed to the unchanged
`seat_runs.log_verdict`. It never skips a bad record,
never searches backward for a settlement, never scans earlier prose for a verdict, and never imports the
supplied replay script. Only classification `complete` lets the caller consult a fresh result file.
"""
import json
import os

from . import seat_runs

SETTLED = "agent_settled"

def is_pi_json(argv):
    """Spec §4: the child argv is Pi JSON mode (executable basename exactly `pi`, then one mode form)."""
    if not argv or not isinstance(argv[0], str):
        return False
    if os.path.basename(argv[0]) != "pi":
        return False
    tokens = list(argv[1:])
    for index, token in enumerate(tokens):
        if token == "--mode=json":
            return True
        if token == "--mode" and index + 1 < len(tokens) and tokens[index + 1] == "json":
            return True
    return False

def terminal_result(raw, exit_code, ended=True):
    """Spec §4: `(classification, stored verdict, verdict_line)` for one Pi JSON run; never raises."""
    if not ended or exit_code is None:
        return ("open", "none", "open")
    if exit_code != 0:
        line = f"error(exit {exit_code})"
        return (line, "error", line)
    if raw is None:
        return ("no-evidence", "none", "no-evidence")
    text = _decode(raw)
    if text is None:
        return ("unevaluable", "none", "unevaluable")
    events = _events(text)
    if events is None:
        return ("unevaluable", "none", "unevaluable")
    if not events:
        return ("no-evidence", "none", "no-evidence")
    last = events[-1]
    if last.get("type") != SETTLED or not isinstance(last.get("aborted"), bool):
        return ("unevaluable", "none", "unevaluable")
    if last["aborted"]:
        return ("aborted", "none", "aborted")
    message = _final_message(events)
    if message is None:
        return ("incomplete", "none", "incomplete")
    stop = message.get("stopReason")
    if stop == "error":
        return ("error(stop)", "error", "error(stop)")
    blocks = _blocks(message)
    if blocks is None:
        return ("incomplete", "none", "incomplete")
    if stop != "stop" or any(block.get("type") == "toolCall" for block in blocks):
        return ("incomplete", "none", "incomplete")
    assistant_text = _text(blocks)
    if assistant_text is None:
        return ("incomplete", "none", "incomplete")
    verdict, line = seat_runs.log_verdict(_last_text_line(assistant_text), 0)
    return ("complete", verdict, line)

def _decode(raw):
    """The raw log as strict UTF-8 text, or None when the value is not UTF-8 bytes."""
    if not isinstance(raw, bytes):
        return None
    try:
        return raw.decode("utf-8")
    except UnicodeDecodeError:
        return None

def _events(text):
    """Every nonblank record as a JSON object, or None when the strict LF/JSON framing is broken."""
    lines = text.split("\n")
    if lines[-1] != "":
        return None
    events = []
    for line in lines[:-1]:
        if not line.strip():
            continue
        try:
            event = json.loads(line, parse_constant=_reject_constant)
        except ValueError:
            return None
        if not isinstance(event, dict):
            return None
        events.append(event)
    return events

def _reject_constant(_value):
    """`json.loads` accepts NaN/Infinity/-Infinity by default; JSON has no such values, so refuse them."""
    raise ValueError("not a JSON constant")

def _final_message(events):
    """The last assistant `message_end` message, or None when the run recorded no usable assistant message.

    The final record is already known to be the settlement, so every event is inspected: a settlement
    record is never a `message_end`, and an earlier settlement is not one either. A `message_end` whose
    `message` is not an object cannot be inspected for its role or completion state, so it is refused
    rather than skipped: an earlier assistant never survives later malformed message evidence. A message
    that is an object with any other role is a legitimate non-assistant message and is ignored.
    """
    final = None
    for event in events:
        if event.get("type") != "message_end":
            continue
        message = event.get("message")
        if not isinstance(message, dict):
            return None
        if message.get("role") == "assistant":
            final = message
    return final

def _blocks(message):
    """The message's content blocks, or None when the content shape is not a list of objects."""
    blocks = message.get("content")
    if blocks is None:
        return []
    if not isinstance(blocks, list):
        return None
    if not all(isinstance(block, dict) for block in blocks):
        return None
    return blocks

def _text(blocks):
    """The concatenated `text` of the text blocks, or None when a text value is not a string."""
    parts = []
    for block in blocks:
        if block.get("type") != "text":
            continue
        value = block.get("text", "")
        if not isinstance(value, str):
            return None
        parts.append(value)
    return "".join(parts)

def _last_text_line(text):
    """The final nonempty line of the assistant text, or "" when it has none."""
    lines = [line for line in text.splitlines() if line.strip()]
    return lines[-1] if lines else ""
