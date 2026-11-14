"""Seat occupancy ledger (SO §3.6) and the version 1->2 seat migration with its read-only and
deferred-roster diagnostics (§3.13, R17/R24).

Task 5 owns the migration and the diagnostics. Task 7 adds actor selection/normalization, the
occupancy lifecycle (`occupy`, `on_bind`); later tasks extend this module (party resolution,
profile delivery); nothing here imports the facade, the API or the CLI.
"""
import contextlib
import os
import re
import sqlite3
import sys
import time
import uuid

from anjirlib.core import config, db
from anjirlib.core.errors import AnjirError
from anjirlib.core import seat_names
from anjirlib.core.seat_names import ALIASES as SEAT_ALIASES, canonical as canonical_seat
import anjirlib.core.adapters as adapters_module

# §3.13: the exact read-only refusal for version 0 or a pending version 1.
PREDATES_SEAT_MIGRATION = ("state.db predates the seat migration; run any anjir command outside the "
                           "sandbox once")

_deferred_error = None
_deferred_reported = False


def reset_deferred():
    """Compatibility helper (SO2a §3.4): the automatic migration no longer defers, so this only resets the
    historical once-per-process warning state."""
    global _deferred_error, _deferred_reported
    _deferred_error, _deferred_reported = None, False


def deferred_error():
    """Compatibility helper: the retired roster no longer defers the seat migration, so this is always None."""
    return _deferred_error


def roster_defers(effective):
    """SO2a §3.4: the automatic import replaces indefinite invalid-roster retry, so no roster defers the
    1->2 migration any more. Kept as a compatibility predicate for callers and tests."""
    return False


def readonly_decision(conn):
    """§3.13/§3.4 read-only decision: 'read' at version 2; 'refuse' for version 0 or a pending version 1
    (the migration always completes now, so there is no retired-file probe and no plain-name state)."""
    version = conn.execute('PRAGMA user_version').fetchone()[0]
    return 'read' if version >= db.SO_SCHEMA_2 else 'refuse'


def report_deferred(stream=None):
    """Compatibility helper: a skipped import is reported once by `config_store`, so this is a no-op."""
    return None


def _migration_actor(seat, actors, model):
    """D4 selection for a migration row: unknown model -> first actor, known -> first match, else null."""
    ids = seat["actors"] if seat is not None else []
    if not ids:
        return None
    if model is None or model == "" or model == "?":
        return ids[0]
    target = normalize_model(model)
    for actor_id in ids:
        actor = actors.get(actor_id)
        if actor is not None and (actor["model"] is None or normalize_model(actor["model"]) == target):
            return actor_id
    return None


def _rewrite(conn, column, conv_id, old, new):
    """UPDATE OR IGNORE one message column; return (changed, conflicts_left_bare)."""
    expected = conn.execute(f"SELECT COUNT(*) FROM messages WHERE conv_id=? AND {column}=?",
                            (conv_id, old)).fetchone()[0]
    changed = conn.execute(f"UPDATE OR IGNORE messages SET {column}=? WHERE conv_id=? AND {column}=?",
                           (new, conv_id, old)).rowcount
    return changed, expected - changed


