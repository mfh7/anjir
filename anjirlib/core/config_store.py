"""SO2a §3.2/§3.4 — served-sibling config store, once-only migration and bootstrap audit.

The store owns the SQLite lifecycle of `config.db`: a separate database beside the served state file
(`paths.config_file`), its version-1 schema, the one-time roster import and the config event log. It is
not wired into startup here (Task 5); the only state-ledger write is the §3.1 `bootstrap_read` audit.

Public interfaces:
  * ``ensure(conn, *, readonly=False)`` — writable-startup readiness/initialization on a served state
    connection; returns the latest roster import outcome (``None`` for an in-memory connection).
  * ``read(conn)`` — a short read-only snapshot ``{entities, events, import_outcome}``.
  * ``apply(conn, entities, *, replace, event, detail)`` — the guarded atomic-edit engine (Task 6): state
    lock → config lock → reread layers → candidate → removal/reference guards → one event → commit. The
    operation-specific ``apply_remove``/``apply_roster`` helpers share the same engine.
"""
import hashlib
import json
import os
import sqlite3
import sys
import time
import tomllib

from anjirlib.core import config_codec, paths, roster, seat_names
from anjirlib.core.errors import AnjirError

READONLY_FIX = "config.db missing or not migrated; run any anjir command outside the sandbox once"
READER_TIMEOUT = 10  # §3.2: the existing state reader's 10s bounded wait
WRITER_TIMEOUT = 10  # §3.5: the existing db timeout bounding a config write-lock wait (state→config)
_OUTCOME_KINDS = ("roster_imported", "roster_import_absent", "roster_import_skipped")
_KIND_ORDER = {kind: index for index, kind in enumerate(config_codec.KINDS)}

ENTITIES_SQL = """CREATE TABLE entities(
  kind TEXT NOT NULL CHECK(kind IN ('seat','actor','setting')),
  id TEXT NOT NULL, body TEXT NOT NULL, base TEXT, legacy_seat TEXT,
  updated_at REAL NOT NULL, updated_by TEXT NOT NULL CHECK(updated_by IN ('user','migration')),
  ordinal INTEGER NOT NULL CHECK(ordinal >= 0), PRIMARY KEY(kind,id))"""
EVENTS_SQL = """CREATE TABLE config_events(
  id INTEGER PRIMARY KEY, at REAL NOT NULL, kind TEXT NOT NULL, detail TEXT NOT NULL)"""

_skipped_reported = False


def reset_skipped_report():
    """Test/process reset of the once-per-process skipped-import warning state."""
    global _skipped_reported
    _skipped_reported = False


def _fail(message):
    raise AnjirError(message, 2)


def _events(conn, *, limit=None):
    """Config events ordered by id, detail decoded from canonical JSON.

    SO2a Fix 8 (finding 5): a syntactically valid detail of the wrong shape is corruption too, so a
    non-object detail is refused here (`AnjirError(2)` naming config.db, the event id and the field),
    and the fields a consumer reads from a recognized kind are type-checked before any caller can use
    them. A well-formed store reads exactly as before.
    """
    sql = "SELECT id, at, kind, detail FROM config_events ORDER BY id"
    if limit is not None:
        sql += " LIMIT %d" % int(limit)
    events = []
    for row in conn.execute(sql):
        try:
            detail = json.loads(row[3])
        except (TypeError, ValueError) as error:
            _fail(f"config.db: config_events {row[0]}: detail is not valid JSON: {error}")
        if not isinstance(detail, dict):
            _fail(f"config.db: config_events {row[0]}: detail must be a JSON object, not "
                  f"{type(detail).__name__}")
        _check_consumed_detail(row[0], row[2], detail)
        events.append({"id": row[0], "at": row[1], "kind": row[2], "detail": detail})
    return events


def _check_consumed_detail(event_id, kind, detail):
    """Type-check the fields a consumer reads from a recognized event kind (SO2a Fix 8, finding 5).

    Only the consumed fields of the kinds the product reads are checked; other kinds keep their arbitrary
    detail. `roster_imported.seats` is the operational-migration S and `roster_import_skipped.error` is
    doctor's repair text, so neither may arrive as the wrong type and crash a caller.
    """
    if kind == "roster_imported" and "seats" in detail:
        seats = detail["seats"]
        if not isinstance(seats, list) or any(not isinstance(seat, str) for seat in seats):
            _fail(f"config.db: config_events {event_id}: detail field 'seats' must be a list of strings")
    if kind == "roster_import_skipped" and "error" in detail:
        if not isinstance(detail["error"], str):
            _fail(f"config.db: config_events {event_id}: detail field 'error' must be a string")


def _import_outcome(events):
    for event in reversed(events):
        if event["kind"] in _OUTCOME_KINDS:
            return {"kind": event["kind"], "detail": event["detail"]}
    return None


def _automatic_import_outcome(events):
    """The first recorded automatic-import outcome, or None (SO2a Fix 8, finding 3).

    §3.4: the pending operational migration takes S from the automatic import, never from a later explicit
    `import-roster` repair, so a second pending ledger sharing this config.db keeps the automatic S. The
    automatic import is the installation's first `_OUTCOME_KINDS` event (initialization records exactly
    one and every later event of those kinds is an explicit operation), so the earliest event of those
    kinds is the separately identifiable automatic outcome. Doctor keeps `_import_outcome`'s latest one.
    """
    for event in events:
        if event["kind"] in _OUTCOME_KINDS:
            return {"kind": event["kind"], "detail": event["detail"]}
    return None


def _entity_fail(kind, entity_id, field, expected):
    _fail(f"config.db: entity {kind} {entity_id}: {field} must be {expected}")


