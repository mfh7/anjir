"""SO2a §3.2/§3.5 — strict portable entity codec and immutable shipped defaults.

Pure stdlib: this module owns entity/candidate validation, the portable directory text codec and the
legacy roster conversion. It never persists, prints or reads a served connection. Records are the internal
interchange `{kind,id,body,base,legacy_seat}`; per-kind relative list order is authoritative.
"""
import copy
import json
import os
import re
import tomllib

from anjirlib.core import roster, seat_names
from anjirlib.core.errors import AnjirError

KINDS = ("seat", "actor", "setting")
_SEAT_FIELDS = ("position", "nickname", "character", "duties", "profile", "expertise", "actors")
# ROSTER R6: optional metadata. A stored or portable body may omit them (absent means inherit the shipped
# metadata for a renamed shipped seat); presence is preserved, so a missing field is never fabricated and an
# explicit null is never confused with a missing one. They are not in the persisted-key set above.
_SEAT_OPTIONAL = ("division", "reports_to", "allowed_models")
_SEAT_ALL = _SEAT_FIELDS + _SEAT_OPTIONAL
_ACTOR_FIELDS = ("name", "model", "persona")
# SO2a Fix 13 (code review round 7 finding 2): SemVer 2.0.0 items 9-10. Core `MAJOR.MINOR.PATCH` as before;
# prerelease and build are each one or more non-empty dot-separated identifiers of `[0-9A-Za-z-]`, and a
# prerelease identifier made only of digits carries no leading zero (`0` is allowed). Build identifiers may
# carry leading zeroes. The old `[0-9A-Za-z.-]+` suffix accepted empty identifiers and `01`.
# SO2a Fix 14 (code review round 8 finding 2): every digit fragment is ASCII `[0-9]`, not `\d`, which in a
# Python `str` pattern also matches non-ASCII decimal digits; SemVer 2.0.0 items 2 and 9-10 admit ASCII only.
_SEMVER_IDENT = r"[0-9A-Za-z-]+"
_SEMVER_NUMERIC_IDENT = r"(?:0|[1-9][0-9]*)"
_SEMVER_PRERELEASE_IDENT = rf"(?:{_SEMVER_NUMERIC_IDENT}|[0-9]*[A-Za-z-][0-9A-Za-z-]*)"
_SEMVER_RE = re.compile(
    r"^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)"
    rf"(?:-{_SEMVER_PRERELEASE_IDENT}(?:\.{_SEMVER_PRERELEASE_IDENT})*)?"
    rf"(?:\+{_SEMVER_IDENT}(?:\.{_SEMVER_IDENT})*)?$")
_PORTABLE_FILES = ("manifest.toml", "seats.toml", "settings.toml")


def _fail(message):
    raise AnjirError(message, 2)


def canonical_json(value):
    """The one canonical JSON encoding (§3.2): sorted keys, compact separators, non-ASCII preserved."""
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


# --------------------------------------------------------------------------- reading helpers
def _read_bytes(path):
    try:
        with open(path, "rb") as handle:
            return handle.read()
    except OSError as error:
        _fail(f"{path}: unreadable: {error}")


def _write_bytes(path, data):
    with open(path, "wb") as handle:
        handle.write(data)


def _remove_file(path):
    os.remove(path)


def _read_toml(path, label):
    raw = _read_bytes(path)
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError as error:
        _fail(f"{label}: not valid UTF-8: {error}")
    try:
        return tomllib.loads(text)
    except tomllib.TOMLDecodeError as error:
        _fail(f"{label}: malformed TOML: {error}")


def _toml_string(value):
    """A TOML basic string for `value` (SO2a Fix 8, finding 4).

    Every character TOML forbids in a basic string is escaped with its TOML escape (``\\b \\t \\n \\f \\r
    \\" \\\\``) and every other control character -- U+0000..U+001F and U+007F -- as ``\\uXXXX``; every
    other character stays literal. JSON quoting was wrong here because it leaves U+007F (and other
    TOML-forbidden control characters) unescaped, so a valid stored value exported successfully and then
    failed to import. The value itself is never changed or restricted.
    """
    out = ['"']
    for char in value:
        if char == '"':
            out.append('\\"')
        elif char == "\\":
            out.append("\\\\")
        elif char == "\b":
            out.append("\\b")
        elif char == "\t":
            out.append("\\t")
        elif char == "\n":
            out.append("\\n")
        elif char == "\f":
            out.append("\\f")
        elif char == "\r":
            out.append("\\r")
        elif ord(char) < 0x20 or ord(char) == 0x7f:
            out.append("\\u%04X" % ord(char))
        else:
            out.append(char)
    out.append('"')
    return "".join(out)


