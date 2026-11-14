"""Roster configuration (C1 §3, foundation F3): pure parsing, validation and team/seat data."""
import os, re, time, tomllib

from anjirlib.core import db, seat_names
from anjirlib.core.errors import AnjirError


# ---------- roster (C1 §3) ----------
ROSTER_REQUIRED = ("position",)
ROSTER_OPTIONAL = ("nickname", "character", "duties", "profile", "expertise", "actors")
ACTOR_ID_RE = re.compile(r"^[a-z][a-z0-9-]{1,31}$")
MODEL_ID_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.:/@+-]{0,99}$")
SEAT_NAME_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]*$")


class RosterError(AnjirError):
    """C1 §3: `roster` and `whoami` exit 2 with this; `status` and `standup` catch it and show one warning line."""
    def __init__(self, msg):
        super().__init__(msg, 2)


def roster_path():
    return os.path.join(os.path.dirname(os.path.abspath(db.db_path())), "roster.toml")


def _read_roster_file(path):
    """The parsed TOML dict, or {} when the file is missing. anjir never writes this file."""
    if not os.path.exists(path):
        return {}
    try:
        with open(path, "rb") as f:
            return tomllib.load(f)
    except tomllib.TOMLDecodeError as e:
        raise RosterError(f"{path}: {e}")


def _team_from_data(path, data):
    """C2: the optional [team] name (str, non-empty after stripping, <=40 chars, no control characters), or
    None when there is no [team] table. SO2a Fix 6: validation runs over the supplied parsed table, so a
    caller that already read the source bytes parses exactly those bytes once."""
    team = data.get("team") if isinstance(data, dict) else None
    if team is None:
        return None
    if not isinstance(team, dict):
        raise RosterError(f"{path}: [team] must be a table")
    for key in team:
        if key != "name":
            raise RosterError(f"{path}: team.{key} is not a valid key")
    name = team.get("name")
    if not isinstance(name, str) or not name.strip():
        raise RosterError(f"{path}: team.name must be a non-empty string")
    name = name.strip()
    if len(name) > 40:
        raise RosterError(f"{path}: team.name must be at most 40 characters")
    if not name.isprintable():
        raise RosterError(f"{path}: team.name must not contain control characters")
    return name


def team_name(path=None):
    """C2: the optional [team] name of the roster file at PATH, or None when the file is missing or has no
    [team] table. SO2a Fix 6: retained as the file-reading compatibility wrapper; the store's import path
    validates the same parsed table it read, never the pathname again."""
    path = path or roster_path()
    return _team_from_data(path, _read_roster_file(path))


def _load_configuration(path, *, include_team=True):
    """Strict raw roster schema, including synthesized legacy actors. Never writes."""
    return _configuration_from_data(path, _read_roster_file(path), include_team=include_team)