def _check_entity_columns(kind, entity_id, base, legacy_seat, updated_at, updated_by, ordinal):
    """SO2a Fix 9 (finding 1): the persisted metadata the snapshot consumes, type-checked before use.

    SQLite does not enforce a column's declared type: TEXT affinity keeps a blob as a blob, REAL affinity
    keeps non-numeric text as text, and `CHECK(ordinal >= 0)` is true for `'oops'` and for `0.5`. The
    reader therefore refuses a wrong-typed or negative value as corruption (one named `AnjirError(2)`
    naming config.db, the entity and the field) *before* the value becomes a duplicate or sort key, and it
    never normalizes a corrupt value into a new order. `kind`, `id` and `updated_by` are NOT NULL text;
    `base` and `legacy_seat` are nullable text; `updated_at` is a number; `ordinal` a non-negative integer
    (a Python bool is not an int here).
    """
    for field, value, nullable in (("kind", kind, False), ("id", entity_id, False),
                                   ("base", base, True), ("legacy_seat", legacy_seat, True),
                                   ("updated_by", updated_by, False)):
        if value is None and nullable:
            continue
        if not isinstance(value, str):
            _entity_fail(kind, entity_id, field, "text or null" if nullable else "text")
    if isinstance(updated_at, bool) or not isinstance(updated_at, (int, float)):
        _entity_fail(kind, entity_id, "updated_at", "a number")
    if isinstance(ordinal, bool) or not isinstance(ordinal, int) or ordinal < 0:
        _entity_fail(kind, entity_id, "ordinal", "a non-negative integer")


def _read_entities(conn):
    rows = conn.execute(
        "SELECT kind, id, body, base, legacy_seat, updated_at, updated_by, ordinal FROM entities").fetchall()
    records = []
    for kind, entity_id, body, base, legacy_seat, updated_at, updated_by, ordinal in rows:
        _check_entity_columns(kind, entity_id, base, legacy_seat, updated_at, updated_by, ordinal)
        try:
            decoded = json.loads(body)
        except (TypeError, ValueError) as error:
            _fail(f"config.db: entity {kind} {entity_id}: body is not valid JSON: {error}")
        records.append({"kind": kind, "id": entity_id, "body": decoded, "base": base,
                        "legacy_seat": legacy_seat, "ordinal": ordinal,
                        "updated_at": updated_at, "updated_by": updated_by})
    seen = {}
    for record in records:
        key = (record["kind"], record["ordinal"])
        if key in seen:
            _fail(f"config.db: duplicate ordinal {record['ordinal']} for {record['kind']} "
                  f"({seen[key]}, {record['id']})")
        seen[key] = record["id"]
    records.sort(key=lambda record: (_KIND_ORDER.get(record["kind"], len(_KIND_ORDER)), record["ordinal"]))
    return records


def _open_reader(path):
    """A short read-only config connection; the immutable fallback only for the read-only-WAL failure.

    SO2a Fix 8 (finding 2): the URI is built by `db.readonly_uri`, which percent-encodes the absolute
    pathname before the read-only parameters, so a `#`, `?` or `%` in a valid directory name cannot
    truncate the filename or create a stray file.
    """
    from anjirlib.core import db  # call-time import: config_store is imported by db
    conn = None
    try:
        conn = sqlite3.connect(db.readonly_uri(path), uri=True, timeout=READER_TIMEOUT, isolation_level=None)
        conn.execute("SELECT 1 FROM sqlite_master LIMIT 1")
    except sqlite3.Error as error:
        code = getattr(error, "sqlite_errorcode", 0) & 0xFF
        if code in (sqlite3.SQLITE_READONLY, sqlite3.SQLITE_CANTOPEN):
            if conn is not None:
                try:
                    conn.close()
                except Exception:
                    pass
            conn = None
            try:
                conn = sqlite3.connect(db.readonly_uri(path, immutable=True), uri=True,
                                       timeout=READER_TIMEOUT, isolation_level=None)
                conn.execute("SELECT 1 FROM sqlite_master LIMIT 1")
            except sqlite3.Error as fallback:
                # SO2a Fix 9 (finding 2): a refused read never leaves its own connection open.
                if conn is not None:
                    try:
                        conn.close()
                    except Exception:
                        pass
                _fail(f"config.db: {fallback}")
            return conn
        # SO2a Fix 9 (finding 2): a non-fallback open failure (for example a file that is not a database)
        # is reported after the connection this function opened is closed.
        if conn is not None:
            try:
                conn.close()
            except Exception:
                pass
        _fail(f"config.db: {error}")
    return conn


def _validated_entities(entities, defaults):
    """SO2a Fix 6 (finding 4): persisted canonical-body validation, separate from portable-input
    normalization. A stored body must already carry every persisted key with the exact §3.2 shape; an
    absent key is corruption (`AnjirError(2)` naming config.db, the entity and the field), never filled in
    by the portable normalizer. The returned bodies are the validated representation, so a caller can
    never receive values that differ from what was validated."""
    persisted = {"seat": config_codec._SEAT_FIELDS, "actor": config_codec._ACTOR_FIELDS,
                 "setting": ("value",)}
    portable = []
    for record in entities:
        kind, entity_id, body = record["kind"], record["id"], record["body"]
        if not isinstance(body, dict):
            _fail(f"config.db: entity {kind} {entity_id}: body must be a JSON object")
        for field in persisted.get(kind, ()):
            if field not in body:
                _fail(f"config.db: entity {kind} {entity_id}: missing persisted field {field!r}")
        portable.append({key: record[key] for key in ("kind", "id", "body", "base", "legacy_seat")})
    return config_codec.validate(portable, layer="user", defaults=defaults)


def read(conn):
    """A validated read-only snapshot of the served sibling store.

    Returns ``{entities, events, import_outcome}``; raises ``AnjirError(2)`` naming config.db for a
    missing/old/future store, invalid entity body, duplicate ordinal, dangling reference or invalid
    shipped default. Never writes and never initializes. SO2a Fix 6: the version, entity and event queries
    run inside one short read transaction (ended before any later lock), so a snapshot is wholly before or
    wholly after a concurrent commit and the returned bodies are the validated representation.
    """
    path = paths.config_file(conn)
    if path is None or not os.path.exists(path):
        _fail(READONLY_FIX)
    config = _open_reader(path)
    try:
        # §3.2: one SQLite read snapshot across version, entities and events (never autocommit-per-query).
        # The transaction ends here, before any caller can take a later state lock.
        config.execute("BEGIN")
        try:
            version = config.execute("PRAGMA user_version").fetchone()[0]
            if version < 1:
                _fail(READONLY_FIX)
            if version > 1:
                _fail(f"config.db: unsupported schema version {version}")
            entities = _read_entities(config)
            events = _events(config)
        except BaseException:
            if config.in_transaction:
                config.execute("ROLLBACK")
            raise
        if config.in_transaction:
            config.execute("COMMIT")
    except sqlite3.Error as error:
        _fail(f"config.db: {error}")
    finally:
        config.close()
    defaults = config_codec.load_defaults()
    validated = _validated_entities(entities, defaults)
    # The validated representation is authoritative: the raw decoded bodies are replaced by it (they are
    # identical for a well-formed store, and an absent key can no longer reach a consumer).
    by_key = {(record["kind"], record["id"]): record for record in validated}
    for record in entities:
        record["body"] = by_key[(record["kind"], record["id"])]["body"]
    return {"entities": entities, "events": events, "import_outcome": _import_outcome(events),
            "automatic_import_outcome": _automatic_import_outcome(events),
            "statuses": edit_status(entities, events)}


