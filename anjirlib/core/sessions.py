"""Session ledger rules (foundation F6): project identity, session lookup/binding, definite liveness,
registration, and caller identity.

Extracted verbatim from anjir.py; anjir.py remains the compatibility facade that re-exports every
name here. This module imports the adapter module and DB collaborators through ``anjirlib.core.adapters``
and ``anjirlib.core.db`` at call time (``adapters_module.ADAPTERS``, ``adapters_module.Claude``,
``adapters_module._socket_accepts``, ``db.tx``, ``db.event``), so patching them on those modules is
observed. It never imports the facade, protocol, API/HTTP, outbox, handover, handoffs or views.
"""
import json, os, re, sqlite3, subprocess, sys, time, tomllib

from anjirlib.core.errors import AnjirError
import anjirlib.core.adapters as adapters_module
import anjirlib.core.db as db

# F8 owns NOTICE_SENDER in the facade; sessions keeps only an equal private reserved value and never
# imports the facade. test_sessions.py asserts the two stay equal.
_RESERVED_SENDER = "anjir"

# SO §3.4 project identity. The strict parser lives here (not roster/config) because the frozen F6 import
# rule lets sessions import only stdlib plus adapters/db/errors, so the project id grammar is duplicated.
PROJECT_ID_RE = re.compile(r"^[a-z][a-z0-9-]{1,31}$")
_PROJECT_KEYS = ("schema", "id", "name", "seats", "actors")
_ORIGIN_URL_RE = re.compile(r"^(?P<scheme>[A-Za-z][A-Za-z0-9+.-]*)://(?P<rest>.*)$")
_ORIGIN_SCP_RE = re.compile(r"^(?P<userinfo>[^/@]*)@(?P<host>[^/:@]+):(?P<path>.+)$")
_ORIGIN_DRIVE_RE = re.compile(r"^[A-Za-z]:[\\/]")


def _git(repo, *args):
    """Stdout of a git command, or None when git fails or is unavailable."""
    try:
        out = subprocess.run(["git", "-C", repo, *args], capture_output=True, text=True, timeout=10)
    except (OSError, subprocess.TimeoutExpired):
        return None
    return out.stdout.strip() if out.returncode == 0 else None


def _read_project_file(path):
    """Parse a `.anjir/project.toml`; a bad key, type or value raises AnjirError exit 2 naming file and key."""
    try:
        with open(path, "rb") as file:
            data = tomllib.load(file)
    except tomllib.TOMLDecodeError as error:
        raise AnjirError(f"{path}: {error}", 2)
    except OSError as error:
        raise AnjirError(f"{path}: {error}", 2)
    if not isinstance(data, dict):
        raise AnjirError(f"{path}: project file must be a table", 2)
    for key in data:
        if key not in _PROJECT_KEYS:
            raise AnjirError(f"{path}: {key} is not a valid key", 2)
    if type(data.get("schema")) is not int or data["schema"] != 1:
        raise AnjirError(f"{path}: schema must be the integer 1", 2)
    if not isinstance(data.get("id"), str) or not PROJECT_ID_RE.fullmatch(data["id"]):
        raise AnjirError(f"{path}: id must match {PROJECT_ID_RE.pattern}", 2)
    if "name" in data and (not isinstance(data["name"], str) or len(data["name"]) > 60):
        raise AnjirError(f"{path}: name must be a string of at most 60 characters", 2)
    for key in ("seats", "actors"):
        if key in data and (not isinstance(data[key], list)
                            or any(not isinstance(value, str) for value in data[key])):
            raise AnjirError(f"{path}: {key} must be a list of ids", 2)
    return data


def _nearest_existing(path):
    path = os.path.realpath(path)
    while not os.path.isdir(path):
        parent = os.path.dirname(path)
        if parent == path:
            return path
        path = parent
    return path


def _within(path, root):
    return path == root or path.startswith(root + os.sep)