def _toml_array(values):
    return "[" + ", ".join(_toml_string(value) for value in values) + "]"


def _toml_key(name):
    if re.fullmatch(r"[A-Za-z0-9_-]+", name):
        return name
    return _toml_string(name)


# --------------------------------------------------------------------------- validation
def _check_base(record_id, base):
    if base is None:
        return None
    if not isinstance(base, str):
        _fail(f"base for {record_id!r} must be a string")
    prefix, separator, version = base.partition("@")
    if not separator or prefix != record_id:
        _fail(f"base {base!r} must start with {record_id!r}@")
    if not _SEMVER_RE.fullmatch(version):
        _fail(f"base {base!r} does not carry a valid SemVer version")
    return base


def _normalize_seat(record, layer):
    record_id = record["id"]
    body = record["body"]
    if not isinstance(body, dict):
        _fail(f"{layer}: seat {record_id}: body must be a table")
    if set(body) - set(_SEAT_ALL):
        _fail(f"{layer}: seat {record_id}: unknown field {sorted(set(body) - set(_SEAT_ALL))[0]!r}")
    if not roster.SEAT_NAME_RE.fullmatch(record_id):
        _fail(f"{layer}: {record_id!r} is not a valid seat id")
    position = body.get("position")
    if not isinstance(position, str) or not position:
        _fail(f"{layer}: seat {record_id}: position must be a non-empty string")
    for key in ("nickname", "character", "duties", "profile"):
        value = body.get(key)
        if value is not None and not isinstance(value, str):
            _fail(f"{layer}: seat {record_id}: {key} must be a string or null")
    nickname = body.get("nickname")
    if nickname is not None and not nickname:
        _fail(f"{layer}: seat {record_id}: nickname must be a non-empty string or null")
    expertise = body.get("expertise", [])
    if not isinstance(expertise, list) or any(not isinstance(value, str) for value in expertise):
        _fail(f"{layer}: seat {record_id}: expertise must be a list of strings")
    actors = body.get("actors", [])
    if not isinstance(actors, list) or any(not isinstance(value, str) for value in actors):
        _fail(f"{layer}: seat {record_id}: actors must be a list of ids")
    if len(set(actors)) != len(actors):
        _fail(f"{layer}: seat {record_id}: actors contains duplicate ids")
    normalized = {"position": position, "nickname": nickname, "character": body.get("character"),
                  "duties": body.get("duties"), "profile": body.get("profile"),
                  "expertise": list(expertise), "actors": list(actors)}
    if "division" in body:
        division = body["division"]
        if division is not None and (not isinstance(division, str) or not division
                                     or len(division) > 60 or not division.isprintable()):
            _fail(f"{layer}: seat {record_id}: division must be a non-empty printable string or null")
        normalized["division"] = division
    if "reports_to" in body:
        reports_to = body["reports_to"]
        if reports_to is not None and (not isinstance(reports_to, str)
                                       or not roster.SEAT_NAME_RE.fullmatch(reports_to)):
            _fail(f"{layer}: seat {record_id}: reports_to must be a seat id or null")
        normalized["reports_to"] = reports_to
    if "allowed_models" in body:
        allowed = body["allowed_models"]
        if not isinstance(allowed, list):
            _fail(f"{layer}: seat {record_id}: allowed_models must be a list of model ids")
        for value in allowed:
            if (not isinstance(value, str) or not roster.MODEL_ID_RE.fullmatch(value)
                    or value.lower() == "auto"):
                _fail(f"{layer}: seat {record_id}: allowed_models must hold concrete model ids "
                      f"(not {value!r})")
        if len(set(allowed)) != len(allowed):
            _fail(f"{layer}: seat {record_id}: allowed_models contains duplicate ids")
        normalized["allowed_models"] = list(allowed)
    return normalized