def _map_seats(conn, installation, *, seat_names=None):
    """§3.13 steps 1-6: rewrite the legacy seat ledger in one transaction.

    SO2a §3.4: `seat_names` is the explicit S of rename-eligible seats (the validated legacy source
    seats recorded by the automatic import). It defaults to every effective installation seat only when
    the caller passes none, preserving the historical call shape; `db.connect` always passes S. Project
    selection and actor choice still use the effective project configuration.
    """
    now = time.time()
    if seat_names is None:
        seat_names = set(installation["seats"]) | {old for old, new in SEAT_ALIASES.items()
                                                    if new in installation["seats"]}
    else:
        seat_names = set(seat_names)
    project_cache = {}

    def project_config(project_id):
        if project_id not in project_cache:
            project_cache[project_id] = (installation if project_id is None
                                         else config.effective(conn, project_id))
        return project_cache[project_id]

    counts = {"seats": 0, "occupancies": 0, "excluded": 0, "conflicts": 0,
              "messages": 0, "notices": 0, "handoffs": 0, "handovers": 0, "cancelled": 0}
    rows = conn.execute("SELECT * FROM sessions").fetchall()
    used = {row["name"] for row in rows}
    handle_map, project_map = {}, {}

    # Step 1: rename every seat session to a handle and start its historical occupancy.
    for row in rows:
        name = row["name"]
        project_map[name] = db._col(row, "project_id")
        if name not in seat_names:
            continue
        base = f"{row['harness']}-{row['native_id'][:8]}"
        handle, suffix = base, 2
        while handle in used:
            handle, suffix = f"{base}-{suffix}", suffix + 1
        used.discard(name)
        used.add(handle)
        handle_map[name] = handle
        conn.execute("UPDATE sessions SET name=? WHERE name=?", (handle, name))
        counts["seats"] += 1
        project_id = project_map[name]
        if project_id is None:
            continue
        project = project_config(project_id)
        seat = project["seats"].get(canonical_seat(name))
        if seat is None:
            counts["excluded"] += 1
            actor = None  # retained historical occupancy outside this project's selection
        else:
            actor = _migration_actor(seat, project["actors"], db._col(row, "last_model"))
        started = db._col(row, "last_seen")
        conn.execute("INSERT INTO occupancies(id, seat, project_id, actor, harness, native_id, model, state,"
                     " started_at, started_by, config_hash) VALUES(?,?,?,?,?,?,?, 'active', ?, 'migration', ?)",
                     ("o-" + uuid.uuid4().hex[:12], name, project_id, actor, row["harness"], row["native_id"],
                      db._col(row, "last_model"), started if started is not None else now, project["hash"]))
        counts["occupancies"] += 1

    # Notices follow their message's conversation; process them before the message rewrite so the
    # recipient lookup still matches the bare name.
    for notice in conn.execute("SELECT msg_id, recipient, condition FROM notices").fetchall():
        name = notice["recipient"]
        if name not in handle_map:
            continue
        message = conn.execute("SELECT conv_id FROM messages WHERE msg_id=? AND recipient=?",
                               (notice["msg_id"], name)).fetchone()
        if message is None:
            continue
        conv = conn.execute("SELECT project_id, cross_project FROM conversations WHERE id=?",
                            (message["conv_id"],)).fetchone()
        if conv is None:
            continue
        if conv["cross_project"]:
            project_id = project_map.get(name)
            if project_id is None:
                continue
            new = f"{name}@{project_id}"
        elif conv["project_id"] is not None:
            new = f"{name}@{conv['project_id']}"
        else:
            continue
        counts["notices"] += conn.execute(
            "UPDATE OR IGNORE notices SET recipient=? WHERE msg_id=? AND recipient=? AND condition=?",
            (new, notice["msg_id"], name, notice["condition"])).rowcount

    # Step 2: project-scoped conversation names move to addresses; cross-project uses the step-1 project.
    for conv in conn.execute("SELECT id, project_id, cross_project FROM conversations").fetchall():
        for name in handle_map:
            if conv["cross_project"]:
                project_id = project_map.get(name)
                if project_id is None:
                    continue
                new = f"{name}@{project_id}"
            elif conv["project_id"] is not None:
                new = f"{name}@{conv['project_id']}"
            else:
                continue
            for column in ("sender", "recipient", "verdict_adopted_by"):
                changed, conflicts = _rewrite(conn, column, conv["id"], name, new)
                counts["messages"] += changed
                counts["conflicts"] += conflicts

    # Step 3: seat handoff keys and author/claimer names become addresses.
    for handoff in conn.execute("SELECT id, key, project_id, author_name, claimed_by FROM handoffs").fetchall():
        changes = {}
        if handoff["key"] and handoff["key"].startswith("seat:") and handoff["project_id"] is not None:
            changes["key"] = f"seat:{handoff['key'][5:]}@{handoff['project_id']}"
        for column in ("author_name", "claimed_by"):
            name = handoff[column]
            if name in handle_map and project_map.get(name) is not None:
                changes[column] = f"{name}@{project_map[name]}"
        if changes:
            assignments = ", ".join(f"{column}=?" for column in changes)
            conn.execute(f"UPDATE handoffs SET {assignments} WHERE id=?",
                         (*changes.values(), handoff["id"]))
            counts["handoffs"] += 1

    # Step 4: open handover offers move to the step-1 address; handles replace names.
    for offer in conn.execute("SELECT id, seat, state, from_name, to_name, backup FROM handovers").fetchall():
        if offer["state"] != "open":
            continue  # closed handovers/events stay history
        seat = offer["seat"]
        if seat in handle_map and project_map.get(seat) is None:
            conn.execute("UPDATE handovers SET state='cancelled', reason='seat migration', updated_at=?"
                         " WHERE id=? AND state='open'", (now, offer["id"]))
            counts["cancelled"] += 1
            continue
        changes = {}
        if seat in handle_map:
            changes["seat"] = f"{seat}@{project_map[seat]}"
        for column in ("from_name", "to_name", "backup"):
            name = offer[column]
            if name in handle_map:
                changes[column] = handle_map[name]
        if changes:
            assignments = ", ".join(f"{column}=?" for column in changes)
            conn.execute(f"UPDATE handovers SET {assignments} WHERE id=?", (*changes.values(), offer["id"]))
            counts["handovers"] += 1

    # Handover notices follow the same handle mapping.
    for notice in conn.execute("SELECT offer_id, condition, recipient FROM handover_notices").fetchall():
        if notice["recipient"] in handle_map:
            conn.execute("UPDATE handover_notices SET recipient=? WHERE offer_id=? AND condition=?",
                         (handle_map[notice["recipient"]], notice["offer_id"], notice["condition"]))

    return counts


def migrate_seats(conn, effective=None, *, config_import_seats=None, import_outcome=None, pending=True):
    """§3.13 step 1->2. Returns the seat_migration counts, or None when already version 2.

    SO2a §3.4: S is only the validated legacy source seats recorded by the automatic import
    (`config_import_seats`); an absent/skipped import completes 1->2 with S empty and no re-keying, so a
    newly shipped default seat id can never rename an unrelated old handle. The record carries
    `config_import_seats` and the import outcome. `pending` is False for a fresh version-0 install whose
    safety stage just set version 1 (no migration happened, no event). `effective` overrides the
    installation view. Commits steps 1-6 atomically; repeat connects never rename or backfill again.
    """
    if conn.in_transaction:
        raise RuntimeError("migrate_seats must run outside a transaction")
    conn.execute("BEGIN IMMEDIATE")
    try:
        version = conn.execute("PRAGMA user_version").fetchone()[0]
        if version != db.SO_SCHEMA_1:
            conn.execute("COMMIT")
            return None
        db.normalize_v1_schema(conn)  # an earlier-build version-1 copy may lack SO schema
        eff = effective if effective is not None else config.effective(conn, None)
        seat_names = [] if config_import_seats is None else list(config_import_seats)
        counts = _map_seats(conn, eff, seat_names=seat_names)
        counts["config_import_seats"] = seat_names
        counts["import_outcome"] = import_outcome["kind"] if import_outcome else None
        # A fresh/empty install performs no migration and records nothing; a real pending ledger (any
        # legacy session row) records the migration even when S is empty, so the absent/skipped S and
        # the import outcome are auditable.
        has_rows = conn.execute("SELECT 1 FROM sessions LIMIT 1").fetchone() is not None
        if pending or has_rows or any(value for key, value in counts.items()
                                      if key not in ("config_import_seats", "import_outcome")):
            db.event(conn, "seat_migration", **counts)
        conn.execute("PRAGMA user_version=2")
        conn.execute("COMMIT")
        return counts
    except BaseException:
        if conn.in_transaction:
            conn.execute("ROLLBACK")
        raise


# ---------- SO Task 6: addresses, handles and the party view (D12, §3.5) ----------

SEAT_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]*$")
MIN_PROJECT_PREFIX = 7


