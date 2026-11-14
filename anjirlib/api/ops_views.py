"""R3 read operations `status` and `inbox` (spec R1, R2, D1, D2).

Both cover every project and tag items with their `project_id`. Liveness and the live model come from the core
adapter map read at call time (`adapters_module.ADAPTERS`, never a default argument), like `anjir status`; the
operations themselves read no environment or cwd, start no process and print nothing. Items are field
allow-lists: handover offers, attention items and undelivered events are not returned at all.
"""
import time

from anjirlib.api import registry
from anjirlib.core import adapters as adapters_module
from anjirlib.core import config, protocol, views

_STR = {"type": "string"}
_NUM = {"type": "number"}
_INT = {"type": "integer"}
_STR_OR_NULL = {"type": ["string", "null"]}
_NUM_OR_NULL = {"type": ["number", "null"]}

_SESSION_ITEM = {
    "type": "object", "additionalProperties": False,
    "required": ["name", "seat", "actor", "actor_id", "nickname", "position", "harness", "alive", "model",
                 "model_source", "project_id", "last_seen"],
    "properties": {"name": _STR, "seat": _STR_OR_NULL, "actor": _STR_OR_NULL, "actor_id": _STR_OR_NULL,
                   "nickname": _STR_OR_NULL,
                   "position": _STR_OR_NULL, "harness": _STR, "alive": _STR, "model": _STR_OR_NULL,
                   "model_source": _STR_OR_NULL, "project_id": _STR_OR_NULL, "last_seen": _NUM_OR_NULL}}

# R3.1 R1: one entry per project id; R2: the label map, independent of any status filter.
_PROJECT_ITEM = {
    "type": "object", "additionalProperties": False, "required": ["project_id", "label"],
    "properties": {"project_id": _STR, "label": _STR}}

# R3.1 R1: one entry per project with a positive hidden count, the null project last.
_HIDDEN_OLD_ITEM = {
    "type": "object", "additionalProperties": False, "required": ["project_id", "count"],
    "properties": {"project_id": _STR_OR_NULL, "count": _INT}}

_STATUS_OUTPUT = {
    "type": "object", "additionalProperties": False,
    "required": ["now", "sessions", "hidden_dead_auto", "projects", "hidden_dead_old"],
    "properties": {"now": _NUM, "sessions": {"type": "array", "items": _SESSION_ITEM},
                   "hidden_dead_auto": _INT, "projects": {"type": "array", "items": _PROJECT_ITEM},
                   "hidden_dead_old": {"type": "array", "items": _HIDDEN_OLD_ITEM}}}

# R3.1 R3: the nullable party kind of every displayed sender/recipient; `requester_kind` is never added.
_KIND = {"type": ["string", "null"], "enum": ["seat", "session", None]}

# The registry's schema subset has no union, so the open-verdict item names the fields of both shapes
# (block: requester, created_at, body; pending: recipient, reply_state, updated_at); `kind` says which.
_VERDICT_ITEM = {
    "type": "object", "additionalProperties": False,
    "required": ["kind", "conv_id", "msg_id", "sender", "project_id", "sender_kind", "recipient_kind"],
    "properties": {"kind": {"type": "string", "enum": ["block", "pending"]}, "conv_id": _STR, "msg_id": _STR,
                   "sender": _STR_OR_NULL, "requester": _STR_OR_NULL, "created_at": _NUM_OR_NULL,
                   "body": _STR_OR_NULL, "recipient": _STR_OR_NULL, "reply_state": _STR_OR_NULL,
                   "updated_at": _NUM_OR_NULL, "project_id": _STR_OR_NULL, "sender_kind": _KIND,
                   "recipient_kind": _KIND}}

_UNANSWERED_ITEM = {
    "type": "object", "additionalProperties": False,
    "required": ["conv_id", "msg_id", "sender", "recipient", "state", "updated_at", "body", "project_id",
                 "sender_kind", "recipient_kind"],
    "properties": {"conv_id": _STR, "msg_id": _STR, "sender": _STR_OR_NULL, "recipient": _STR_OR_NULL,
                   "state": _STR, "updated_at": _NUM_OR_NULL, "body": _STR_OR_NULL, "project_id": _STR_OR_NULL,
                   "sender_kind": _KIND, "recipient_kind": _KIND}}

