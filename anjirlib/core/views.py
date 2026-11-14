"""F12 read models moved from anjir.py: results are plain dicts/lists/strings/numbers/booleans/None; probes
only through the ``adapters`` argument; collaborators are module-attribute reads; this module never imports
the facade, ``anjirlib.api`` or ``anjirlib.cli``."""
import json, os, re, sqlite3, time
from datetime import datetime

from anjirlib.core.errors import AnjirError
import anjirlib.core.adapters as adapters_module
import anjirlib.core.config as config
import anjirlib.core.db as db
import anjirlib.core.handover as handover
import anjirlib.core.occupancy as occupancy
import anjirlib.core.protocol as protocol
import anjirlib.core.seat_names as seat_names
import anjirlib.core.send as core_send
import anjirlib.core.sessions as sessions

UNDELIVERED_EVENTS = ("outbox_failed", "outbox_expired", "reply_failed", "codex_stop_error",
                      "delivery_report_failed", "delivery_report_skipped",
                      "turn_window_unknown", "stop_payload_invalid", "notice_failed", "notice_error")


def _is_default_name(s):
    """Review M1: the name anjir generated itself, derived from the native id (not a look-alike user name)."""
    nid = s["native_id"] or ""
    return s["name"] in (f"claude-{nid[:8]}", f"codex-{nid[-12:]}", f"codex-{nid[:8]}", f"pi-{nid[:8]}")


def _resent(conn, m):
    """True if a resend chain from this row (A -> B resend_of=A -> C resend_of=B ...) reached its recipient."""
    try:  # an unmigrated read-only database has no resend_of column
        ids, seen = [m["msg_id"]], set()
        while ids:
            rows = conn.execute(f"SELECT msg_id, status FROM messages WHERE recipient=? AND resend_of IN"
                                f" ({','.join('?' * len(ids))})", (m["recipient"], *ids)).fetchall()
            if any(r["status"] == "sent" for r in rows):
                return True
            seen.update(ids)
            ids = [r["msg_id"] for r in rows if r["msg_id"] not in seen]
        return False
    except sqlite3.OperationalError:
        return False


def _scope(conv, all_projects, proj):
    """C1 §6: current project only, unless --all-projects or a single --conv (spec §8, unchanged)."""
    return "(? OR c.project_id IS ?)", (bool(all_projects or conv), proj) + ((conv,) if conv else ())


SINCE_RE = re.compile(r"^(\d+)([mhd])$")
SINCE_ERR = "--since takes 90m, 24h, 7d or 2026-09-25T09:00"


def _parse_since(spec, now):
    """C1 §6: a duration or a local, unzoned ISO date-time; a future point is refused like a bad SPEC."""
    spec = spec or "24h"
    m = SINCE_RE.match(spec)
    if m:
        n = int(m.group(1))
        if n <= 0:
            raise AnjirError(SINCE_ERR, 2)
        start = now - n * {"m": 60, "h": 3600, "d": 86400}[m.group(2)]
    else:
        try:
            dt = datetime.fromisoformat(spec)
        except ValueError:
            raise AnjirError(SINCE_ERR, 2)
        if dt.tzinfo is not None:  # spec §6: local time, no zone
            raise AnjirError(SINCE_ERR, 2)
        start = dt.timestamp()
    if start > now:
        raise AnjirError(SINCE_ERR, 2)
    return start


def _seat_state(s, adapters):
    """C1 §5: alive/dead/? and model, shared by roster and standup."""
    adapter = adapters.get(s["harness"])
    alive, is_alive = "?", False
    if adapter:
        try:
            is_alive = adapter.is_alive(s)
            alive = "alive" if is_alive else "dead"
        except Exception:
            alive, is_alive = "?", False
    model = None
    if is_alive:
        try:
            model = adapter.current_model(s)
        except Exception:
            model = None
    model = model or s["last_model"] or "?"
    return alive, model


