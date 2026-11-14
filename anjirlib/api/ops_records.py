"""R3 (read-only web view): the `runs` and `competence` read operations.

`runs` selects only the allow-listed `seat_runs` columns (never command, cwd, log, run_area, PF JSON, pids or
harness_ref); `verdict_line` and `override_reason` are stored free text and returned as stored. `competence`
returns the rows `anjir competence show` prints, from the same `competence.show_report` call. The bodies read no
environment or cwd, run no subprocess and print nothing: input comes from the caller and the ledger."""
import sqlite3
import time

from anjirlib.api import registry
from anjirlib.core import competence, config, seat_names, seat_runs, sync

RUN_FIELDS = ("id", "slice", "phase", "seat", "model", "actor", "project_id", "kind", "stack", "tier",
              "started_at", "ended_at", "exit_code", "verdict", "verdict_line", "override_reason", "containment")
DEFAULT_LIMIT, MAX_LIMIT = 50, 200

_S = {"type": "string"}
_SN = {"type": ["string", "null"]}
_NN = {"type": ["number", "null"]}
_RUN = {"type": "object", "required": list(RUN_FIELDS), "additionalProperties": False,
        "properties": {"id": _S, "slice": _S, "phase": _S, "seat": _S, "model": _S, "actor": _SN,
                       "project_id": _SN, "kind": _SN, "stack": _SN, "tier": _SN, "started_at": {"type": "number"},
                       "ended_at": _NN, "exit_code": {"type": ["integer", "null"]}, "verdict": _SN,
                       "verdict_line": _SN, "override_reason": _SN, "containment": _SN}}
_CELL = {"type": "object",
         "required": ["actor", "stack", "tier", "model", "status", "score", "events", "neutral", "age_days",
                      "declared", "ceiling"],
         "additionalProperties": False,
         "properties": {"actor": _S, "stack": _SN, "tier": _SN, "model": _SN, "status": _S, "score": _NN,
                        "events": {"type": "integer"}, "neutral": {"type": "integer"}, "age_days": _NN,
                        "declared": _SN, "ceiling": _SN}}
# R3.1 R4: one entry per configured actor, in configuration order; never a persona, source, hash or selection.
_ACTOR = {"type": "object", "required": ["id", "name", "model"], "additionalProperties": False,
          "properties": {"id": _S, "name": _S, "model": _SN}}
# R3.1 Task 13 fix 5: the ledger's sync state, the same reading the CLI's sync line prints.
_SYNC = {"type": "object", "required": ["hub", "synced_at", "skew"], "additionalProperties": False,
         "properties": {"hub": _SN, "synced_at": _NN, "skew": _NN}}


@registry.operation("runs", registry.READ,
                    input={"type": "object", "additionalProperties": False,
                           "properties": {"slice": {"type": "string"}, "limit": {"type": "integer"}}},
                    output={"type": "object", "required": ["runs"], "additionalProperties": False,
                            "properties": {"runs": {"type": "array", "items": _RUN}}})
def runs(conn, identity, slice=None, limit=DEFAULT_LIMIT):
    """The newest executed and refusal seat runs (never a PM-session row), newest first, at most `limit`
    (1-200, default 50), optionally for one slice. Only the allow-listed columns are read; a column the ledger
    lacks is null and a ledger without the table gives no runs."""
    if limit < 1 or limit > MAX_LIMIT:
        raise ValueError(f"runs: limit must be between 1 and {MAX_LIMIT}")
    if slice is not None and not seat_runs.SLICE_RE.fullmatch(slice):
        raise ValueError(f"runs: invalid slice {slice!r}")
    try:
        have = {row[1] for row in conn.execute("PRAGMA table_info(seat_runs)")}
        if not have:
            return {"runs": []}
        columns = ", ".join(f'"{name}"' if name in have else f"NULL AS {name}" for name in RUN_FIELDS)
        where, params = [], []
        if "kind" in have:
            where.append("(kind IS NULL OR kind IN ('seat','refusal'))")
        if slice is not None:
            where.append("slice=?")
            params.append(slice)
        sql = f"SELECT {columns} FROM seat_runs"
        if where:
            sql += " WHERE " + " AND ".join(where)
        sql += " ORDER BY started_at DESC, id DESC LIMIT ?"
        rows = [dict(zip(RUN_FIELDS, tuple(row))) for row in conn.execute(sql, (*params, limit))]
    except sqlite3.OperationalError as e:  # same rule as seat_runs.report_data: only a missing table is "no rows"
        if "no such table" not in str(e):
            raise
        return {"runs": []}
    for row in rows:
        row["seat"] = seat_names.canonical(row["seat"])
    return {"runs": rows}


@registry.operation("competence", registry.READ,
                    input={"type": "object", "additionalProperties": False,
                           "properties": {"actor": {"type": "string"}}},
                    output={"type": "object", "required": ["now", "rows", "actors", "sync"],
                            "additionalProperties": False,
                            "properties": {"now": {"type": "number"},
                                           "rows": {"type": "array", "items": _CELL},
                                           "actors": {"type": "array", "items": _ACTOR},
                                           "sync": _SYNC}})
def competence_rows(conn, identity, actor=None):
    """The rows `anjir competence show [ACTOR]` prints, from the installation actors' models and every
    recorded competence event, plus the full configured actor list (id, name, model) in configuration order.
    A missing or empty configured name falls back to the actor id and a missing model to null. An input actor
    filters the evidence rows only. An actor that is neither configured nor in any event is a ValueError."""
    configured = config.effective(conn, None)["actors"]  # one snapshot: the model map and the actor list
    names = {actor_id: (body or {}).get("name") or actor_id for actor_id, body in configured.items()}
    models = {actor_id: (body or {}).get("model") for actor_id, body in configured.items()}
    events = competence.read_events(conn)
    if actor is not None and actor not in models and not any(event.get("actor") == actor for event in events):
        raise ValueError(f"unknown actor {actor}")
    now = time.time()
    return {"now": now, "rows": competence.show_report(events, models, now, actor=actor),
            "actors": [{"id": actor_id, "name": names[actor_id], "model": models[actor_id]}
                       for actor_id in configured],
            "sync": sync.read_sync_summary(conn)}