def automatic_import_outcome(conn):
    """The automatic-import outcome for the pending operational migration, or None.

    SO2a Fix 8 (finding 3): `db.connect` takes S and the recorded migration provenance from this, never
    from the latest outcome (`_import_outcome`, which doctor keeps using), so a later explicit
    `import-roster` repair cannot erase the automatic S for another pending ledger sharing config.db. An
    in-memory or otherwise file-less connection has no store and therefore no outcome.
    """
    if paths.config_file(conn) is None:
        return None
    return read(conn)["automatic_import_outcome"]


# --------------------------------------------------------------------------- ROSTER body provenance
# `updated_by` alone cannot say whether a user changed a seat body: `config import --replace` of an unchanged
# export rewrites every row to `user`. The store therefore records, in the same transaction as each write, a
# `body_provenance` config event carrying the canonical pre-inheritance body fingerprint of every seat row the
# write supplied and whether that row's body actually changed. The events live in the existing `config_events`
# table, so `user_version` stays 1 and a reader without this code ignores them; a store without them reads
# cleanly and yields `unknown` for rows whose original body it cannot prove.
PROVENANCE_EVENT = "body_provenance"
STATUSES = ("imported", "explicit", "edited", "unknown", "superseded")
# Fingerprints of the frozen legacy bodies the first-cut roster import produced from the repository fixture
# `tests/fixtures/live-roster.toml` (canonical JSON, sha256, first 32 hex). An old store whose provenance was
# never recorded can still prove such a body is the untouched original.
_LEGACY_BODIES = frozenset({
    ("arya", "ad4cebc727a45bbd67e22ce6bc64512e"),
    ("luna-maya", "318b3e18d5298865ce7d061eaa8e4222"),
    ("fabian", "4cd3a97585d6fe67970a72f93a630018"),
    ("co-pm", "bd6d325c70d967cfe8d151989067b3c0"),
    ("pm", "29f3ad9847230b5d4da10b496b013447"),
    ("spec-author", "7f1613a8eaa3d6fd3229c57064947b8b"),
    ("plan-author", "6d63480917def51975c6617225948d11"),
    ("plan-review", "b7222f3a365441b5dcc9344f18bb8905"),
    ("code-review", "67882e3e6929a80fa7e6bd970095301f"),
    ("developer-routine", "e2d4abd24a36fa63fb46e7f556115b7a"),
    ("developer-standard", "2504d1f1c63373fb8f93f8918d02f776"),
    ("helper", "5ba31fd0fc3d55a8739a958b73a8628b"),
})


def body_fingerprint(body):
    """The canonical pre-inheritance fingerprint of a stored seat body (missing fields stay missing)."""
    return hashlib.sha256(config_codec.canonical_json(body).encode("utf-8")).hexdigest()[:32]


def edit_status(entities, events):
    """`{seat id: imported|edited|unknown|superseded}` for the stored seat rows, read-only and total.

    Provenance events are replayed in order: a row whose body changed is `imported` when the write was a
    roster import (or the body equals its import baseline again) and `edited` otherwise; an unchanged row
    keeps its status; acknowledgments and unchanged replaces never mark a row edited. A row the events do not
    prove (old store, or a body changed outside the tracked writes) falls back to the legacy evidence: a
    migration-owned row, or a frozen known legacy body whose owning `legacy_seat` actor exists, is
    `imported`; anything else is `unknown` and is treated conservatively as an override candidate. Malformed
    event details are skipped, never raised.
    """
    tracked, baseline, superseded = {}, {}, set()
    for event in events:
        if event.get("kind") != PROVENANCE_EVENT:
            continue
        detail = event.get("detail")
        if not isinstance(detail, dict) or detail.get("origin") not in ("import", "edit"):
            continue
        rows = detail.get("rows")
        for row in rows if isinstance(rows, list) else []:
            if (not isinstance(row, dict) or row.get("kind") != "seat" or row.get("changed") is not True
                    or not isinstance(row.get("id"), str) or not isinstance(row.get("fp"), str)):
                continue
            key = row["id"]
            if detail["origin"] == "import":
                baseline[key] = row["fp"]
            status = "imported" if baseline.get(key) == row["fp"] else "edited"
            tracked[key] = {"fp": row["fp"], "status": status}
            superseded.discard(key)
        marked = detail.get("superseded")
        for key in marked if isinstance(marked, list) else []:
            if isinstance(key, str):
                superseded.add(key)
    owners = {record["legacy_seat"] for record in entities
              if record["kind"] == "actor" and record.get("legacy_seat")}
    out = {}
    for record in entities:
        if record["kind"] != "seat":
            continue
        key = record["id"]
        fingerprint = body_fingerprint(record["body"])
        entry = tracked.get(key)
        if key in superseded:
            out[key] = "superseded"
        elif entry is not None and entry["fp"] == fingerprint:
            out[key] = entry["status"]
        elif record.get("updated_by") == "migration":
            out[key] = "imported"
        elif (key, fingerprint) in _LEGACY_BODIES and key in owners:
            out[key] = "imported"
        else:
            out[key] = "unknown"
        # an unchanged import is only "untouched legacy" when it has the synthesized legacy shape (one null-model
        # actor owned by the seat); a seat the source roster authored with explicit actors is the user's own
        # configuration and stays an override
        if out[key] == "imported" and not (key in owners and record["body"].get("actors") == [key]):
            out[key] = "explicit"
    return out


def _provenance(config, origin, existing_bodies, supplied, superseded=()):
    """Insert the `body_provenance` event for one write, in the caller's open config transaction."""
    rows = [{"kind": "seat", "id": record["id"], "fp": body_fingerprint(record["body"]),
             "changed": ("seat", record["id"]) not in existing_bodies
             or config_codec.canonical_json(existing_bodies[("seat", record["id"])])
             != config_codec.canonical_json(record["body"])}
            for record in supplied if record["kind"] == "seat"]
    if rows or superseded:
        _config_event(config, PROVENANCE_EVENT, origin=origin, rows=rows, superseded=sorted(superseded))