def reply_state(conn, m, now, adapters, cache):
    """Spec §5, for a row with status='sent'. cache: recipient name -> is_mid_turn, per report."""
    if m["answered_by"]:
        return "answered"
    if db._col(m, "expects_reply") == 0:  # gap G-1
        return "fyi"
    deadline_at = db._col(m, "deadline_at")
    if deadline_at and now >= deadline_at:  # B2a §5
        return "expired"
    ds = core_send.delivery_state(conn, m, adapters)  # B2a §4: the recipient's own log, when it can tell
    if ds:
        return ds
    if now - m["updated_at"] < adapters_module.STALE_AFTER:
        return "unacked"
    if m["recipient"] not in cache:
        busy = None
        s = sessions.find_session(conn, m["recipient"], protocol.get_conv(conn, m["conv_id"])["project_id"])
        if s is not None and s["harness"] in adapters:
            ad = adapters[s["harness"]]
            try:  # plan review I2: an abandoned session can end mid-turn forever; only a live one is busy
                busy = ad.is_alive(s) and ad.is_mid_turn(s)
            except Exception:
                busy = None
        cache[m["recipient"]] = busy
    return "unacked" if cache[m["recipient"]] else "stale"


def _display_parties(conn, items, project):
    """Render message parties in the viewer's project (§3.5)."""
    for item in items:
        for field in ("sender", "recipient", "requester", "adopted_by"):
            if field in item:
                item[field] = occupancy.display(item[field], project)
    return items


SESSION_PREFIXES = ("claude-", "codex-", "pi-")


def party_kind(seats, party):
    """R3.1 R3: `seat`, `session` or None for an already displayed party string.

    The final `@project` suffix is removed, the rest is canonicalized with `seat_names.canonical` and checked
    against the caller's effective installation roster or the shipped `CANONICAL_SEATS`; only then do the
    three default-name session prefixes apply. Anything else, including null and an empty string, is null:
    an unknown party keeps its name and gets no guessed kind word."""
    if not isinstance(party, str) or not party:
        return None
    name = party.rsplit("@", 1)[0] if "@" in party else party
    seat = seat_names.canonical(name)
    if seat in (seats or {}) or seat in seat_names.CANONICAL_SEATS:
        return "seat"
    return "session" if name.startswith(SESSION_PREFIXES) else None


def party_kinds(items, seats):
    """R3.1 R3: add the nullable `sender_kind`/`recipient_kind` of each already displayed party.

    A block carries no `recipient` at all, so its `recipient_kind` is null; `requester_kind` is never added.
    `seats` is the caller's effective installation roster snapshot; a caller that passes none keeps only the
    shipped `CANONICAL_SEATS` and the session prefixes, which is all the CLI renderer needs (it shows no kind).
    The kinds such a CLI-path call produces are not authoritative: the `inbox` operation computes them from the
    caller's effective roster, so a custom installation seat reads `seat` there and stays null on the CLI path."""
    for item in items:
        for field in ("sender", "recipient"):
            item[field + "_kind"] = party_kind(seats, item.get(field))
    return items


def needs_attention_data(conn, conv, all_projects, proj, now):
    """C1 §6: extracted from status_text's NEEDS ATTENTION so standup can reuse it verbatim."""
    scope, args = _scope(conv, all_projects, proj)
    out = []
    for m in conn.execute("SELECT m.* FROM messages m JOIN conversations c ON c.id=m.conv_id WHERE m.status!='sent'"
                          f" AND {scope}" + (" AND m.conv_id=?" if conv else "") + " ORDER BY m.created_at", args):
        st = m["status"]
        if st in ("capped", "failed", "unknown") and _resent(conn, m):
            continue  # an explicit resend reached this recipient: handled
        if st == "reserved":
            if now - m["updated_at"] < protocol.STALE_RESERVED:
                continue
            st = "unknown (stale)"
        out.append({"conv_id": m["conv_id"], "msg_id": m["msg_id"], "sender": m["sender"],
                    "recipient": m["recipient"], "status": st, "error": m["error"], "body": m["body"]})
    return _display_parties(conn, out, proj)


def open_verdicts_data(conn, conv, all_projects, proj, adapters, now, *, seats=None):
    """C1 §6: extracted from status_text's OPEN VERDICTS so standup can reuse it verbatim.

    R3.1 R3: every item also carries the nullable `sender_kind`/`recipient_kind` of its displayed party, from
    `seats` (the caller's effective installation roster) or the shipped seat list when the caller passes none;
    those keys are additive, so the CLI renderer and every old item key stay unchanged. Verdicts are never
    age-filtered."""
    scope, args = _scope(conv, all_projects, proj)
    items, not_migrated = [], False
    try:
        for b in protocol.open_blocks(conn, conv_id=conv):
            if not (all_projects or conv or protocol.get_conv(conn, b["conv_id"])["project_id"] == proj):
                continue
            items.append({"kind": "block", "conv_id": b["conv_id"], "msg_id": b["msg_id"], "sender": b["sender"],
                          "requester": b["requester"], "created_at": b["created_at"], "body": b["body"]})
        for p in conn.execute("SELECT m.* FROM messages m JOIN conversations c ON c.id=m.conv_id WHERE m.asks_verdict=1"
                              " AND m.status='sent' AND m.answered_by IS NULL AND m.verdict_superseded_by IS NULL"
                              f" AND m.verdict_waived=0 AND {scope}" + (" AND m.conv_id=?" if conv else "")
                              + " ORDER BY m.created_at", args):
            items.append({"kind": "pending", "conv_id": p["conv_id"], "msg_id": p["msg_id"], "sender": p["sender"],
                          "recipient": p["recipient"], "reply_state": reply_state(conn, p, now, adapters, {}),
                          "updated_at": p["updated_at"]})
    except sqlite3.OperationalError:  # a read-only reader of an unmigrated database
        not_migrated = True
    return {"items": party_kinds(_display_parties(conn, items, proj), seats), "not_migrated": not_migrated}