def _nearest_project_file(start, stop):
    """The nearest `.anjir/project.toml` from start up to stop inclusive, or None."""
    current, stop = os.path.realpath(start), os.path.realpath(stop)
    while True:
        candidate = os.path.join(current, ".anjir", "project.toml")
        if os.path.isfile(candidate):
            return candidate
        if current == stop or os.path.dirname(current) == current:
            return None
        nxt = os.path.dirname(current)
        if not _within(nxt, stop):
            return None
        current = nxt


def _in_index(repo, path):
    return _git(repo, "ls-files", "--error-unmatch", path) is not None


def _git_origin(repo):
    return _git(repo, "remote", "get-url", "origin")


def _trim_origin(text):
    if text.endswith("/"):
        text = text[:-1]
    if text.endswith(".git"):
        text = text[:-4]
    return text or None


def normalize_origin(raw):
    """§3.4: credential-free normalized remote origin, or None for local/malformed origins."""
    if not isinstance(raw, str):
        return None
    raw = raw.strip()
    if not raw or raw.lower().startswith("file:"):
        return None
    if raw.startswith(("/", "./", "../", "~")) or _ORIGIN_DRIVE_RE.match(raw):
        return None
    match = _ORIGIN_URL_RE.match(raw)
    if match:
        rest = match.group("rest")
        slash = rest.find("/")
        authority, path = (rest, "") if slash < 0 else (rest[:slash], rest[slash:])
        if "@" in authority:
            authority = authority.rsplit("@", 1)[1]
        authority = authority.lower()
        if not authority:
            return None
        return _trim_origin(authority + path)
    match = _ORIGIN_SCP_RE.match(raw)
    if match:
        host, path = match.group("host").lower(), match.group("path")
        if not host or not path:
            return None
        return _trim_origin(host + "/" + path)
    return None


def _resolve(cwd):
    """§3.4: (project_id, counted project file path or None, normalized origin or None)."""
    cwd = os.path.realpath(cwd)
    top = _git(cwd, "rev-parse", "--show-toplevel")
    if top:
        top = os.path.realpath(top)
        path = _nearest_project_file(cwd, top)
        if path is not None:
            if not _in_index(top, path):
                raise AnjirError(
                    f"{path} is not in the git index; git add and commit it so every clone and worktree "
                    "shares one project id (when .anjir/ is ignored, un-ignore it with !.anjir/project.toml)", 2)
            data = _read_project_file(path)
            return data["id"], path, normalize_origin(_git_origin(top))
        gitdir = _git(cwd, "rev-parse", "--path-format=absolute", "--git-dir")
        common = _git(cwd, "rev-parse", "--path-format=absolute", "--git-common-dir")
        if (gitdir and common and os.path.realpath(gitdir) != os.path.realpath(common)
                and os.path.basename(os.path.realpath(common)) == ".git"):
            main = os.path.dirname(os.path.realpath(common))
            rel = os.path.relpath(cwd, top)
            candidate = main if rel == "." else os.path.join(main, rel)
            path = _nearest_project_file(_nearest_existing(candidate), main)
            if path is not None and _in_index(main, path):
                data = _read_project_file(path)
                return data["id"], path, normalize_origin(_git_origin(main))
        roots = _git(cwd, "rev-list", "--max-parents=0", "HEAD")
        roots = sorted(roots.split()) if roots else []
        return (roots[0], None, None) if roots else (None, None, None)
    path = os.path.join(cwd, ".anjir", "project.toml")
    if os.path.isfile(path):
        data = _read_project_file(path)
        return data["id"], path, None
    return None, None, None


def project_id(cwd):
    """§3.4 project id of cwd: tracked project file, main-worktree fallback, root-commit sha, or None."""
    return _resolve(cwd)[0]


def _origin_pair_recorded(conn, project_id, new_origin):
    for (detail,) in conn.execute("SELECT detail FROM events WHERE kind='project_origin_differs'"):
        try:
            recorded = json.loads(detail)
        except ValueError:
            continue
        if recorded.get("project_id") == project_id and recorded.get("new_origin") == new_origin:
            return True
    return False