def _normalize_actor(record, layer):
    record_id = record["id"]
    body = record["body"]
    legacy_seat = record.get("legacy_seat")
    if not isinstance(body, dict):
        _fail(f"{layer}: actor {record_id}: body must be a table")
    if set(body) - set(_ACTOR_FIELDS):
        _fail(f"{layer}: actor {record_id}: unknown field {sorted(set(body) - set(_ACTOR_FIELDS))[0]!r}")
    name = body.get("name")
    if not isinstance(name, str) or not name:
        _fail(f"{layer}: actor {record_id}: name must be a non-empty string")
    persona = body.get("persona", "")
    if not isinstance(persona, str):
        _fail(f"{layer}: actor {record_id}: persona must be a string")
    model = body.get("model")
    if legacy_seat is None:
        # §3.2: the explicit-actor name rule (printable, at most 60) applies only to explicit actors.
        if len(name) > 60 or not name.isprintable():
            _fail(f"{layer}: actor {record_id}: name must be a non-empty printable string of at most 60 characters")
        if not roster.ACTOR_ID_RE.fullmatch(record_id):
            _fail(f"{layer}: {record_id!r} is not a valid actor id")
        if not isinstance(model, str) or not roster.MODEL_ID_RE.fullmatch(model) or model.lower() == "auto":
            _fail(f"{layer}: actor {record_id}: model must be a model id other than auto")
    else:
        if not isinstance(legacy_seat, str) or legacy_seat != record_id:
            _fail(f"{layer}: actor {record_id}: legacy_seat must equal the actor id")
        if not roster.SEAT_NAME_RE.fullmatch(record_id):
            _fail(f"{layer}: {record_id!r} is not a valid legacy actor id")
        if model is not None:
            _fail(f"{layer}: actor {record_id}: a legacy actor cannot carry a model")
    return {"name": name, "model": model, "persona": persona}


def _normalize_setting(record, layer):
    record_id = record["id"]
    body = record["body"]
    if record_id != "team.name":
        _fail(f"{layer}: setting {record_id}: only team.name is supported")
    if not isinstance(body, dict) or set(body) != {"value"}:
        _fail(f"{layer}: setting {record_id}: body must be exactly {{'value': ...}}")
    value = body["value"]
    if not isinstance(value, str) or not value or value != value.strip() or len(value) > 40 \
            or not value.isprintable():
        _fail(f"{layer}: setting {record_id}: value must be a trimmed printable non-empty string of at most 40 characters")
    return {"value": value}


def _normalize_record(record, layer):
    if not isinstance(record, dict) or set(record) != {"kind", "id", "body", "base", "legacy_seat"}:
        _fail(f"{layer}: each record must be {{kind,id,body,base,legacy_seat}}")
    kind = record["kind"]
    record_id = record["id"]
    if kind not in KINDS:
        _fail(f"{layer}: unknown kind {kind!r}")
    if not isinstance(record_id, str) or not record_id:
        _fail(f"{layer}: {kind} id must be a non-empty string")
    if kind == "seat":
        body = _normalize_seat(record, layer)
    elif kind == "actor":
        body = _normalize_actor(record, layer)
    else:
        body = _normalize_setting(record, layer)
    return {"kind": kind, "id": record_id, "body": body,
            "base": _check_base(record_id, record.get("base")),
            "legacy_seat": record.get("legacy_seat")}


def _normalize_all(entities, layer):
    if not isinstance(entities, list):
        _fail(f"{layer}: entities must be a list")
    normalized = []
    seen = set()
    for record in entities:
        entry = _normalize_record(record, layer)
        key = (entry["kind"], entry["id"])
        if key in seen:
            _fail(f"{layer}: duplicate {entry['kind']} {entry['id']}")
        seen.add(key)
        normalized.append(entry)
    return normalized


def _records_of(defaults):
    if defaults is None:
        return []
    if isinstance(defaults, dict) and "entities" in defaults:
        return defaults["entities"]
    return defaults