# --------------------------------------------------------------------------- initialization
def _apply_schema(config):
    config.execute(ENTITIES_SQL)
    config.execute(EVENTS_SQL)


def _set_version(config):
    config.execute("PRAGMA user_version=1")


def _commit(config):
    config.execute("COMMIT")


def _insert_entity(config, record, base, ordinal, now):
    config.execute(
        "INSERT INTO entities(kind,id,body,base,legacy_seat,updated_at,updated_by,ordinal)"
        " VALUES(?,?,?,?,?,?,?,?)",
        (record["kind"], record["id"], config_codec.canonical_json(record["body"]), base,
         record["legacy_seat"], now, "migration", ordinal))


def _config_event(config, event_kind, **detail):
    config.execute("INSERT INTO config_events(at, kind, detail) VALUES(?,?,?)",
                   (time.time(), event_kind, config_codec.canonical_json(detail)))


def _report_skipped(message):
    global _skipped_reported
    if _skipped_reported:
        return
    _skipped_reported = True
    print(f"anjir: roster.toml not imported: {message}; fix it, then run anjir config import-roster",
          file=sys.stderr)


def _records_from_parsed(parsed, layer="roster", defaults=None):
    """SO2a §3.4: map the first-cut parser's normalized output to ordered portable records.

    Every seat keeps its ID/order/fields/explicit actor order; every legacy seat already carries an
    exact-ID/null-model actor with `legacy_seat` metadata from the parser. The store uses this seam so it
    can read the source bytes once for parse/hash consistency, and validates merged references against the
    shipped defaults when supplied.
    """
    records = []
    for seat_id, seat in parsed["seats"].items():
        records.append({"kind": "seat", "id": seat_id,
                        "body": {"position": seat["position"], "nickname": seat["nickname"],
                                 "character": seat["character"], "duties": seat["duties"],
                                 "profile": seat["profile"], "expertise": list(seat["expertise"]),
                                 "actors": list(seat["actors"])},
                        "base": None, "legacy_seat": None})
    for actor_id, actor in parsed["actors"].items():
        legacy = actor["model"] is None
        records.append({"kind": "actor", "id": actor_id,
                        "body": {"name": actor["name"], "model": actor["model"],
                                 "persona": actor["persona"]},
                        "base": None, "legacy_seat": actor_id if legacy else None})
    if parsed["team"] is not None:
        records.append({"kind": "setting", "id": "team.name", "body": {"value": parsed["team"]},
                        "base": None, "legacy_seat": None})
    return config_codec.validate(records, layer=layer, defaults=defaults)


def _import(config, roster_path, defaults):
    """Import the served sibling roster; insert the outcome event and return it.

    Reads the source bytes once so parse and hash agree, then maps via the first-cut parser seam. Absent
    and invalid sources finalize version 1 with zero user entities. The source file is never written.
    """
    try:
        with open(roster_path, "rb") as handle:
            raw = handle.read()
    except FileNotFoundError:
        _config_event(config, "roster_import_absent", path=roster_path)
        return {"kind": "roster_import_absent", "detail": {"path": roster_path}}
    except OSError as error:
        detail = {"path": roster_path, "sha256": None, "error": str(error)}
        _report_skipped(str(error))
        _config_event(config, "roster_import_skipped", **detail)
        return {"kind": "roster_import_skipped", "detail": detail}
    sha256 = hashlib.sha256(raw).hexdigest()
    try:
        data = tomllib.loads(raw.decode("utf-8"))
        parsed = roster._configuration_from_data(roster_path, data)
        entities = _records_from_parsed(parsed, layer="roster", defaults=defaults)
    except (tomllib.TOMLDecodeError, UnicodeDecodeError, roster.RosterError, AnjirError) as error:
        detail = {"path": roster_path, "sha256": sha256, "error": str(error)}
        _report_skipped(str(error))
        _config_event(config, "roster_import_skipped", **detail)
        return {"kind": "roster_import_skipped", "detail": detail}
    defaults_by_key = {(record["kind"], record["id"]) for record in defaults["entities"]}
    counts = {"seat": 0, "actor": 0, "setting": 0}
    seat_ids = []
    ordinals = {kind: 0 for kind in config_codec.KINDS}
    now = time.time()
    for record in entities:
        base = record["base"]
        if base is None and _default_key(record) in defaults_by_key:
            base = f"{record['id']}@{defaults['version']}"
        _insert_entity(config, record, base, ordinals[record["kind"]], now)
        ordinals[record["kind"]] += 1
        counts[record["kind"]] += 1
        if record["kind"] == "seat":
            seat_ids.append(record["id"])
    # §3.4: the imported seat IDs travel in the event metadata so Task 5's migration S can use them; no
    # entity body ever enters an event.
    detail = {"path": roster_path, "sha256": sha256, "counts": counts, "seats": seat_ids}
    _config_event(config, "roster_imported", **detail)
    _provenance(config, "import", {}, entities)  # ROSTER R4: the import baseline, same transaction
    return {"kind": "roster_imported", "detail": detail}


def _initialize(config, roster_path, defaults):
    """One config BEGIN IMMEDIATE: schema, import, events, version 1, commit. No early commit."""
    config.execute("BEGIN IMMEDIATE")
    try:
        if config.execute("PRAGMA user_version").fetchone()[0] != 0:
            config.execute("COMMIT")
            return None
        _apply_schema(config)
        outcome = _import(config, roster_path, defaults)
        _config_event(config, "schema_migrated", **{"from": 0, "to": 1})
        _set_version(config)
        _commit(config)
        return outcome
    except BaseException:
        if config.in_transaction:
            config.execute("ROLLBACK")
        raise


def _bootstrap_audited(state, bootstrap):
    """True when no `bootstrap_read` event is owed: no bootstrap file, or this (path, SHA-256) is recorded."""
    if bootstrap is None:
        return True
    for row in state.execute("SELECT detail FROM events WHERE kind='bootstrap_read'"):
        try:
            detail = json.loads(row[0])
        except (TypeError, ValueError):
            continue
        if detail.get("path") == bootstrap["path"] and detail.get("sha256") == bootstrap["sha256"]:
            return True
    return False


def _audit_bootstrap(state, bootstrap):
    """Record one `bootstrap_read` event per (path, byte SHA-256) in the served state DB; never content."""
    if _bootstrap_audited(state, bootstrap):
        return
    from anjirlib.core import db
    db.event(state, "bootstrap_read", path=bootstrap["path"], sha256=bootstrap["sha256"])