def _effective(conn, project_id):
    return config.effective(conn, project_id)


# SO Task 10: public alias for the call-time configuration read handover/handoffs reach through `db`.
effective = _effective


def _installation_seats(conn):
    return _effective(conn, None)["seats"]


def is_installation_seat(conn, token):
    return canonical_seat(token) in _installation_seats(conn)


def validate_handle(conn, token):
    """§3.5: a new handle matches the grammar, is not `anjir` and is not an installation seat id."""
    if not isinstance(token, str) or not SEAT_RE.fullmatch(token):
        raise AnjirError(f"{token!r} is not a valid session handle", 2)
    if token == "anjir":
        raise AnjirError("the name anjir is reserved for notices", 2)
    if seat_names.is_retired(token):  # ROSTER R2: `reviewer` has no replacement; a new use names the choices
        seat_names.resolve_operand(token)
    if is_installation_seat(conn, token):
        raise AnjirError(f"{token} is a seat of this installation; a new handle cannot be a seat id", 2)
    return token


def _known_project_ids(conn):
    ids = set()
    for table in ("occupancies", "sessions"):
        try:
            for (pid,) in conn.execute(f"SELECT DISTINCT project_id FROM {table} WHERE project_id IS NOT NULL"):
                ids.add(pid)
        except Exception:  # a pre-SO read-only ledger lacks the table
            continue
    return ids


def _match_project(conn, part):
    """§3.5 rule 1: the project part equals an id, or is a >=7-char prefix of exactly one known id."""
    known = _known_project_ids(conn)
    if part in known:
        return part
    if len(part) >= MIN_PROJECT_PREFIX:
        candidates = sorted(pid for pid in known if pid.startswith(part))
        if len(candidates) == 1:
            return candidates[0]
        if len(candidates) > 1:
            raise AnjirError(f"ambiguous project {part}: {','.join(candidates)}", 2)
    raise AnjirError(f"unknown project {part}", 2)


def _session_handle(conn, token):
    """The handle of TOKEN when it names a recorded session, else None."""
    from anjirlib.core import sessions as sessions_module
    view = sessions_module.find_session(conn, token)
    return view["handle"] if view is not None else None


def _address_of_handle(conn, handle):
    from anjirlib.core import sessions as sessions_module
    view = sessions_module.find_session(conn, handle)
    return view["name"] if view is not None and view["seat"] is not None else None


def _party_key(conn, seat, project, notice):
    """The party key of seat address `seat@project`: the live (else latest) holder's own stored spelling, so a
    message keeps meaning one address, else the canonical id. An old explicit spelling gets the PI-N1 notice."""
    if notice:
        seat_names.resolve_operand(seat)
    return f"{_address_spelling(conn, seat, project)}@{project}"


def resolve(conn, token, caller_project, notice=True):
    """§3.5: the party key a CLI/API party token names, or an AnjirError exit 2.

    ROSTER R2/R3: the seat part resolves through the shared canonical resolver; `notice=False` is stored-name
    resolution (a queued outbox record), which never prints the explicit-input notice."""
    if token and "@" in token:
        seat, part = token.rsplit("@", 1)
        project = _match_project(conn, part)
        effective = _effective(conn, project)
        if canonical_seat(seat) not in effective["seats"]:
            if is_installation_seat(conn, seat):
                raise AnjirError(f"{seat} is not a seat of project {project}", 2)
            raise AnjirError(f"{seat} is not a seat", 2)
        return _party_key(conn, seat, project, notice)
    if is_installation_seat(conn, token):
        if caller_project is None:
            raise AnjirError("seats need a project (a git repository or a tracked .anjir/project.toml)", 2)
        effective = _effective(conn, caller_project)
        if canonical_seat(token) not in effective["seats"]:
            raise AnjirError(f"{token} is not a seat of project {caller_project}", 2)
        return _party_key(conn, token, caller_project, notice)
    address = _address_of_handle(conn, token)
    return address if address is not None else token


def resolve_handle(conn, token):
    """§3.8: `handover --to/--backup` take a session handle; a seat id is refused."""
    if is_installation_seat(conn, token):
        raise AnjirError(f"handover --to/--backup take a session handle; {token} is a seat", 2)
    return token


def display(party_key, viewer_project):
    """§3.5 display rule: `<seat>@<p>` renders as `<seat>` in the viewer's project, else fully."""
    if party_key and "@" in party_key:
        seat, project = party_key.rsplit("@", 1)
        seat = canonical_seat(seat)  # ROSTER: output is canonical, whatever spelling the party key is stored in
        return seat if project == viewer_project else f"{seat}@{project_key(project)}"
    return party_key


# ---------- SO Task 10: connection-scoped handoffs and project-scoped handover (R11, R13, §3.8, §3.9) ----------

@contextlib.contextmanager
def party_scope(conn):
    """§3.9: a call-scoped ContextVar of installation seat ids from `effective(conn, None)`, so the
    connectionless `handoffs._seat_of` never reads a wrong ANJIR_DB. It holds no persistent configuration
    copy and never validates a foreign project's selection; it resets on normal and exception exit. The
    storage lives in `db` so `handoffs` can read it without importing this module (frozen F10 import rule)."""
    seats = config.effective(conn, None)["seats"]
    # old spellings of effective seats keep their stored addresses valid for the whole alias window
    token = db.party_scope.set(frozenset(seats) | {old for old, new in SEAT_ALIASES.items() if new in seats})
    try:
        yield
    finally:
        db.party_scope.reset(token)


def address_occupancy(conn, seat, project):
    """§3.8: the address's active occupancy row, or None (handover's rebound check and release)."""
    return _address_occupancy(conn, seat, project)


def handover_release(conn, seat, project, offer_id):
    """§3.8: end the address's active occupancy with reason `handover:<offer>` inside the caller's
    transaction; returns the ended occupancy id or None."""
    occ = _address_occupancy(conn, seat, project)
    if occ is not None:
        _end_occupancy(conn, occ, f"handover:{offer_id}")
        return occ["id"]
    return None