def _check_references(records, layer):
    seats = {record["id"]: record for record in records if record["kind"] == "seat"}
    actors = {record["id"]: record for record in records if record["kind"] == "actor"}
    legacy_owners = {}
    for actor_id, actor in actors.items():
        owner_id = actor["legacy_seat"]
        if owner_id is None:
            continue
        owner = seats.get(owner_id)
        if owner is None:
            _fail(f"{layer}: legacy actor {actor_id} has no owner seat {owner_id}")
        if owner["body"]["actors"] != [actor_id]:
            _fail(f"{layer}: legacy actor {actor_id} must be the only actor of seat {owner_id}")
        if owner["body"]["nickname"] != actor["body"]["name"]:
            _fail(f"{layer}: legacy actor {actor_id} name must equal seat {owner_id} nickname")
        if (owner["body"]["character"] or "") != actor["body"]["persona"]:
            _fail(f"{layer}: legacy actor {actor_id} persona must equal seat {owner_id} character")
        legacy_owners[actor_id] = owner_id
    for seat_id, seat in seats.items():
        for reference in seat["body"]["actors"]:
            if reference not in actors:
                _fail(f"{layer}: seat {seat_id} references unknown actor {reference}")
            owner_id = legacy_owners.get(reference)
            # ROSTER R4: the owner constraint resolves through the seat alias, so an override stored or
            # written under the canonical id may keep referencing the legacy actor of its old spelling.
            if owner_id is not None and seat_names.canonical(owner_id) != seat_names.canonical(seat_id):
                _fail(f"{layer}: seat {seat_id} cannot reference legacy actor {reference}")
        reports_to = seat["body"].get("reports_to")
        if reports_to is not None and reports_to not in seats:
            _fail(f"{layer}: seat {seat_id} reports_to unknown installation seat {reports_to}")


# --------------------------------------------------------------------------- ROSTER seat projection (pure)
# A stored override's status decides whether it contributes to the runtime projection of a renamed shipped seat.
# `edited`: a body the user changed; `unknown`: the original baseline is unprovable; `explicit`: imported and
# unchanged, but authored with explicit actors (not the synthesized legacy shape), so it is the user's own
# configuration and still an override. Only an unchanged legacy-shaped import (no `actors` key in the source
# roster) is `imported` and contributes nothing to a renamed shipped seat.
EXPLICIT = ("edited", "unknown", "explicit")


def derived_allowed_models(body, actors):
    """A custom seat's initial explicit allow-list: the concrete models of its actors, in order, once each.
    A null-model (legacy) actor grants no wildcard permission."""
    out = []
    for actor_id in body.get("actors") or []:
        model = (actors.get(actor_id) or {}).get("model")
        if model is not None and model not in out:
            out.append(model)
    return out


def complete_seat(body, shipped, actors):
    """The seat body with the three R6 metadata fields present (inherit-on-missing; explicit values win).

    A renamed shipped override inherits the shipped metadata/policy; a custom seat gets no division and no
    reporting seat and an allow-list derived from its concrete actors. Never mutates its inputs.
    """
    out = dict(body)
    out["expertise"] = list(out.get("expertise") or [])
    out["actors"] = list(out.get("actors") or [])
    for key in _SEAT_OPTIONAL:
        if key in out:
            continue
        if shipped is not None:
            out[key] = copy.deepcopy(shipped.get(key, [] if key == "allowed_models" else None))
        elif key == "allowed_models":
            out[key] = derived_allowed_models(out, actors)
        else:
            out[key] = None
    if isinstance(out.get("allowed_models"), list):
        out["allowed_models"] = list(out["allowed_models"])
    return out


def resolve_seat_group(canon, members, shipped, actors):
    """The logical runtime seat for one canonical id.

    `members` is `[(record, status)]` for every stored user row whose canonical id is `canon` (status:
    imported | edited | unknown | superseded). `shipped` is the shipped body or None for a custom seat. Returns
    `{layer, body, base, sources, conflict, retained}`:

    * a custom seat is its single stored body (completed), layer user;
    * a shipped seat with no explicit candidate (untouched imports, superseded originals) is the complete
      shipped seat, layer default;
    * explicit candidates (edited or unknown) that are identical after completion coalesce into one override;
    * differing explicit candidates never pick a winner: the complete shipped seat is the fallback and
      `conflict` names every source id and status. This is a read-time safe default, not a refusal.
    """
    shipped_full = None if shipped is None else complete_seat(shipped, shipped, actors)
    if shipped is None:
        record = members[0][0]
        return {"layer": "user", "body": complete_seat(record["body"], None, actors),
                "base": record["base"], "sources": [record["id"]], "conflict": None,
                "retained": [r["id"] for r, _status in members[1:]]}
    explicit = [(r, status) for r, status in members if status in EXPLICIT]
    retained = [r["id"] for r, status in members if status not in EXPLICIT]
    if not explicit:
        return {"layer": "default", "body": shipped_full, "base": None, "sources": [],
                "conflict": None, "retained": retained}
    completed = [(r, status, complete_seat(r["body"], shipped, actors)) for r, status in explicit]
    distinct = {canonical_json(body) for _r, _s, body in completed}
    if len(distinct) > 1:
        return {"layer": "default", "body": shipped_full, "base": None,
                "sources": [r["id"] for r, _s, _b in completed],
                "conflict": {"seat": canon,
                             "sources": [{"id": r["id"], "status": status} for r, status, _b in completed]},
                "retained": retained}
    first = next((item for item in completed if item[0]["id"] == canon), completed[0])
    return {"layer": "user", "body": first[2], "base": first[0]["base"],
            "sources": [r["id"] for r, _s, _b in completed], "conflict": None, "retained": retained}