def _pointer_write(conn, pid, file, origin, now):
    """Upsert the pointer inside the caller's transaction; return an origin warning tuple or None."""
    row = conn.execute("SELECT file, origin FROM projects WHERE project_id=?", (pid,)).fetchone()
    if row is None:
        conn.execute("INSERT INTO projects(project_id, file, seen_at, origin) VALUES(?,?,?,?)",
                     (pid, file, now, origin))
        return None
    stored = row["origin"]
    new_origin = stored if stored is not None else origin
    conn.execute("UPDATE projects SET file=?, seen_at=?, origin=? WHERE project_id=?", (file, now, new_origin, pid))
    if file is not None and origin is not None and stored is not None and stored != origin \
            and not _origin_pair_recorded(conn, pid, origin):
        db.event(conn, "project_origin_differs", project_id=pid, stored_origin=stored, new_origin=origin)
        return pid, stored, origin
    return None


def resolve_project(conn, cwd):
    """§3.2/§3.4: the project id plus a best-effort pointer update on a writable connection."""
    pid = project_id(cwd)
    if pid is None:
        return None
    resolved, file, origin = _resolve(cwd)
    if resolved != pid:
        file, origin = None, None
    now, warning = time.time(), None
    try:
        if conn.in_transaction:
            warning = _pointer_write(conn, pid, file, origin, now)
        else:
            with db.tx(conn):
                warning = _pointer_write(conn, pid, file, origin, now)
    except sqlite3.OperationalError:
        return pid  # a read-only or pre-SO connection never writes the pointer
    if warning is not None:
        print(f"anjir: project {warning[0]} origin differs: {warning[1]} -> {warning[2]}", file=sys.stderr)
    return pid


def _active_occupancy(conn, harness, native_id):
    """The session's active occupancy row, or None (also on a pre-SO ledger without the table)."""
    try:
        return conn.execute("SELECT * FROM occupancies WHERE harness=? AND native_id=? AND state='active'"
                            " ORDER BY started_at DESC LIMIT 1", (harness, native_id)).fetchone()
    except sqlite3.OperationalError:
        return None


def _occupancy_for_address(conn, seat, project):
    clause, params = db.occupancy_module().seat_in_clause("seat", seat)  # ROSTER: old and canonical spelling are one address
    try:
        return conn.execute(f"SELECT * FROM occupancies WHERE {clause} AND project_id=? AND state='active'"
                            " ORDER BY started_at DESC LIMIT 1", (*params, project)).fetchone()
    except sqlite3.OperationalError:
        return None


def _view(conn, row, occ=None):
    """§3.5 party view: the sessions columns plus handle (=sessions.name), name (=party key), occupancy, seat."""
    view = {key: row[key] for key in row.keys()}
    view["handle"] = view["name"]
    if occ is None:
        occ = _active_occupancy(conn, row["harness"], row["native_id"])
    if occ is None:
        view["occupancy"], view["seat"] = None, None
    else:
        view["occupancy"], view["seat"] = occ["id"], occ["seat"]
        view["name"] = f"{occ['seat']}@{occ['project_id']}"
    return view


def _bare_seat_holder(conn, seat, project_id=None):
    """Legacy bare keys resolve only with a known row/conversation project, never across projects."""
    if project_id is None:
        return None, None
    clause, params = db.occupancy_module().seat_in_clause("seat", seat)
    try:
        occ = conn.execute(f"SELECT * FROM occupancies WHERE {clause} AND project_id=? AND state='active'"
                           " ORDER BY started_at DESC, rowid DESC LIMIT 1", (*params, project_id)).fetchone()
    except sqlite3.OperationalError:  # a pre-SO ledger has no table
        return None, None
    if occ is None:
        return None, None
    row = conn.execute("SELECT * FROM sessions WHERE harness=? AND native_id=?",
                       (occ["harness"], occ["native_id"])).fetchone()
    return (row, occ) if row is not None else (None, None)