def unanswered_data(conn, conv, all_projects, proj, adapters, now, *, older_than_days=None, seats=None,
                    metadata=None):
    """C1 §6: extracted from status_text's UNANSWERED so standup can reuse it verbatim.

    Returns `{"items", "more"}` exactly as before. R3.1 R3: `older_than_days` (keyword-only, default absent)
    hides eligible items whose `updated_at` is older than that strict day cutoff, using the caller's `now`.
    Eligibility comes first and the count comes before the 20-item cap, so `more` keeps counting only the
    visible overflow; a null timestamp is never age-hidden and equality stays visible. `metadata`, when given,
    receives `hidden_old` (the integer count the operation projects), so a default caller keeps the old result
    shape and gets no new metadata. Every item also carries the nullable `sender_kind`/`recipient_kind` of its
    displayed party, from `seats` (an effective installation roster) or the shipped seat list; those keys are
    additive, so the CLI renderer and every old item key stay unchanged."""
    cutoff = None
    if older_than_days is not None:
        cutoff = age_days(older_than_days, "older_than_days") * 86400  # validated before any read or probe
    scope, args = _scope(conv, all_projects, proj)
    items, cache, more, hidden_old = [], {}, 0, 0
    for m in conn.execute("SELECT m.* FROM messages m JOIN conversations c ON c.id=m.conv_id WHERE m.status='sent'"
                          f" AND m.answered_by IS NULL AND {scope}"
                          + (" AND m.conv_id=?" if conv else "") + " ORDER BY m.updated_at DESC", args):
        state = reply_state(conn, m, now, adapters, cache)
        if state not in ("stale", "seen", "expired"):  # B2a: seen and expired need the sender now, not in 10 min
            continue
        if cutoff is not None and m["updated_at"] is not None and now - m["updated_at"] > cutoff:
            hidden_old += 1  # counted before the cap, so a hidden row is never `more`
            continue
        if len(items) == 20:  # review focus 3: old test conversations must not flood the report
            more += 1
            continue
        items.append({"conv_id": m["conv_id"], "msg_id": m["msg_id"], "sender": m["sender"],
                      "recipient": m["recipient"], "state": state, "updated_at": m["updated_at"], "body": m["body"]})
    if metadata is not None:
        metadata["hidden_old"] = hidden_old
    return {"items": party_kinds(_display_parties(conn, items, proj), seats), "more": more}


# Compatibility names share the production diagnostic implementation (§3.12).
stale_open_run_findings = occupancy.stale_open_run_findings
seat_run_counts = occupancy.seat_run_counts
context_pointers = occupancy.context_pointers
context_pointer_warnings = occupancy.context_pointer_warnings
origin_pairs = occupancy.origin_pairs


def handover_status_data(conn, adapters, now, proj=None):
    """C3 §4.4, §6: the HANDOVER section and NEEDS ATTENTION lines for open offers. Display only."""
    try:
        offers = conn.execute("SELECT * FROM handovers WHERE state='open' ORDER BY seat").fetchall()
    except sqlite3.OperationalError:  # a read-only reader of a database not yet migrated for C3
        return {"now": now, "offers": []}
    out, cache = [], {}
    for o in offers:
        out.append({"seat": occupancy.display(o["seat"], proj),
                    "from_name": occupancy.display(o["from_name"], proj), "from_harness": o["from_harness"],
                    "from_native_short": o["from_native"][:8], "created_at": o["created_at"], "model": o["model"],
                    "permission_mode": o["permission_mode"], "to_name": o["to_name"], "backup": o["backup"],
                    "unowned": handover._handover_recipient(conn, o, adapters, cache) is None})
    return {"now": now, "offers": out}