def _configuration_from_data(path, data, *, include_team=True):
    """SO2a §3.4 private seam: the same strict parser over already-parsed roster data, so the store can
    read the source bytes once for parse/hash consistency. Public signatures/validation are unchanged."""
    if not isinstance(data, dict):
        raise RosterError(f"{path}: roster must be a table")
    actors = data.get("actors", {})
    seats = data.get("seats", {})
    if not isinstance(actors, dict):
        raise RosterError(f"{path}: actors must be a table")
    if not isinstance(seats, dict):
        raise RosterError(f"{path}: seats must be a table")
    parsed_actors = {}
    for name, actor in actors.items():
        entity = f"{path}: actors.{name}"
        if not ACTOR_ID_RE.fullmatch(name):
            raise RosterError(f"{entity}.id is not a valid actor id")
        if not isinstance(actor, dict):
            raise RosterError(f"{entity} must be a table")
        for key in actor:
            if key not in ("name", "model", "persona"):
                raise RosterError(f"{entity}.{key} is not a valid key")
        label = actor.get("name")
        if not isinstance(label, str) or not label or len(label) > 60 or not label.isprintable():
            raise RosterError(f"{entity}.name must be a non-empty printable string of at most 60 characters")
        model = actor.get("model")
        if not isinstance(model, str) or not MODEL_ID_RE.fullmatch(model) or model.lower() == "auto":
            raise RosterError(f"{entity}.model must be a model id other than auto")
        persona = actor.get("persona", "")
        if not isinstance(persona, str):
            raise RosterError(f"{entity}.persona must be a string")
        parsed_actors[name] = {"name": label, "model": model, "persona": persona}
    out = {}
    for name, seat in seats.items():
        entity = f"{path}: seats.{name}"
        if not SEAT_NAME_RE.fullmatch(name):
            raise RosterError(f"{path}: {name!r} is not a valid seat name")
        if not isinstance(seat, dict):
            raise RosterError(f"{entity} must be a table")
        for key in seat:
            if key not in ROSTER_REQUIRED + ROSTER_OPTIONAL:
                raise RosterError(f"{entity}.{key} is not a valid key")
        required = ("position",) if "actors" in seat else ("position", "nickname")
        for key in required:
            if key not in seat:
                raise RosterError(f"{entity}.{key} is required")
        for key in ("position", "nickname", "character", "duties", "profile"):
            if key in seat:
                value = seat[key]
                if not isinstance(value, str) or (key in ("position", "nickname") and not value):
                    raise RosterError(f"{entity}.{key} must be a {'non-empty ' if key in ('position', 'nickname') else ''}string")
        expertise = seat.get("expertise", [])
        if not isinstance(expertise, list) or any(not isinstance(x, str) for x in expertise):
            raise RosterError(f"{entity}.expertise must be a list of strings")
        if "actors" in seat:
            selection = seat["actors"]
            if not isinstance(selection, list) or any(not isinstance(x, str) for x in selection):
                raise RosterError(f"{entity}.actors must be a list of actor ids")
            if len(set(selection)) != len(selection):
                raise RosterError(f"{entity}.actors contains duplicate ids")
            if any(x not in actors for x in selection):
                raise RosterError(f"{entity}.actors contains an unknown actor reference")
        else:
            if name in actors:
                raise RosterError(f"{entity}.actors legacy id collides with actors.{name}")
            selection = [name]
            parsed_actors[name] = {"name": seat["nickname"], "model": None,
                                   "persona": seat.get("character", "")}
        out[name] = {key: seat.get(key) for key in ("position", "nickname", "character", "duties", "profile")}
        out[name].update(expertise=expertise, actors=selection)
    return {"seats": out, "actors": parsed_actors, "team": _team_from_data(path, data) if include_team else None}


def load_roster(path=None):
    """Seat map with ordered actor ids and expertise; retains the legacy call signature."""
    return _load_configuration(path or roster_path())["seats"]


def _roster_or_warn():
    """C1 §3: for status/standup, which never fail on a broken roster."""
    try:
        # Legacy views validate/display team separately until Task 12. Keep their
        # team-only warning and valid seat data, while effective validates everything.
        return _load_configuration(roster_path(), include_team=False)['seats'], None
    except RosterError as e:
        return {}, f"(roster.toml invalid: {e}; showing plain names)"


def _served_db_filename(conn):
    """The resolved filename of the `main` database on the served connection, from PRAGMA database_list.
    Empty for :memory:/temp databases. The roster is the sibling of this filename, never ANJIR_DB or cwd."""
    for row in conn.execute("PRAGMA database_list"):
        if row[1] == "main":
            return row[2]
    return ""


def _occupancy_actor(conn, occupancy_id, actors):
    """§3.12: the recorded actor `{id,name}` of OCCUPANCY_ID, or None (no actor / unknown id)."""
    if not occupancy_id:
        return None
    row = conn.execute("SELECT actor FROM occupancies WHERE id=?", (occupancy_id,)).fetchone()
    actor_id = None if row is None else row["actor"]
    if actor_id is None:
        return None
    entry = actors.get(actor_id)
    return {"id": actor_id, "name": entry["name"] if entry else actor_id}


def _seat_occupant(conn, project_id, seat_id):
    """§3.12 occupant: the seat address's active occupancy as recorded wire data, never a live probe.
    `{harness, last_model, actor {id,name} or null, occupancy id or null}` or None when vacant."""
    from anjirlib.core import config, sessions
    if project_id is None:
        return None
    view = None
    # ROSTER compatibility seam: an occupancy may still be stored under an old spelling of the seat
    for spelling in seat_names.spellings(seat_id):
        view = sessions.find_session(conn, f"{spelling}@{project_id}")
        if view is not None:
            break
    if view is None:
        return None
    effective = config.effective(conn, project_id)
    return {"harness": view["harness"], "last_model": view["last_model"],
            "actor": _occupancy_actor(conn, view.get("occupancy"), effective["actors"]),
            "occupancy": view.get("occupancy")}