def _probe_writable_nowait(conn):
    """§3.4 writable probe without waiting for the write lock; fails like the locked path when not writable.

    SQLITE_BUSY means another writer holds the lock, which a writable file can show but a read-only one
    reports as READONLY first, so it establishes writable capability. The connection's busy timeout is
    restored afterwards, also on error.
    """
    previous = conn.execute("PRAGMA busy_timeout").fetchone()[0]
    conn.execute("PRAGMA busy_timeout=0")
    try:
        try:
            conn.execute("BEGIN IMMEDIATE")
            conn.execute("CREATE TABLE IF NOT EXISTS _anjir_writable_probe(x)")
            conn.execute("ROLLBACK")
        except sqlite3.OperationalError as error:
            if conn.in_transaction:
                conn.execute("ROLLBACK")
            if (getattr(error, "sqlite_errorcode", 0) & 0xFF) != sqlite3.SQLITE_BUSY:
                _fail(f"state.db: not writable: {error}")
        except sqlite3.Error as error:
            if conn.in_transaction:
                conn.execute("ROLLBACK")
            _fail(f"state.db: not writable: {error}")
    finally:
        conn.execute(f"PRAGMA busy_timeout={int(previous)}")


def ensure(conn, *, readonly=False):
    """Writable-startup readiness/initialization of the served sibling store.

    ``readonly=True`` only checks readiness and returns the latest import outcome; a missing/unmigrated
    store raises the §3.2 fix line and nothing is created. ``readonly=False`` first proves writable
    capability on the state connection, then initializes once under state→config locks and audits the
    bootstrap. On the no-lock fast path (nothing to create, migrate or audit) the proof is a non-waiting
    probe (busy timeout 0): a busy write lock still counts as writable, any other error is "not writable".
    Returns the latest roster import outcome, or ``None`` for an in-memory connection.
    """
    path = paths.config_file(conn)
    if path is None:
        return None
    if readonly:
        return read(conn)["import_outcome"]
    if conn.in_transaction:
        _fail("config initialization must run outside a state transaction")
    bootstrap = paths.read_bootstrap(env=os.environ)  # validates the whole file even when a location env wins
    try:
        # Nothing to create, migrate or audit: an initialized sibling at version 1 and an audit already
        # recorded, on a state already in WAL mode (no conversion write pending). The writable probe exists
        # to stop a read-only state from authorizing a config file (§3.4); here it runs without waiting
        # (busy timeout 0, a busy write lock still proves a writable file), so a PF-complete ledger
        # connects while another writer holds the write lock (PF F1). Any other state takes the waiting
        # probe and the locked path below.
        if (os.path.exists(path) and conn.execute("PRAGMA journal_mode").fetchone()[0] == "wal"
                and _config_version(path) == 1 and _bootstrap_audited(conn, bootstrap)):
            _probe_writable_nowait(conn)
            outcome = read(conn)["import_outcome"]
            config = sqlite3.connect(path, timeout=10, isolation_level=None)
            # the same sidecar cleanup as the locked path: a read-only reader leaves `-wal`/`-shm` behind
            try:
                config.execute("PRAGMA journal_mode=WAL")
                _checkpoint(config)
            except sqlite3.Error:
                pass  # checkpoint contention is harmless
            finally:
                config.close()
            return outcome
    except sqlite3.Error:
        pass  # an unreadable state falls through to the probe, which names it
    try:
        conn.execute("BEGIN IMMEDIATE")
        # `_anjir_writable_probe` is a rolled-back writability probe of state.db, never schema.
        conn.execute("CREATE TABLE IF NOT EXISTS _anjir_writable_probe(x)")
        conn.execute("ROLLBACK")
    except sqlite3.Error as error:
        if conn.in_transaction:
            conn.execute("ROLLBACK")
        _fail(f"state.db: not writable: {error}")
    defaults = config_codec.load_defaults()
    roster_path = os.path.join(os.path.dirname(path), "roster.toml")
    config = None
    try:
        # SO2a Fix 10 (cr-4 finding 1): the connection creation itself is inside the named SQLite-error
        # boundary. A config.db that cannot be opened (a malformed installation: the file replaced by a
        # directory, an unreadable path) is a configuration failure and becomes AnjirError(2) naming
        # config.db, never a raw sqlite3.OperationalError that the generic CLI reports as exit 1. The
        # cleanup below closes the connection only when it was created; no fallback configuration is
        # created here, and state.db handling is unchanged.
        config = sqlite3.connect(path, timeout=10, isolation_level=None)
        config.row_factory = sqlite3.Row
        # SO2a Fix 2 / §3.6: the version-1 validation read is a short config snapshot taken with no state
        # transaction open. The state write lock below covers only the version reread, a rare
        # initialization and the bootstrap audit (which writes state), so a second state open is never
        # serialized behind a defaults parse plus full merged-graph validation.
        version = config.execute("PRAGMA user_version").fetchone()[0]
        if version > 1:
            _fail(f"config.db: unsupported schema version {version}")
        read_outside = version == 1
        outcome = read(conn)["import_outcome"] if read_outside else None
        reread = not read_outside
        conn.execute("BEGIN IMMEDIATE")
        try:
            version = config.execute("PRAGMA user_version").fetchone()[0]
            if version > 1:
                _fail(f"config.db: unsupported schema version {version}")
            if version < 1:
                outcome = _initialize(config, roster_path, defaults)
                reread = outcome is None  # lost the config race inside _initialize
            _audit_bootstrap(conn, bootstrap)
            conn.execute("COMMIT")
        except BaseException:
            if conn.in_transaction:
                conn.execute("ROLLBACK")
            raise
        if reread:
            # another process initialized between the version reread outside and the reread under the
            # state lock (or _initialize lost the config race): initialization still ran exactly once, so
            # the committed outcome is the only correct answer and is read here, again outside the lock
            outcome = read(conn)["import_outcome"]
        try:
            config.execute("PRAGMA journal_mode=WAL")
            _checkpoint(config)
        except sqlite3.Error:
            pass  # checkpoint contention cannot undo a committed write
    except sqlite3.Error as error:
        _fail(f"config.db: {error}")
    finally:
        if config is not None:
            config.close()
    return outcome


def _checkpoint(config):
    """A PASSIVE checkpoint after a committed write; contention must never undo the commit."""
    config.execute("PRAGMA wal_checkpoint(PASSIVE)")