def _party_actor_id(conn, view):
    """The actor id of a party view's active occupancy, or None (status/team display, §3.12)."""
    oid = view.get("occupancy") if hasattr(view, "get") else None
    if not oid:
        return None
    row = conn.execute("SELECT actor FROM occupancies WHERE id=?", (oid,)).fetchone()
    return None if row is None else row["actor"]


def member_data(conn, s, adapters, start, end):
    """C1 §6, SO §3.12: one standup team member: liveness/model probe plus the window's message counts.
    A seated session's messages live at its party address; a plain session's at its handle, so both keys count."""
    alive, model = _seat_state(s, adapters)
    handle = s["handle"] if "handle" in s.keys() else s["name"]
    keys = (s["name"], handle) if handle != s["name"] else (s["name"],)
    marks = ",".join("?" * len(keys))
    sent = conn.execute(f"SELECT COUNT(*) FROM messages WHERE kind='message' AND sender IN ({marks})"
                        " AND created_at>=? AND created_at<=?", (*keys, start, end)).fetchone()[0]
    received = conn.execute(f"SELECT COUNT(*) FROM messages WHERE kind='message' AND recipient IN ({marks})"
                            " AND created_at>=? AND created_at<=?", (*keys, start, end)).fetchone()[0]
    return {"name": s["name"], "harness": s["harness"], "alive": alive, "model": model,
            "sent": sent, "received": received}


def team_data(conn, roster, actors, all_projects, proj, adapters, start, end):
    """C1 §6, C2, SO §3.12: every effective seat (vacant too), then every other session of the scope that is
    alive or was active. A seat's label uses the §3.2 always-string nickname display."""
    entries = []  # (name, nickname, position, session-or-None); build phase first, probes in the second
    for name, seat in roster.items():
        # ROSTER compatibility seam: the seat may be occupied under an old spelling of its name
        s = next((found for found in (sessions.find_session(conn, spelling)
                                      for spelling in seat_names.spellings(name)) if found is not None), None)
        entries.append((name, config.display_nickname(seat, actors, name, _party_actor_id(conn, s) if s else None),
                        seat["position"], s))
    for s in conn.execute("SELECT * FROM sessions" + ("" if all_projects else " WHERE project_id IS ?"),
                          () if all_projects else (proj,)):
        if s["name"] in roster:
            continue
        adapter = adapters.get(s["harness"])
        try:
            alive = adapter.is_alive(s) if adapter else False
        except Exception:
            alive = False
        active = conn.execute("SELECT 1 FROM messages WHERE kind='message' AND (sender=? OR recipient=?)"
                              " AND created_at>=? AND created_at<=? LIMIT 1",
                              (s["name"], s["name"], start, end)).fetchone()
        if not (alive or active):  # spec §6: dead, inactive sessions are left out, as in status
            continue
        entries.append((s["name"], None, None, s))
    return [{"name": name, "nickname": nick, "position": pos, "vacant": s is None,
             "member": None if s is None else member_data(conn, s, adapters, start, end)}
            for name, nick, pos, s in entries]


def conversations_data(conn, all_projects, proj, start, end):
    """C1 §6: the standup CONVERSATIONS lines' data: participants, counts and hop use per conversation."""
    scope, args = _scope(None, all_projects, proj)
    out = []
    for c in conn.execute(f"SELECT DISTINCT c.* FROM conversations c JOIN messages m ON m.conv_id=c.id"
                          f" WHERE m.kind='message' AND {scope} AND m.created_at>=? AND m.created_at<=?"
                          " ORDER BY (SELECT MAX(created_at) FROM messages WHERE conv_id=c.id AND kind='message') DESC",
                          args + (start, end)).fetchall():
        participants = sorted({r[0] for r in conn.execute("SELECT sender FROM messages WHERE conv_id=? AND kind='message'", (c["id"],))}
                              | {r[0] for r in conn.execute("SELECT recipient FROM messages WHERE conv_id=? AND kind='message'",
                                                            (c["id"],))})
        count = conn.execute("SELECT COUNT(DISTINCT msg_id) FROM messages WHERE conv_id=? AND kind='message'"
                             " AND created_at>=? AND created_at<=?", (c["id"], start, end)).fetchone()[0]
        last = conn.execute("SELECT MAX(created_at) FROM messages WHERE conv_id=? AND kind='message'",
                            (c["id"],)).fetchone()[0]
        out.append({"id": c["id"], "participants": participants, "count": count, "hops_used": c["hops_used"],
                    "max_hops": c["max_hops"], "batches_granted": c["batches_granted"], "last": last,
                    "state": c["state"]})
    return out


