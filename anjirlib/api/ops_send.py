"""Send operation (foundation F7, spec §5): the in-process `send` write.

Only a resolved Claude `session` identity with a registered string name may send; every other identity
(terminal, HTTP agent, Codex, unregistered/unnamed) is refused with ValueError before any write. The body
delegates an existing-conversation request to the core send rules and never prints, parses, reads cwd or
the environment, starts a watcher or performs handover checks. `cwd`, `resend_of`, `msg_id`, `sender_model`
and `adapters` are not accepted: resend stays CLI/outbox-only and the adapter map keeps its core default.
"""
from anjirlib.api import registry
from anjirlib.core import send as core_send
from anjirlib.core import occupancy, sessions

_SEND_INPUT = {"type": "object", "required": ["conv", "recipients", "text"], "additionalProperties": False,
               "properties": {"conv": {"type": "string"},
                              "recipients": {"type": "array", "items": {"type": "string"}},
                              "text": {"type": "string"},
                              "reply_to": {"type": "array", "items": {"type": "string"}},
                              "fyi": {"type": "boolean"},
                              "deadline": {"type": "number"},
                              "verdict": {"type": "boolean"}}}


@registry.operation("send", registry.WRITE,
                    input=_SEND_INPUT,
                    output={"type": "object", "required": ["msg_id", "results"], "additionalProperties": False,
                            "properties": {"msg_id": {"type": "string"},
                                           "results": {"type": "object"}}})
def send(conn, identity, conv, recipients, text, reply_to=(), fyi=False, deadline=None, verdict=False):
    """Send `text` on the existing conversation `conv` to the named `recipients`, with the current reply,
    deadline, FYI and verdict semantics, and return the JSON-serialisable `{"msg_id": string, "results":
    object}` equivalent of the CLI result. Only a registered Claude session name may send; a Codex,
    terminal, HTTP-agent, unregistered or unnamed identity and an empty recipients list raise ValueError
    before any write. A missing conversation, an unknown recipient or any other core refusal raises the
    core `AnjirError` instead, and the `verdict_refused` paths write an event before raising. No `cwd` is
    read and no watcher, handover check, conversation or resend side effect occurs."""
    if identity.get("principal") != "session":
        raise ValueError("send: only a session principal can send")
    harness, native_id, name = identity.get("harness"), identity.get("native_id"), identity.get("name")
    if harness == "codex":
        raise ValueError("send: Codex sessions send through the outbox")
    if harness != "claude":
        raise ValueError(f"send: unsupported harness {harness!r}")
    if not isinstance(native_id, str) or not native_id:
        raise ValueError("send: a string native_id is required")
    if not isinstance(name, str) or not name:
        raise ValueError("send: a registered session name is required")
    me = sessions.find_session(conn, name)
    if me is None or me["harness"] != "claude" or me["native_id"] != native_id:
        raise ValueError(f"send: session {name!r} is not registered for this native id")
    if not recipients:
        raise ValueError("send: recipients must not be empty")
    me = sessions.get_session(conn, name)
    resolved = [occupancy.resolve(conn, r, me["project_id"]) for r in recipients]
    msg_id, results = core_send.send(conn, conv, name, resolved, text, reply_to=reply_to, fyi=fyi,
                                     deadline=deadline, verdict=verdict)
    return {"msg_id": msg_id, "results": results}