# --------------------------------------------------------------------------- explicit edits (Task 6)
def _config_version(path):
    """The served sibling's user_version, or 0 when it is absent/unreadable."""
    try:
        config = sqlite3.connect(path, timeout=10, isolation_level=None)
    except sqlite3.Error:
        return 0
    try:
        return config.execute("PRAGMA user_version").fetchone()[0]
    except sqlite3.Error:
        return 0
    finally:
        config.close()


def _portable(record):
    return {key: record[key] for key in ("kind", "id", "body", "base", "legacy_seat")}


def _default_key(record):
    """The shipped-default key a stored record overrides: a seat stored under an old spelling overrides the
    renamed default (the stored id and the `id@version` base keep their original spelling)."""
    if record["kind"] == "seat":
        return ("seat", seat_names.canonical(record["id"]))
    return (record["kind"], record["id"])


def _with_bases(records, existing, defaults):
    """Infer the base only when the portable input omits it (§3.2/§3.5).

    An explicit old stored base is preserved: an absent portable base never overwrites it (M8-2). A new
    row whose ID collides with a current default receives the current `id@version`; otherwise null.
    """
    defaults_by_key = {(record["kind"], record["id"]) for record in defaults["entities"]}
    existing_by_key = {(record["kind"], record["id"]): record for record in existing}
    out = []
    for record in records:
        copy = dict(record)
        if copy["base"] is None:
            key = (copy["kind"], copy["id"])
            prior = existing_by_key.get(key)
            if prior is not None and prior["base"] is not None:
                copy["base"] = prior["base"]
            elif _default_key(copy) in defaults_by_key:
                copy["base"] = f"{copy['id']}@{defaults['version']}"
        out.append(copy)
    return out


def _merged_bodies(defaults, user, kind):
    bodies = {}
    for record in defaults["entities"]:
        if record["kind"] == kind:
            bodies[record["id"]] = record["body"]
    for record in user:
        if record["kind"] == kind:
            bodies[record["id"]] = record["body"]
    return bodies


def _blocking_addresses(conn, seat_id):
    """§3.5: every served-state address of a disappearing seat across all projects.

    Active occupancies, open handover offers (already `seat@project`) and open seat handoffs
    (`seat:<address>`); project selections never pin an ID.
    """
    found = set()
    try:
        for row in conn.execute("SELECT seat, project_id FROM occupancies WHERE state='active'"):
            if seat_names.canonical(row[0]) == seat_id and row[1] is not None:
                found.add(f"{row[0]}@{row[1]}")
    except sqlite3.Error:
        pass  # a pre-SO ledger lacks the table
    try:
        for row in conn.execute("SELECT seat FROM handovers WHERE state='open'"):
            if row[0] and seat_names.canonical(row[0].rsplit("@", 1)[0]) == seat_id:
                found.add(row[0])
    except sqlite3.Error:
        pass
    try:
        for row in conn.execute("SELECT key FROM handoffs WHERE state='open' AND key LIKE 'seat:%'"):
            address = row[0][5:]
            if seat_names.canonical(address.rsplit("@", 1)[0]) == seat_id:
                found.add(address)
    except sqlite3.Error:
        pass
    return found


def _removal_guards(conn, defaults, existing, final):
    """§3.5 removal/reference guards on the resulting candidate installation.

    A revealed default is not a disappearance because the merged candidate still supplies the ID.
    """
    gone_actors = sorted(set(_merged_bodies(defaults, existing, "actor")) - set(_merged_bodies(defaults, final, "actor")))
    if gone_actors:
        merged_seats = _merged_bodies(defaults, final, "seat")
        for actor_id in gone_actors:
            referrers = sorted(seat_id for seat_id, seat in merged_seats.items()
                               if actor_id in seat["actors"])
            if referrers:
                _fail(f"cannot remove actor {actor_id}: referenced by seat(s) {', '.join(referrers)}")
    # ROSTER: a seat disappears only when no spelling of it remains (removing the `pm` row of a project that
    # still ships `project-manager` removes no seat).
    gone_seats = sorted({seat_names.canonical(seat_id) for seat_id in _merged_bodies(defaults, existing, "seat")}
                        - {seat_names.canonical(seat_id) for seat_id in _merged_bodies(defaults, final, "seat")})
    addresses = set()
    for seat_id in gone_seats:
        addresses |= _blocking_addresses(conn, seat_id)
    if addresses:
        _fail("cannot remove seat(s) " + ", ".join(gone_seats) + ": in use at "
              + ", ".join(sorted(addresses)))


def _collision_guard(config, existing, final, records, defaults, origin):
    """ROSTER R4: refuse an edit/import candidate that leaves differing explicit overrides for one shipped seat.

    Only the edit/import validation path calls this; reads never do. A group is checked only when this write
    changed one of its rows, so an unrelated edit is never blocked by an older stored collision, and a
    terminal repair candidate that resolves the collision passes. A changed canonical-spelled row supersedes
    the older explicit rows stored under an old spelling of the same seat (they stay stored, separately
    identifiable, and no longer contribute). Returns the superseded row ids; raises before any write.
    """
    existing_bodies = {(r["kind"], r["id"]): r["body"] for r in existing}
    changed = [r for r in records if r["kind"] == "seat"
               and (("seat", r["id"]) not in existing_bodies
                    or config_codec.canonical_json(existing_bodies[("seat", r["id"])])
                    != config_codec.canonical_json(r["body"]))]
    if not changed:
        return set()
    status = edit_status(existing, _events(config))
    for record in changed:
        status[record["id"]] = "imported" if origin == "import" else "edited"
    shipped = {r["id"]: r["body"] for r in defaults["entities"] if r["kind"] == "seat"}
    actors = _merged_bodies(defaults, final, "actor")
    superseded = set()
    for canon in sorted({seat_names.canonical(r["id"]) for r in changed}):
        if canon not in shipped:
            continue
        members = [(r, status.get(r["id"], "unknown")) for r in final
                   if r["kind"] == "seat" and seat_names.canonical(r["id"]) == canon]
        if origin == "edit" and any(r["id"] == canon for r in changed):
            superseded |= {r["id"] for r, state in members
                           if r["id"] != canon and state in config_codec.EXPLICIT}
        members = [(r, "superseded" if r["id"] in superseded else state) for r, state in members]
        outcome = config_codec.resolve_seat_group(canon, members, shipped[canon], actors)
        if outcome["conflict"] is not None:
            ids = " and ".join(item["id"] for item in outcome["conflict"]["sources"])
            _fail(f"seat {canon}: differing explicit overrides stored as {ids}; nothing was written. "
                  f"Repair: run `anjir config export DIR`, keep one body for seat {canon} in DIR, "
                  f"then run `anjir config import DIR --replace`")
    return superseded