def standup_data(conn, *, start, now, proj, all_projects, adapters, roster, actors, roster_warning, team):
    """C1 §6, SO §3.12: standup's read model: team, window counts, the shared sections and the venv-broken notice."""
    members = team_data(conn, roster, actors, all_projects, proj, adapters, start, now)
    scope, args = _scope(None, all_projects, proj)
    messages = conn.execute(f"SELECT COUNT(DISTINCT m.msg_id) FROM messages m JOIN conversations c ON c.id=m.conv_id"
                            f" WHERE m.kind='message' AND {scope} AND m.created_at>=? AND m.created_at<=?",
                            args + (start, now)).fetchone()[0]
    conversations = conversations_data(conn, all_projects, proj, start, now) if messages else []
    needs_attention = needs_attention_data(conn, None, all_projects, proj, now)
    open_verdicts = open_verdicts_data(conn, None, all_projects, proj, adapters, now)
    unanswered = unanswered_data(conn, None, all_projects, proj, adapters, now)
    venv_broken_at = conn.execute("SELECT MAX(at) FROM events WHERE kind='venv_was_broken' AND at>=? AND at<=?",
                                  (start, now)).fetchone()[0]
    totals = None
    if messages:
        notices = conn.execute(f"SELECT COUNT(DISTINCT m.msg_id) FROM messages m JOIN conversations c"
                               f" ON c.id=m.conv_id WHERE m.kind='notice' AND {scope}"
                               " AND m.created_at>=? AND m.created_at<=?", args + (start, now)).fetchone()[0]
        verdicts_ok = conn.execute(f"SELECT COUNT(DISTINCT m.msg_id) FROM messages m JOIN conversations c ON c.id=m.conv_id"
                                   f" WHERE m.kind='message' AND m.verdict='ok' AND {scope}"
                                   " AND m.created_at>=? AND m.created_at<=?", args + (start, now)).fetchone()[0]
        verdicts_blocking = conn.execute(f"SELECT COUNT(DISTINCT m.msg_id) FROM messages m JOIN conversations c"
                                         f" ON c.id=m.conv_id WHERE m.kind='message' AND m.verdict='blocking' AND {scope}"
                                         " AND m.created_at>=? AND m.created_at<=?", args + (start, now)).fetchone()[0]
        totals = {"notices": notices, "verdicts_ok": verdicts_ok, "verdicts_blocking": verdicts_blocking}
    return {"team": team, "start": start, "now": now, "all_projects": all_projects, "project": proj,
            "roster_warning": roster_warning, "members": members, "messages": messages,
            "conversations": conversations, "needs_attention": needs_attention, "open_verdicts": open_verdicts,
            "unanswered": unanswered, "venv_broken_at": venv_broken_at, "totals": totals}