def conflict_text(conflict):
    ids = ", ".join(f"{item['id']} ({item['status']})" for item in conflict["sources"])
    return (f"seat {conflict['seat']}: differing explicit overrides {ids}; no user override was applied "
            f"and the shipped seat is in effect")


def validate(entities, *, layer, defaults=None):
    """Normalized portable records, or ``AnjirError(2)``. Merged references are checked when defaults are supplied."""
    normalized = _normalize_all(entities, layer)
    merged = _normalize_all(_records_of(defaults), layer) + normalized if defaults is not None else normalized
    _check_references(merged, layer)
    return normalized


# --------------------------------------------------------------------------- portable codec
def _load_manifest(path, *, require_version, layer):
    data = _read_toml(path, "manifest.toml")
    allowed = {"schema", "version", "seats", "actors", "settings"}
    if set(data) - allowed:
        _fail(f"{layer}: manifest.toml: unknown field {sorted(set(data) - allowed)[0]!r}")
    missing = {"schema", "seats", "actors", "settings"} - set(data)
    if missing:
        _fail(f"{layer}: manifest.toml: missing field {sorted(missing)[0]!r}")
    schema = data.get("schema")
    if isinstance(schema, bool) or not isinstance(schema, int) or schema != 1:
        _fail(f"{layer}: manifest.toml: schema must be the integer 1")
    version = None
    if require_version:
        version = data.get("version")
        if not isinstance(version, str) or not _SEMVER_RE.fullmatch(version):
            _fail(f"{layer}: manifest.toml: version must be a valid SemVer string")
    elif "version" in data:
        _fail(f"{layer}: manifest.toml: a user export must not carry a version")
    for key in ("seats", "actors", "settings"):
        value = data.get(key)
        if not isinstance(value, list) or any(not isinstance(item, str) for item in value):
            _fail(f"{layer}: manifest.toml: {key} must be a list of ids")
        if len(set(value)) != len(value):
            _fail(f"{layer}: manifest.toml: {key} contains a duplicate id")
    return {"version": version, "seats": list(data["seats"]), "actors": list(data["actors"]),
            "settings": list(data["settings"])}


def _load_seats(path, layer):
    data = _read_toml(path, "seats.toml")
    if set(data) - {"schema", "seats"}:
        _fail(f"{layer}: seats.toml: unknown field {sorted(set(data) - {'schema', 'seats'})[0]!r}")
    schema = data.get("schema")
    if isinstance(schema, bool) or not isinstance(schema, int) or schema != 1:
        _fail(f"{layer}: seats.toml: schema must be the integer 1")
    tables = data.get("seats", {})
    if not isinstance(tables, dict):
        _fail(f"{layer}: seats.toml: seats must be a table")
    records = []
    for seat_id, table in tables.items():
        if not isinstance(table, dict):
            _fail(f"{layer}: seats.{seat_id} must be a table")
        if set(table) - set(_SEAT_ALL) - {"base"}:
            _fail(f"{layer}: seats.{seat_id}: unknown field {sorted(set(table) - set(_SEAT_ALL) - {'base'})[0]!r}")
        body = {key: table.get(key) for key in _SEAT_FIELDS}
        body["expertise"] = table.get("expertise", [])
        body["actors"] = table.get("actors", [])
        for key in _SEAT_OPTIONAL:
            if key in table:
                # TOML has no null: an empty string is the explicit null of division/reports_to
                body[key] = (None if table[key] == "" and key != "allowed_models" else table[key])
        records.append({"kind": "seat", "id": seat_id, "body": body,
                        "base": table.get("base"), "legacy_seat": None})
    return records


