"""Recorded-state roster operations (foundation F3, spec §4.3): `roster` and `whoami` reads.

Only the roster module's recorded-data helpers are used; they obtain configuration through
config.effective on the served connection. No adapters, processes or environment identity are imported.
SO2a §3.4/§3.6: configuration corruption is never suppressed into an empty roster; an AnjirError from the
served store propagates to the existing API error handling. The module is imported as `core_roster` because
the functions registered literally as `roster` and `whoami` would otherwise shadow it."""
from anjirlib.api import registry
from anjirlib.core import roster as core_roster, sessions as core_sessions


def _identity_project(conn, identity):
    """§3.12/AC42: the caller's recorded project, never the cwd. A session identity resolves its recorded
    sessions row; a non-session identity (the HTTP agent, a terminal) has no project and sees the
    installation seats vacant."""
    if identity.get("principal") != "session":
        return None
    view = core_sessions.session_by_native(conn, identity.get("harness"), identity.get("native_id"))
    return view["project_id"] if view is not None else None

_SEAT_OPTIONAL = {"character": {"type": ["string", "null"]}, "duties": {"type": ["string", "null"]},
                  "profile": {"type": ["string", "null"]}}
_ACTOR = {"type": "object", "required": ["id", "name"], "additionalProperties": False,
          "properties": {"id": {"type": "string"}, "name": {"type": "string"}}}
_OCCUPANT = {"type": ["object", "null"],
             "required": ["harness", "last_model", "actor", "occupancy"], "additionalProperties": False,
             "properties": {"harness": {"type": "string"}, "last_model": {"type": ["string", "null"]},
                            "actor": {"type": ["object", "null"], "required": ["id", "name"],
                                      "additionalProperties": False,
                                      "properties": {"id": {"type": "string"}, "name": {"type": "string"}}},
                            "occupancy": {"type": ["string", "null"]}}}
# ROSTER R6: the seat metadata every roster/whoami read exposes (division and reporting seat are informational).
_SEAT_META = {"division": {"type": ["string", "null"]}, "reports_to": {"type": ["string", "null"]},
              "allowed_models": {"type": "array", "items": {"type": "string"}}}
_DIAGNOSTIC = {"type": "object", "required": ["kind", "seat", "sources", "detail"],
               "additionalProperties": False,
               "properties": {"kind": {"type": "string"}, "seat": {"type": "string"},
                              "sources": {"type": "array", "items": {
                                  "type": "object", "required": ["id", "status"],
                                  "additionalProperties": False,
                                  "properties": {"id": {"type": "string"}, "status": {"type": "string"}}}},
                              "detail": {"type": "string"}}}
_SEAT = {"type": "object", "required": ["name", "nickname", "position", "character", "duties", "profile",
                                         "actors", "expertise", "division", "reports_to", "allowed_models",
                                         "occupant", "runs"],
         "additionalProperties": False,
         "properties": {"name": {"type": "string"}, "nickname": {"type": "string"},
                        "position": {"type": "string"}, **_SEAT_OPTIONAL, **_SEAT_META,
                        "actors": {"type": "array", "items": {"type": "string"}},
                        "expertise": {"type": "array", "items": {"type": "string"}},
                        "occupant": _OCCUPANT, "runs": {"type": "integer"}}}
_WHOAMI_SEAT = {"type": ["object", "null"],
                "required": ["name", "nickname", "position", "character", "duties", "profile", "actors",
                             "expertise", "division", "reports_to", "allowed_models", "address", "project",
                             "actor", "occupancy"],
                "additionalProperties": False,
                "properties": {"name": {"type": "string"}, "nickname": {"type": "string"},
                               "position": {"type": "string"}, **_SEAT_OPTIONAL, **_SEAT_META,
                               "actors": {"type": "array", "items": {"type": "string"}},
                               "expertise": {"type": "array", "items": {"type": "string"}},
                               "address": {"type": "string"}, "project": {"type": ["string", "null"]},
                               "actor": _ACTOR, "occupancy": {"type": "string"}}}


@registry.operation("roster", registry.READ,
                    input={"type": "object", "additionalProperties": False},
                    output={"type": "object", "required": ["team", "seats"], "additionalProperties": False,
                            "properties": {"team": {"type": ["string", "null"]},
                                           "seats": {"type": "array", "items": _SEAT},
                                           "diagnostics": {"type": "array", "items": _DIAGNOSTIC}}})
def roster(conn, identity):
    """Declared effective seats and their recorded occupancy, in effective configuration order, from the
    effective configuration of the served project. Each seat exposes name/nickname/
    position/character/duties/profile, its effective `actors` and `expertise`, the party occupant
    (`harness`, `last_model`, actor `{id,name}` or null, occupancy id or null) and `runs`; `nickname` is
    always a string by the §3.2 display rule. The caller's recorded project scopes the read (never the cwd).
    Configuration corruption propagates as an AnjirError rather than being suppressed into an empty roster.
    Occupant is never a live probe, so a dead or stale session still appears."""
    return core_roster.roster_data(conn, _identity_project(conn, identity))


@registry.operation("whoami", registry.READ,
                    input={"type": "object", "additionalProperties": False},
                    output={"type": "object",
                            "required": ["principal", "name", "harness", "last_model", "seat"],
                            "additionalProperties": False,
                            "properties": {"principal": {"type": "string"},
                                           "name": {"type": ["string", "null"]},
                                           "harness": {"type": ["string", "null"]},
                                           "last_model": {"type": ["string", "null"]},
                                           "seat": _WHOAMI_SEAT}})
def whoami(conn, identity):
    """The supplied identity's recorded session handle and its active-occupancy seat, if any, from the
    effective configuration of the session's project. `name` stays the handle; `seat` is null without an
    active occupancy, else the seat object without occupant/runs plus address/project/actor/occupancy. Only
    a named recorded session reads the roster; a non-session identity and an unnamed session return null
    name/last_model/seat without reading it. No live probe and no ANJIR_DB/cwd fallback. Configuration
    corruption propagates as an AnjirError rather than being suppressed."""
    return core_roster.whoami_data(conn, identity)