def session_status_rows(conn, *, proj, all_projects, all_sessions, adapters, roster, actors,
                        dead_older_than_days=None, now=None, metadata=None):
    """R3 R1, R3.1 R1: the SESSIONS rows of `status`, shared by the CLI report and the `status` operation.

    Returns `(rows, hidden_dead_auto, last_seen_by_index)`: the display rows exactly as `status_data`
    computed them, the count of hidden dead default-named sessions, and one side map keyed by returned-row
    index to `s["last_seen"]` captured from the same source row before it is lost, so a later join by name
    can neither fail nor mix timestamps. A session's seat comes from its active occupancy (party view); the
    nickname uses the §3.2 always-string display rule.

    R3.1: `dead_older_than_days` (keyword-only, default absent) hides dead sessions older than that strict
    day cutoff, after the existing hidden-auto test, using the caller's `now` (the operation passes its one
    captured clock, never a post-probe read). `metadata`, when given, is filled with
    `actor_id_by_index` (returned-row index -> nullable actor id, captured with `last_seen`) and
    `hidden_dead_old` (API-shaped `[{"project_id", "count"}]`, positive counts, project-id order, null last).
    Callers that pass neither keep exactly the old shapes and results."""
    cutoff = None
    if dead_older_than_days is not None:
        days = age_days(dead_older_than_days, "dead_older_than_days")  # validated before any probe
        now = time.time() if now is None else now
        cutoff = (now, days * 86400)
    rows, hidden_dead_auto, last_seen_by_index, actor_id_by_index = [], 0, {}, {}
    hidden_old = {}
    for s in conn.execute("SELECT * FROM sessions ORDER BY name"):
        if not (all_projects or s["project_id"] == proj):
            continue
        adapter = adapters.get(s["harness"])
        alive, is_alive = "?", False  # M1: an unknown harness has no liveness, so it is not claimed "dead"
        if adapter:
            try:  # a denied or hung lsof must not break the report for every other session
                is_alive = adapter.is_alive(s)
                alive = "alive" if is_alive else "dead"
            except Exception:
                alive, is_alive = "?", False
        if alive == "dead" and not all_sessions and _is_default_name(s):
            hidden_dead_auto += 1  # dead headless runs pile up; messages to them still show in the sections below
            continue
        if alive == "dead" and cutoff is not None and s["last_seen"] is not None \
                and cutoff[0] - s["last_seen"] > cutoff[1]:
            # R3.1 R1: strict day cutoff after hidden-auto, so each session feeds at most one counter. A null
            # timestamp and an unknown liveness are never age-hidden, and equality stays visible.
            hidden_old[s["project_id"]] = hidden_old.get(s["project_id"], 0) + 1
            continue
        # M2: a live model is only read for a live session, so "(live)" never lies about a dead one
        model, source = None, None
        if is_alive:
            try:
                model = adapter.current_model(s)
            except Exception:
                model = None
            if model:
                source = "live"
        if not model:
            model, source = s["last_model"], s["model_source"]
        view = sessions._view(conn, s)
        # §3.12/§3.2: a session that holds an occupancy shows that seat's nickname; a legacy row named for an
        # effective seat id (no occupancy yet) keeps the same display, so the transition is invisible here.
        seat_id = view["seat"] or s["name"]
        seat = roster.get(seat_names.canonical(seat_id))  # ROSTER compatibility seam: old spelling -> canonical key
        nickname = position = None
        if seat is not None:
            nickname = config.display_nickname(seat, actors, seat_id, _party_actor_id(conn, view))
            position = seat["position"]
        actor_id = _party_actor_id(conn, view)
        actor = actors.get(actor_id)
        last_seen_by_index[len(rows)] = s["last_seen"]  # captured with its source row, never re-queried by name
        actor_id_by_index[len(rows)] = actor_id  # R3.1 R1: same source row, no second join by name
        rows.append({"name": view["handle"],
                     "seat": occupancy.display(view["name"], proj) if view["occupancy"] else None,
                     "actor": (actor["name"] if actor else "none") if view["occupancy"] else None,
                     "nickname": nickname, "position": position,
                     "harness": s["harness"], "alive": alive, "model": model,
                     "model_source": source, "project_id": s["project_id"]})
    if metadata is not None:
        metadata["actor_id_by_index"] = actor_id_by_index
        metadata["hidden_dead_old"] = _hidden_old_list(hidden_old)
    return rows, hidden_dead_auto, last_seen_by_index


def age_days(value, name):
    """R3.1 R1/R3: a supplied day count is a whole number of at least one; booleans and floats are refused."""
    if isinstance(value, bool) or not isinstance(value, int) or value < 1:
        raise ValueError(f"{name} takes a positive whole number of days")
    return value


def _hidden_old_list(hidden):
    """R3.1 R1: `[{project_id, count}]`, positive counts only, project-id order and a null project last."""
    return [{"project_id": pid, "count": count}
            for pid, count in sorted(((pid, count) for pid, count in hidden.items() if count > 0),
                                     key=lambda item: (item[0] is None, item[0] or ""))]


def _origin_label(origin):
    """R3.1 R2: the last non-empty component of a stored origin, a terminal `.git` stripped; never a path."""
    if not isinstance(origin, str):
        return None
    text = origin.strip().rstrip("/")
    if text.endswith(".git"):
        text = text[:-4]
    parts = [part for part in text.split("/") if part]
    return parts[-1] if parts else None


def _cwd_label(cwds):
    """R3.1 R2: basename of the most frequent valid full `cwd` (plurality, not >50%).

    Full values are counted, not basenames, after one trailing `/` is stripped (the caller normalises, so two
    spellings of one directory count together). Null, empty and `/` are skipped; ties use the greatest
    `last_seen` for that cwd (null oldest), then the lexical cwd."""
    if not cwds:
        return None
    winner = sorted(cwds.items(),
                    key=lambda item: (-item[1][0], item[1][1] is None, -(item[1][1] or 0.0), item[0]))[0][0]
    base = winner.rstrip("/").rsplit("/", 1)[-1]
    return base or None