def runtime_seat_occupancy(conn, harness, native_id, seat, project):
    """PM-DONE: the runtime's active occupancy of `seat` (any stored spelling) in `project`, or None."""
    for occ in _runtime_occupancies(conn, harness, native_id):
        if canonical_seat(occ["seat"]) == canonical_seat(seat) and occ["project_id"] == project:
            return occ
    return None


def release_occupancy(conn, occ, reason="released"):
    """PM-DONE: end one active occupancy in its own transaction. The UPDATE rowcount decides: the
    `occupancy_ended` event is written only when the row changed from `active`. Returns True on that
    change, False when the row was no longer active (nothing is written then)."""
    with db.tx(conn):
        cur = conn.execute("UPDATE occupancies SET state='ended', ended_at=?, ended_reason=? WHERE id=?"
                           " AND state='active'", (time.time(), reason, occ["id"]))
        if cur.rowcount != 1:
            return False
        db.event(conn, "occupancy_ended", id=occ["id"], reason=reason)
    return True


# ---------- SO Task 7: actor selection and model-bound session occupancy (R3, R23, §3.6) ----------

def normalize_model(text):
    """D13/§3.6: text after the last `/`, lowercased, every `.` -> `-`.

    One normalizer serves the session, run and explicit-actor match (R23). It is not PX7's exact
    model comparison (`seat_runs`) nor the handover offer's substring constraint (§3.6)."""
    return str(text).rsplit("/", 1)[-1].lower().replace(".", "-")


def is_seat(conn, project_id, token):
    """§3.6: TOKEN is an effective seat of PROJECT_ID's selection; a null project means the
    installation selection, exactly as `config.effective(conn, None)` defines it."""
    return bool(token) and canonical_seat(token) in config.effective(conn, project_id)["seats"]


def seat_entry(effective, seat_id):
    """The effective seat dict carrying its `id` (the pure selector's first argument), or None when
    the seat is not effective. ROSTER compatibility seam: an old spelling resolves to its canonical key
    before the lookup; the entry keeps the spelling the caller used (output canonicalization is Task 2)."""
    seat = effective.get("seats", {}).get(canonical_seat(seat_id))
    return None if seat is None else {"id": seat_id, **seat}


def select_actor(effective_seat, actors, model, explicit=None):
    """§3.6 pure actor selector.

    Without an explicit choice: unknown model (null/empty/`?`) -> the first effective actor; known
    model -> the first matching effective actor; no list or no match -> None. A legacy actor (null
    model) always matches. An explicit actor must be in the seat's effective list, else exit 2
    `unknown actor <id> for seat <seat>`; a known mismatching session model gives exit 2
    `actor <id> model <actor model> does not match session model <model>`; an unknown model permits
    the explicit choice."""
    seat_id = effective_seat.get("id")
    ids = list(effective_seat.get("actors") or [])
    known = model not in (None, "", "?")
    if explicit is not None:
        if explicit not in ids:
            raise AnjirError(f"unknown actor {explicit} for seat {seat_id}", 2)
        entry = actors.get(explicit)
        if (known and entry is not None and entry.get("model") is not None
                and normalize_model(entry["model"]) != normalize_model(model)):
            raise AnjirError(f"actor {explicit} model {entry['model']} does not match session model"
                             f" {model}", 2)
        return explicit
    if not ids:
        return None
    if not known:
        return ids[0]
    target = normalize_model(model)
    for actor_id in ids:
        entry = actors.get(actor_id)
        if entry is not None and (entry.get("model") is None
                                  or normalize_model(entry["model"]) == target):
            return actor_id
    return None


def _actor_matches(actors, actor_id, model):
    """§3.6 `matches`: normalized equality; a legacy (null-model) actor always matches; an actor the
    configuration no longer lists never matches."""
    if actor_id is None:
        return False
    entry = actors.get(actor_id)
    if entry is None:
        return False
    return entry.get("model") is None or normalize_model(entry["model"]) == normalize_model(model)


# ---------- SO Task 8: occupancy lifecycle, continuation and project-change release (R9, §3.6) ----------

def project_key(project_id):
    """§3.4 display form of a project: the explicit id, the first 12 characters of a sha, or `none`."""
    if not project_id:
        return "none"
    if re.fullmatch(r"[0-9a-f]{40}", project_id):
        return project_id[:12]
    return project_id


def _announce_project_change(seat, old_project, new_project):
    """§3.6 binds: a project-breaking bind prints exactly this one stderr line."""
    print(f"anjir: seat {seat}@{project_key(old_project)} released: this session is now in project"
          f" {project_key(new_project)}", file=sys.stderr)


def release_runtime(conn, harness, native_id, reason="released"):
    """§3.6 start commands: a non-seat NAME becomes a handle and releases the runtime's active
    occupancies inside the caller's transaction. Occupancy age never ends a row (§3.6 lifecycle);
    only the named transitions do. Returns the ended occupancy ids."""
    ended = []
    for occ in list(_runtime_occupancies(conn, harness, native_id)):
        _end_occupancy(conn, occ, reason)
        ended.append(occ["id"])
    return ended


def seat_line(conn, view):
    """§3.6 start-command output: `seat <address> actor=<id or ->` for a seated party view, else None."""
    if not view or not view.get("occupancy"):
        return None
    row = conn.execute("SELECT actor FROM occupancies WHERE id=?", (view["occupancy"],)).fetchone()
    actor = None if row is None else row[0]
    return f"seat {seat_names.canonical_address(view['name'])} actor={actor or '-'}"


def _field(row, name):
    """One field of a sessions row or party-view dict; None when the row/dict lacks it."""
    try:
        return row[name]
    except (IndexError, KeyError, TypeError):
        return None


def _runtime_occupancies(conn, harness, native_id):
    try:
        return conn.execute("SELECT * FROM occupancies WHERE harness=? AND native_id=? AND"
                            " state='active' ORDER BY started_at DESC, rowid DESC",
                            (harness, native_id)).fetchall()
    except sqlite3.OperationalError:  # a pre-SO ledger has no table; nothing can be held
        return []