def _row_for_key(conn, key, project_id=None):
    """(row, occupancy) for a party key: a seat address resolves its active session occupancy."""
    if key and "@" in key:
        seat, project = key.rsplit("@", 1)
        occ = _occupancy_for_address(conn, seat, project)
        if occ is None:
            return None, None
        row = conn.execute("SELECT * FROM sessions WHERE harness=? AND native_id=?",
                           (occ["harness"], occ["native_id"])).fetchone()
        return row, occ
    row = conn.execute("SELECT * FROM sessions WHERE name=?", (key,)).fetchone()
    if row is not None or not key:
        return row, None
    return _bare_seat_holder(conn, key, project_id)


def get_session(conn, key, project_id=None):
    """§3.5: a party key. A handle keeps its lookup contract; a seat address resolves its active
    occupancy and exits 2 when there is none (a send to a vacant seat must fail)."""
    row, occ = _row_for_key(conn, key, project_id)
    if row is None:
        if key and "@" in key:
            seat, project = key.rsplit("@", 1)
            raise AnjirError(f"seat {seat} in project {project} is vacant", 2)
        raise AnjirError(f"unknown session {key}; register it first", 2)
    return _view(conn, row, occ)


def find_session(conn, key, project_id=None):
    """§3.5: the non-raising party lookup: the party view, or None."""
    row, occ = _row_for_key(conn, key, project_id)
    return None if row is None else _view(conn, row, occ)


def party_view(conn, key):
    """§3.5: the centralized party view for KEY (an alias of find_session)."""
    return find_session(conn, key)


def session_by_native(conn, harness, native_id):
    row = conn.execute("SELECT * FROM sessions WHERE harness=? AND native_id=?",
                       (harness, native_id)).fetchone()
    return None if row is None else _view(conn, row)


def upsert_session(conn, name, harness, native_id, socket_path, cwd, model, model_source, adapters=None,
                   take=None, release=False):
    """SO §3.6: `take=(seat, actor, started_by)` runs the explicit seat bind and its occupancy change
    in this one transaction; `release=True` (a non-seat NAME of a start command) releases the
    runtime's active occupancies in the same transaction, after the bind so a /clear-style
    continuation of the same bind is released too."""
    adapters = adapters or adapters_module.ADAPTERS
    if name == _RESERVED_SENDER:  # B2a plan correction 4: only notices may carry this sender
        raise AnjirError(f"the name {_RESERVED_SENDER} is reserved for notices", 2)
    old = conn.execute("SELECT * FROM sessions WHERE name=?", (name,)).fetchone()
    same_process = bool(old and socket_path and old["socket"] == socket_path)  # Claude /clear: new sid, same socket
    if old and (old["harness"], old["native_id"]) != (harness, native_id) and not same_process:
        try:
            alive = adapters[old["harness"]].is_alive(old)
        except Exception:  # a broken liveness check fails closed: keep the name bound
            alive = True
        if alive:
            raise AnjirError(f"name {name} is bound to a live session ({old['harness']} {old['native_id']})", 2)
    with db.tx(conn):
        _bind_session(conn, name, harness, native_id, socket_path, cwd, model, model_source)
        if release:  # SO §3.6: a non-seat NAME becomes a handle and releases the occupancy
            db.occupancy_module().release_runtime(conn, harness, native_id)
        if take is not None:  # SO §3.6: the explicit bind and its occupancy change share one transaction
            occupancy = db.occupancy_module()  # call-time seam (F6: sessions imports only adapters/db/errors)
            seat, explicit, started_by = take
            row = conn.execute("SELECT * FROM sessions WHERE name=?", (name,)).fetchone()
            occupancy.occupy(conn, row, seat, explicit, started_by)


def _free_handle(conn, base):
    """SO §3.6: a new handle keeps BASE when free, else gains the -2/-3 collision suffix."""
    handle, suffix = base, 2
    while conn.execute("SELECT 1 FROM sessions WHERE name=?", (handle,)).fetchone():
        handle, suffix = f"{base}-{suffix}", suffix + 1
    return handle


