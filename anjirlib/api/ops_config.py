"""SO2a §3.6 — the read-only `config_show` operation (R7, R8, R10, R12; AC28).

This is the one configuration read surface authorized by C5: no arguments, ANY principal, the exact
`config.show_data` result of the caller's **recorded** project. The project is resolved with the same rule
`ops_roster` uses (a session identity's recorded `sessions.project_id`, never the cwd and never an
environment identity), so a terminal, the HTTP agent or an unknown session reads the installation with a
null project. The operation is a pure delegate: `config.show_data` owns the effective read, and an
`AnjirError` from the served store propagates to the existing API error handling instead of being
suppressed into an empty configuration. No adapter, process, subprocess or stdout call is made here.

Only a READ operation is registered: explicit configuration writes stay terminal-only (§3.5/AD8) and no
configuration write is reachable over the API. `http` imports this module from its existing `ops_*`
registration import, so the operation is present wherever the API surface is built."""
from anjirlib.api import registry
from anjirlib.api.ops_roster import _identity_project
from anjirlib.core import config

_SOURCE = {"type": "object", "required": ["layer", "base"], "additionalProperties": False,
           "properties": {"layer": {"type": "string", "enum": ["default", "user"]},
                          "base": {"type": ["string", "null"]}}}
_SOURCES = {"type": "object", "required": ["seat", "actor", "setting"], "additionalProperties": False,
            "properties": {"seat": {"type": "object", "additionalProperties": _SOURCE},
                           "actor": {"type": "object", "additionalProperties": _SOURCE},
                           "setting": {"type": "object", "additionalProperties": _SOURCE}}}
_IGNORED = {"type": "object", "required": ["kind", "id"], "additionalProperties": False,
            "properties": {"kind": {"type": "string", "enum": ["seat", "actor"]},
                           "id": {"type": "string"}}}
_SELECTION = {"type": "object", "additionalProperties": False,
              "properties": {"schema": {"type": "integer"}, "id": {"type": "string"},
                             "name": {"type": "string"},
                             "seats": {"type": "array", "items": {"type": "string"}},
                             "actors": {"type": "array", "items": {"type": "string"}}}}
_OUTPUT = {"type": "object",
           "required": ["schema", "project_id", "seats", "actors", "team", "ignored", "hash",
                        "sources", "selection"],
           "additionalProperties": False,
           "properties": {"schema": {"type": "integer"},
                          "project_id": {"type": ["string", "null"]},
                          "seats": {"type": "object"},
                          "actors": {"type": "object"},
                          "team": {"type": ["string", "null"]},
                          "ignored": {"type": "array", "items": _IGNORED},
                          "hash": {"type": "string"},
                          "sources": _SOURCES,
                          "selection": _SELECTION,
                          "diagnostics": {"type": "array", "items": {"type": "object"}},
                          "retained": {"type": "array", "items": {"type": "object"}}}}


@registry.operation("config_show", registry.READ,
                    input={"type": "object", "additionalProperties": False},
                    output=_OUTPUT)
def config_show(conn, identity):
    """The effective configuration of the caller's recorded project: the exact §3.5 show document
    `{schema,project_id,seats,actors,team,ignored,hash,sources,selection}`. The project comes from the
    caller's recorded session row (never the cwd, never an environment identity); a terminal, the HTTP
    agent or an unknown session reads the installation with a null project. Read-only: the served store
    is never initialized or written, and configuration corruption propagates as an AnjirError."""
    return config.show_data(conn, _identity_project(conn, identity))