def project_labels(conn):
    """R3.1 R2: `[{project_id, label}]` for every project known to `projects` or `sessions`.

    One pure read with its own query, independent of any status filter: the label is the origin component,
    else the plurality full-cwd basename over all that project's session rows (hidden ones included), else
    `occupancy.project_key`. Colliding base labels each gain ` (<project_key>)`. A missing `projects` table
    or `origin` column simply means no origin labels, never an error. No filesystem/Git lookup, no raw path."""
    ids, origins = set(), {}
    try:
        for row in conn.execute("SELECT project_id, origin FROM projects"):
            if row[0] is not None and row[0] != "":  # m5: an empty id is no project, like a null one
                ids.add(row[0])
                origins[row[0]] = row[1]
    except sqlite3.OperationalError:  # an old ledger: no projects table or no origin column
        origins = {}
        try:
            for row in conn.execute("SELECT project_id FROM projects"):
                if row[0] is not None and row[0] != "":
                    ids.add(row[0])
        except sqlite3.OperationalError:
            ids = set()
    cwds = {}
    try:
        for row in conn.execute("SELECT project_id, cwd, last_seen FROM sessions"):
            if row[0] is None or row[0] == "":
                continue
            ids.add(row[0])
            seen, cwd = row[2], row[1]
            if not isinstance(cwd, str) or not cwd.strip("/"):
                continue  # null, empty and `/` are not project directories
            cwd = cwd.rstrip("/")  # m1: one directory however its trailing slash is spelled
            count, latest = cwds.setdefault(row[0], {}).get(cwd, (0, None))
            if seen is not None and (latest is None or seen > latest):
                latest = seen
            cwds[row[0]][cwd] = (count + 1, latest)
    except sqlite3.OperationalError:  # no sessions table at all
        pass
    labels = {pid: (_origin_label(origins.get(pid)) or _cwd_label(cwds.get(pid))
                    or occupancy.project_key(pid)) for pid in ids}
    uses = {}
    for label in labels.values():
        uses[label] = uses.get(label, 0) + 1
    return [{"project_id": pid,
             "label": labels[pid] + (f" ({occupancy.project_key(pid)})" if uses[labels[pid]] > 1 else "")}
            for pid in sorted(labels)]


def status_data(conn, *, proj, conv, all_projects, all_sessions, adapters, roster, actors, roster_warning):
    """C1 §6, C3 §4.4, SO §3.12: status's read model: sessions, conversations, the shared sections and
    undelivered events. The session rows come from `session_status_rows`, whose side maps only the operation
    needs (R3 R1, R3.1 R1), so the CLI's own read model keeps the old shapes and its exact text."""
    rows, hidden_dead_auto, _ = session_status_rows(conn, proj=proj, all_projects=all_projects,
                                                   all_sessions=all_sessions, adapters=adapters,
                                                   roster=roster, actors=actors)
    handover_data = handover_status_data(conn, adapters, time.time(), proj)  # C3 §4.4: only while one is open
    conversations = []
    q = "SELECT * FROM conversations" + (" WHERE id=?" if conv else "")
    for c in conn.execute(q, (conv,) if conv else ()):
        if all_projects or conv or c["project_id"] == proj:
            conversations.append({"id": c["id"], "state": c["state"], "hops_used": c["hops_used"],
                                  "max_hops": c["max_hops"], "batches_granted": c["batches_granted"],
                                  "peer_extensions_used": c["peer_extensions_used"],
                                  "peer_extensions": c["peer_extensions"]})
    now = time.time()
    needs_attention = needs_attention_data(conn, conv, all_projects, proj, now)
    open_verdicts = open_verdicts_data(conn, conv, all_projects, proj, adapters, now)
    unanswered = unanswered_data(conn, conv, all_projects, proj, adapters, now)
    kinds = ",".join("?" * len(UNDELIVERED_EVENTS))
    # MP2 R2: a joined conversation owns scope; without one only a non-null stamp equal to the current
    # project is visible. A legacy read-only ledger may have no column, so the orphan predicate is a
    # constant there (no absent-column reference and no write/migration).
    stamped = "project_id" in {row[1] for row in conn.execute("PRAGMA table_info(events)")}
    if conv and all_projects:  # explicit --conv with --all-projects keeps only its e.conv_id filter
        where, scope_args = "e.conv_id=?", (conv,)
    elif conv:
        # F10/R2: an extant conversation owns its events. A dangling id grants no visibility by itself, so the
        # orphan rule applies there: only a non-null stamp equal to the current project is visible.
        if stamped:
            where = ("e.conv_id=? AND (c.id IS NOT NULL OR (c.id IS NULL AND e.project_id IS NOT NULL"
                     " AND e.project_id IS ?))")
            scope_args = (conv, proj)
        else:
            where, scope_args = "e.conv_id=? AND c.id IS NOT NULL", (conv,)
    elif all_projects:
        where, scope_args = "1", ()
    elif stamped:
        where = "((c.id IS NOT NULL AND c.project_id IS ?) OR (c.id IS NULL AND e.project_id IS NOT NULL" \
                " AND e.project_id IS ?))"
        scope_args = (proj, proj)
    else:
        where, scope_args = "(c.id IS NOT NULL AND c.project_id IS ?)", (proj,)
    undelivered_events = []
    for e in conn.execute(f"SELECT e.* FROM events e LEFT JOIN conversations c ON c.id=e.conv_id WHERE e.kind IN"
                          f" ({kinds}) AND {where} ORDER BY e.id DESC LIMIT 20",
                          UNDELIVERED_EVENTS + scope_args):
        undelivered_events.append({"kind": e["kind"], "conv_id": e["conv_id"], "detail": e["detail"]})
    return {"roster_warning": roster_warning, "sessions": rows, "hidden_dead_auto": hidden_dead_auto,
            "handover": handover_data, "conversations": conversations, "now": now,
            "needs_attention": needs_attention, "open_verdicts": open_verdicts, "unanswered": unanswered,
            "undelivered_events": undelivered_events}