def handle_for(conn, harness, native_id, socket_path=None):
    """SO §3.6: the session handle a seat NAME keeps: the already bound handle, else the socket-bound
    one (/clear), else `<harness>-<id8>` with the collision suffix."""
    existing = session_by_native(conn, harness, native_id)
    if existing is not None:
        return existing["handle"]
    if socket_path:
        by_sock = conn.execute("SELECT name FROM sessions WHERE harness=? AND socket=?",
                               (harness, socket_path)).fetchone()
        if by_sock is not None:
            return by_sock["name"]
    if harness == "claude":
        base = f"claude-{native_id[:8]}"
    elif harness == "pi":
        base = f"pi-{native_id[:8]}"
    else:
        base = f"codex-{native_id[-12:]}"
    return _free_handle(conn, base)


def _bind_session(conn, name, harness, native_id, socket_path, cwd, model, model_source):
    """C3 §4.2: the body of upsert_session, run inside the caller's transaction (tx() does not nest). upsert_session
    keeps its liveness refusal and wraps this in its own tx(); handover accept calls it inside its single tx().
    SO §3.6: every bind ends by calling `occupancy.on_bind` inside the same transaction."""
    # B2b review #7: carry history only for the same native session id. A socket path is keyed by PID and can
    # be reused by an unrelated session; a Claude /clear (new id, same socket) leaves the old name's blocks
    # orphaned instead, which gates the project until the new session runs anjir adopt.
    prev = conn.execute("SELECT name FROM sessions WHERE name!=? AND harness=? AND native_id=?",
                        (name, harness, native_id)).fetchone()
    if prev:  # same session, new name: its messages, blocks and notices follow it
        for col in ("sender", "recipient", "verdict_adopted_by"):  # OR IGNORE: review #6, (msg_id, new) may exist
            conn.execute(f"UPDATE OR IGNORE messages SET {col}=? WHERE {col}=?", (name, prev["name"]))
        conn.execute("UPDATE notices SET recipient=? WHERE recipient=?", (name, prev["name"]))
        db.event(conn, "session_renamed", old=prev["name"], new=name, harness=harness, native_id=native_id)
    clause = "name=? OR (harness=? AND native_id=?)" + (" OR (harness='claude' AND socket=?)" if socket_path else "")
    args = (name, harness, native_id) + ((socket_path,) if socket_path else ())
    replaced = conn.execute(f"SELECT * FROM sessions WHERE {clause}", args).fetchall()
    conn.execute(f"DELETE FROM sessions WHERE {clause}", args)
    conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id, last_model,"
                 " model_source, last_seen) VALUES(?,?,?,?,?,?,?,?,?)",
                 (name, harness, native_id, socket_path, cwd, resolve_project(conn, cwd) if cwd else None,
                  model, model_source, time.time()))
    db.event(conn, "session_bound", name=name, harness=harness, native_id=native_id)
    # SO §3.6 (spec §2: call-time `occupancy.on_bind`): every bind corrects its occupancy inside this
    # transaction; db resolves the occupancy module at call time (frozen F6 import rule for sessions).
    occupancy = db.occupancy_module()
    occupancy.on_bind(conn, replaced, conn.execute("SELECT * FROM sessions WHERE name=?", (name,)).fetchone())


def _session_dead(conn, name, adapters, cache, env=None, project_id=None):
    """B2b §4 rule 4: True only when NAME is definitely dead (or its row is gone), None for "?", else False.

    §3.5: a seat address with no active occupancy, or whose occupancy's session row is gone, is definitely
    dead, so `adopt` may take over a vacant seat's blocks; otherwise the session's liveness contract applies."""
    env = os.environ if env is None else env
    row, occ = _row_for_key(conn, name, project_id)
    if row is None:
        return True
    name = row["name"]  # the scoped holder handle drives the existing liveness contract
    if name not in cache:
        s = conn.execute("SELECT * FROM sessions WHERE name=?", (name,)).fetchone()
        if s is None:
            cache[name] = True  # plan decision 2: gone without a rename (renames move messages, see upsert_session)
        elif env.get("CODEX_SANDBOX"):
            cache[name] = None  # Fable plan N-1: lsof and connect are not trustworthy from inside a Codex sandbox
        elif s["harness"] == "claude" and not s["socket"]:
            cache[name] = None  # Fable plan N-2: registered without a socket, liveness cannot be told
        else:
            try:
                adapter = adapters[s["harness"]]
                alive = adapter.is_alive(s)
                if alive and adapter is adapters_module.Claude:  # plan decision 1: a crash leaves the socket behind
                    alive = adapters_module._socket_accepts(s["socket"])
                cache[name] = None if alive is None else (alive is False)
            except Exception:
                cache[name] = None
    return cache[name]


