"""Handoff operations (foundation F10, spec §4): the `handoffs_list` read and the `wrap` and `claim`
writes, open to a registered Claude or Pi session (PI-N1 R2).

Every operation takes an AD3-resolved identity; it never prints, parses arguments, reads the environment,
the facade or an implicit cwd, and returns a closed JSON dict. Schema and body validation happen before any
write, and the core `AnjirError` surfaces as it does in F6/F7. `handoffs_list` is a read and accepts every
identity the API resolves, including the HTTP agent; the two writes accept only a registered, string-named
Claude or Pi session whose recorded harness and native id match the identity, matching the F6 `register` and
F7 `send` rule. The operation `wrap` deliberately has no `unkeyed` input and `claim` supplies `who` only from
the identity: both stay CLI-only paths.
"""
import math
import time

from anjirlib.api import registry
import anjirlib.core.handoffs as handoffs
import anjirlib.core.sessions as core_sessions

_HANDOFFS_ROW = {"type": "object",
                 "required": ["id", "age_seconds", "key_label", "author_name", "title"],
                 "additionalProperties": False,
                 "properties": {"id": {"type": "string"}, "age_seconds": {"type": "integer"},
                                "key_label": {"type": "string"}, "author_name": {"type": "string"},
                                "title": {"type": "string"}}}
_LIST_INPUT = {"type": "object", "required": ["cwd"], "additionalProperties": False,
               "properties": {"cwd": {"type": "string"},
                              "days": {"type": ["number", "null"]},
                              "limit": {"type": ["integer", "null"]}}}
_WRAP_INPUT = {"type": "object", "required": ["cwd", "title", "body"], "additionalProperties": False,
               "properties": {"cwd": {"type": "string"}, "title": {"type": "string"}, "body": {"type": "string"}}}
_CLAIM_INPUT = {"type": "object", "required": ["id"], "additionalProperties": False,
                "properties": {"id": {"type": "string"}}}
_CLAIM_STATES = ["claimed", "already_claimed_by_self", "claimed_by_other", "superseded"]


def _claude_session(conn, identity):
    """The (name, harness, native) of a registered, string-named Claude or Pi session, else ValueError. The
    same rule as F6 `register`/F7 `send`: Codex, terminal, HTTP-agent, missing/non-string or unregistered
    identities are refused before any ledger or event write. PI-N1: a Pi session is the same kind of
    registered, string-named caller; the identity's harness must equal the recorded row's harness and the
    native ids must match."""
    if identity.get("principal") != "session":
        raise ValueError("handoff: only a session principal may write")
    harness, native_id, name = identity.get("harness"), identity.get("native_id"), identity.get("name")
    if harness == "codex":
        raise ValueError("handoff: Codex sessions write handoffs through the outbox")
    if harness not in ("claude", "pi"):
        raise ValueError(f"handoff: unsupported harness {harness!r}")
    if not isinstance(native_id, str) or not native_id:
        raise ValueError("handoff: a string native_id is required")
    if not isinstance(name, str) or not name:
        raise ValueError("handoff: a registered session name is required")
    view = core_sessions.find_session(conn, name)
    if view is None or view["harness"] != harness or view["native_id"] != native_id:
        raise ValueError(f"handoff: session {name!r} is not registered for this native id")
    return name, harness, native_id


@registry.operation("handoffs_list", registry.READ,
                    input=_LIST_INPUT,
                    output={"type": "object", "required": ["handoffs"], "additionalProperties": False,
                            "properties": {"handoffs": {"type": "array", "items": _HANDOFFS_ROW}}})
def handoffs_list(conn, identity, cwd, days=handoffs.LIST_DAYS, limit=None):
    """The open handoffs of `cwd`'s project, newest first, as the five non-sensitive fields `id`,
    `age_seconds`, `key_label`, `author_name` and `title` in that order. `cwd` must be a non-empty string and
    only resolves `project_id` read-only; the loopback path restriction is FA carry-over. An omitted `days`
    is `LIST_DAYS`; `days: null` means all ages; otherwise it must be a finite, non-negative number. An
    omitted, `null` or `0` `limit` means all rows, a positive integer caps the count with no upper bound, and
    a negative `limit` is refused. Every identity may read; the body, cwd, project/native ids and claimed
    fields are never exposed and an unknown author is `"?"`."""
    if not isinstance(cwd, str) or not cwd:
        raise ValueError("handoffs_list: cwd must be a non-empty string")
    if days is not None:
        if not isinstance(days, (int, float)) or isinstance(days, bool) or not math.isfinite(days) or days < 0:
            raise ValueError("handoffs_list: days must be a finite number >= 0 or null")
    if limit is not None:
        if not isinstance(limit, int) or isinstance(limit, bool) or limit < 0:
            raise ValueError("handoffs_list: limit must be a non-negative integer or null")
    now = time.time()
    rows = handoffs.open_handoffs(conn, cwd, days=days, limit=limit or None, now=now)
    return {"handoffs": [{"id": r["id"], "age_seconds": int(max(now - r["created_at"], 0)),
                          "key_label": handoffs._key_label(r["key"]),
                          "author_name": r["author_name"] or "?", "title": r["title"]} for r in rows]}


@registry.operation("wrap", registry.WRITE,
                    input=_WRAP_INPUT,
                    output={"type": "object", "required": ["id", "key", "state"], "additionalProperties": False,
                            "properties": {"id": {"type": "string"}, "key": {"type": ["string", "null"]},
                                           "state": {"type": "string", "enum": ["open"]}}})
def wrap(conn, identity, cwd, title, body):
    """Write one handoff for the registered Claude or Pi session and return `{"id": "w-...", "key":
    string|null, "state": "open"}`. Only a registered, string-named Claude or Pi session may write; every
    other identity raises ValueError before any ledger or event write. `cwd`, `title` and `body` must be
    non-empty strings, the title/body limits come from the moved `_check_handoff`, and the key is computed
    exactly as the CLI does.
    No `unkeyed` input, stdin, environment, F9 queue, print, long-body warning or checkpoint is involved."""
    name, harness, native_id = _claude_session(conn, identity)
    if not isinstance(cwd, str) or not cwd:
        raise ValueError("wrap: cwd must be a non-empty string")
    if not isinstance(title, str) or not isinstance(body, str):
        raise ValueError("wrap: title and body must be strings")
    hid, key, _ = handoffs.write_handoff(conn, harness, native_id, name, cwd, title, body)
    return {"id": hid, "key": key, "state": "open"}


@registry.operation("claim", registry.WRITE,
                    input=_CLAIM_INPUT,
                    output={"type": "object", "required": ["id", "state", "text", "claimed"],
                            "additionalProperties": False,
                            "properties": {"id": {"type": "string"},
                                           "state": {"type": "string", "enum": _CLAIM_STATES},
                                           "text": {"type": "string"}, "claimed": {"type": "boolean"}}})
def claim(conn, identity, id):
    """Claim the handoff `id` as the registered Claude or Pi session, returning `{id, state, text, claimed}`.
    `who` is supplied only by the identity. The body delegates to the shared `handoffs.claim_data` with no SQL
    of its own, so `text` is the exact complete `claim_text` (including any `note:`) and `claimed` is true only
    for the atomic winner. `state` is the closed operation-outcome enum, never the raw ledger state; an unknown
    id stays an `AnjirError`. Only a registered, string-named Claude or Pi session may claim."""
    name, harness, native_id = _claude_session(conn, identity)
    return handoffs.claim_data(conn, id, (name, harness, native_id))
