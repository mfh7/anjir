"""Core operations available from F2 (foundation spec §6)."""
from anjirlib.api import registry


@registry.operation("health", registry.READ,
                    input={"type": "object", "additionalProperties": False},
                    output={"type": "object", "required": ["ok", "api_version", "events_max_id"],
                            "additionalProperties": False,
                            "properties": {"ok": {"type": "boolean"}, "api_version": {"type": "integer"},
                                           "events_max_id": {"type": "integer"}}})
def health(conn, identity):
    """The API and the ledger are reachable; events_max_id lets a client resume /v1/events. No path or
    environment value is returned (AD3: operations take input from the caller, not the environment)."""
    return {"ok": True, "api_version": registry.API_VERSION,
            "events_max_id": conn.execute("SELECT COALESCE(MAX(id), 0) FROM events").fetchone()[0]}