def _load_settings(path, layer):
    data = _read_toml(path, "settings.toml")
    if set(data) - {"schema", "team", "team_base"}:
        _fail(f"{layer}: settings.toml: unknown field {sorted(set(data) - {'schema', 'team', 'team_base'})[0]!r}")
    schema = data.get("schema")
    if isinstance(schema, bool) or not isinstance(schema, int) or schema != 1:
        _fail(f"{layer}: settings.toml: schema must be the integer 1")
    team = data.get("team")
    if team is None:
        return []
    if not isinstance(team, dict) or set(team) != {"name"}:
        _fail(f"{layer}: settings.toml: team must be a table with exactly name")
    return [{"kind": "setting", "id": "team.name", "body": {"value": team["name"]},
             "base": data.get("team_base"), "legacy_seat": None}]


def _load_actor_file(path, expected_id, layer):
    raw = _read_bytes(path)
    if not raw.startswith(b"+++\n"):
        _fail(f"{layer}: {expected_id}: actor file must open with a +++ front matter line")
    body = raw[4:]
    close = body.find(b"\n+++\n")
    if close < 0:
        _fail(f"{layer}: {expected_id}: actor front matter is not closed")
    front_bytes = body[:close]
    persona_bytes = body[close + 5:]
    try:
        front = tomllib.loads(front_bytes.decode("utf-8"))
    except (tomllib.TOMLDecodeError, UnicodeDecodeError) as error:
        _fail(f"{layer}: {expected_id}: malformed front matter: {error}")
    allowed = {"id", "name", "model", "base", "legacy_seat"}
    if set(front) - allowed:
        _fail(f"{layer}: {expected_id}: unknown front matter field {sorted(set(front) - allowed)[0]!r}")
    actor_id = front.get("id")
    if actor_id != expected_id:
        _fail(f"{layer}: {expected_id}: front matter id must equal the filename")
    name = front.get("name")
    if not isinstance(name, str):
        _fail(f"{layer}: {expected_id}: front matter name is required")
    try:
        persona = persona_bytes.decode("utf-8")
    except UnicodeDecodeError as error:
        _fail(f"{layer}: {expected_id}: persona is not valid UTF-8: {error}")
    if "model" in front:
        if "legacy_seat" in front:
            _fail(f"{layer}: {expected_id}: an explicit actor cannot carry legacy_seat")
        model = front["model"]
        legacy_seat = None
    else:
        legacy_seat = front.get("legacy_seat")
        if legacy_seat is None:
            _fail(f"{layer}: {expected_id}: an actor must declare model or legacy_seat")
        model = None
    return {"kind": "actor", "id": expected_id,
            "body": {"name": name, "model": model, "persona": persona},
            "base": front.get("base"), "legacy_seat": legacy_seat}


def _require_plain_file(path, layer, name):
    """SO2a Fix 6 (finding 5): a required root member must be a regular file and not a symlink."""
    if os.path.islink(path) or not os.path.isfile(path):
        _fail(f"{layer}: {name}: must be a regular file, not a symlink")


def _precheck_root(path, layer):
    """Refuse a symlinked/non-regular required root member *before* any of them is read."""
    for required in _PORTABLE_FILES:
        _require_plain_file(os.path.join(path, required), layer, required)


def _load_directory(path, manifest, *, allow_absent_actors_dir, layer, base=()):
    entries = set(os.listdir(path))
    unknown = entries - set(_PORTABLE_FILES) - {"actors"}
    if unknown:
        _fail(f"{layer}: unknown file {sorted(unknown)[0]!r}")
    for required in _PORTABLE_FILES:
        if required not in entries:
            _fail(f"{layer}: missing required file {required}")
        _require_plain_file(os.path.join(path, required), layer, required)
    actors_dir = os.path.join(path, "actors")
    if "actors" not in entries:
        if not allow_absent_actors_dir:
            _fail(f"{layer}: missing required directory actors")
        if manifest["actors"]:
            _fail(f"{layer}: manifest lists actors but the actors directory is absent")
        actor_records = []
    else:
        if os.path.islink(actors_dir) or not os.path.isdir(actors_dir):
            _fail(f"{layer}: actors must be a plain directory")
        actor_records = []
        names = os.listdir(actors_dir)
        for name in names:
            full = os.path.join(actors_dir, name)
            if os.path.islink(full) or not os.path.isfile(full):
                _fail(f"{layer}: actors/{name}: not a regular file")
            if not name.endswith(".md"):
                _fail(f"{layer}: actors/{name}: only .md actor files are allowed")
            actor_records.append(_load_actor_file(full, name[:-3], layer))
    seat_records = _load_seats(os.path.join(path, "seats.toml"), layer)
    setting_records = _load_settings(os.path.join(path, "settings.toml"), layer)
    records = seat_records + actor_records + setting_records
    by_kind = {"seat": [r["id"] for r in seat_records], "actor": [r["id"] for r in actor_records],
               "setting": [r["id"] for r in setting_records]}
    for kind, key in (("seat", "seats"), ("actor", "actors"), ("setting", "settings")):
        if sorted(by_kind[kind]) != sorted(manifest[key]):
            _fail(f"{layer}: manifest {key} does not match the directory's {kind} set")
    normalized = _normalize_all(records, layer)
    _check_references(list(base) + normalized, layer)
    ordered = []
    for kind, key in (("seat", "seats"), ("actor", "actors"), ("setting", "settings")):
        index = {record["id"]: record for record in normalized if record["kind"] == kind}
        ordered += [index[entity_id] for entity_id in manifest[key]]
    return ordered