def _address_occupancy(conn, seat, project):
    """The address's active occupancy. ROSTER R3: an old and the canonical spelling are one address, so the
    lookup matches every stored spelling and a second live holder cannot be created through either."""
    clause, params = seat_names.in_clause("seat", seat)
    try:
        return conn.execute(f"SELECT * FROM occupancies WHERE {clause} AND project_id=? AND state='active'"
                            " ORDER BY started_at DESC, rowid DESC LIMIT 1", (*params, project)).fetchone()
    except sqlite3.OperationalError:
        return None


seat_in_clause = seat_names.in_clause  # call-time seam for sessions (frozen F6 import rule): `seat IN (spellings)`


def _address_spelling(conn, seat, project):
    """The seat spelling a new occupancy of this address is stored under: the spelling its most recent
    occupancy already used (so party keys in messages, offers and handoffs keep meaning one address), else
    the canonical id. Stored rows are never rewritten."""
    clause, params = seat_names.in_clause("seat", seat)
    try:
        row = conn.execute(f"SELECT seat FROM occupancies WHERE {clause} AND project_id=?"
                           " ORDER BY started_at DESC, rowid DESC LIMIT 1", (*params, project)).fetchone()
    except sqlite3.OperationalError:
        row = None
    return row[0] if row is not None else canonical_seat(seat)


def _holder_dead(conn, occ, adapters):
    """§3.6 step 4: the address holder is definitely dead (or its session row is gone); any other
    answer refuses the take, using the existing liveness seams (§3.5)."""
    from anjirlib.core import sessions as sessions_module
    row = conn.execute("SELECT * FROM sessions WHERE harness=? AND native_id=?",
                       (occ["harness"], occ["native_id"])).fetchone()
    if row is None:
        return True
    return sessions_module._session_dead(conn, row["name"], adapters, {}, env=os.environ) is True


def _end_occupancy(conn, occ, reason):
    conn.execute("UPDATE occupancies SET state='ended', ended_at=?, ended_reason=? WHERE id=?"
                 " AND state='active'", (time.time(), reason, occ["id"]))
    db.event(conn, "occupancy_ended", id=occ["id"], reason=reason)


def _start_occupancy(conn, session, seat, project, actor, model, started_by, config_hash):
    oid = "o-" + uuid.uuid4().hex[:12]
    harness, native_id = _field(session, "harness"), _field(session, "native_id")
    conn.execute("INSERT INTO occupancies(id, seat, project_id, actor, harness, native_id, model,"
                 " state, started_at, started_by, config_hash)"
                 " VALUES(?,?,?,?,?,?,?, 'active', ?, ?, ?)",
                 (oid, seat, project, actor, harness, native_id, model, time.time(), started_by,
                  config_hash))
    db.event(conn, "occupancy_started", id=oid, seat=f"{seat}@{project}", actor=actor, harness=harness,
             native_id=native_id, model=model, started_by=started_by, hash=config_hash)
    return oid


def _move_party_rows(conn, handle, address, project):
    """§3.6 step 6: the session's handle-keyed rows move to its address, only for its project's and
    the cross-project conversations. Messages use UPDATE OR IGNORE (a conflict may leave a row at
    the handle); notices keep their plain transaction failure behavior."""
    if not handle or handle == address:
        return
    convs = [row[0] for row in conn.execute("SELECT id FROM conversations WHERE project_id=? OR"
                                            " cross_project=1", (project,))]
    spellings = seat_names.address_spellings(address)
    for conv in convs:
        for column in ("sender", "recipient", "verdict_adopted_by"):
            # ROSTER R3: a duplicate stored under another spelling of the same address is a conflict too
            guard = (" AND NOT EXISTS (SELECT 1 FROM messages m2 WHERE m2.msg_id=messages.msg_id"
                     f" AND m2.recipient IN ({','.join('?' * len(spellings))}))" if column == "recipient" else "")
            conn.execute(f"UPDATE OR IGNORE messages SET {column}=? WHERE conv_id=? AND {column}=?" + guard,
                         (address, conv, handle) + (tuple(spellings) if guard else ()))
        conn.execute("UPDATE notices SET recipient=? WHERE recipient=? AND msg_id IN"
                     " (SELECT msg_id FROM messages WHERE conv_id=?)", (address, handle, conv))


def occupy(conn, session, seat, actor=None, started_by="register", adapters=None):
    """§3.6 occupy: seat SESSION at `seat` for its project in the caller's transaction (never nests).

    Validates the requested actor against the newly resolved project/model before altering the
    session or its occupancy (a refused choice raises inside the transaction, so the bind rolls back
    with it). Steps: require a non-null project and an effective seat; keep the same session's
    occupancy of this address when nothing contradicts it (no churn from repeated registration);
    refuse a live or unknown-liveness holder, end a definitely dead one rebound; end the caller's
    other active occupancies released; insert the new occupancy with the config hash; move the
    handle-keyed rows to the address. Returns the active occupancy id."""
    if not conn.in_transaction:
        raise RuntimeError("occupy must run inside the caller's transaction")
    adapters = adapters or adapters_module.ADAPTERS
    project = _field(session, "project_id")
    if project is None:
        raise AnjirError("seats need a project (a git repository or a tracked .anjir/project.toml)", 2)
    if started_by in ("register", "name"):  # explicit input: an old spelling gets the notice (or exit 2)
        seat = seat_names.resolve_operand(seat)
    effective = config.effective(conn, project)
    entry = seat_entry(effective, seat)
    if entry is None:
        if canonical_seat(seat) in config.effective(conn, None)["seats"]:
            raise AnjirError(f"{canonical_seat(seat)} is not a seat of project {project}", 2)
        raise AnjirError(f"{seat} is not a seat", 2)
    seat = canonical_seat(seat)
    model = _field(session, "last_model")
    chosen = select_actor(entry, effective["actors"], model, explicit=actor)  # exit 2 before any write
    harness, native_id = _field(session, "harness"), _field(session, "native_id")
    runtime = (_runtime_occupancies(conn, harness, native_id) or [None])[0]
    same = (runtime is not None and canonical_seat(runtime["seat"]) == seat
            and runtime["project_id"] == project)
    keep = False
    if same:  # step 3: no churn; an explicit change or a contradicting known model starts a successor
        if actor is not None:
            keep = chosen == runtime["actor"]
        else:
            keep = model in (None, "", "?") or _actor_matches(effective["actors"], runtime["actor"], model)
    holder = _address_occupancy(conn, seat, project)  # step 4: another session holds this address
    if holder is not None and (holder["harness"], holder["native_id"]) != (harness, native_id):
        if not _holder_dead(conn, holder, adapters):
            raise AnjirError(f"seat {seat} in project {project} is held by a live session"
                             f" ({holder['harness']} {holder['native_id'][:8]})", 2)
        _end_occupancy(conn, holder, "rebound")
    for other in _runtime_occupancies(conn, harness, native_id):  # step 5: the caller's other seats
        if keep and other["id"] == runtime["id"]:
            continue
        _end_occupancy(conn, other, "released")
    if keep:
        return runtime["id"]
    started = f"continued:{runtime['id']}" if same else started_by  # §3.6 started_by values
    stored = runtime["seat"] if same else _address_spelling(conn, seat, project)
    oid = _start_occupancy(conn, session, stored, project, chosen, model, started, effective["hash"])
    _move_party_rows(conn, _field(session, "handle") or _field(session, "name"),
                     f"{stored}@{project}", project)  # step 6
    return oid