def validate_new_handle(conn, name):
    """Validate creation only; legacy stored handles are not revalidated (§3.5)."""
    if conn.execute("SELECT 1 FROM sessions WHERE name=?", (name,)).fetchone() is None:
        db.occupancy_module().validate_handle(conn, name)


def register_claude(conn, sid, sock, cwd, name=None, actor=None, adapters=None):
    """The register body (C4 §4.4 step 1). SO §3.6: an explicit seat NAME keeps the session handle
    (`claude-<sid8>`, collision suffix -2/-3) and starts its occupancy in the same transaction, with
    the optional `--actor` validated inside it; a NAME that is not an installation seat becomes a
    handle and releases the runtime's occupancy (`--actor` there is exit 2 `--actor needs a seat`);
    no NAME reuses the bound/socket/auto handle and never takes a new seat. A NAME that is an
    installation seat always routes through `occupy`, so a seat outside the caller project's
    selection is refused (§3.6 step 1, AC28) instead of being stored as a handle. Returns the
    stored handle."""
    adapters = adapters or adapters_module.ADAPTERS
    take, release = None, False
    if name:
        occupancy = db.occupancy_module()  # call-time seam (F6: sessions imports only adapters/db/errors)
        if occupancy.is_installation_seat(conn, name):
            stored = handle_for(conn, "claude", sid, sock)
            take = (name, actor, "register")
        else:
            if actor is not None:
                raise AnjirError("--actor needs a seat", 2)
            validate_new_handle(conn, name)
            stored = name
            release = True
    else:
        stored = handle_for(conn, "claude", sid, sock)
    model = adapters_module.Claude.current_model({"native_id": sid, "socket": None})
    upsert_session(conn, stored, "claude", sid, sock, cwd, model, "transcript", adapters=adapters,
                   take=take, release=release)
    return stored


def register_pi(conn, session_id, cwd, name=None, actor=None, adapters=None):
    """PI1 §3.4: the Pi register body, mirroring `register_claude`'s seat/no-seat shape. An explicit
    seat NAME keeps the `pi-<id8>` handle and starts its occupancy in the same transaction; a non-seat
    NAME with `--actor` is exit 2 `--actor needs a seat`; no NAME reuses the bound handle or takes
    `pi-<id8>` and never takes a seat. `socket` is always None (the endpoint lives in the facts file; a
    `sessions.socket` value would lie to `_session_dead`'s Claude socket special case). The model comes
    from the extension-published facts, source `"extension"`. Returns the stored handle."""
    adapters = adapters or adapters_module.ADAPTERS
    take, release = None, False
    if name:
        occupancy = db.occupancy_module()  # call-time seam (F6: sessions imports only adapters/db/errors)
        if occupancy.is_installation_seat(conn, name):
            stored = handle_for(conn, "pi", session_id)
            take = (name, actor, "register")
        else:
            if actor is not None:
                raise AnjirError("--actor needs a seat", 2)
            validate_new_handle(conn, name)
            stored = name
            release = True
    else:
        stored = handle_for(conn, "pi", session_id)
    model = adapters_module.Pi.current_model({"native_id": session_id, "socket": None, "cwd": cwd})
    upsert_session(conn, stored, "pi", session_id, None, cwd, model, "extension", adapters=adapters,
                   take=take, release=release)
    return stored


def caller_session(conn):
    sid = os.environ.get("CLAUDE_CODE_SESSION_ID")
    row = session_by_native(conn, "claude", sid) if sid else None
    if row is None:
        pid = os.environ.get("PI_SESSION_ID")  # PI1 §3.4: Pi last, after the Claude lookup
        row = session_by_native(conn, "pi", pid) if pid else None
    if row is None:
        raise AnjirError("calling session is not registered; run `anjir register --name NAME`", 2)
    return row