def _refuse_load_path(path):
    if os.path.islink(path) or not os.path.isdir(path):
        _fail(f"{path}: not a plain directory")


def load_dir(path):
    """Read and validate a portable export/import directory into ordered portable records."""
    _refuse_load_path(path)
    _precheck_root(path, "portable")  # finding 5: before the manifest is read
    manifest = _load_manifest(os.path.join(path, "manifest.toml"), require_version=False, layer="portable")
    # ROSTER: a portable seat may reference a shipped actor, so references resolve against the shipped defaults
    return _load_directory(path, manifest, allow_absent_actors_dir=False, layer="portable",
                           base=load_defaults()["entities"])


_DEFAULTS_CACHE = None


def _load_defaults_uncached():
    base = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "defaults")
    _precheck_root(base, "defaults")  # finding 5: the shipped tree has the same plain-file contract
    manifest = _load_manifest(os.path.join(base, "manifest.toml"), require_version=True, layer="defaults")
    entities = _load_directory(base, manifest, allow_absent_actors_dir=True, layer="defaults")
    return {"version": manifest["version"], "entities": entities}


def load_defaults():
    """The shipped defaults ``{version, entities}``, located relative to this module, never cwd.

    SO2a Fix 2: the shipped tree is release-owned and immutable at runtime, so the parsed value is cached
    per process and a fresh deep copy is returned each call, so no caller can mutate the cached value.
    Bootstrap reading (``paths.read_bootstrap``) is deliberately not cached across edits.
    """
    global _DEFAULTS_CACHE
    if _DEFAULTS_CACHE is None:
        _DEFAULTS_CACHE = _load_defaults_uncached()
    return copy.deepcopy(_DEFAULTS_CACHE)


def load_roster(path):
    """Convert the first-cut roster file at ``path`` into ordered portable records; a missing source errors."""
    if not isinstance(path, str) or not path or not os.path.isfile(path):
        _fail(f"{path}: roster file not found")
    try:
        parsed = roster._load_configuration(path)
    except roster.RosterError as error:
        raise AnjirError(str(error), 2) from error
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
                        "body": {"name": actor["name"], "model": actor["model"], "persona": actor["persona"]},
                        "base": None, "legacy_seat": actor_id if legacy else None})
    if parsed["team"] is not None:
        records.append({"kind": "setting", "id": "team.name", "body": {"value": parsed["team"]},
                        "base": None, "legacy_seat": None})
    return validate(records, layer="roster")


# --------------------------------------------------------------------------- writers
def _manifest_text(records, version):
    lines = ["schema = 1\n"]
    if version is not None:
        lines.append(f"version = {_toml_string(version)}\n")
    for key, kind in (("seats", "seat"), ("actors", "actor"), ("settings", "setting")):
        lines.append(f"{key} = {_toml_array([r['id'] for r in records if r['kind'] == kind])}\n")
    return "".join(lines).encode("utf-8")


def _seats_text(records):
    lines = ["schema = 1\n"]
    for record in records:
        if record["kind"] != "seat":
            continue
        body = record["body"]
        lines.append(f"\n[seats.{_toml_key(record['id'])}]\n")
        lines.append(f"position = {_toml_string(body['position'])}\n")
        for key in ("nickname", "character", "duties", "profile"):
            if body[key] is not None:
                lines.append(f"{key} = {_toml_string(body[key])}\n")
        lines.append(f"expertise = {_toml_array(body['expertise'])}\n")
        lines.append(f"actors = {_toml_array(body['actors'])}\n")
        for key in ("division", "reports_to"):
            if key in body:
                lines.append(f"{key} = {_toml_string(body[key] if body[key] is not None else '')}\n")
        if "allowed_models" in body and isinstance(body["allowed_models"], list):
            lines.append(f"allowed_models = {_toml_array(body['allowed_models'])}\n")
        if record["base"] is not None:
            lines.append(f"base = {_toml_string(record['base'])}\n")
    return "".join(lines).encode("utf-8")