def _retained_keys(existing, events, defaults):
    """`{(kind, id)}` of the stored rows a replace must leave alone: seat rows of a shipped seat that do not
    contribute to the projection (untouched legacy imports and superseded originals) and the legacy actors
    those rows own."""
    shipped = {r["id"] for r in defaults["entities"] if r["kind"] == "seat"}
    status = edit_status(existing, events)
    seats = {key for key, state in status.items()
             if state in ("imported", "superseded") and seat_names.canonical(key) in shipped}
    keep = {("seat", key) for key in seats}
    keep |= {("actor", r["id"]) for r in existing
             if r["kind"] == "actor" and r.get("legacy_seat") in seats}
    return keep


def _merge_edit(existing, records, mode, removals, keep=frozenset()):
    """The resulting user layer for an edit, in per-kind display order (ordinals assigned at write).

    Upsert keeps existing rows in their prior order and appends new rows in import order; replace takes the
    supplied manifest order. `existing` is already sorted by (kind, ordinal) by `_read_entities`.
    """
    if mode == "replace":
        # ROSTER R4: retained originals (untouched imports, superseded rows) are not part of a normal export,
        # so a replace never deletes them: they follow the supplied rows of their kind, rows untouched.
        supplied_keys = {(record["kind"], record["id"]) for record in records}
        kept = [dict(record) for record in existing
                if (record["kind"], record["id"]) in keep and (record["kind"], record["id"]) not in supplied_keys]
        return sorted([dict(record) for record in records] + kept,
                      key=lambda record: config_codec.KINDS.index(record["kind"]))
    by_key = {(record["kind"], record["id"]): dict(record) for record in existing}
    for key in removals:
        by_key.pop(key, None)
    ordered = [dict(record) for record in existing if (record["kind"], record["id"]) not in set(removals)]
    seen = {(record["kind"], record["id"]) for record in ordered}
    for record in records:
        key = (record["kind"], record["id"])
        if key in by_key:
            for row in ordered:
                if (row["kind"], row["id"]) == key:
                    row.update(body=record["body"], base=record["base"], legacy_seat=record["legacy_seat"])
                    break
        else:
            ordered.append(dict(record))
            seen.add(key)
    return ordered


def _write_edit(config, existing, final, supplied, mode, removals, now, updated_by, keep=frozenset()):
    """Write the merged candidate and return `(affected, removed)` ID strings.

    Ordinals are assigned from each kind's position in `final`, so the merge's ordering is authoritative.
    SO2a Fix 15 (code review round 9 finding 1): only the rows this edit supplies or creates carry the
    edit's body/base/legacy_seat/updated_at/updated_by; every other surviving existing row keeps its own
    provenance (spec §3.4) and only has its ordinal rewritten, which is skipped when it is unchanged.
    """
    existing_keys = {(record["kind"], record["id"]) for record in existing}
    final_keys = {(record["kind"], record["id"]) for record in final}
    supplied_keys = {(record["kind"], record["id"]) for record in supplied}
    removed = []
    if mode == "replace":
        removed = sorted(f"{kind}:{entity_id}" for (kind, entity_id) in existing_keys - final_keys)
        for kind, entity_id in existing_keys - (keep - supplied_keys):
            config.execute("DELETE FROM entities WHERE kind=? AND id=?", (kind, entity_id))
    else:
        for key in removals:
            cursor = config.execute("DELETE FROM entities WHERE kind=? AND id=?", key)
            if cursor.rowcount:
                removed.append(f"{key[0]}:{key[1]}")
    prior_ordinals = {(record["kind"], record["id"]): record["ordinal"] for record in existing}
    counters = {kind: 0 for kind in config_codec.KINDS}
    for record in final:
        ordinal = counters[record["kind"]]
        counters[record["kind"]] += 1
        key = (record["kind"], record["id"])
        if ((mode == "upsert" or key in keep) and key not in supplied_keys and key in existing_keys):
            if prior_ordinals.get(key) != ordinal:
                config.execute("UPDATE entities SET ordinal=? WHERE kind=? AND id=?",
                               (ordinal, key[0], key[1]))
            continue
        config.execute(
            "INSERT INTO entities(kind,id,body,base,legacy_seat,updated_at,updated_by,ordinal)"
            " VALUES(?,?,?,?,?,?,?,?)"
            " ON CONFLICT(kind,id) DO UPDATE SET body=excluded.body, base=excluded.base,"
            " legacy_seat=excluded.legacy_seat, updated_at=excluded.updated_at,"
            " updated_by=excluded.updated_by, ordinal=excluded.ordinal",
            (record["kind"], record["id"], config_codec.canonical_json(record["body"]), record["base"],
             record["legacy_seat"], now, updated_by, ordinal))
    affected = [f"{record['kind']}:{record['id']}" for record in supplied]
    return affected, sorted(removed)


def _counts(affected, removed):
    counts = {kind: sum(1 for entry in affected if entry.startswith(kind + ":"))
              for kind in config_codec.KINDS}
    counts["removed"] = len(removed)
    return counts


def _state_path(conn):
    """The served state file named in an exhaustion diagnostic (its main filename)."""
    try:
        for row in conn.execute("PRAGMA database_list"):
            if row[1] == "main" and row[2]:
                return row[2]
    except sqlite3.Error:
        pass
    return "state.db"