def _continuation_row(replaced_rows, new_row):
    """§3.6 /clear: the replaced row whose runtime continues into this bind — same harness, same
    non-null socket, new native id. A reused handle from another runtime is never a continuation;
    that dead runtime's occupancy stays untouched until rebound."""
    socket_path = _field(new_row, "socket")
    if not socket_path:
        return None
    harness, native_id = _field(new_row, "harness"), _field(new_row, "native_id")
    for row in replaced_rows or ():
        if (_field(row, "harness") == harness and _field(row, "native_id") != native_id
                and _field(row, "socket") == socket_path):
            return row
    return None


def on_bind(conn, replaced_rows, new_row):
    """§3.6 every bind (`sessions._bind_session` calls this inside its transaction):

    - Same socket, new native id (/clear): end the old occupancy `continued` and start its
      successor on the new identity with the same address/actor and the newly recorded model
      (`started_by continued:<old>`); no profile is redelivered (§3.10).
    - A different/null new project ends the bound runtime's occupancy `project_changed` with the
      §3.6 stderr line and takes no seat in the new project (invariant 5, §3.4 ceiling (c)).
    - Then a bind storing a **known** model corrects only a null or mismatching actor of the seated
      runtime's occupancy of the same project: the first effective matching actor takes over (end
      released, start `continued:<old>` in the same transaction); no match with a non-null actor
      starts a null-actor successor; an already-null actor with no match changes nothing. A matching
      actor survives every bind, an unknown model never corrects, no correction delivers a profile.
    - A reused handle from another runtime leaves that dead runtime's occupancy untouched until
      rebound. Returns the occupancy id this bind last started/ended, or None."""
    if new_row is None:
        return None
    if not conn.in_transaction:
        raise RuntimeError("on_bind must run inside the caller's transaction")
    new_project = _field(new_row, "project_id")
    result = None
    # /clear: same socket, new native id — continue the old runtime's occupancy onto the new identity
    source = _continuation_row(replaced_rows, new_row)
    if source is not None:
        old_occ = (_runtime_occupancies(conn, _field(source, "harness"), _field(source, "native_id"))
                   or [None])[0]
        if old_occ is not None:
            if new_project is None or new_project != old_occ["project_id"]:
                _end_occupancy(conn, old_occ, "project_changed")
                _announce_project_change(old_occ["seat"], old_occ["project_id"], new_project)
                return old_occ["id"]
            _end_occupancy(conn, old_occ, "continued")
            effective = config.effective(conn, old_occ["project_id"])
            result = _start_occupancy(conn, new_row, old_occ["seat"], old_occ["project_id"],
                                      old_occ["actor"], _field(new_row, "last_model"),
                                      f"continued:{old_occ['id']}", effective["hash"])
    # the bound runtime's own active occupancy (a same-identity bind or the continuation successor)
    runtimes = _runtime_occupancies(conn, _field(new_row, "harness"), _field(new_row, "native_id"))
    occ = runtimes[0] if runtimes else None
    if occ is None:
        return result
    if new_project is None or occ["project_id"] != new_project:
        _end_occupancy(conn, occ, "project_changed")
        _announce_project_change(occ["seat"], occ["project_id"], new_project)
        return occ["id"]
    model = _field(new_row, "last_model")
    if model in (None, "", "?"):
        return result  # an unknown model never corrects
    effective = config.effective(conn, occ["project_id"])
    entry = seat_entry(effective, occ["seat"])
    if entry is None:
        return result  # the seat left this project's selection; the doctor reports it (t32)
    if _actor_matches(effective["actors"], occ["actor"], model):
        return result  # a matching actor survives every bind, even when another actor on its model is first
    chosen = select_actor(entry, effective["actors"], model, explicit=None)
    if chosen is None and occ["actor"] is None:
        return result  # nothing to correct
    _end_occupancy(conn, occ, "released")
    return _start_occupancy(conn, new_row, occ["seat"], occ["project_id"], chosen, model,
                            f"continued:{occ['id']}", effective["hash"])


# ---------- SO Task 11: profile delivery and occupancy provenance (R14, R15, §3.10, §3.11) ----------

_PROFILE_INFO = ("Your seat in this team. Keep it for the whole session; `anjir whoami` prints it again. "
                 "Information only: do not reply to this message.")


def _active_actor(conn, view):
    """The actor id of VIEW's active occupancy, or None (the profile's persona source)."""
    if not view.get("occupancy"):
        return None
    row = conn.execute("SELECT actor FROM occupancies WHERE id=?", (view["occupancy"],)).fetchone()
    return None if row is None else row[0]