def _settings_text(records):
    lines = ["schema = 1\n"]
    for record in records:
        if record["kind"] != "setting":
            continue
        if record["base"] is not None:
            lines.append(f"team_base = {_toml_string(record['base'])}\n")
        lines.append("\n[team]\n")
        lines.append(f"name = {_toml_string(record['body']['value'])}\n")
    return "".join(lines).encode("utf-8")


def _actor_text(record):
    front = {"id": record["id"], "name": record["body"]["name"]}
    if record["legacy_seat"] is None:
        front["model"] = record["body"]["model"]
    else:
        front["legacy_seat"] = record["legacy_seat"]
    if record["base"] is not None:
        front["base"] = record["base"]
    lines = ["+++\n"]
    for key, value in front.items():
        lines.append(f"{key} = {_toml_string(value)}\n")
    lines.append("+++\n")
    lines.append(record["body"]["persona"])
    return "".join(lines).encode("utf-8")


def _emit_file(directory, name, data, created):
    """SO2a Fix 6 (finding 7): a newly created file is owned for cleanup *before* its contents are written.
    Only a path this invocation created is recorded, so a preexisting unrelated file is never removed."""
    path = os.path.join(directory, name)
    created.append(path)
    _write_bytes(path, data)
    return path


def _refuse_destination(path):
    if os.path.islink(path):
        _fail(f"{path}: export destination must not be a symlink")
    if os.path.exists(path):
        if not os.path.isdir(path):
            _fail(f"{path}: export destination must be a directory")
        if os.listdir(path):
            _fail(f"{path}: export destination must be empty")


def _cleanup(created):
    """Remove only the paths this invocation created; return the ones that remain on disk.

    SO2a Fix 6 (finding 7): a path that was never created (the failure happened before its contents
    reached the file) is not a leftover; a file that exists but cannot be removed is reported. A directory
    is removed only when this invocation created it and it is empty, so a retry to the same destination
    sees an empty destination and a preexisting directory is never removed.
    """
    retained = []
    for path in reversed(created):
        try:
            if os.path.isdir(path) and not os.path.islink(path):
                os.rmdir(path)
            else:
                _remove_file(path)
        except FileNotFoundError:
            continue
        except OSError:
            retained.append(path)
    return retained


def _refuse_folded_actor_collisions(normalized):
    """SO2a Fix 16 (code review round 9 finding 2): two actor ids equal under `str.casefold()` are one file
    on a case-insensitive file system (this repo's APFS), so the export would silently lose a persona.

    The export directory is a transfer artefact and must be valid on every supported file system, so the
    refusal does not depend on the host's case sensitivity.
    """
    by_folded = {}
    for record in normalized:
        if record["kind"] != "actor":
            continue
        by_folded.setdefault(record["id"].casefold(), set()).add(record["id"])
    for ids in by_folded.values():
        if len(ids) > 1:
            _fail("configuration export refused: actor ids collide when case is ignored: "
                  + ", ".join(sorted(ids)))


def write_dir(path, entities):
    """Export ``entities`` to the portable directory at ``path``; nothing unrelated is overwritten."""
    normalized = _normalize_all(entities, "export")
    _refuse_folded_actor_collisions(normalized)
    _refuse_destination(path)
    created = []
    try:
        if not os.path.isdir(path):
            os.makedirs(path)
            created.append(path)
        _emit_file(path, "manifest.toml", _manifest_text(normalized, None), created)
        _emit_file(path, "seats.toml", _seats_text(normalized), created)
        actors_dir = os.path.join(path, "actors")
        if not os.path.isdir(actors_dir):
            os.makedirs(actors_dir)
            created.append(actors_dir)
        for record in normalized:
            if record["kind"] == "actor":
                _emit_file(actors_dir, record["id"] + ".md", _actor_text(record), created)
        _emit_file(path, "settings.toml", _settings_text(normalized), created)
    except BaseException as error:
        retained = _cleanup(created)
        if retained:
            _fail(f"configuration export failed: {error}; retained " + ", ".join(retained))
        _fail(f"configuration export failed: {error}")