def roster_data(conn, project_id=None):
    """Recorded-state roster (§3.12): {team, seats} for PROJECT_ID's effective seats (None = the installation
    seats). A seat carries name/nickname/position/character/duties/profile, its effective `actors` and
    `expertise`, the party occupant (`harness`, `last_model`, actor `{id,name}` or null, occupancy id or null)
    and `runs`. `nickname` is always a string by the §3.2 display rule. Occupancy comes from the active
    occupancy of `<seat>@<project>`, never a live probe; a caller without project sees vacant/zero. The
    effective configuration never fails: a seat that is not effective is simply absent."""
    from anjirlib.core import config, seat_runs
    effective = config.effective_detail(conn, project_id)
    counts = seat_runs.open_run_counts(conn, project_id, time.time()) if project_id is not None else {}
    seats = []
    for name, seat in effective['seats'].items():
        occupant = _seat_occupant(conn, project_id, name)
        actor_id = occupant["actor"]["id"] if occupant and occupant["actor"] else None
        seats.append({"name": name, "nickname": config.display_nickname(seat, effective['actors'], name, actor_id),
                      "position": seat["position"], "character": seat["character"], "duties": seat["duties"],
                      "profile": seat["profile"], "actors": list(seat["actors"]),
                      "expertise": list(seat["expertise"]),
                      "division": seat.get("division"), "reports_to": seat.get("reports_to"),
                      "allowed_models": list(seat.get("allowed_models") or []),
                      "occupant": occupant,
                      # ROSTER compatibility seam: runs are addressed by the spelling they were started under
                      "runs": sum(counts.get(f"{spelling}@{project_id}", 0)
                                  for spelling in seat_names.spellings(name))})
    data = {"team": effective['team'], "seats": seats}
    if effective['diagnostics']:  # ROSTER R4: a conflict diagnostic travels with the roster read
        data["diagnostics"] = effective['diagnostics']
    return data


def whoami_data(conn, identity):
    """Recorded-state whoami (§3.12): {principal, name, harness, last_model, seat}. `name` stays the session
    handle; `seat` is null without an active occupancy, else the seat object without occupant/runs plus
    address/project/actor/occupancy. Resolves the recorded sessions row by (harness, native_id); no live probe
    and no ANJIR_DB/cwd fallback. A non-session identity and an unnamed recorded session read no roster."""
    from anjirlib.core import sessions
    principal = identity.get("principal")
    if principal != "session":
        return {"principal": principal, "name": None, "harness": None, "last_model": None, "seat": None}
    harness = identity.get("harness")
    view = sessions.session_by_native(conn, harness, identity.get("native_id")) if harness else None
    if view is None:
        return {"principal": principal, "name": None, "harness": harness, "last_model": None, "seat": None}
    return {"principal": principal, "name": view["handle"], "harness": harness, "last_model": view["last_model"],
            "seat": _whoami_seat(conn, view)}


def _whoami_seat(conn, view):
    """The effective seat object (no occupant/runs) for a party view, with address/project/actor/occupancy, or
    None when the session holds no active occupancy or the seat is not effective."""
    from anjirlib.core import config
    project_id = view.get("project_id")
    effective = config.effective(conn, project_id)
    if not view.get("occupancy") or not view.get("seat"):
        return None
    seat = effective['seats'].get(seat_names.canonical(view["seat"]))  # ROSTER compatibility seam
    if seat is None:
        return None
    actor = _occupancy_actor(conn, view["occupancy"], effective['actors'])
    actor_id = actor["id"] if actor else None
    canon = seat_names.canonical(view["seat"])  # ROSTER: whoami output is canonical whatever the stored spelling
    return {"name": canon,
            "nickname": config.display_nickname(seat, effective['actors'], canon, actor_id),
            "position": seat["position"], "character": seat["character"], "duties": seat["duties"],
            "profile": seat["profile"], "actors": list(seat["actors"]), "expertise": list(seat["expertise"]),
            "division": seat.get("division"), "reports_to": seat.get("reports_to"),
            "allowed_models": list(seat.get("allowed_models") or []),
            "address": seat_names.canonical_address(view["name"]), "project": project_id,
            "actor": actor, "occupancy": view["occupancy"]}