def profile_text(seat_id, seat, actors, actor_id, shown):
    """§3.10: the exact delivered profile text, or None when the roster profile is empty.

    Header, information-only paragraph, blank line, labelled position/duties/nickname, the actor
    persona as `character` (omitted when no actor), the `expertise` line when non-empty, blank line,
    roster profile text. §3.2 display nickname is used even with no actor."""
    body = seat.get("profile")
    if not body:
        return None
    lines = [adapters_module._side_head_text("profile", seat=shown), _PROFILE_INFO, "",
             f"position: {seat['position']}"]
    if seat.get("duties"):
        lines.append(f"duties: {seat['duties']}")
    lines.append(f"nickname: {config.display_nickname(seat, actors, seat_id, actor_id)}")
    if actor_id is not None:
        lines.append(f"character: {actors[actor_id]['persona']}")
    if seat.get("expertise"):
        lines.append(f"expertise: {', '.join(seat['expertise'])}")
    lines += ["", body]
    return "\n".join(lines)


def send_profile(conn, address, adapters=None):
    """§3.10: deliver a seat's profile once, right after an explicit `register --name`/`name`/accept.

    Preserves the C1 return/event/delivery contract: no conversation, hop or messages row; a failed
    delivery never fails the binding. `address` is the requested NAME (a seat id, a party address or
    a handle); the seat is resolved through the effective configuration of its project. Returns None
    when there is no profile, False for a best-effort failure and True for delivery."""
    from anjirlib.core import sessions as sessions_module
    adapters = adapters or adapters_module.ADAPTERS
    view = sessions_module.get_session(conn, address)
    project = view.get("project_id")
    seat_id = canonical_seat(view.get("seat") or (address.rsplit("@", 1)[0] if address and "@" in address
                                                  else address))  # ROSTER: the delivered profile is canonical
    effective = config.effective(conn, project)
    seat = effective["seats"].get(canonical_seat(seat_id))
    if not seat or not seat.get("profile"):
        return None
    shown = seat_id if not view.get("seat") else display(view["name"], project)
    text = profile_text(seat_id, seat, effective["actors"], _active_actor(conn, view), shown)
    if text is None:
        return None
    ok, err = False, None
    try:
        alive = adapters[view["harness"]].is_alive(view)
    except Exception as e:
        alive, err = False, f"is_alive: {e}"
    if not alive:
        err = err or "not_alive"
    else:
        try:
            adapters[view["harness"]].deliver(view, text)
            ok = True
        except Exception as e:  # the binding is already committed; a profile never fails it
            err = str(e)
    with db.tx(conn):
        db.event(conn, "profile_sent" if ok else "profile_failed", seat=seat_id,
                 session=f"{view['harness']}:{view['native_id']}", error=err)
    print(f"profile for seat {shown} delivered" if ok
          else f"profile for seat {shown} not delivered: {err}; run anjir whoami")
    return ok


# §3.10: the owner-map contract keeps the underscore alias as the identical object.
_send_profile = send_profile


def occupancy_id_for(conn, party):
    """§3.11: the active occupancy id PARTY holds, or None (a nullable message/handoff provenance
    pointer). An address resolves its project's address occupancy; a handle resolves through its
    session's runtime. A pre-SO ledger without the table yields None."""
    try:
        if party and "@" in party:
            seat, project = party.rsplit("@", 1)
            clause, params = seat_names.in_clause("seat", seat)
            row = conn.execute(f"SELECT id FROM occupancies WHERE {clause} AND project_id=? AND state='active'"
                               " ORDER BY started_at DESC, rowid DESC LIMIT 1", (*params, project)).fetchone()
        elif party:
            row = conn.execute("SELECT o.id FROM occupancies o JOIN sessions s"
                               " ON s.harness=o.harness AND s.native_id=o.native_id"
                               " WHERE s.name=? AND o.state='active'"
                               " ORDER BY o.started_at DESC, o.rowid DESC LIMIT 1", (party,)).fetchone()
        else:
            row = None
    except sqlite3.OperationalError:
        return None
    return row[0] if row else None


# ---------- SO Task 12: doctor findings (R16, §3.12) ----------

def _finding(kind, project_id, seat_address, detail):
    """One §3.12 finding row: null fields where the finding does not apply."""
    return {"kind": kind, "project_id": project_id, "seat_address": seat_address, "detail": detail}


def _doctor_project_ids(conn):
    ids = set()
    for table in ("projects", "occupancies", "sessions"):
        try:
            for (pid,) in conn.execute(f"SELECT DISTINCT project_id FROM {table}"
                                       " WHERE project_id IS NOT NULL"):
                ids.add(pid)
        except sqlite3.OperationalError:
            continue
    return ids


def _pre_so_files(conn):
    """Every `<state.db>.pre-so-*` safety copy beside the served database (§3.12)."""
    import glob
    from anjirlib.core import roster as roster_module
    filename = roster_module._served_db_filename(conn)
    if not filename:
        return []
    return sorted(glob.glob(filename + ".pre-so-*"))


def context_pointers(conn):
    """§3.7: read recorded pointers, without capturing content or writing state."""
    from anjirlib.core import seat_runs
    executed = seat_runs._executed(conn, 'seat_runs')
    # PF R3/F7: a PF refusal keeps its exclusively created log (the full refusal messages), so it stays a pointer;
    # a legacy ledger without `pf_json` has no PF rows.
    pf_log = ("pf_json IS NOT NULL" if any(r[1] == 'pf_json' for r in conn.execute('PRAGMA table_info(seat_runs)'))
              else "0")
    out = []
    for row in conn.execute("SELECT key, harness, native_id, transcript FROM lineages ORDER BY key"):
        if row["transcript"]:
            out.append({"kind": "transcript", "harness": row["harness"], "native_id": row["native_id"],
                        "ref": row["transcript"]})
    for row in conn.execute("SELECT id, seat_address, log, harness_ref, " + executed +
                            " AS executed, " + pf_log + " AS pf_log FROM seat_runs ORDER BY started_at, id"):
        # PX8 §11: refusal/PM rows have no run log by design, so only an executed seat emits that pointer; a PF
        # refusal is the one refusal that keeps its log.
        if row["executed"] or row["pf_log"]:
            out.append({"kind": "run-log", "id": row["id"], "seat_address": row["seat_address"],
                        "ref": row["log"]})
        if row["harness_ref"]:
            out.append({"kind": "harness-ref", "id": row["id"], "seat_address": row["seat_address"],
                        "ref": row["harness_ref"]})
    for row in conn.execute("SELECT id, key FROM handoffs WHERE key LIKE 'seat:%' ORDER BY created_at, id"):
        out.append({"kind": "seat-handoff", "id": row["id"], "ref": row["key"]})
    return out