def _edit(conn, build, *, event, detail):
    """The internal transactional engine: state lock -> config lock -> candidate -> guards -> commit.

    `build(config, existing, defaults)` returns `(records, mode, removals)` and runs under both locks so
    an operation never reads a candidate before the lock and then blindly applies it. The config
    transaction commits first, then the state transaction is released with no operational changes; a
    checkpoint after the commit is best effort and never undoes it.
    """
    path = paths.config_file(conn)
    if path is None:
        _fail("configuration edits need a file-backed served state (config.db)")
    if not os.path.exists(path) or _config_version(path) < 1:
        ensure(conn)
    defaults = config_codec.load_defaults()
    now = time.time()
    try:
        conn.execute("BEGIN IMMEDIATE")
    except sqlite3.Error as error:
        # §3.2/§3.5: bounded lock exhaustion is a named exit-2 diagnostic, never a raw sqlite error.
        _fail(f"{_state_path(conn)}: {error}")
    config = None
    try:
        config = sqlite3.connect(path, timeout=WRITER_TIMEOUT, isolation_level=None)
        config.row_factory = sqlite3.Row
        config.execute("BEGIN IMMEDIATE")
        version = config.execute("PRAGMA user_version").fetchone()[0]
        if version != 1:
            _fail(f"config.db: unsupported schema version {version}")
        existing = _read_entities(config)
        records, mode, removals = build(config, existing, defaults)
        keep = _retained_keys(existing, _events(config), defaults) if mode == "replace" else frozenset()
        final = _merge_edit(existing, records, mode, removals, keep)
        _removal_guards(conn, defaults, existing, final)
        config_codec.validate([_portable(record) for record in final], layer="user", defaults=defaults)
        origin = "import" if event == "roster_imported" else "edit"
        superseded = _collision_guard(config, existing, final, records, defaults, origin)
        affected, removed = _write_edit(config, existing, final, records, mode, removals, now, "user", keep)
        counts = _counts(affected, removed)
        merged_detail = dict(detail or {})
        merged_detail.update({"counts": counts, "affected": affected, "removed": removed})
        _config_event(config, event, **merged_detail)
        _provenance(config, origin, {(r["kind"], r["id"]): r["body"] for r in existing}, records, superseded)
        _commit(config)
        result = {"counts": counts, "affected": affected, "removed": removed}
    except sqlite3.Error as error:
        if config is not None and config.in_transaction:
            config.execute("ROLLBACK")
        if conn.in_transaction:
            conn.execute("ROLLBACK")
        _fail(f"config.db: {error}")
    except BaseException:
        if config is not None and config.in_transaction:
            config.execute("ROLLBACK")
        if conn.in_transaction:
            conn.execute("ROLLBACK")
        raise
    finally:
        if config is not None:
            config.close()
    if conn.in_transaction:
        conn.execute("COMMIT")
    try:
        checkpoint = sqlite3.connect(path, timeout=10, isolation_level=None)
        try:
            checkpoint.execute("PRAGMA journal_mode=WAL")
            _checkpoint(checkpoint)
        finally:
            checkpoint.close()
    except sqlite3.Error:
        pass  # checkpoint contention cannot undo a committed edit
    return result


def apply(conn, entities, *, replace=False, event, detail=None):
    """Guarded atomic upsert (`replace=False`) or whole-candidate replacement of the user layer.

    The supplied records are normalized to complete portable bodies first, so a user row is always a full
    replacement (an absent optional field becomes an explicit null), never a field patch over a default.
    Returns `{counts:{seat,actor,setting,removed}, affected:[...], removed:[...]}`; the core helpers own
    the terminal authority and pass the event kind and any extra detail.
    """
    normalized = config_codec._normalize_all([_portable(record) for record in entities], layer="input")

    def build(config, existing, defaults):
        return _with_bases(normalized, existing, defaults), ("replace" if replace else "upsert"), []
    return _edit(conn, build, event=event, detail=detail)


def apply_remove(conn, kind, entity_id, *, event, require_default=False, detail=None, ids=None,
                 default_id=None):
    """Delete user row(s) through the same engine; `require_default` is reset's precondition.

    `ids` (ROSTER) lists the stored ids of one logical override (a renamed seat stored under an old
    spelling); `default_id` is the canonical id its shipped default is found under.
    """
    targets = list(ids) if ids else [entity_id]

    def build(config, existing, defaults):
        keys = [(kind, target) for target in targets]
        for key in keys:
            if not any((record["kind"], record["id"]) == key for record in existing):
                _fail(f"no user {kind} {key[1]} to remove")
        wanted = (kind, default_id or entity_id)
        if require_default and not any((record["kind"], record["id"]) == wanted
                                       for record in defaults["entities"]):
            _fail(f"{kind} {entity_id} is not an override of a current default")
        if kind == "seat":
            # a legacy actor exists only for its owner seat: removing the seat removes the actor it owns
            keys += [("actor", record["id"]) for record in existing
                     if record["kind"] == "actor" and record.get("legacy_seat") in targets]
        return [], "upsert", keys
    return _edit(conn, build, event=event, detail=detail)


def apply_acknowledge(conn, kind, entity_id, *, select, event="config_acknowledge"):
    """ROSTER R8: record that the user saw the current shipped default version of one overridden entity.

    The same engine as every other explicit edit (state lock, config lock, one transaction, an event), but the
    only column that changes is `base` of the addressed override rows: a row keeps its id, body, actors,
    `legacy_seat`, `updated_at` and `updated_by`, so its edited status and the provenance events are untouched
    and the next shipped default version warns again. `select(existing, defaults)` runs under both locks and
    returns `(canonical id, the addressed stored rows, current shipped version)` or raises before any write.
    Returns `{kind, id, version, acknowledged}` where `acknowledged` lists the stored ids whose base moved
    (empty when the request repeats an earlier acknowledgment).
    """
    detail = {"kind": kind, "id": entity_id}
    outcome = {}

    def build(config, existing, defaults):
        canon, rows, version = select(existing, defaults)
        moved = []
        for row in rows:
            if row["base"] is None:
                continue  # an override with no base never warns, so there is nothing to acknowledge
            current = row["base"].partition("@")[0] + "@" + version
            if row["base"] != current:
                config.execute("UPDATE entities SET base=? WHERE kind=? AND id=?", (current, row["kind"], row["id"]))
                moved.append(row["id"])
        detail.update({"canonical": canon, "version": version, "acknowledged": moved})
        outcome.update({"kind": kind, "id": canon, "version": version, "acknowledged": moved})
        return [], "upsert", []
    _edit(conn, build, event=event, detail=detail)
    return outcome


def apply_roster(conn, path, entities, *, force=False, sha256=None):
    """Explicit roster repair through the same engine; without force any successful import refuses."""
    def build(config, existing, defaults):
        if not force:
            found = config.execute("SELECT 1 FROM config_events WHERE kind='roster_imported' LIMIT 1").fetchone()
            if found is not None:
                _fail("roster already imported; use --force")
        return _with_bases(entities, existing, defaults), "upsert", []
    return _edit(conn, build, event="roster_imported",
                 detail={"path": path, "sha256": sha256})