def log_data(conn, conv, adapters, proj=None):
    """Spec §5, §8: one conversation's messages with their computed reply state."""
    protocol.get_conv(conn, conv)  # unknown conversation raises before any row is read
    out, now, cache = [], time.time(), {}
    for m in conn.execute("SELECT * FROM messages WHERE conv_id=? ORDER BY created_at, msg_id", (conv,)):
        st = m["status"]
        state = reply_state(conn, m, now, adapters, cache) if st == "sent" else None
        out.append({"created_at": m["created_at"], "msg_id": m["msg_id"], "sender": m["sender"],
                    "recipient": m["recipient"], "sender_model": m["sender_model"], "status": st,
                    "reply_state": state, "answered_by": m["answered_by"], "late": bool(db._col(m, "late")),
                    "hop": m["hop"], "reply_to": m["reply_to"], "resend_of": db._col(m, "resend_of"),
                    "asks_verdict": bool(db._col(m, "asks_verdict")), "verdict": db._col(m, "verdict"),
                    "superseded_by": db._col(m, "verdict_superseded_by"),
                    "waived": bool(db._col(m, "verdict_waived")), "adopted_by": db._col(m, "verdict_adopted_by"),
                    "body": m["body"]})
    for item in out:
        for field in ("sender", "recipient", "adopted_by"):
            item[field] = occupancy.display(item[field], proj)
    return {"conv_id": conv, "messages": out}


def inbox_data(conn, name):
    """Gap G-2: messages to NAME that still wait for its reply, across conversations."""
    now = time.time()
    blocks, messages, more = [], [], 0
    try:  # B2b §7: the caller's own open blocks come first
        for b in protocol.open_blocks(conn, requester=name):
            blocks.append({"conv_id": b["conv_id"], "msg_id": b["msg_id"], "sender": b["sender"], "body": b["body"]})
    except sqlite3.OperationalError:
        pass
    for m in conn.execute("SELECT * FROM messages WHERE recipient=? AND status='sent' AND answered_by IS NULL"
                          " ORDER BY updated_at", (name,)):
        if db._col(m, "expects_reply") == 0:
            continue
        if 1 + len(blocks) + len(messages) > 20:  # review M4: same cap as UNANSWERED
            more += 1
            continue
        messages.append({"conv_id": m["conv_id"], "msg_id": m["msg_id"], "sender": m["sender"],
                         "late": bool(db._col(m, "late")), "asks_verdict": bool(db._col(m, "asks_verdict")),
                         "updated_at": m["updated_at"], "body": m["body"]})
    view = sessions.find_session(conn, name)
    project = view["project_id"] if view else None
    return {"name": occupancy.display(name, project), "now": now,
            "blocks": _display_parties(conn, blocks, project),
            "messages": _display_parties(conn, messages, project), "more": more}
