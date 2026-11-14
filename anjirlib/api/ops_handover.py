"""Handover operations (foundation F11, spec §3): the `handover_offer`, `handover_accept` and
`handover_cancel` writes, open to a registered Claude or Pi session (PI-N1 R2).

Every operation takes an AD3-resolved identity; it never prints, parses arguments, reads the environment,
the facade or an implicit cwd, and returns a closed JSON dict. Schema and body validation happen before any
write, and the core `AnjirError` surfaces as it does in F6/F7/F10. All three writes accept only a registered,
string-named Claude or Pi session whose recorded harness and native id match the identity, matching the F6
`register`, F7 `send` and F10 `wrap`/`claim` rule: a Codex, terminal, HTTP-agent, missing/non-string or
unregistered identity raises ValueError before any write. The bodies delegate to the shared `core.handover`
data helpers (`handover_offer_data`, `handover_accept_data`, `handover_cancel_data`) and never run SQL of
their own. The offer deliberately never starts the sender watcher, and the cancel never exposes the terminal
`--by-user` path: both stay CLI-only (FA carry-over).
"""
import os

from anjirlib.api import registry
import anjirlib.core.handover as core_handover
import anjirlib.core.sessions as core_sessions

PERMISSION_MODES = ["auto", "default", "plan", "acceptEdits", "bypassPermissions", "dontAsk", "manual"]

_OFFER_INPUT = {"type": "object", "required": ["seat", "file"], "additionalProperties": False,
                "properties": {"seat": {"type": "string"},
                               "file": {"type": ["string", "null"]},
                               "model": {"type": ["string", "null"]},
                               "permission_mode": {"type": "string", "enum": PERMISSION_MODES},
                               "to": {"type": ["string", "null"]},
                               "backup": {"type": ["string", "null"]}}}
_SEAT_INPUT = {"type": "object", "required": ["seat"], "additionalProperties": False,
               "properties": {"seat": {"type": "string"}}}


def _claude_session(conn, identity):
    """The (name, harness, native) of a registered, string-named Claude or Pi session, else ValueError. The
    same rule as F6 `register`, F7 `send` and F10 `wrap`/`claim`: Codex, terminal, HTTP-agent, missing/non-
    string or unregistered identities are refused before any ledger or event write. PI-N1: the identity's
    harness must equal the recorded row's harness and the native ids must match."""
    if identity.get("principal") != "session":
        raise ValueError("handover: only a session principal may write")
    harness, native_id, name = identity.get("harness"), identity.get("native_id"), identity.get("name")
    if harness == "codex":
        raise ValueError("handover: Codex sessions use the handoff/outbox paths, not handover operations")
    if harness not in ("claude", "pi"):
        raise ValueError(f"handover: unsupported harness {harness!r}")
    if not isinstance(native_id, str) or not native_id:
        raise ValueError("handover: a string native_id is required")
    if not isinstance(name, str) or not name:
        raise ValueError("handover: a registered session name is required")
    view = core_sessions.find_session(conn, name)
    if view is None or view["harness"] != harness or view["native_id"] != native_id:
        raise ValueError(f"handover: session {name!r} is not registered for this native id")
    return name, harness, native_id


def _string_or_null(name, value):
    if value is not None and not isinstance(value, str):
        raise ValueError(f"handover_offer: {name} must be a string or null")


@registry.operation("handover_offer", registry.WRITE,
                    input=_OFFER_INPUT,
                    output={"type": "object", "required": ["id", "seat", "state", "file", "launch"],
                            "additionalProperties": False,
                            "properties": {"id": {"type": "string"}, "seat": {"type": "string"},
                                           "state": {"type": "string", "enum": ["open"]},
                                           "file": {"type": "string"}, "launch": {"type": "string"}}})
def handover_offer(conn, identity, seat, file, model=None, permission_mode="auto", to=None, backup=None):
    """Offer `seat` for handover as the registered Claude or Pi session and return the closed ordered
    `{"id": "h-...", "seat": string, "state": "open", "file": string, "launch": string}`. `seat` must be a
    non-empty string; a supplied `file` must be a non-empty absolute path (never resolved against the cwd),
    while `null` or `""` uses the seat's existing open handoff and fails `AnjirError` if there is none.
    `model`, `to` and `backup` are string-or-null; `permission_mode` is the closed CLI enum. The body
    delegates to the shared core helper and starts no watcher. Only a registered, string-named Claude or Pi
    session may offer; every other identity raises ValueError before any write."""
    _claude_session(conn, identity)
    if not isinstance(seat, str) or not seat:
        raise ValueError("handover_offer: seat must be a non-empty string")
    if file is not None:
        if not isinstance(file, str):
            raise ValueError("handover_offer: file must be a string or null")
        if file and not os.path.isabs(file):
            raise ValueError("handover_offer: file must be an absolute path")
    _string_or_null("model", model)
    _string_or_null("to", to)
    _string_or_null("backup", backup)
    return core_handover.handover_offer_data(conn, seat, file, model, permission_mode, to, backup, identity)


@registry.operation("handover_accept", registry.WRITE,
                    input={"type": "object", "required": ["seat"], "additionalProperties": False,
                           "properties": {"seat": {"type": "string"},
                                          "actor": {"type": ["string", "null"]}}},
                    output={"type": "object", "required": ["id", "seat", "state", "text"],
                            "additionalProperties": False,
                            "properties": {"id": {"type": "string"}, "seat": {"type": "string"},
                                           "state": {"type": "string", "enum": ["accepted"]},
                                           "text": {"type": "string"}}})
def handover_accept(conn, identity, seat, actor=None):
    """Accept the open `seat` offer as the registered Claude or Pi session and return the closed ordered
    `{"id": string, "seat": string, "state": "accepted", "text": string}`. `text` is exactly the CLI core
    return (`you now hold seat ...` plus the claimed handoff text when present). The body performs the same
    profile, bounded-wait, accepted-notice, claim and handover-check effects as the CLI, but the profile
    stdout line is suppressed. The optional `actor` is the explicit receiver actor choice (validated inside
    the accept transaction; §3.8). Only a registered, string-named Claude or Pi session may accept; every
    other identity raises ValueError before any write. A registered-but-not-alive receiver keeps the core refusal
    event/notice and surfaces `AnjirError`."""
    _claude_session(conn, identity)
    if not isinstance(seat, str) or not seat:
        raise ValueError("handover_accept: seat must be a non-empty string")
    _string_or_null("actor", actor)
    return core_handover.handover_accept_data(conn, seat, identity, actor=actor)


@registry.operation("handover_cancel", registry.WRITE,
                    input=_SEAT_INPUT,
                    output={"type": "object", "required": ["id", "seat", "state"], "additionalProperties": False,
                            "properties": {"id": {"type": "string"}, "seat": {"type": "string"},
                                           "state": {"type": "string", "enum": ["cancelled"]}}})
def handover_cancel(conn, identity, seat):
    """Cancel the open `seat` offer as the registered Claude or Pi session (the sender) and return the
    closed ordered `{"id": string, "seat": string, "state": "cancelled"}`. The body uses the shared core
    cancel rule with no terminal `--by-user` path and no environment/cwd read, so only the recorded sender
    may cancel. Only a registered, string-named Claude or Pi session may cancel; every other identity raises
    ValueError before any write."""
    _claude_session(conn, identity)
    if not isinstance(seat, str) or not seat:
        raise ValueError("handover_cancel: seat must be a non-empty string")
    return core_handover.handover_cancel_data(conn, seat, identity)