_INBOX_OUTPUT = {
    "type": "object", "additionalProperties": False, "required": ["now", "open_verdicts", "unanswered"],
    "properties": {
        "now": _NUM,
        "open_verdicts": {"type": "object", "additionalProperties": False, "required": ["items", "not_migrated"],
                          "properties": {"items": {"type": "array", "items": _VERDICT_ITEM},
                                         "not_migrated": {"type": "boolean"}}},
        "unanswered": {"type": "object", "additionalProperties": False,
                       "required": ["items", "more", "hidden_old"],
                       "properties": {"items": {"type": "array", "items": _UNANSWERED_ITEM}, "more": _INT,
                                      "hidden_old": _INT}}}}


@registry.operation("status", registry.READ,
                    input={"type": "object", "additionalProperties": False,
                           "properties": {"all_sessions": {"type": "boolean"},
                                          "dead_older_than_days": _INT}},
                    output=_STATUS_OUTPUT)
def status(conn, identity, all_sessions=False, dead_older_than_days=None):
    """The sessions of every project with seat, actor, its actor id, liveness (probed through the adapters),
    model and `last_seen`, plus the count of dead default-named sessions hidden unless `all_sessions` is true.
    `dead_older_than_days` hides dead sessions older than that strict day cutoff after the auto rule and counts
    them per project; a supplied value below 1 is refused. `projects` labels every known project id from its
    own read, independent of the filters. Uses the installation roster and actors, not a project selection."""
    if dead_older_than_days is not None:
        views.age_days(dead_older_than_days, "dead_older_than_days")  # ValueError -> HTTP 400, before probes
    effective = config.effective(conn, None)
    now = time.time()  # one captured clock for the payload and the age cutoff
    metadata = {}
    rows, hidden_dead_auto, last_seen_by_index = views.session_status_rows(
        conn, proj=None, all_projects=True, all_sessions=bool(all_sessions),
        adapters=adapters_module.ADAPTERS, roster=effective["seats"], actors=effective["actors"],
        dead_older_than_days=dead_older_than_days, now=now, metadata=metadata)
    sessions = [{"name": r["name"], "seat": r["seat"], "actor": r["actor"],
                 "actor_id": metadata["actor_id_by_index"][i], "nickname": r["nickname"],
                 "position": r["position"], "harness": r["harness"], "alive": r["alive"], "model": r["model"],
                 "model_source": r["model_source"], "project_id": r["project_id"],
                 "last_seen": last_seen_by_index[i]} for i, r in enumerate(rows)]
    return {"now": now, "sessions": sessions, "hidden_dead_auto": hidden_dead_auto,
            "projects": views.project_labels(conn), "hidden_dead_old": metadata["hidden_dead_old"]}


def _project_ids(conn, items):
    """`project_id` of each item's conversation; null when the conversation has none or is gone."""
    cache = {}
    for item in items:
        conv_id = item["conv_id"]
        if conv_id not in cache:
            row = conn.execute("SELECT project_id FROM conversations WHERE id=?", (conv_id,)).fetchone()
            cache[conv_id] = None if row is None else row[0]
        item["project_id"] = cache[conv_id]
    return items


@registry.operation("inbox", registry.READ,
                    input={"type": "object", "additionalProperties": False,
                           "properties": {"older_than_days": _INT}},
                    output=_INBOX_OUTPUT)
def inbox(conn, identity, older_than_days=None):
    """Open verdict blocks, pending verdict requests and stale unanswered messages of every project, each
    tagged with its conversation's `project_id` and with the nullable `sender_kind`/`recipient_kind` of its
    displayed party (`seat`, `session` or null; never a `requester_kind`). Message bodies are returned; error
    and detail text of attention items and events never is. `older_than_days` hides unanswered messages older
    than that strict day cutoff and reports their count in `unanswered.hidden_old`; a supplied value below 1
    is refused, and verdicts are never age-filtered."""
    if older_than_days is not None:
        views.age_days(older_than_days, "older_than_days")  # ValueError -> HTTP 400, before any probe
    effective = config.effective(conn, None)  # one snapshot: the installation roster decides the party kinds
    now = time.time()
    adapters = adapters_module.ADAPTERS
    metadata = {}
    verdicts = views.open_verdicts_data(conn, None, True, None, adapters, now, seats=effective["seats"])
    unanswered = views.unanswered_data(conn, None, True, None, adapters, now,
                                       older_than_days=older_than_days, seats=effective["seats"],
                                       metadata=metadata)
    return {"now": now,
            "open_verdicts": {"items": _project_ids(conn, verdicts["items"]),
                              "not_migrated": verdicts["not_migrated"]},
            "unanswered": {"items": _project_ids(conn, unanswered["items"]), "more": unanswered["more"],
                           "hidden_old": metadata["hidden_old"]}}