def _caller_row(conn, env=None):
    """C3 §4: the caller, identified like whoami (C1 §4): CODEX_THREAD_ID first, then CLAUDE_CODE_SESSION_ID,
    then PI_SESSION_ID (PI1 §3.4: Pi last, an inherited PI_SESSION_ID never overrides an inner harness).
    None when the environment names no registered session."""
    env = os.environ if env is None else env
    tid, sid, pid = env.get("CODEX_THREAD_ID"), env.get("CLAUDE_CODE_SESSION_ID"), env.get("PI_SESSION_ID")
    return ((session_by_native(conn, "codex", tid) if tid else None)
            or (session_by_native(conn, "claude", sid) if sid else None)
            or (session_by_native(conn, "pi", pid) if pid else None))


def _caller_name(conn):
    sid, tid = os.environ.get("CLAUDE_CODE_SESSION_ID"), os.environ.get("CODEX_THREAD_ID")
    # review I2: a Codex run started from a Claude Bash inherits CLAUDE_CODE_SESSION_ID; the innermost harness wins
    row = ((session_by_native(conn, "codex", tid) if tid else None)
           or (session_by_native(conn, "claude", sid) if sid else None))
    if row is None:
        pid = os.environ.get("PI_SESSION_ID")  # PI1 §3.4: Pi last, after the Codex/Claude lookups
        row = session_by_native(conn, "pi", pid) if pid else None
    if row is None:
        raise AnjirError("--inbox: the calling session is not registered", 2)
    return row["name"]


# ---------- AD3 recorded-read helpers (F6 step b) ----------
SESSION_ROW_FIELDS = ("name", "harness", "last_model", "model_source", "tier", "project_id", "last_seen")


def session_rows(conn, name=None):
    """AD3 §4: the recorded ledger rows the `sessions`/`register` operations expose, shaped to the seven
    public fields in schema order. No liveness probe, environment or cwd read; `socket`, `native_id`
    and `cwd` are never returned. Returns a list: every row ordered by name ascending when `name` is
    None, or a list with that one row, or an empty list when the name has no recorded row."""
    cols = ",".join(SESSION_ROW_FIELDS)
    if name is None:
        rows = conn.execute(f"SELECT {cols} FROM sessions ORDER BY name ASC").fetchall()
    else:
        rows = conn.execute(f"SELECT {cols} FROM sessions WHERE name=?", (name,)).fetchall()
    return [{k: r[k] for k in SESSION_ROW_FIELDS} for r in rows]


def register_operation_data(conn, identity, cwd, socket=None, name=None):
    """AD3 §4: the Claude-only `register` operation body. Refuses every non-Claude/incomplete identity
    before any write, then delegates the write to `register_claude` and returns the recorded post-row
    from `session_rows`. No parse/print, cwd/environment discovery, liveness probe, profile, handoff,
    handover-check or checkpoint side effect."""
    if identity.get("principal") != "session":
        raise ValueError("register: only a session principal can register")
    harness, native_id = identity.get("harness"), identity.get("native_id")
    if harness == "codex":
        raise ValueError("register: Codex sessions register with `anjir name` or the codex-stop hook")
    if harness not in ("claude", "pi"):
        raise ValueError(f"register: unsupported harness {harness!r}")
    if not isinstance(native_id, str) or not native_id:
        raise ValueError("register: a string native_id is required")
    if harness == "pi":  # PI1 §3.4: the Pi arm delegates to register_pi (socket is always None)
        effective_name = register_pi(conn, native_id, cwd, name=name)
    else:
        effective_name = register_claude(conn, native_id, socket, cwd, name=name)
    row = session_rows(conn, effective_name)
    if not row:  # defensive: register_claude always inserts a row under the effective name
        raise ValueError(f"register: session {effective_name!r} was not recorded")
    return row[0]
