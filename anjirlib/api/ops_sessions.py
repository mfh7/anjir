"""Recorded-state session operations (foundation F6, spec §4): the `sessions` read and the Claude-only
in-process `register` write.

Only the core session module's data helpers are used; the decorated bodies delegate and never print,
parse, read cwd/environment or probe liveness. The module is imported as `core_sessions` because the
function registered literally as `sessions` would otherwise shadow it.
"""
from anjirlib.api import registry
from anjirlib.core import sessions as core_sessions

_ROW = {"type": "object",
        "required": list(core_sessions.SESSION_ROW_FIELDS),
        "additionalProperties": False,
        "properties": {"name": {"type": "string"}, "harness": {"type": "string"},
                       "last_model": {"type": ["string", "null"]}, "model_source": {"type": ["string", "null"]},
                       "tier": {"type": ["string", "null"]}, "project_id": {"type": ["string", "null"]},
                       "last_seen": {"type": ["number", "null"]}}}


@registry.operation("sessions", registry.READ,
                    input={"type": "object", "additionalProperties": False},
                    output={"type": "object", "required": ["sessions"], "additionalProperties": False,
                            "properties": {"sessions": {"type": "array", "items": _ROW}}})
def sessions(conn, identity):
    """Every recorded session ledger row, ordered by name ascending. Each record exposes exactly
    name, harness, last_model, model_source, tier, project_id and last_seen in that field order; the
    socket, native id and cwd are never returned and no liveness probe, environment or cwd read occurs."""
    return {"sessions": core_sessions.session_rows(conn)}


@registry.operation("register", registry.WRITE,
                    input={"type": "object", "required": ["cwd", "socket"], "additionalProperties": False,
                           "properties": {"cwd": {"type": "string"}, "socket": {"type": ["string", "null"]},
                                          "name": {"type": ["string", "null"]}}},
                    output={"type": "object", "required": list(core_sessions.SESSION_ROW_FIELDS),
                            "additionalProperties": False,
                            "properties": {"name": {"type": "string"}, "harness": {"type": "string"},
                                           "last_model": {"type": ["string", "null"]},
                                           "model_source": {"type": ["string", "null"]},
                                           "tier": {"type": ["string", "null"]},
                                           "project_id": {"type": ["string", "null"]},
                                           "last_seen": {"type": ["number", "null"]}}})
def register(conn, identity, cwd, socket=None, name=None):
    """Bind the supplied Claude session identity (principal "session", harness "claude", string native
    id) to the supplied cwd/socket/name and return its recorded post-registration row with the same
    seven fields and field order as a `sessions` item. Every other identity (terminal, HTTP agent,
    missing/non-string native id, wrong harness including Codex) is refused with ValueError before a
    write. Only binding happens: unlike CLI register there is no profile, handoff, handover-check or
    checkpoint side effect."""
    return core_sessions.register_operation_data(conn, identity, cwd, socket=socket, name=name)