def context_pointer_warnings(conn):
    """§3.7/§3.12: one existence check for diagnostics and the pointer read model."""
    warnings = []
    labels = {"transcript": "transcript", "run-log": "run log", "harness-ref": "harness ref"}
    for pointer in context_pointers(conn):
        kind, ref = pointer["kind"], pointer["ref"]
        if kind not in labels or not ref or (kind == "harness-ref" and not os.path.isabs(ref)):
            continue
        if not os.path.isfile(ref):
            warning = {"kind": kind, "ref": ref, "detail": f"{labels[kind]} missing: {ref}"}
            if "id" in pointer:
                warning["id"] = pointer["id"]
            warnings.append(warning)
    return warnings


def _context_pointer_findings(conn):
    return [_finding(w["kind"] + "-missing", None, None, w["detail"])
            for w in context_pointer_warnings(conn)]


def seat_run_counts(conn, project_id, now):
    from anjirlib.core import seat_runs
    return seat_runs.open_run_counts(conn, project_id, now)


def stale_open_run_findings(conn, now):
    from anjirlib.core import seat_runs
    return [_finding("stale-run", row["project_id"], row["seat_address"],
                     f"run {row['id']} open since {time.strftime('%Y-%m-%d %H:%M', time.localtime(row['started_at']))}")
            for row in seat_runs.stale_open_runs(conn, now)]


def origin_pairs(conn):
    """§3.4/§3.12: every recorded origin-differs triple, sorted, non-mutating."""
    import json
    pairs = []
    for (detail,) in conn.execute("SELECT detail FROM events WHERE kind='project_origin_differs'"):
        try:
            recorded = json.loads(detail)
        except ValueError:
            continue
        pairs.append({key: recorded.get(key) for key in ("project_id", "stored_origin", "new_origin")})
    pairs.sort(key=lambda p: (p.get("project_id") or "", p.get("stored_origin") or "",
                              p.get("new_origin") or ""))
    return pairs


def _origin_pair_findings(conn):
    return [_finding("origin-differs", p["project_id"], None,
                     f"origin {p['stored_origin']} -> {p['new_origin']}") for p in origin_pairs(conn)]


def doctor_findings(conn):
    """§3.12: sorted, non-mutating warning findings for doctor. Each finding is
    `{kind,project_id,seat_address,detail}` with null where the field does not apply; the list is sorted by
    kind/project/address/detail. It writes neither the ledger nor the roster, and warning-only findings never
    change doctor's success exit."""
    from anjirlib.core import seat_runs
    # SO2a Task 8 §3.6: configuration owns the project-selection (ignored IDs), project-file pointer and
    # roster-error findings; occupancy keeps the operational findings below and the context pointer read
    # model, so no finding is printed twice.
    findings = []
    project_ids = _doctor_project_ids(conn)
    for project_id in sorted(project_ids):
        effective = config.effective(conn, project_id)
        for seat_id, seat in effective["seats"].items():
            if not seat["actors"]:
                findings.append(_finding("empty-actors", project_id, f"{seat_id}@{project_id}",
                                         f"seat {seat_id} has no effective actor"))
    # the installation view, only when no project has ever resolved: empty actor lists (otherwise every
    # project already reports its own selection's findings)
    installation = config.effective(conn, None)
    if not project_ids:
        for seat_id, seat in installation["seats"].items():
            if not seat["actors"]:
                findings.append(_finding("empty-actors", None, None, f"seat {seat_id} has no effective actor"))
    installation_seats = installation["seats"]
    try:
        active = conn.execute("SELECT * FROM occupancies WHERE state='active' ORDER BY id").fetchall()
    except sqlite3.OperationalError:
        active = []
    for occ in active:
        project = occ["project_id"]
        address = f"{occ['seat']}@{project}"
        effective = config.effective(conn, project)
        entry = seat_entry(effective, occ["seat"])
        if entry is None:
            findings.append(_finding("occupancy-seat-removed", project, address,
                                     f"seat {occ['seat']} is no longer effective"))
            continue
        if occ["actor"] is None:
            findings.append(_finding("occupancy-no-actor", project, address,
                                     f"occupancy {occ['id']} has no actor"))
        elif occ["actor"] not in effective["actors"]:
            findings.append(_finding("occupancy-actor-removed", project, address,
                                     f"actor {occ['actor']} is no longer effective"))
        elif not _actor_matches(effective["actors"], occ["actor"], occ["model"]):
            findings.append(_finding("occupancy-actor-mismatch", project, address,
                                     f"actor {occ['actor']} does not match known model {occ['model']}"))
    # an existing handle that a later roster change made collide with an installation seat id (§3.12)
    if installation_seats:
        try:
            rows = conn.execute("SELECT name FROM sessions ORDER BY name").fetchall()
        except sqlite3.OperationalError:
            rows = []
        for (name,) in rows:
            if canonical_seat(name) in installation_seats:
                findings.append(_finding("handle-seat-collision", None, None,
                                         f"handle {name} collides with an installation seat id"))
    findings += stale_open_run_findings(conn, time.time())
    findings += _context_pointer_findings(conn)
    findings += _origin_pair_findings(conn)
    for path in _pre_so_files(conn):
        findings.append(_finding("pre-so-file", None, None, path))
    return sorted(findings, key=lambda f: (f["kind"] or "", f["project_id"] or "",
                                           f["seat_address"] or "", f["detail"] or ""))
