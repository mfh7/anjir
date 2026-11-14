"""PX8 §3 (R2, R3): the private same-user runner transport, validated launch and host orchestration.

One unsandboxed host runner per uid owns the endpoint, the frame protocol, the kernel peer boundary, the
per-connection cancel contract, launch validation (§4) and the run lifecycle (§3, §8). Task 12 is the only
production caller of `ensure_runner`. It imports no CLI code: `handle_request` is the sole execution API.

The endpoint is uid-wide, exactly as spec §3 states, so every unit test uses an explicit fixture endpoint below
its own short TMPDIR; `default_endpoint` is only ever compared as text.
"""
import ctypes, fcntl, hashlib, json, os, signal, socket, sqlite3, stat, struct, subprocess, sys, tempfile, threading, time, uuid

import anjirlib
from anjirlib.core import competence, config, db, occupancy, pi_results, preflight, process_identity, runner_bootstrap, seat_recorder, seat_reports, seat_runs, seat_sandbox, sessions, sync
from anjirlib.core.errors import AnjirError
from anjirlib.core import seat_names
from anjirlib.core.seat_names import canonical as canonical_seat

PROTOCOL_VERSION = 1
MAX_FRAME = 8 * 1024 * 1024  # spec §3: 8 MiB
SUN_PATH_MAX = 103  # AF_UNIX sun_path is 104 bytes including the terminating NUL (spec §12 arithmetic)
READY_TIMEOUT = 5.0  # spec §3: the launcher waits at most 5 seconds for readiness
CANCEL_POLL = 0.02  # the cancel watcher's bounded wait; a run that ends normally must not wait for a cancel
POLL = 0.02
ENDPOINT_NAME = "sock"
LOCK_NAME = "runner.lock"
RECORD_NAME = "runner.json"
LOG_NAME = "runner.log"

TMP_ROOTS = {"darwin": "/private/tmp", "linux": "/tmp"}
VERBS = ("run", "cancel")
RESPONSES = ("accepted", "diagnostic", "finished", "refused", "cancelled")
CANCEL_SIGNALS = (signal.SIGINT, signal.SIGTERM, signal.SIGHUP)
REQUEST_KEYS = frozenset({"v", "request_id", "verb", "payload"})
RESPONSE_KEYS = frozenset({"v", "request_id", "response", "payload"})
CANCEL_KEYS = frozenset({"run_id", "signal"})
SEAT_KEYS = frozenset({
    "kind", "mode", "slice", "phase", "seat", "model", "argv", "cwd", "project_id", "db_path", "log",
    "brief_path", "brief_sha256", "env", "env_names", "override", "harness_ref", "resume_run", "guard_rules",
    "actor", "seat_address", "gap_line", "refusal_reason",
})
# Spec §13: registration is `run` with kind `pm-session` and mode `register`; the exact remaining payload keys
# are argv, model, project_id, cwd, project_root, worktrees_root, db_path and env. No pid, area, run id or
# descriptor is accepted: the runner derives all of those, so a caller cannot select its own row or area.
PM_KEYS = frozenset({"kind", "mode", "argv", "model", "project_id", "cwd", "project_root", "worktrees_root",
                     "db_path", "env"})
# PF R2/R10 (spec A4): the four raw PF inputs travel in the request, except `--brief`, which PX8 §4 already
# carries as `brief_path`/`brief_sha256`. The key is optional in the frame schema, but an execute request
# without it is refused (`validate_launch`): PF evaluation is never skipped. The CLI client always sends it
# (`seat_recorder.run_seat`).
PF_INPUT_KEYS = ("head", "estimate", "basis")
PM_KIND = "pm-session"
PM_MODE = "register"
PM_ACCEPTED_KEYS = ("run_id", "area", "profile_path", "sandbox_backend", "write_list_hash", "argv_prefix")
MODES = ("execute", "refuse")
RUN_ID_RE = __import__("re").compile(r"r-[0-9a-f]{12}")
UUID_RE = __import__("re").compile(r"[0-9a-f]{32}")
LOCAL_PEERPID = 0x002  # <sys/un.h> LOCAL_PEERPID on Darwin, level SOL_LOCAL (0)
# MP2 revision 4: the one line an installed client sees when the running runner is not its build.
BUILD_NOTICE = "anjir: a newer build is installed; restart the runner when idle"


# ---------------------------------------------------------------------------------------------------------
# Endpoints and the runner record (spec §3)
# ---------------------------------------------------------------------------------------------------------

def _platform():
    return "darwin" if sys.platform == "darwin" else "linux"


def _expected_uid():
    """The uid whose endpoint the runner serves. A private seam so a test can prove the owner check."""
    return os.geteuid()


def endpoint_dir(uid=None, platform=None):
    """`<platform tmp>/anjir-runner-<uid>/`: short by construction, mode 0700, owned by the uid."""
    uid = _expected_uid() if uid is None else int(uid)
    platform = _platform() if platform is None else platform
    if platform not in TMP_ROOTS:
        raise AnjirError(f"unsupported platform {platform!r}", 2)
    return os.path.join(TMP_ROOTS[platform], f"anjir-runner-{uid}")


def default_endpoint(uid=None, platform=None):
    """Spec §3's exact production socket path."""
    return os.path.join(endpoint_dir(uid, platform), ENDPOINT_NAME)


def check_endpoint(endpoint):
    """Reject a non-absolute or over-budget AF_UNIX path before any bind or directory creation."""
    path = os.fspath(endpoint)
    if not os.path.isabs(path):
        raise AnjirError(f"endpoint {path!r} must be an absolute path", 2)
    size = len(os.fsencode(path))
    if size > SUN_PATH_MAX:
        raise AnjirError(f"AF_UNIX endpoint {path!r} is {size} bytes; the sun_path budget is "
                         f"{SUN_PATH_MAX} bytes", 2)
    return path


def runner_record_path(endpoint):
    return os.path.join(os.path.dirname(os.fspath(endpoint)), RECORD_NAME)


def lock_path(endpoint):
    return os.path.join(os.path.dirname(os.fspath(endpoint)), LOCK_NAME)


def read_runner_record(endpoint):
    """Read a regular, non-symlink `runner.json` identity without blocking under the startup flock.

    A FIFO, device, directory, symlink, corrupt record, or unreadable identity is refused rather than treated as
    absence: it must not license replacement or retain startup serialization on an unbounded open.
    """
    path = runner_record_path(endpoint)
    flags = os.O_RDONLY | os.O_NONBLOCK | os.O_NOFOLLOW
    try:
        fd = os.open(path, flags)
    except FileNotFoundError:
        return None
    except OSError as error:
        raise AnjirError(f"runner record {path} is unreadable: {error}", 2) from error
    try:
        info = os.fstat(fd)
        if not stat.S_ISREG(info.st_mode):
            raise AnjirError(f"runner record {path} is not a regular file", 2)
        with os.fdopen(fd, "r", encoding="utf-8") as handle:
            fd = None
            record = json.load(handle)
    except (OSError, ValueError) as error:
        raise AnjirError(f"runner record {path} is unreadable: {error}", 2) from error
    finally:
        if fd is not None:
            os.close(fd)
    if not isinstance(record, dict):
        raise AnjirError(f"runner record {path} is not a JSON object", 2)
    return record


def _source_root():
    """The canonical checkout root of the imported package, never cwd."""
    return os.path.dirname(os.path.dirname(os.path.realpath(os.path.abspath(anjirlib.__file__))))


def runner_code_digest():
    """The digest of the code in this process's checkout, or None when it cannot be hashed."""
    try:
        return runner_bootstrap.code_digest(_source_root())
    except (runner_bootstrap.ManifestError, OSError):
        return None


def installed_build(endpoint=None):
    """`(running, installed)` build digests, or None when this process may not claim either.

    `running` is what the daemon published in `runner.json` before readiness; `installed` is the digest of the
    checkout this process runs from, and is reported only when this process is an installed client: its own
    package root must equal the checkout the wrapper exported as `REPO` (spec R5). A worktree process, a copy in
    another checkout and a bare script are therefore unmarked and get None, so nothing is claimed for them. The
    lookup is one read-only file read: nothing here starts, stops or writes a runner.
    """
    try:
        identity = runner_bootstrap.installed_identity(_source_root(), os.environ.get("REPO"), sys.executable)
        record = read_runner_record(check_endpoint(endpoint or default_endpoint()))
    except (runner_bootstrap.IdentityError, AnjirError, OSError):
        return None  # silent: a client's stderr carries the notice or nothing, never a diagnostic of its own
    running = record.get("code_digest") if isinstance(record, dict) else None
    if not identity or not isinstance(running, str):
        return None
    return running, identity["code_digest"]


def build_notice(endpoint=None):
    """The one short line an installed client sees when the running runner is not its build, or None."""
    builds = installed_build(endpoint)
    if builds is None or builds[0] == builds[1]:
        return None
    return BUILD_NOTICE


def _write_record(endpoint, record):
    """Atomic replace of the identity file, mode 0600 (spec §3)."""
    path = runner_record_path(endpoint)
    tmp = f"{path}.{os.getpid()}.{uuid.uuid4().hex[:8]}.tmp"
    fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    try:
        os.write(fd, json.dumps(record, sort_keys=True).encode("utf-8"))
        os.fsync(fd)
    finally:
        os.close(fd)
    os.replace(tmp, path)


def _remove_record(endpoint):
    try:
        os.unlink(runner_record_path(endpoint))
    except FileNotFoundError:
        pass


def _start_epoch(pid):
    """A pid's start identity: bounded `ps` on Linux, KERN_PROC sysctl on Darwin.

    An ordinary missing identity remains an `OSError`; Linux `ps` timeout is an `AnjirError` so callers fail
    closed while holding the startup flock. Darwin uses a fixed-size non-blocking syscall, so no subprocess
    timeout applies there.
    """
    if sys.platform == "darwin":
        info = process_identity.process_info(pid)
        if info is None:
            raise OSError(f"process identity gives no start identity for pid {pid}")
        return info["start"]
    try:
        proc = subprocess.run(["/bin/ps", "-o", "lstart=", "-p", str(int(pid))], capture_output=True, text=True,
                              env={**os.environ, "LC_ALL": "C"}, stdin=subprocess.DEVNULL,
                              timeout=READY_TIMEOUT)
    except subprocess.TimeoutExpired as error:
        raise AnjirError(f"ps start-identity lookup for pid {pid} timed out after {READY_TIMEOUT:g} seconds", 2) \
            from error
    text = " ".join(proc.stdout.split())
    if proc.returncode != 0 or not text:
        raise OSError(f"ps gives no start identity for pid {pid}")
    return time.mktime(time.strptime(text, "%a %b %d %H:%M:%S %Y"))


def _same_start(stored, live, tolerance=1.0):
    """Same process by start identity; `ps` granularity is one second, so compare with that tolerance."""
    try:
        return stored is not None and abs(float(stored) - float(live)) <= tolerance
    except (TypeError, ValueError):
        return False


def _alive(pid):
    try:
        os.kill(int(pid), 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    except (OSError, ValueError):
        return False
    return True


def _pgid(pid):
    try:
        return os.getpgid(int(pid))
    except OSError:
        return None


def _getpeereid(fd):
    """Darwin's getpeereid(3): the peer's effective uid/gid, unavailable => error (never a guess)."""
    libc = ctypes.CDLL(None, use_errno=True)
    uid, gid = ctypes.c_uint(), ctypes.c_uint()
    if libc.getpeereid(ctypes.c_int(int(fd)), ctypes.byref(uid), ctypes.byref(gid)) != 0:
        err = ctypes.get_errno()
        raise OSError(err, os.strerror(err))
    return uid.value, gid.value


def _peer_pid_uid(sock):
    """The kernel's peer (pid, uid) for a connected AF_UNIX socket. Private seam: patched to prove fail-closed."""
    fd = sock.fileno()
    if sys.platform == "darwin":
        (pid,) = struct.unpack("i", sock.getsockopt(0, LOCAL_PEERPID, struct.calcsize("i")))
        uid, _gid = _getpeereid(fd)
        return int(pid), int(uid)
    raw = sock.getsockopt(socket.SOL_SOCKET, socket.SO_PEERCRED, struct.calcsize("3i"))
    pid, uid, _gid = struct.unpack("3i", raw)
    return int(pid), int(uid)


def peer_identity(sock):
    """Spec §3: (peer pid, peer effective uid, peer start identity) from the kernel, or refuse.

    A caller-supplied pid is never accepted; an unavailable getter fails closed because a peer that cannot be
    identified cannot be admitted.
    """
    try:
        pid, uid = _peer_pid_uid(sock)
        start = _start_epoch(pid)
    except (OSError, ValueError, struct.error) as error:
        raise AnjirError(f"peer identity unavailable: {error}", 2) from error
    return int(pid), int(uid), start


def _is_pm(row):
    # ROSTER R3: a PM row stored by an older build says `pm`; a new one says `project-manager`.
    return row.get("kind") == "pm-session" or canonical_seat(row.get("seat")) == "project-manager"


def validate_peer(peer, active):
    """Spec §3's peer boundary: same effective uid; no peer inside an active seat group/profile/namespace.

    PM profiles are not seat profiles and may submit requests. Returns None when accepted.
    """
    pid, uid = int(peer[0]), int(peer[1])
    start = peer[2]
    expected = _expected_uid()
    if uid != expected:
        raise AnjirError(f"peer uid {uid} is not the runner's effective uid {expected}", 2)
    group = _pgid(pid)
    for row in active or ():
        if _is_pm(row):
            continue
        if row.get("process_group") is not None and group is not None and row["process_group"] == group:
            raise AnjirError(f"peer {pid} is in active seat process group {group}", 2)
        if pid in (row.get("members") or ()) or pid in (row.get("namespace") or ()):
            raise AnjirError(f"peer {pid} is an active seat member or namespace process", 2)
        if row.get("leader_pid") == pid and _same_start(row.get("leader_started_at"), start):
            raise AnjirError(f"peer {pid} is the leader of an active seat run", 2)
    return None


def _active_rows():
    """Active run rows for the peer boundary, read from the persisted served ledgers (spec §3/§9).

    The runner exposes no other storage: a peer is judged against the ledgers the daemon actually serves, never
    against a payload-selected database. A ledger that cannot be read is skipped with a diagnostic, so one
    broken ledger cannot blind the boundary for the others.
    """
    rows = []
    for path in _served_databases():
        try:
            conn = db.connect(path, readonly=True, timeout=2)
        except (OSError, sqlite3.Error, AnjirError) as error:
            _log(f"runner: served ledger {path} is unreadable: {error}")
            continue
        try:
            rows.extend(dict(row) for row in conn.execute(
                "SELECT id, kind, seat, leader_pid, leader_started_at, process_group FROM seat_runs"
                " WHERE ended_at IS NULL"))
        except sqlite3.Error as error:
            _log(f"runner: served ledger {path} has no readable run rows: {error}")
        finally:
            conn.close()
    return rows


def _served_databases():
    """The absolute served database paths the daemon persisted (spec §9's `runner/databases.json`)."""
    path = os.path.join(_anjir_home(), "runner", "databases.json")
    try:
        with open(path, encoding="utf-8") as handle:
            stored = json.load(handle)
    except (OSError, ValueError):
        return []
    if not isinstance(stored, dict) or not isinstance(stored.get("databases"), list):
        return []
    return [p for p in stored["databases"] if isinstance(p, str) and os.path.isabs(p)]


def _log(text):
    """The runner's diagnostic sink: the daemon's stderr is `runner/runner.log`. A private seam for tests."""
    print(text, file=sys.stderr, flush=True)


# ---------------------------------------------------------------------------------------------------------
# Frames (spec §3)
# ---------------------------------------------------------------------------------------------------------

def _no_duplicates(pairs):
    seen = {}
    for key, value in pairs:
        if key in seen:
            raise ValueError(f"duplicate JSON key {key!r}")
        seen[key] = value
    return seen


def _encode(frame):
    return json.dumps(frame, ensure_ascii=False, separators=(",", ":")).encode("utf-8")


def _decode(blob):
    try:
        return json.loads(blob.decode("utf-8"), object_pairs_hook=_no_duplicates)
    except UnicodeDecodeError as error:
        raise AnjirError(f"frame is not UTF-8: {error}", 2) from error
    except ValueError as error:
        raise AnjirError(f"frame is not one JSON object: {error}", 2) from error


def _nul_free(value, where):
    if isinstance(value, str):
        if "\x00" in value:
            raise AnjirError(f"NUL in {where}", 2)
    elif isinstance(value, dict):
        for key, item in value.items():
            _nul_free(key, where)
            _nul_free(item, where)
    elif isinstance(value, (list, tuple)):
        for item in value:
            _nul_free(item, where)


def _exact_keys(payload, allowed, what):
    unknown = set(payload) - set(allowed)
    if unknown:
        raise AnjirError(f"unknown {what} fields: {', '.join(sorted(map(str, unknown)))}", 2)
    missing = set(allowed) - set(payload)
    if missing:
        raise AnjirError(f"missing {what} fields: {', '.join(sorted(missing))}", 2)


def validate_payload(verb, payload):
    """Spec §3's payload schemas. Unknown fields, NUL, bad verbs and bad values are refused."""
    if not isinstance(payload, dict):
        raise AnjirError("payload must be a JSON object", 2)
    _nul_free(payload, "payload")
    if verb == "cancel":
        _exact_keys(payload, CANCEL_KEYS, "cancel payload")
        if not isinstance(payload["run_id"], str) or not RUN_ID_RE.fullmatch(payload["run_id"]):
            raise AnjirError(f"invalid cancel run_id {payload['run_id']!r}", 2)
        if payload["signal"] not in [int(s) for s in CANCEL_SIGNALS]:
            raise AnjirError(f"cancel signal {payload['signal']!r} is not SIGINT, SIGTERM or SIGHUP", 2)
        return
    if verb != "run":
        raise AnjirError(f"unknown verb {verb!r} (one of {', '.join(VERBS)})", 2)
    if payload.get("kind") == PM_KIND:
        # Spec §13: the strict PM register envelope. Only the run/cancel verbs exist, and a PM has no seat
        # fields at all, so a payload that mixes the two shapes is refused rather than reinterpreted.
        if payload.get("mode") != PM_MODE:
            raise AnjirError(f"a {PM_KIND} request must use mode {PM_MODE!r} (got {payload.get('mode')!r})", 2)
        _exact_keys(payload, PM_KEYS, "pm-session payload")
        for key in ("model", "cwd", "project_root", "worktrees_root", "db_path"):
            if not isinstance(payload.get(key), str) or not payload[key]:
                raise AnjirError(f"pm-session payload field {key} must be a nonempty string", 2)
        if not isinstance(payload.get("project_id"), str) or not payload["project_id"]:
            raise AnjirError("pm-session payload field project_id must be a nonempty string", 2)
        # Spec §13: the launcher's own harness rule. Envelope validation refuses an impossible argv early, so a
        # malformed frame never reaches storage; `register_pm` repeats it after storage validation for a direct
        # caller (the exact §13 refusal text is the same function's).
        seat_sandbox.validate_pm_harness(payload["argv"], payload.get("env") or {})
        argv = payload.get("argv")
        if not isinstance(argv, list) or not argv or not all(isinstance(a, str) and a for a in argv):
            raise AnjirError("pm-session payload argv must be a nonempty list of nonempty strings", 2)
        env = payload.get("env")
        if not isinstance(env, dict) or not all(isinstance(k, str) and isinstance(v, str)
                                               for k, v in env.items()):
            raise AnjirError("pm-session payload env must be a string-to-string map", 2)
        return
    allowed = set(SEAT_KEYS)
    if "pf_inputs" in payload:
        allowed.add("pf_inputs")
        pf_inputs = payload["pf_inputs"]
        if (not isinstance(pf_inputs, dict) or set(pf_inputs) != set(PF_INPUT_KEYS)
                or not all(isinstance(pf_inputs[key], list) and all(isinstance(v, str) for v in pf_inputs[key])
                           for key in PF_INPUT_KEYS)):
            raise AnjirError("run payload field pf_inputs must be an object of head/estimate/basis string lists", 2)
    # PI-N1 §4: the optional Pi JSON keys. `pi_json` only records the caller's intent (the runner classifies on
    # the authorized harness argv); the two result-file values are optional and add no run refusal.
    for key in ("pi_json", "result_root", "result_file"):
        if key in payload:
            allowed.add(key)
    if "competence" in payload:  # COMPETENCE R1: optional, present only when both labels were given
        allowed.add("competence")
        problem = competence.label_problem(payload["competence"])
        if problem is not None:
            raise AnjirError(problem, 2)
    if "task" in payload:  # VERDICT-GUARD C1: optional, present only when the launch names a task
        allowed.add("task")
        if payload["task"] is not None:
            problem = seat_runs.task_problem(payload["task"])
            if problem is not None:
                raise AnjirError(problem, 2)
    mode = payload.get("mode")
    if mode == "refuse":
        _exact_keys(payload, allowed, "run payload")
        if not isinstance(payload.get("refusal_reason"), str) or not payload["refusal_reason"].strip():
            raise AnjirError("a refuse-mode request needs a one-line refusal_reason", 2)
    elif mode == "execute":
        _exact_keys(payload, allowed - {"refusal_reason"}, "run payload")
    else:
        _exact_keys(payload, allowed | {"refusal_reason"}, "run payload")
        raise AnjirError(f"unknown run mode {mode!r} (one of {', '.join(MODES)})", 2)
    if payload.get("kind") != "seat":
        raise AnjirError(f"unsupported run kind {payload.get('kind')!r}", 2)
    for key in ("slice", "phase", "seat", "model", "cwd", "db_path", "log", "brief_path", "brief_sha256"):
        if not isinstance(payload.get(key), str):
            raise AnjirError(f"run payload field {key} must be a string", 2)
    # Spec §4: a projectless launch keeps a null project id (invalid metadata is preserved as text, never
    # guessed); the runner refuses it as `no-project` and never executes it.
    if payload.get("project_id") is not None and not isinstance(payload.get("project_id"), str):
        raise AnjirError("run payload field project_id must be a string or null", 2)
    argv = payload.get("argv")
    if (not isinstance(argv, list) or not all(isinstance(a, str) and a for a in argv)
            or (mode == "execute" and not argv)):
        raise AnjirError("run payload argv must be a nonempty list of nonempty strings", 2)
    env = payload.get("env")
    if not isinstance(env, dict) or not all(isinstance(k, str) and isinstance(v, str) for k, v in env.items()):
        raise AnjirError("run payload env must be a string-to-string map", 2)
    names = payload.get("env_names")
    if not isinstance(names, list) or not all(isinstance(n, str) for n in names):
        raise AnjirError("run payload env_names must be a list of strings", 2)
    rules = payload.get("guard_rules")
    if not isinstance(rules, list) or not all(isinstance(r, str) for r in rules):
        raise AnjirError("run payload guard_rules must be a list of rule names", 2)
    for key in ("override", "harness_ref", "resume_run", "actor", "seat_address", "gap_line"):
        if payload.get(key) is not None and not isinstance(payload.get(key), str):
            raise AnjirError(f"run payload field {key} must be a string or null", 2)
    if "pi_json" in payload and not isinstance(payload["pi_json"], bool):
        raise AnjirError("run payload field pi_json must be a boolean", 2)
    for key in ("result_root", "result_file"):
        if payload.get(key) is not None and not isinstance(payload[key], str):
            raise AnjirError(f"run payload field {key} must be a string or null", 2)


def validate_frame(frame, direction):
    """One complete frame in one direction: exact envelope, version, request id and payload."""
    if not isinstance(frame, dict):
        raise AnjirError("a frame is one JSON object", 2)
    keys = set(frame)
    if direction == "request":
        if keys != REQUEST_KEYS:
            raise AnjirError(f"request frame fields are exactly {sorted(REQUEST_KEYS)}, got {sorted(keys)}", 2)
    elif direction == "response":
        if keys != RESPONSE_KEYS:
            raise AnjirError(f"response frame fields are exactly {sorted(RESPONSE_KEYS)}, got {sorted(keys)}", 2)
    else:
        if keys not in (REQUEST_KEYS, RESPONSE_KEYS):
            raise AnjirError(f"frame fields match neither a request nor a response: {sorted(keys)}", 2)
        direction = "request" if keys == REQUEST_KEYS else "response"
    if frame["v"] != PROTOCOL_VERSION:
        raise AnjirError(f"unsupported protocol version {frame['v']!r} (this runner speaks "
                         f"{PROTOCOL_VERSION})", 2)
    if not isinstance(frame["request_id"], str) or not UUID_RE.fullmatch(frame["request_id"]):
        raise AnjirError(f"invalid request_id {frame['request_id']!r}", 2)
    if direction == "request":
        validate_payload(frame["verb"], frame["payload"])
    else:
        if frame["response"] not in RESPONSES:
            raise AnjirError(f"unknown response {frame['response']!r}", 2)
        if not isinstance(frame["payload"], dict):
            raise AnjirError("response payload must be a JSON object", 2)
        _nul_free(frame["payload"], "payload")
    return direction


def request_frame(verb, payload, request_id=None):
    return {"v": PROTOCOL_VERSION, "request_id": request_id or uuid.uuid4().hex, "verb": verb,
            "payload": payload}


def response_frame(response, payload, request_id):
    return {"v": PROTOCOL_VERSION, "request_id": request_id, "response": response, "payload": payload}


def _ancillary_fds(ancdata):
    fds = []
    for level, kind, data in ancdata:
        if (level, kind) != (socket.SOL_SOCKET, socket.SCM_RIGHTS):
            close_fds(fds)
            raise AnjirError(f"unexpected ancillary data level={level} kind={kind}", 2)
        count = len(data) // struct.calcsize("i")
        fds.extend(struct.unpack(f"{count}i", data[:count * struct.calcsize("i")]))
    return fds


def close_fds(fds):
    for fd in fds or ():
        try:
            os.close(fd)
        except OSError:
            pass


def _recv_header(sock, slots):
    space = socket.CMSG_SPACE(struct.calcsize("i") * slots)
    data, ancdata, flags, _ = sock.recvmsg(4, space)
    return data, ancdata, flags


def _read_exact(sock, length):
    chunks = []
    while length:
        chunk = sock.recv(length)
        if not chunk:
            raise EOFError("peer closed inside a frame body")
        chunks.append(chunk)
        length -= len(chunk)
    return b"".join(chunks)


def send_frame(sock, frame, fds=()):
    """Spec §3: one 4-byte big-endian length, one JSON object, and any descriptors on the first header byte."""
    validate_frame(frame, "request" if "verb" in frame else "response")
    blob = _encode(frame)
    if len(blob) > MAX_FRAME:
        raise AnjirError(f"frame body is {len(blob)} bytes; the 8 MiB maximum is {MAX_FRAME}", 2)
    header = struct.pack(">I", len(blob))
    if fds:
        raw = struct.pack(f"{len(fds)}i", *[int(fd) for fd in fds])
        sock.sendmsg([header], [(socket.SOL_SOCKET, socket.SCM_RIGHTS, raw)])
        sock.sendall(blob)
    else:
        sock.sendall(header + blob)


def recv_frame(sock, *, descriptors=0):
    """Read one frame. `descriptors` is the expected descriptor count; None accepts what arrives and lets the
    caller decide after the mode is known. Returns (frame, fds)."""
    slots = (3 if descriptors is None else max(int(descriptors), 3)) + 1
    header, ancdata, flags = _recv_header(sock, slots)
    fds = _ancillary_fds(ancdata)
    for fd in fds:
        os.set_inheritable(fd, False)  # close-on-exec immediately (spec §3), before any other check
    try:
        if flags & socket.MSG_CTRUNC:
            raise AnjirError("truncated ancillary data: more descriptors arrived than the frame accepts", 2)
        if not header:
            raise EOFError("peer closed before a frame header")
        if len(header) < 4:
            header += _read_exact(sock, 4 - len(header))
        (length,) = struct.unpack(">I", header)
        if length == 0:
            raise AnjirError("frame length 0 is invalid", 2)
        if length > MAX_FRAME:
            raise AnjirError(f"frame length {length} exceeds the 8 MiB maximum {MAX_FRAME}", 2)
        body = _read_exact(sock, length)
        frame = _decode(body)
        validate_frame(frame, "any")
        if descriptors is not None and len(fds) != int(descriptors):
            raise AnjirError(f"expected {int(descriptors)} descriptors, received {len(fds)}; extra or "
                             "truncated descriptors are refused", 2)
        return frame, tuple(fds)
    except BaseException:
        close_fds(fds)
        raise


# ---------------------------------------------------------------------------------------------------------
# Server (spec §3)
# ---------------------------------------------------------------------------------------------------------

class CancelSignal:
    """A connection-bound cancellation queue; ``signal`` remains the first signal for status selection."""

    def __init__(self):
        self._event = threading.Event()
        self._lock = threading.Lock()
        self._pending = []
        self._seen = False
        self.signal = None

    def set(self, signum):
        with self._lock:
            if not self._seen:
                self.signal = signum
                self._seen = True
            self._pending.append(signum)
            self._event.set()

    def is_set(self):
        return self._seen

    def wait(self, timeout=None):
        received, signum = self.wait_next(timeout)
        return signum if received else None

    def wait_next(self, timeout=None):
        """Return ``(received, signal)`` so the watcher can forward every accepted frame once."""
        if not self._event.wait(timeout):
            return False, None
        with self._lock:
            signum = self._pending.pop(0)
            if not self._pending:
                self._event.clear()
            return True, signum


class Connection:
    """The handler context of one accepted request: accept/diagnostic/finish, say, and its own cancel event."""

    def __init__(self, sock, peer, request, fds):
        self.sock = sock
        self.peer = peer
        self.request = request
        self.fds = tuple(fds)
        self.run_id = None
        self.accepted = False
        self.finished = False
        self.stdout_broken = False
        self.cancel_event = CancelSignal()
        self.cancel_frames = []  # every accepted cancel frame for this connection, in arrival order
        self._write_lock = threading.Lock()
        self.stdin = os.fdopen(self.fds[0], "rb", closefd=False) if len(self.fds) > 0 else None
        self.stdout = self.fds[1] if len(self.fds) > 1 else None
        self.stderr = self.fds[2] if len(self.fds) > 2 else None

    def _reply(self, response, payload):
        with self._write_lock:
            send_frame(self.sock, response_frame(response, payload, self.request["request_id"]))

    def accept(self, run_id):
        self.run_id = run_id
        self.accepted = True
        try:
            self._reply("accepted", {"run_id": run_id})
        except OSError:
            # The row is already committed. Preserve this as connection cancellation so _execute can
            # durably finalize its no-spawn outcome instead of unwinding with an active row.
            self.cancel_event.set(None)
            raise

    def accept_pm(self, info):
        """Spec §13: the PM registration answer, one `accepted` frame with exactly the six §13 fields.

        A PM has no finished/refused run to follow and no connection-owned cancellation: the answer is the whole
        exchange, so the connection is marked finished and the disconnect rule never cancels a PM.
        """
        self.run_id = info["run_id"]
        self.accepted = True
        self._reply("accepted", {key: info[key] for key in PM_ACCEPTED_KEYS})
        self.finished = True

    def _report(self, response, payload):
        """Report after acceptance without letting a departed client alter the run outcome."""
        try:
            self._reply(response, payload)
        except OSError:
            if not self.accepted:
                raise

    def diagnostic(self, text):
        self._report("diagnostic", {"text": str(text)})

    def finish(self, payload):
        """Send the finished frame. A broken connection raises OSError: the run is drained, not resurrected."""
        self.finished = True
        self._reply("finished", dict(payload))

    def refuse(self, reason, *, run_id=None, status=2, lines=None):
        """Send the `refused` frame (spec §3): `run_id` only when the refusal was durably stored.

        `lines` (PF R3) are complete stderr lines the client prints verbatim instead of one
        `anjir: seat-run: <reason>` line.
        """
        self.finished = True
        payload = {"reason": str(reason), "status": int(status)}
        if run_id is not None:
            payload["run_id"] = run_id
        if lines is not None:
            payload["lines"] = [str(line) for line in lines]
        self._reply("refused", payload)

    def say(self, text):
        """Write an ordinary line to the caller's own stdout descriptor (spec §3: only the runner writes
        start/end lines, and a broken stdout never changes the command result)."""
        if self.stdout is None:
            return False
        try:
            os.write(self.stdout, (str(text) + "\n").encode("utf-8"))
        except OSError:
            self.stdout_broken = True
            return False
        return True

    def cancel_wait(self, timeout=None):
        return self.cancel_event.wait(timeout)


# ---------------------------------------------------------------------------------------------------------
# Task 8 (R2, R3, R4, R8, R9, R10, R12, R16; AC2, AC3, AC7): validated launch and host orchestration.
#
# `handle_request` is the sole execution API (spec §3/§4). The chain it runs is pinned and ordered:
#   peer/storage validation -> register_database -> allocate/expand/hash -> provision_grants ->
#   [VPS capabilities + Claude deployment status] -> self_test -> log O_EXCL + backend argv ->
#   insert/start under the guard transaction -> spawn (new group) -> complete_mac|complete_vps ->
#   marker_probe only after proven emptiness -> ingest_mac|ingest_trace -> ended_at -> finished frame.
# Every seam a unit test needs to double is private (`_spawn`, `_backend_argv`, `_close_run`, `_signal_group`,
# `_now`, `_clock`, `_sleep`, `_home`, `_anjir_home`, `_owner_uid`, `_served_databases`): production takes the
# real one, and there is no production bypass flag.
# ---------------------------------------------------------------------------------------------------------

ORPHAN_REFUSAL = "refusal not recorded"


class SandboxRefusal(AnjirError):
    """A routable refusal that also carries structured evidence for its ended row (spec §8).

    `self_test`/`self_test_detail` must be stored for a sandbox-unavailable refusal, so the refusal needs a
    place to carry them; it is still one ended `kind=refusal` row and still spawns nothing.
    """

    def __init__(self, msg, extras=None, code=2):
        super().__init__(msg, code)
        self.extras = dict(extras or {})


def _home():
    """The installation's home directory. A private seam: no test reads or writes the real one."""
    return os.path.expanduser("~")


def _anjir_home():
    """The installation's anjir home: the directory holding its default state database."""
    return os.path.join(_home(), ".anjir")


def _now():
    return time.time()


def _clock():
    return time.time()


def _sleep(seconds):
    time.sleep(seconds)


def _owner_uid(path):
    """The owning uid of one path (a seam: ownership refusals are observable without root)."""
    return os.stat(path).st_uid


def _spawn(argv, **kwargs):
    """Start the sandboxed harness. The one seam every test patches instead of starting a backend."""
    return subprocess.Popen(argv, **kwargs)


def _signal_group(group, signum):
    """Signal the run's own process group; a group that already ended has nothing to signal."""
    try:
        os.killpg(int(group), signum)
    except (ProcessLookupError, PermissionError):
        pass


def _close_run(conn, run_id, ended, exit_code, verdict, line, marker):
    """Spec §8: `ended_at` follows completion, the marker probe and the final ingestion, never precedes them.

    COMPETENCE R3: the same transaction appends the automatic `run`/`review` events, under a savepoint, so a
    failed append rolls back alone: the close below still commits with the same verdict. The update is
    conditional on `ended_at IS NULL` (ORPHAN-CLOSE-LEADER amendment 1 C7), so a normal end never overwrites an
    orphan close, and a close that matches no row writes no competence event either. Returns None, or the one
    diagnostic line (the caller reports it); nothing here lets an event failure raise through `db.tx`."""
    problem = None
    machine = None
    wants = competence.close_wants_events(conn, run_id, verdict)
    if wants:  # read before the transaction opens; a run that cannot write an event never creates the file
        try:
            machine = competence.machine_id(conn)
        except competence.MachineIdError as error:
            problem = f"machine id unreadable: {error}"
    with db.tx(conn):
        cursor = conn.execute("UPDATE seat_runs SET ended_at=?, exit_code=?, verdict=?, verdict_line=?, "
                             "recorder_marker=? WHERE id=? AND ended_at IS NULL",
                             (ended, exit_code, verdict, line, marker, run_id))
        if cursor.rowcount and wants and problem is None:
            problem = competence.append_close_events(conn, run_id, ended, machine)
    if problem is not None:
        return f"anjir: seat-run {run_id}: competence event not written: {problem}"
    return None


def _backend_argv(expanded, backend, run_id, argv, project, capabilities=None):
    """Spec §6/§7: the exact backend command for this run, plus the Mac profile path (None on VPS).

    The Mac profile is the immutable mode-0600 `<area>/seat.sb` and is re-allowed only for this run's control
    literal; the VPS argv is the bwrap+strace shape writing the run's own trace. A private seam, so a fixture
    harness double can be launched by a test without any production bypass.
    """
    if backend == seat_sandbox.MAC_BACKEND:
        control = seat_sandbox.control_path(expanded, run_id)
        profile = seat_sandbox.write_profile(expanded, project, run_id,
                                            seat_sandbox.mac_profile(expanded, run_id, control))
        return [seat_sandbox.SANDBOX_EXEC, "-f", profile, "--", *argv], profile
    trace = os.path.join(os.path.realpath(expanded["area"]), "st.txt")
    names = capabilities if capabilities is not None else seat_sandbox.vps_capabilities()
    return seat_sandbox.vps_argv(expanded, list(argv), trace, names), None


def allocate_area(project_id, run_id, platform):
    """Spec §14: create the canonical exclusive uid/0700 short run area, verifying every ancestor.

    The area is `<area_root>/<first 8 project-id characters>/<run_id>/`. An existing path is a collision and is
    never reused; a symlinked or foreign-owned ancestor refuses rather than being followed. Task 10 adds the
    acceptance matrix; this is the allocator orchestration needs at this boundary.
    """
    path = seat_sandbox.area_path(project_id, run_id, platform)
    prefix = os.path.dirname(path)
    roots = seat_sandbox.runtime_roots(platform)
    uid = os.geteuid()
    for component in (roots.area_root, prefix):
        if os.path.islink(component):
            raise AnjirError(f"area ancestor {component} is a symlink; a run area is never allocated through "
                             "a link", 2)
        if os.path.isdir(component):
            owner = _owner_uid(component)
            if owner != uid:
                raise AnjirError(f"area ancestor {component} is owned by uid {owner}, not {uid}", 2)
        else:
            os.makedirs(component, mode=0o700, exist_ok=True)
            os.chmod(component, 0o700)
    try:
        os.mkdir(path, 0o700)
    except FileExistsError as error:
        raise AnjirError(f"run area {path} already exists; run ids are unique and an area is never reused",
                         2) from error
    except OSError as error:
        raise AnjirError(f"run area {path} cannot be created: {error}", 2) from error
    os.chmod(path, 0o700)
    return path


# -- storage -----------------------------------------------------------------------------------------------

def _storage_error(message):
    """A storage refusal cannot be recorded: the storage is exactly what was rejected (spec §4)."""
    return AnjirError(f"{ORPHAN_REFUSAL}: {message}", 2)


def _writable_paths(payload):
    """The writable paths the new seat would receive, known before the area is created.

    `expand_policy` is pure, so the grant list can be computed without creating anything; the per-project area
    root is included as a whole so a ledger in a sibling run's area of the same project is refused too.
    """
    paths = []
    cwd = payload.get("cwd")
    if isinstance(cwd, str) and os.path.isabs(cwd):
        paths.append(os.path.realpath(cwd))
    project = payload.get("project_id")
    try:
        roots = seat_sandbox.runtime_roots(_platform())
    except AnjirError:
        return [p for p in paths if p]
    paths.extend([roots.area_root, roots.control_root])
    if isinstance(project, str) and project:
        try:
            paths.append(os.path.join(roots.area_root, seat_sandbox._project_prefix(project)))
        except AnjirError:
            pass
    return [p for p in paths if p]


def _validate_storage(payload, *, uid=None):
    """Spec §4: the shared ledger must be a regular same-uid non-symlink file, or an absent file in a same-uid
    writable directory, and it must never be inside the new seat's writable grants.

    Returns the canonical ledger path. Every failure is a `refusal not recorded` refusal, because the storage
    the refusal would be written to is exactly what was rejected.
    """
    uid = os.geteuid() if uid is None else uid
    path = payload.get("db_path")
    if not isinstance(path, str) or not os.path.isabs(path):
        raise _storage_error(f"ledger {path!r} must be an absolute path")
    canonical = os.path.realpath(path)
    if canonical != os.path.abspath(path):
        raise _storage_error(f"ledger {path} resolves through a symlink to {canonical}")
    if os.path.lexists(path):
        info = os.lstat(path)
        if stat.S_ISLNK(info.st_mode):
            raise _storage_error(f"ledger {path} is a symlink; a shared ledger is never followed")
        if not stat.S_ISREG(info.st_mode):
            raise _storage_error(f"ledger {path} is not a regular file")
        owner = _owner_uid(path)
        if owner != uid:
            raise _storage_error(f"ledger {path} is owned by uid {owner}, not {uid}")
    else:
        parent = os.path.dirname(path) or "."
        if not os.path.isdir(parent):
            raise _storage_error(f"database directory {parent} does not exist")
        owner = _owner_uid(parent)
        if owner != uid:
            raise _storage_error(f"database directory {parent} is owned by uid {owner}, not {uid}")
        if not os.access(parent, os.W_OK | os.X_OK):
            raise _storage_error(f"database directory {parent} is not writable by uid {uid}")
    for grant in _writable_paths(payload):
        if path == grant or path.startswith(grant.rstrip("/") + "/"):
            raise _storage_error(f"ledger {path} is inside the new seat's writable grant {grant}")
    return canonical


# -- launch validation (spec §4) ---------------------------------------------------------------------------

def validate_launch(payload, *, uid):
    """Spec §4: canonical cwd/git-root/project, operator log and brief, read just before launch.

    Returns `{"cwd", "git_root", "project", "log", "slice", "harness", "brief"}`. Every failure is a routable
    refusal (one ended `kind=refusal` row, no spawn).
    """
    if "pf_inputs" not in payload:
        # PF R1/R10: the runner owns the one authoritative evaluation, so an executable request that carries no
        # PF inputs is a malformed request (fail closed), not a run without PF.
        raise AnjirError("run payload field pf_inputs is required for an execute request: PF evaluation "
                         "cannot be skipped", 2)
    cwd = payload.get("cwd")
    if not isinstance(cwd, str) or not os.path.isabs(cwd):
        raise AnjirError(f"cwd {cwd!r} must be an absolute path", 2)
    if not os.path.isdir(cwd):
        raise AnjirError(f"cwd {cwd} is not a directory", 2)
    canonical = os.path.realpath(cwd)
    root = seat_sandbox.git_root(canonical)
    if root is None:
        raise AnjirError(f"no-project: cwd {cwd} has no git root (git rev-parse --show-toplevel gives "
                         "nothing); a plain export or projectless checkout is a hard refusal that --override "
                         "cannot bypass", 2)
    if root != canonical:
        raise AnjirError(f"cwd {cwd} is not the git root {root}; a seat runs from the git-root worktree", 2)
    try:
        project = sessions.project_id(root)
    except AnjirError as error:
        raise AnjirError(f"git root {root} has no readable project identity: {error}", 2) from error
    if project is None:
        raise AnjirError(f"no-project: git root {root} has no project identity; the obsolete log-directory "
                         "fallback is gone and --override cannot bypass it", 2)
    if payload.get("project_id") != project:
        raise AnjirError(f"project id {payload.get('project_id')!r} does not match {project!r} for {root}; a "
                         "mismatched identity is a hard refusal", 2)
    slice_name = payload.get("slice")
    log = _validate_log(payload, root, project, slice_name, uid)
    brief = _validate_brief(payload, root, slice_name, canonical)
    harness = seat_sandbox.validate_harness(payload["argv"], payload.get("env") or {},
                                            payload.get("resume_run"))
    return {"cwd": canonical, "git_root": root, "project": project, "log": log, "slice": slice_name,
            "harness": harness, "brief": brief}


def _validate_log(payload, root, project, slice_name, uid):
    """Spec §4: the log lives in a git-root operator tree of the same project under `.devrun/<slice>/`, its
    parent exists and is owned by the uid, its ancestors are not symlinks and its final path is absent."""
    log = payload.get("log")
    if not isinstance(log, str) or not os.path.isabs(log):
        raise AnjirError(f"log {log!r} must be an absolute path", 2)
    parent = os.path.dirname(log)
    nearest = parent
    while nearest and not os.path.exists(nearest):
        nxt = os.path.dirname(nearest)
        if nxt == nearest:
            break
        nearest = nxt
    operator_root = seat_sandbox.git_root(nearest)
    if operator_root is None:
        raise AnjirError(f"log {log} is not inside a git root operator tree (nearest existing ancestor "
                         f"{nearest})", 2)
    try:
        operator_project = sessions.project_id(operator_root)
    except AnjirError as error:
        raise AnjirError(f"log operator tree {operator_root} has no readable project identity: {error}", 2) \
            from error
    if operator_project != project:
        raise AnjirError(f"log operator tree {operator_root} belongs to project {operator_project!r}, not "
                         f"{project!r}", 2)
    relative = os.path.relpath(log, operator_root)
    if relative == ".." or relative.startswith(".." + os.sep):
        raise AnjirError(f"log {log} is outside the operator tree {operator_root}", 2)
    expected = os.path.join(".devrun", slice_name or "")
    if not relative.startswith(expected + os.sep):
        raise AnjirError(f"log {log} must sit under {os.path.join(operator_root, expected)}/ (the operator "
                         "tree's .devrun/<slice>/ directory)", 2)
    if not os.path.isdir(parent):
        raise AnjirError(f"log directory {parent} does not exist", 2)
    resolved = os.path.realpath(parent)
    if resolved != os.path.abspath(parent):
        raise AnjirError(f"log directory {parent} resolves through a symlink to {resolved}; an ancestor alias "
                         "is refused", 2)
    owner = _owner_uid(parent)
    if owner != uid:
        raise AnjirError(f"log directory {parent} is owned by uid {owner}, not {uid}", 2)
    # Spec §4 requires an existing final path to be refused. The O_EXCL open in `_execute` is that refusal
    # (it also closes the validation-to-open race); a separate pre-check would be a second, weaker mechanism.
    return log


def _validate_brief(payload, root, slice_name, cwd):
    """Spec §4: one physical `writable-root:` line equal to cwd, a matching stored byte copy, and the caller's
    hash of the very bytes read here (the runner never re-reads by filename later)."""
    path = payload.get("brief_path")
    if not isinstance(path, str) or not os.path.isabs(path):
        raise AnjirError(f"brief {path!r} must be an absolute path", 2)
    data, declared = seat_sandbox.read_brief(path)
    if os.path.realpath(declared) != cwd:
        raise AnjirError(f"brief {path} declares writable-root {declared}, not the git-root cwd {cwd}", 2)
    digest = hashlib.sha256(data).hexdigest()
    if payload.get("brief_sha256") != digest:
        raise AnjirError(f"brief {path} hash {digest} does not match the request's "
                         f"{payload.get('brief_sha256')!r}; the stored bytes must match", 2)
    briefs_dir = os.path.join(root, ".devrun", slice_name or "", "briefs")
    stored = seat_sandbox.stored_brief(briefs_dir, data)
    if stored is None:
        raise AnjirError(f"brief {path} has no byte-equal stored copy under {briefs_dir}/; the operator stores "
                         "the exact bytes it launches", 2)
    return {"path": path, "bytes": data, "sha256": digest, "stored": stored}


# -- rows --------------------------------------------------------------------------------------------------

REFUSAL_COLUMNS = ("id", "slice", "phase", "seat", "model", "project_id", "command", "cwd", "log",
                   "started_at", "ended_at", "refusal_reason", "kind", "host_platform", "runner_pid")


def _refusal_row(payload, run_id, reason, *, project=None, now=None, extras=None):
    """Spec §3/§4/§8: one ended `kind=refusal` row.

    Supplied metadata is preserved as text only and never executed. `extras` carries the structured evidence a
    named edge recorded before refusing (`self_test`/`self_test_detail` for a sandbox-unavailable refusal, the
    backend for a VPS capability refusal).
    """
    now = _now() if now is None else now
    command = payload.get("argv") or []
    row = {"id": run_id, "slice": payload.get("slice"), "phase": payload.get("phase"),
           "seat": payload.get("seat"), "model": payload.get("model"), "project_id": project,
           "command": os.path.basename(command[0]) if command else "", "cwd": payload.get("cwd") or "",
           "log": payload.get("log") or "", "started_at": now, "ended_at": now,
           "refusal_reason": reason, "kind": "refusal", "host_platform": _platform(),
           "runner_pid": os.getpid(), "task": payload.get("task")}
    row.update(extras or {})
    return row


def _write_refusal_row(conn, payload, run_id, reason, *, project=None, extras=None):
    """Insert one ended refusal row inside an already-open transaction (the caller owns the lock)."""
    row = _refusal_row(payload, run_id, reason, project=project, extras=extras)
    columns = list(row)
    conn.execute(f"INSERT INTO seat_runs({', '.join(columns)}) "
                 f"VALUES({', '.join('?' for _ in columns)})",
                 tuple(row[column] for column in columns))
    return row


def _insert_refusal(conn, payload, run_id, reason, *, project=None, extras=None):
    """Insert one ended refusal row in its own short transaction."""
    with db.tx(conn):
        return _write_refusal_row(conn, payload, run_id, reason, project=project, extras=extras)


def _resolve_run_actor(conn, project, seat, model):
    """§3.7: (actor, seat_address, gap_line, no_actor_rule) for one run.

    Ownership moved here from the recorder (a private name, not a moved public name); the recorder keeps no
    copy of this resolution.
    """
    if project is None:
        return None, None, "no project: no actor recorded", None
    effective = config.effective(conn, project)
    if canonical_seat(seat) not in effective["seats"]:  # ROSTER compatibility seam: old spelling -> canonical key
        return None, None, f"seat {seat} is not in the effective configuration of this project: no actor recorded", None
    address = f"{canonical_seat(seat)}@{project}"  # ROSTER R2: a new run's recorded address is canonical
    entry = occupancy.seat_entry(effective, seat)
    actor = occupancy.select_actor(entry, effective["actors"], model)
    if actor is None:
        rule = seat_runs.Rule("no-actor", seat_runs.no_actor_explanation(
            canonical_seat(seat), model, seat_runs.suggested_actor_id(), canonical_seat(seat)))
        return None, address, None, rule
    return actor, address, None, None


def _admit(conn, project, seat, model, phase=None, labels=None):
    """ROSTER R7 then COMPETENCE R6: `(admitted actor, refusal reason, notices)`.

    The seat/model/actor policy runs first with its text unchanged. Competence is judged for phase `develop`
    only, after that policy passes: a `develop` request without LABELS (`{stack, tier}`) is refused naming both
    flags; with them the events are read and `competence.decide` picks the actor (or refuses). Every other
    phase skips competence whether or not it carries labels: no event is read, `decide` is never called, and
    the labels only reach the executed row and the events written at close. Nothing here looks at
    `--override`: it never reaches this check. A configuration or an event set that cannot be read refuses
    (fail closed) rather than admitting."""
    try:
        effective = config.effective(conn, project)
        actor, denial = seat_runs.admit(effective, seat, model)
    except (OSError, sqlite3.Error) as error:
        return None, f"seat-policy: the project configuration cannot be read: {error}", ()
    if denial is not None:
        return None, denial, ()
    if phase != competence.DEVELOP_PHASE:
        return actor, None, ()
    if labels is None:
        return None, competence.missing_labels_reason(canonical_seat(seat), model), ()
    try:
        events = competence.read_events(conn)
    except (OSError, sqlite3.Error) as error:
        return None, f"competence: the competence events cannot be read: {error}", ()
    actors, allowed = competence.seat_view(effective, seat)
    decision = competence.decide(events, actors, model, labels["stack"], labels["tier"], _now(),
                                 competence.THRESHOLDS, allowed)
    if not decision.admitted:
        return None, decision.refusal(canonical_seat(seat)), ()
    return decision.actor, None, decision.notices


SYNC_STALE_SECONDS = 24 * 3600  # SYNC R7: a hub is set and the last success is missing or older than this


def _sync_notice(conn):
    """SYNC R7: the stale-events notice, `()` or the one age line. It reads only the two small files beside the
    ledger (`sync-hub`, `sync-state`): no network, no ledger write. Any failure to read them prints nothing, and
    nothing here can alter a decision (the caller adds the lines to the notices of an already admitted run)."""
    try:
        spec = sync.read_spec(conn)
        if spec is None:
            return ()
        state = sync.read_state(conn)
        now = _now()
        if state is not None and state.get("hub") == spec and now - state["at"] <= SYNC_STALE_SECONDS:
            return ()
        return (sync.age_line(spec, state, now),)
    except Exception:  # noqa: BLE001 -- a notice must never fail an admission
        return ()


def _precheck_admission(ledger, project, seat, model, phase=None, labels=None):
    """ROSTER R7 / COMPETENCE R6: `(refusal reason or None, notices)` of the pre-allocation check, on its own
    short connection. The notices are the one printing of the admit notice: the insertion-time recheck drops
    them. SYNC R7: an admitted labelled or `develop` run on stale events carries one more notice, the age line."""
    try:
        conn = db.connect(ledger)
    except (OSError, sqlite3.Error) as error:
        return f"seat-policy: the project configuration cannot be read: {error}", ()
    try:
        _, denial, notices = _admit(conn, project, seat, model, phase, labels)
        if denial is None and (labels is not None or phase == competence.DEVELOP_PHASE):
            notices = tuple(notices) + _sync_notice(conn)
        return denial, notices
    finally:
        conn.close()


def _guard_and_insert(conn, payload, run_id, launch, extras, *, pf_evaluated):
    """Spec §3: re-evaluate the guards and actor selection inside the transaction that inserts the row.

    A changed guard result refuses (one ended `kind=refusal` row) unless the existing `--override` permits it.
    The re-read and the insertion share one `BEGIN IMMEDIATE`, so two simultaneous clients cannot both pass a
    model-history exclusion. `seat_runs.guard_rules` selects executed seats only, so a refusal row never enters
    history.

    PF R1: a launch whose PF was not evaluated (a guard fired at the precheck and there was no `--override`)
    never inserts an executed `seat` row. If the guard no longer fires here, the transaction inserts a refusal
    row instead (the launch must be made again); a guard that still fires keeps its own refusal.
    """
    project = launch["project"]
    with db.tx(conn):
        started = _now()
        # ROSTER R7: the insertion-time recheck of the seat/model/actor policy against the configuration read
        # under this lock. Not a guard rule: `--override` never reaches it.
        admitted, denial, _ = _admit(conn, project, payload["seat"], payload["model"], payload.get("phase"),
                                     payload.get("competence"))
        if denial is not None:
            _write_refusal_row(conn, payload, run_id, denial, project=project,
                               extras={"run_area": extras.get("run_area")})
            return {"kind": "refusal", "reason": denial, "started": started}
        actor, address, gap_line, no_actor = _resolve_run_actor(conn, project, payload["seat"],
                                                               payload["model"])
        actor = admitted
        rules = list(seat_runs.guard_rules(conn, payload["slice"], payload["phase"], payload["seat"],
                                          payload["model"], project, payload.get("task")))
        if no_actor is not None:
            rules.append(no_actor)
        override = payload.get("override")
        if rules and override is None:
            reason = "; ".join(f"{rule.name}: {rule.explanation}" for rule in rules)
            _write_refusal_row(conn, payload, run_id, reason, project=project,
                               extras={"run_area": extras.get("run_area")})
            return {"kind": "refusal", "reason": reason, "started": started}
        if not pf_evaluated:
            reason = ("pf: not evaluated: a guard that fired at the PF precheck no longer fires; "
                      "launch again")
            _write_refusal_row(conn, payload, run_id, reason, project=project,
                               extras={"run_area": extras.get("run_area")})
            return {"kind": "refusal", "reason": reason, "started": started}
        override_reason = None
        if rules:
            override_reason = ",".join(rule.name for rule in rules) + ": " + str(override)
        command = payload["argv"]
        # The pure row helper keeps its single definition; the runner supplies the id it already allocated the
        # area/profile/marker for, so the row id, area, profile and marker can never disagree.
        inserted_id = seat_runs._start(
            conn, payload["slice"], payload["phase"], payload["seat"], payload["model"], project,
            os.path.basename(command[0]), launch["cwd"], launch["log"], started, override_reason, actor,
            address, payload.get("harness_ref"), run_id, payload.get("task"))
        stored = dict(extras)
        labels = payload.get("competence")
        if labels is not None:  # COMPETENCE R1: the executed row (never a refusal row) stores the pair
            stored.update(stack=labels["stack"], tier=labels["tier"])
        columns = [column for column in stored]
        conn.execute(f"UPDATE seat_runs SET {', '.join(f'{column}=?' for column in columns)} WHERE id=?",
                     tuple(stored[column] for column in columns) + (inserted_id,))
        return {"kind": "seat", "started": started, "actor": actor, "address": address,
                "gap_line": gap_line, "rules": rules, "no_actor": no_actor is not None}


# -- request handling --------------------------------------------------------------------------------------

def handle_request(frame, fds, peer, connection):
    """Spec §3-§5: validate, then orchestrate one run request to a finished/refused frame.

    The transport already refused a bad frame or peer, so a payload never selects a database before that. The
    storage check comes next: an unusable ledger yields the explicit `refusal not recorded` refusal with no run
    id. Everything after it is routable: one ended `kind=refusal` row and no spawn.
    """
    payload = frame["payload"]
    if payload.get("kind") == PM_KIND:
        # Spec §13: registration is not an execution request. There is no run/cancel response for a PM beyond
        # the accepted answer, and a registration that cannot be prepared is a `refused` frame (status 2).
        try:
            info = register_pm(payload, peer)
        except AnjirError as error:
            connection.refuse(str(error))
            return
        connection.accept_pm(info)
        return
    mode = payload.get("mode")
    if mode not in MODES:
        connection.refuse(f"{ORPHAN_REFUSAL}: unknown run mode {mode!r}")
        return
    try:
        ledger = _validate_storage(payload)
    except AnjirError as error:
        connection.refuse(str(error))
        return
    # Spec §3: register the served ledger after peer and storage validation and before any run insertion --
    # for both modes, because a refusal row is a run insertion too and the recorder must know every ledger the
    # runner writes to. One call site, never a duplicate inside `_execute`.
    seat_reports.register_database(_anjir_home(), ledger)
    run_id = "r-" + uuid.uuid4().hex[:12]
    if mode == "refuse":
        _record_preflight_refusal(ledger, payload, run_id, connection)
        return
    try:
        launch = validate_launch(payload, uid=os.geteuid())
    except AnjirError as error:
        _refuse_and_record(ledger, payload, run_id, str(error), connection)
        return
    try:
        _execute(ledger, payload, run_id, launch, connection, fds)
    except AnjirError as error:
        # A refusal raised after `allocate_area` names the run area (PX8 §14 keeps it); one raised before the
        # allocation (no directory yet) has nothing to name.
        area = launch.get("allocated_area")
        extras = dict(error.extras) if isinstance(error, SandboxRefusal) else {}
        if area is not None:
            extras.setdefault("run_area", os.path.realpath(area))
        _refuse_and_record(ledger, payload, run_id, str(error), connection, extras=extras or None)


def _payload_project(payload):
    """The trusted project of a refusal, or None. A refusal never guesses an identity from a bad payload."""
    cwd = payload.get("cwd")
    if not isinstance(cwd, str) or not os.path.isabs(cwd) or not os.path.isdir(cwd):
        return None
    try:
        return sessions.project_id(os.path.realpath(cwd))
    except AnjirError:
        return None


def _record_preflight_refusal(ledger, payload, run_id, connection):
    """Spec §3: an already-detected CLI refusal is recorded, never executed: no self-test, no argv, no area."""
    reason = payload.get("refusal_reason") or "preflight refusal"
    try:
        conn = db.connect(ledger)
        try:
            _insert_refusal(conn, payload, run_id, reason, project=_payload_project(payload))
        finally:
            conn.close()
    except (OSError, sqlite3.Error, AnjirError) as error:
        connection.refuse(f"{ORPHAN_REFUSAL}: {error}")
        return
    connection.refuse(reason, run_id=run_id)


def _refuse_and_record(ledger, payload, run_id, reason, connection, *, extras=None):
    """Write the refusal row when the ledger is usable; otherwise say so instead of pretending it was stored."""
    try:
        conn = db.connect(ledger)
        try:
            _insert_refusal(conn, payload, run_id, reason, project=_payload_project(payload), extras=extras)
        finally:
            conn.close()
    except (OSError, sqlite3.Error, AnjirError) as error:
        connection.refuse(f"{ORPHAN_REFUSAL}: {error}")
        return
    connection.refuse(reason, run_id=run_id)


def _cancel_watch(connection, run_id, proc, stop):
    """Spec §3: a connection-owned cancel. The 10-second completion bound starts at cancellation, so the
    timestamp is recorded here, not only when the leader exits; the signal goes to the run's own group once.

    The watcher polls a stop event between short bounded waits, so an ordinary finished run never makes the
    runner wait for a cancellation that will not come (a plain join of an open-ended waiter cost 5 s per run).
    """
    def watch():
        while not stop.is_set():
            received, signum = connection.cancel_event.wait_next(CANCEL_POLL)
            if not received:
                continue
            seat_sandbox.request_cancel(run_id)
            if signum is not None:
                _signal_group(proc.pid, signum)

    thread = threading.Thread(target=watch, name=f"cancel-{run_id}", daemon=True)
    thread.start()
    return thread


def _status_of(code, signum):
    """Spec §3: 128 + the first received signal, else the raw status; a negative code is a killed leader."""
    if signum is not None:
        return 128 + int(signum)
    if code is None:
        return 2
    code = int(code)
    return 128 - code if code < 0 else code


def _child_env(payload, run_id, area, pi_session):
    """Spec §3: the caller's snapshot env with the runner's own TMPDIR, seat tag and Pi session storage."""
    env = dict(payload.get("env") or {})
    env["TMPDIR"] = os.path.realpath(area) + "/"
    env["ANJIR_SEAT_RUN"] = run_id
    if pi_session is not None:
        # F16l: Pi 1.3.0 reads `PI_CODING_AGENT_SESSION_DIR` (`dist/config.js:477`, used at `main.js:551`); the
        # old `PI_SESSION_DIR` moved nothing, so a new run wrote under `$HOME/.pi/agent/sessions` and a
        # continuation found no `*.jsonl`. The old name is not passed at all.
        env["PI_CODING_AGENT_SESSION_DIR"] = pi_session
    return env


def resolve_pi_session(conn, payload, area):
    """Spec §5/§14: the effective Pi session directory of this run, or None for a brand-new session.

    A new Pi run uses `<area>/pi-session`. A continuation (`--resume-run`) follows the named row's **stored
    effective directory**, so A->B->C all continue at A and B's own area is never used for C. The named row must
    be an ended same-project/slice/seat Pi seat whose stored directory still exists and holds at least one
    regular `*.jsonl`. A missing/empty/foreign/active/non-Pi row, a moved (Trashed) directory or one without a
    session file refuses: a new empty session is never started under an old resume id.
    """
    resume = payload.get("resume_run")
    if resume is None:
        return None
    row = conn.execute("SELECT * FROM seat_runs WHERE id=?", (resume,)).fetchone()
    if row is None:
        raise AnjirError(f"resume run {resume} has no run row; --resume-run names an earlier ended Pi seat", 2)
    row = dict(row)
    # ROSTER R3: an ended run stored under an old spelling resumes through its canonical seat; a removed
    # `reviewer` row has no automatic resume target.
    if (row.get("command") != "pi" or row.get("project_id") != payload.get("project_id")
            or row.get("slice") != payload.get("slice")
            or canonical_seat(row.get("seat")) != canonical_seat(payload.get("seat"))
            or seat_names.is_retired(canonical_seat(row.get("seat")))
            or row.get("ended_at") is None or row.get("kind") not in (None, "seat")):
        raise AnjirError(f"resume run {resume} is not an ended same-project/slice/seat Pi seat; continuation "
                         "never infers its session directory from another row", 2)
    stored = row.get("pi_session_dir")
    if not isinstance(stored, str) or not stored or not os.path.isabs(stored):
        raise AnjirError(f"resume run {resume} has no stored session directory; continuation refuses rather "
                         "than starting a new empty session", 2)
    if not os.path.isdir(stored) or os.path.islink(stored):
        raise AnjirError(f"resume run {resume} session directory {stored} is gone or not a real directory (a "
                         "retained area is never recreated); continuation refuses", 2)
    if not any(name.endswith(".jsonl") and stat.S_ISREG(os.lstat(os.path.join(stored, name)).st_mode)
               for name in os.listdir(stored)):
        raise AnjirError(f"resume run {resume} session directory {stored} holds no regular *.jsonl session "
                         "file; continuation refuses", 2)
    return os.path.realpath(stored)


# -- PF (spec R1-R3, A4): the one authoritative preflight evaluation ----------------------------------------

def _pf_guard_state(ledger, payload, project):
    """PF R2: the existing guards, read before PF so a guard refusal keeps its own behavior.

    Returns `(rules, actor, address, gap_line)`; `_guard_and_insert` re-reads the same rules under the
    insertion lock, so this is a duplicate read of the same policy, never a second owner.
    """
    conn = db.connect(ledger)
    try:
        with db.tx(conn):
            actor, address, gap_line, no_actor = _resolve_run_actor(conn, project, payload["seat"],
                                                                   payload["model"])
            rules = list(seat_runs.guard_rules(conn, payload["slice"], payload["phase"], payload["seat"],
                                              payload["model"], project, payload.get("task")))
            if no_actor is not None:
                rules.append(no_actor)
    finally:
        conn.close()
    return rules, actor, address, gap_line


def _pf_binding(ledger, payload, harness, pi_session):
    """PF R7 on PX8 §5: the runner's own Pi session, with the continued row's model when there is one."""
    if harness != "pi":
        return None
    resume = payload.get("resume_run")
    model = None
    if resume:
        conn = db.connect(ledger)
        try:
            row = conn.execute("SELECT model FROM seat_runs WHERE id=?", (resume,)).fetchone()
        finally:
            conn.close()
        model = row["model"] if row is not None else None
    return preflight.PiBinding(pi_session, resume, model)


def _pf_evaluate(ledger, payload, run_id, launch, area, harness, pi_session, started):
    """PF R1: evaluate input, P1-P4 for this launch against its final argv/environment (TMPDIR is the area)."""
    values = payload["pf_inputs"]
    inputs = preflight.PFInput.from_values((launch["brief"]["path"],), values["head"], values["estimate"],
                                           values["basis"])
    context = seat_recorder.PFContext(
        cwd=launch["cwd"], log=launch["log"], slice=payload["slice"], phase=payload["phase"],
        seat=payload["seat"], model=payload["model"], project_id=launch["project"],
        child_env=_child_env(payload, run_id, area, pi_session))
    binding = _pf_binding(ledger, payload, harness, pi_session)
    conn = db.connect(ledger)
    try:
        result = seat_recorder.evaluate(inputs, context, conn=conn, now=started, argv=payload["argv"],
                                        pi=binding)
    finally:
        conn.close()
    return context, result


def _pf_finalize(ledger, result, context):
    """PF R7/AC20: the pre-spawn identity recheck, the replaceable hook and a fresh P4 read."""
    conn = db.connect(ledger)
    try:
        return seat_recorder.finalize(result, context, conn=conn,
                                      before_spawn_hook=seat_recorder.pf_before_spawn_hook)
    finally:
        conn.close()


def _write_log(fd, messages):
    """PF R3: write and flush the full ordered refusal messages before the refusal row is committed.

    A private seam, like the other runner edges: a test patches it to prove a failed log write is a
    `pf: record error` and never a claimed refusal."""
    os.write(fd, ("\n".join(messages) + "\n").encode())
    os.fsync(fd)


def _guard_notes(payload, rules, gap_line, no_actor):
    """The stderr notes the existing guards print for a launch they permit, in their historical order: one
    `overridden:` line per fired rule, `--override not needed`, the one gap line, the no-actor override note."""
    notes = [f"anjir: seat-run: overridden: {rule.name}: {rule.explanation}" for rule in rules]
    override = payload.get("override")
    if override is not None and not rules:
        notes.append("anjir: seat-run: --override not needed: no rule fired")
    if gap_line is not None:
        notes.append(gap_line)
    if override is not None and no_actor:
        notes.append(f"seat {payload['seat']} model {payload['model']}: no actor recorded (--override)")
    return notes


def _pf_refuse(ledger, payload, run_id, launch, result, state, started, area, connection, log_fd=None):
    """PF R3: persist exactly one refusal row, keep the log with the full messages, then refuse.

    The row is an ended PX8 `kind=refusal` row that also carries the PF payload (`pf_json`), exit 2, verdict
    `blocked` and the first message as its verdict line. No start line is emitted; stdout gets
    `seat-run <id> refused`, stderr the full `anjir: seat-run: pf: ...` lines (the client prints them
    verbatim). A log or ledger failure is `pf: record error` and never claims a recorded refusal.
    """
    messages = seat_recorder.refusal_messages(result)
    rules, actor, address, gap_line = state
    # PF R2: the existing guards ran first and a permitted launch printed their notes before PF's diagnostics.
    for note in _guard_notes(payload, rules, gap_line, any(rule.name == "no-actor" for rule in rules)):
        connection.diagnostic(note)
    try:
        if log_fd is None:
            log_fd = os.open(launch["log"], os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            owned = True
        else:
            owned = False
        try:
            _write_log(log_fd, messages)
        finally:
            if owned:
                os.close(log_fd)
        override = payload.get("override")
        override_reason = (",".join(rule.name for rule in rules) + ": " + str(override)) if rules else None
        command = payload["argv"]
        identity = {"slice": payload["slice"], "phase": payload["phase"], "seat": payload["seat"],
                    "model": payload["model"], "project_id": launch["project"],
                    "command": os.path.basename(command[0]), "cwd": launch["cwd"], "log": launch["log"],
                    "now": started, "override_reason": override_reason, "actor": actor,
                    "seat_address": address, "harness_ref": payload.get("harness_ref")}
        conn = db.connect(ledger)
        try:
            with db.tx(conn):
                seat_runs.record_pf_attempt(
                    conn, identity, result.payload, refused=True, ended_at=_now(), messages=messages,
                    run_id=run_id, extras={"refusal_reason": "; ".join(messages)[:2000],
                                           "host_platform": _platform(), "runner_pid": os.getpid(),
                                           "run_area": os.path.realpath(area)})
        finally:
            conn.close()
    except (OSError, sqlite3.Error, AnjirError) as error:
        connection.refuse(f"pf: record error: {preflight.one_line(error)}")
        return
    connection.say(f"seat-run {run_id} refused")
    connection.refuse(messages[0] if messages else "pf refusal", run_id=run_id, lines=messages)


def _execute(ledger, payload, run_id, launch, connection, fds):
    """Spec §3/§8's pinned chain for one accepted run request."""
    # ROSTER R2/R3: a new run record, its guards, actor lookup and PF evidence use the canonical seat whatever
    # spelling the request carried; refusals recorded by the caller keep the supplied text.
    payload = dict(payload, seat=canonical_seat(payload["seat"]))
    # ROSTER R7: the trusted boundary resolves the project's current seat/model/actor policy before anything is
    # allocated or started; `_guard_and_insert` repeats it under the insertion lock. A refusal here is
    # routable (one ended refusal row, exit 2) and no `--override` reaches it.
    denial, notices = _precheck_admission(ledger, launch["project"], payload["seat"], payload["model"],
                                          payload.get("phase"), payload.get("competence"))
    if denial is not None:
        raise AnjirError(denial, 2)
    for line in notices:  # COMPETENCE R6: the admit notice, printed once, here; the recheck never prints one
        connection.diagnostic(line)
    platform = _platform()
    backend = seat_sandbox.MAC_BACKEND if platform == "darwin" else seat_sandbox.VPS_BACKEND
    project, cwd, harness = launch["project"], launch["cwd"], launch["harness"]
    policy = seat_sandbox.load_policy()
    area = seat_sandbox.area_path(project, run_id, platform)
    # Spec §5: resolve the Pi continuation **before** `expand_policy`, so only the stored effective session
    # directory is granted (never B's own area for C). One short read connection, closed before the run.
    resume_dir = None
    if harness == "pi":
        probe = db.connect(ledger)
        try:
            resume_dir = resolve_pi_session(probe, payload, area)
        finally:
            probe.close()
    expanded = seat_sandbox.expand_policy(policy, harness=harness, platform=platform, home=_home(),
                                          uid=os.geteuid(), cwd=cwd, project_id=project, area=area,
                                          resume_dir=resume_dir)
    for grant in expanded["grants"]:
        path = grant["path"]
        if ledger == path or ledger.startswith(path.rstrip("/") + "/"):
            raise AnjirError(f"ledger {ledger} is inside the new seat's writable grant {path}", 2)
    allocate_area(project, run_id, platform)
    launch["allocated_area"] = area  # `handle_request` names it on a refusal row
    if harness == "pi" and resume_dir is None:
        # Spec §5: a new Pi run stores its session at `<area>/pi-session`; a continuation never creates one.
        session_dir = os.path.join(os.path.realpath(area), "pi-session")
        os.makedirs(session_dir, mode=0o700, exist_ok=True)
        os.chmod(session_dir, 0o700)
    pi_session = (resume_dir if resume_dir is not None else
                  os.path.join(os.path.realpath(area), "pi-session")) if harness == "pi" else None
    # PF R1/R2 (spec A4): the run area is allocated and the final environment (TMPDIR) is known, so the one
    # authoritative evaluation runs here, only for a launch the existing guards permit (including an overridden
    # one); a guard refusal keeps its own behavior at the insertion below. `validate_launch` already refused a
    # request without `pf_inputs`.
    pf = pf_context = pf_state = None
    pf_started = _now()
    try:
        pf_state = _pf_guard_state(ledger, payload, project)
        if not pf_state[0] or payload.get("override") is not None:
            pf_context, pf = _pf_evaluate(ledger, payload, run_id, launch, area, harness, pi_session,
                                          pf_started)
    except (OSError, sqlite3.Error, AnjirError) as error:  # PF R3: an unreadable ledger never authorizes a spawn
        connection.refuse(f"pf: record error: {preflight.one_line(error)}")
        return
    if pf is not None and not pf.authorized:
        _pf_refuse(ledger, payload, run_id, launch, pf, pf_state, pf_started, area, connection)
        return
    spawn_argv = list(pf.handoff.argv) if pf is not None else None
    # PI-N1 §4: the classification is the authorized harness argv **before** `_backend_argv` adds the sandbox
    # prefix, never the `pi_json` request field (which only records the caller's intent) and never the prefixed
    # Popen argv. The initial result-file snapshot is taken here too, before the log is opened and long before
    # the child exists, so "absent then created" and "changed hash" are both observable.
    pi_json = spawn_argv is not None and pi_results.is_pi_json(spawn_argv)
    result_state = (False, None, None, None, None)
    if payload.get("result_root") is not None and payload.get("result_file") is not None:
        # PI-N1 §4: a relative ROOT belongs to the authorized run cwd (`launch["cwd"]`), never to the
        # persistent runner daemon's own cwd; the same anchored root is carried to the post-run check.
        root = _result_root(payload["result_root"], cwd)
        path, digest, reason = _result_snapshot(root, payload["result_file"])
        result_state = (True, root, path, digest, reason)
    seat_sandbox.provision_grants(expanded)
    capabilities = None
    if backend == seat_sandbox.VPS_BACKEND:
        capabilities = seat_sandbox.vps_capabilities()
        if harness == "claude":
            seat_sandbox.claude_deployment_ready(_anjir_home(), policy)
    outcome = seat_sandbox.self_test(expanded, backend, run_id, sys.executable)
    if outcome.get("result") != "pass":
        detail = outcome.get("detail") or {}
        raise SandboxRefusal(f"sandbox-unavailable: the run's self-test did not pass: "
                             f"{detail.get('reason') or 'no reason recorded'}",
                             extras={"self_test": outcome.get("result") or "fail",
                                     "self_test_detail": json.dumps(_detail_of(outcome), sort_keys=True),
                                     "sandbox_backend": backend, "host_platform": platform,
                                     "run_area": os.path.realpath(area),
                                     "write_list_hash": seat_sandbox.policy_hash(expanded),
                                     "write_list_json": json.dumps(expanded, sort_keys=True,
                                                                   separators=(",", ":"))})
    # Without a PF evaluation (a guard fired at the precheck) the insertion below always refuses, so no backend
    # command is built for it; a spawn only ever takes the PF handoff argv.
    argv = profile = None
    if pf is not None:
        argv, profile = _backend_argv(expanded, backend, run_id, spawn_argv, project, capabilities)
    # The insertion connection comes before the log: a connect failure then leaves no descriptor and no empty
    # log behind, and the log-open refusals below close it before raising.
    conn = db.connect(ledger)
    try:
        log_fd = os.open(launch["log"], os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    except FileExistsError as error:
        conn.close()
        # Spec §4: the log is opened O_EXCL. A path that appeared between validation and the open is a routable
        # refusal, never an uncaught FileExistsError escaping the request.
        raise AnjirError(f"log {launch['log']} exists; the runner opens a new log with O_EXCL", 2) from error
    except OSError as error:
        conn.close()
        raise AnjirError(f"log {launch['log']} cannot be created: {error}", 2) from error
    stderr_fd = None
    if pi_json:
        # PI-N1 §4: a Pi JSON run's stderr is its own artifact next to the log and is never merged into the
        # evaluated stdout log. An existing path is the same routable refusal as the log's own O_EXCL open.
        stderr_path = launch["log"] + ".stderr"
        try:
            stderr_fd = os.open(stderr_path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        except OSError as error:
            try:
                os.close(log_fd)
            except OSError:
                pass
            conn.close()
            _unlink_quietly(launch["log"])
            raise AnjirError(f"stderr {stderr_path} cannot be created with O_EXCL: {error}", 2) from error
    inserted = None
    watcher = None
    pf_stream = None
    try:
        extras = {"kind": "seat", "sandbox_backend": backend, "write_list_hash": seat_sandbox.policy_hash(expanded),
                  "write_list_json": json.dumps(expanded, sort_keys=True, separators=(",", ":")),
                  "self_test": outcome.get("result"),
                  "self_test_detail": json.dumps(_detail_of(outcome), sort_keys=True),
                  "run_area": os.path.realpath(area), "host_platform": platform,
                  "runner_pid": os.getpid(), "pi_session_dir": pi_session}
        if pf is not None:
            # PF R7/AC20: the final recheck, the replaceable hook and a fresh P4 read; a change here is a
            # durable PF refusal on the already open log, never a spawn.
            try:
                pf = _pf_finalize(ledger, pf, pf_context)
            except (OSError, sqlite3.Error, AnjirError) as error:
                connection.refuse(f"pf: record error: {preflight.one_line(error)}")
                return
            if not pf.authorized:
                _pf_refuse(ledger, payload, run_id, launch, pf, pf_state, pf_started, area, connection,
                           log_fd=log_fd)
                return
            if pf.handoff.stdin_bytes is not None:
                try:
                    pf_stream = tempfile.TemporaryFile(mode="w+b", dir=os.path.realpath(area))
                    pf_stream.write(pf.handoff.stdin_bytes)
                    pf_stream.flush()
                    pf_stream.seek(0)
                except OSError as error:
                    connection.refuse(f"pf: record error: {preflight.one_line(error)}")
                    return
            extras["pf_json"] = seat_runs._json_text(pf.payload)
        inserted = _guard_and_insert(conn, payload, run_id, launch, extras, pf_evaluated=pf is not None)
        if inserted["kind"] == "refusal":
            _unlink_quietly(launch["log"])
            connection.refuse(inserted["reason"], run_id=run_id)
            return
        try:
            connection.accept(run_id)
        except OSError:
            # The acceptance write is after the committed insert but before any harness exists.  §3/§8
            # require an explicit finalized outcome, never an exception-only unwind or an unowned spawn.
            _finish_run(conn, payload, run_id, launch, inserted, connection, code=125, complete=True,
                        expanded=expanded, backend=backend, marker=None, spawned=False,
                        pi_json=pi_json, result=result_state)
            return
        # The CLI cannot see the actor rule (its preflight reads history guards only), so the override notes
        # are decided where the rule set is: inside the insertion transaction (spec §3).
        for line in _guard_notes(payload, inserted["rules"], inserted["gap_line"], inserted.get("no_actor")):
            connection.diagnostic(line)
        child_env = _child_env(payload, run_id, area, pi_session)
        field = f" env={','.join(payload.get('env_names') or [])}" if payload.get("env_names") else ""
        connection.say(f"seat-run {run_id} start slice={payload['slice']} phase={payload['phase']} "
                       f"seat={payload['seat']} model={payload['model']} actor={inserted['actor'] or '-'} "
                       f"seat_address={inserted['address'] or '-'}{field} log={launch['log']}")
        if pf is not None and pf.notice:
            connection.diagnostic(pf.notice)
        # PF R7/AC12: the harness input is owned by the runner: Claude gets exactly the checked brief bytes then
        # EOF, Pi/Codex get EOF; the caller's stdin is never read or passed on.
        child_stdin = pf_stream if pf_stream is not None else subprocess.DEVNULL
        try:
            proc = _spawn(argv, stdin=child_stdin, stdout=log_fd,
                          stderr=stderr_fd if pi_json else log_fd, env=child_env,
                          cwd=cwd, start_new_session=True, close_fds=True)
        except OSError as error:
            # Spec §8: the harness executable itself could not execute, so there is no process tree to prove
            # empty -- completion holds by construction, the raw 126/127 status is kept, and `spawned=False`
            # skips the marker probe and both ingesters (nothing ran, so there is nothing to observe).
            code = 127 if isinstance(error, FileNotFoundError) else 126
            try:
                os.write(log_fd, f"seat-run: {error}\n".encode())
            except OSError:
                pass
            _finish_run(conn, payload, run_id, launch, inserted, connection, code=code, complete=True,
                        expanded=expanded, backend=backend, marker=None, spawned=False,
                        pi_json=pi_json, result=result_state)
            return
        try:
            leader_started = _start_epoch(proc.pid)
        except OSError:
            # ORPHAN-CLOSE-LEADER amendment 1 C8: a live leader with no stored start is judged alive by
            # `_live_identity`, so the fallback never invents a start that could prove pid reuse.
            leader_started = None
        with db.tx(conn):
            conn.execute("UPDATE seat_runs SET leader_pid=?, process_group=?, leader_started_at=? WHERE id=?",
                         (proc.pid, proc.pid, leader_started, run_id))
        watch_stop = threading.Event()
        watcher = _cancel_watch(connection, run_id, proc, watch_stop)
        code, complete, diagnostics = _complete(expanded, backend, run_id, proc, leader_started,
                                               spawn_argv)
        _finish_run(conn, payload, run_id, launch, inserted, connection, code=code, complete=complete,
                    expanded=expanded, backend=backend, marker=None, diagnostics=diagnostics,
                    pi_json=pi_json, result=result_state)
    finally:
        if watcher is not None:
            watch_stop.set()
            watcher.join(5)
            seat_sandbox.clear_cancel(run_id)
        if pf_stream is not None:
            pf_stream.close()
        conn.close()
        try:
            os.close(log_fd)
        except OSError:
            pass
        if stderr_fd is not None:
            try:
                os.close(stderr_fd)
            except OSError:
                pass


def _unlink_quietly(path):
    try:
        os.unlink(path)
    except OSError:
        pass


def _detail_of(outcome):
    """The stored self-test detail without the probe source (a scratch path) or recorder observation."""
    detail = dict(outcome.get("detail") or {})
    detail.pop("probe_source", None)
    return detail


def _complete(expanded, backend, run_id, proc, leader_started, argv):
    """Spec §8: prove whole-tree completion before anything else may claim the run ended.

    `argv` is the requested harness argv, the same one the runner executes inside bwrap: the VPS trace's leader
    `execve` shows it, so it is how completion learns which traced pid is the command (spec §7).
    """
    if backend == seat_sandbox.MAC_BACKEND:
        control = seat_sandbox.control_path(expanded, run_id)
        member = seat_sandbox.load_native_helper(seat_sandbox.helper_path(expanded))
        complete = seat_sandbox.complete_mac(leader=proc, run_id=run_id, started_at=leader_started,
                                             group=proc.pid, allow=control, deny=control + ".no",
                                             member=member)
        return proc.poll(), bool(complete), []
    trace = os.path.join(os.path.realpath(expanded["area"]), "st.txt")
    outcome = seat_sandbox.complete_vps(backend=proc, trace_path=trace, argv=list(argv),
                                        cancelled_at=seat_sandbox._cancel_requested(run_id))
    return outcome.get("exit_code"), bool(outcome.get("complete")), list(outcome.get("diagnostics") or [])


def _stream_path():
    return os.path.join(_anjir_home(), "runner", "mac-stream.ndjson")


def _mac_observer(conn, source, run_id):
    """Spec §8: the Mac marker observation. It repeatedly ingests the retained stream to see the run's control
    event, drains 2 s after observing it, or at most 10 s without it, and never invents a marker."""
    def observe(_context):
        diagnostics = []
        start = _clock()
        while True:
            try:
                warnings = seat_reports.ingest_mac(conn, source) or []
            except BaseException as error:  # noqa: BLE001 -- a report failure is a warning, never a verdict
                diagnostics.append(f"ingest-failed: {error}")
                warnings = []
            for warning in warnings:
                if str(warning).startswith("marker-seen:") and run_id in str(warning):
                    drain_until = _clock() + 2.0
                    while _clock() < drain_until:
                        _sleep(seat_sandbox.COMPLETION_POLL)
                        try:
                            seat_reports.ingest_mac(conn, source)
                        except BaseException as error:  # noqa: BLE001
                            diagnostics.append(f"ingest-failed: {error}")
                    return {"marker_seen": True, "diagnostics": diagnostics}
            if _clock() - start >= seat_sandbox.COMPLETION_BOUND:
                return {"marker_seen": False, "diagnostics": diagnostics}
            _sleep(seat_sandbox.COMPLETION_POLL)
    return observe


def _finish_run(conn, payload, run_id, launch, inserted, connection, *, code, complete, expanded, backend,
                marker, diagnostics=None, spawned=True, pi_json=False, result=None):
    """Spec §8's tail: marker only after proven emptiness, the final ingestion, then `ended_at`."""
    warnings = list(diagnostics or [])
    marker_value = None
    if complete and spawned:
        trace = None
        observe = None
        if backend == seat_sandbox.MAC_BACKEND:
            observe = _mac_observer(conn, _stream_path(), run_id)
        else:
            trace = os.path.join(os.path.realpath(expanded["area"]), "st.txt")
        probe = seat_sandbox.marker_probe(expanded, backend, run_id, sys.executable, trace, observe=observe)
        marker_value = probe.get("result")
        warnings.extend(probe.get("diagnostics") or [])
        if backend == seat_sandbox.MAC_BACKEND:
            warnings.extend(seat_reports.ingest_mac(conn, _stream_path()) or [])
        else:
            warnings.extend(seat_reports.ingest_trace(conn, {
                "run_id": run_id, "trace_path": trace, "policy": expanded,
                "project_id": payload.get("project_id")}) or [])
    for warning in warnings:
        connection.diagnostic(f"anjir: seat-run: {warning}")
    # Spec §3: the row keeps the command's raw code and the error verdict a cancellation produces today, so the
    # recorded verdict and the client's `128 + first signal` return come from the same status rule.
    cancelled = connection.cancel_event.signal if connection.cancel_event.is_set() else None
    status = _status_of(code, cancelled)
    if pi_json:
        # PI-N1 §4: a managed Pi JSON run is classified by the fail-closed §4 rule on its raw log bytes, then
        # (only for `complete`) by the fresh result file. Every other run keeps the whole-log `log_verdict` scan.
        verdict, line = _pi_json_verdict(_read_bytes(launch["log"]), status, result, connection)
    elif result is not None and result[0]:
        # VERDICT-GUARD C3: a non-Pi-JSON run given a result-file pair is judged by that fresh report file alone;
        # the child's final chat text is never read. Without the pair, today's whole-log scan is unchanged.
        verdict, line = _report_verdict(status, result, connection)
    else:
        verdict, line = seat_runs.log_verdict(_read_log(launch["log"]), status)
    if complete:
        ended = _now()
        try:
            notice = _close_run(conn, run_id, ended, code, verdict, line, marker_value)
        except (OSError, sqlite3.Error) as error:
            # Spec §3: a reporting failure is a warning, never a change to the command's raw status. The row
            # stays active (containment 2 sees it) and the client still returns what the command returned.
            connection.diagnostic(f"anjir: seat-run {run_id} not finished in database: {error}")
        else:
            if notice:  # one diagnostic line when the competence append failed; the close itself committed
                connection.diagnostic(notice)
            connection.say(f"seat-run {run_id} end exit={code} verdict={verdict} "
                           f"minutes={(ended - inserted['started']) / 60:.1f}")
    else:
        connection.diagnostic(f"anjir: seat-run: {run_id} completion was not proved; the row stays active")
    try:
        connection.finish({"run_id": run_id, "exit_code": code, "status": status, "verdict": verdict})
    except OSError:
        pass  # the final frame is reporting only; the row was already closed above


def _read_log(path):
    try:
        with open(path, encoding="utf-8", errors="replace") as handle:
            return handle.read()
    except OSError:
        return ""

def _read_bytes(path):
    """PI-N1 §4: the raw log bytes exactly as the child wrote them; never a replacing decode."""
    try:
        with open(path, "rb") as handle:
            return handle.read()
    except OSError:
        return b""

def _result_root(root, cwd):
    """PI-N1 §4: a relative ROOT is anchored to the authorized run cwd, never the runner daemon's cwd."""
    if not isinstance(root, str) or not root or os.path.isabs(root):
        return root
    return os.path.join(cwd, root)

def _result_snapshot(root, relative):
    """PI-N1 §4: `(resolved path, initial hash, reason)` for one supplied result-file pair.

    `(path, None, None)` is initial absence: the file must then appear. `(None, None, reason)` is invalid
    evidence: a root that is not an existing writable directory, an absolute or escaping relative path, or an
    unreadable, non-regular or non-UTF-8 file. The runner never writes the result file, and absence stays
    distinguishable from unreadable.
    """
    if not isinstance(root, str) or not root:
        return (None, None, "the result root is not a path")
    if not isinstance(relative, str) or not relative:
        return (None, None, "the result file is not a relative path")
    if os.path.isabs(relative):
        return (None, None, f"result file {relative} is absolute; it must be relative to the root")
    real_root = os.path.realpath(root)
    if not os.path.isdir(real_root):
        return (None, None, f"result root {root} is not an existing directory")
    if not os.access(real_root, os.W_OK | os.X_OK):
        return (None, None, f"result root {real_root} is not writable")
    path = os.path.realpath(os.path.join(real_root, relative))
    if path != real_root and not path.startswith(real_root + os.sep):
        return (None, None, f"result file {relative} resolves outside {real_root}")
    if not os.path.exists(path):
        return (path, None, None)
    if not os.path.isfile(path):
        return (None, None, f"result file {path} is not a regular file")
    try:
        with open(path, "rb") as handle:
            data = handle.read()
    except OSError as error:
        return (None, None, f"result file {path} is unreadable: {error}")
    try:
        data.decode("utf-8")
    except UnicodeDecodeError:
        return (None, None, f"result file {path} is not UTF-8")
    return (path, hashlib.sha256(data).hexdigest(), None)

def _result_contained(root, path):
    """PI-N1 §4's post-run recheck: the reason the final result path is not a contained regular file."""
    if root is None or path is None:
        return "no result-file pair was supplied"
    real_root = os.path.realpath(root)
    real = os.path.realpath(path)
    if real != real_root and not real.startswith(real_root + os.sep):
        return f"the result file {path} resolves outside {real_root}"
    if not os.path.exists(real):
        return f"the result file {path} was not created"
    if not os.path.isfile(real):
        return f"the result file {path} is not a regular file"
    return None

def _fresh_text(path, initial_hash):
    """PI-N1 §4's freshness rule: the file's UTF-8 text when it is fresh, else None.

    Freshness is absence-then-creation or a changed content hash; an unchanged file is stale and supplies
    nothing. A non-regular, unreadable or non-UTF-8 final file is invalid evidence. The file is never written.
    """
    if path is None:
        return None
    try:
        if not stat.S_ISREG(os.stat(path).st_mode):
            return None
        with open(path, "rb") as handle:
            data = handle.read()
    except OSError:
        return None
    if initial_hash is not None and hashlib.sha256(data).hexdigest() == initial_hash:
        return None
    try:
        return data.decode("utf-8")
    except UnicodeDecodeError:
        return None


def _fresh_result(path, initial_hash):
    """PI-N1 §4: the last nonempty line of a fresh result file, or None (the Pi path's reader, unchanged)."""
    text = _fresh_text(path, initial_hash)
    if text is None:
        return None
    lines = [line for line in text.splitlines() if line.strip()]
    return lines[-1] if lines else None


def _report_verdict(status, result, connection):
    """VERDICT-GUARD C3: the run-bound verdict of a non-Pi-JSON launch given a result-file pair.

    The pair is then the only verdict evidence: a nonzero exit still records `error` (its line is kept), and a
    missing, stale, uncontained or unreadable file, or a first line with no verdict, records `none` with one
    diagnostic line on the caller's stderr. It reuses the Pi path's captured snapshot, containment recheck and
    freshness rule instead of a second copy of them, and never rewrites history.

    The caller evaluates this only for a supplied pair (`result[0]` true), so there is no unsupplied branch and
    `result` is unpacked directly.
    """
    _, root, path, initial_hash, reason = result
    if path is None:
        verdict, line = "none", None
        problem = reason or "the result file is unavailable"
    else:
        contained = _result_contained(root, path)
        fresh = None if contained else _fresh_text(path, initial_hash)
        verdict, line = seat_runs.first_line_verdict(fresh)
        if contained is not None:
            verdict, line = "none", None
            problem = contained
        elif fresh is None:
            verdict, line = "none", None
            problem = "no fresh result-file line"
        elif verdict == "none":
            line = None  # no verdict on that line, so the row records none with no verdict line
            problem = "the fresh result file has no verdict on its first nonempty line"
        else:
            problem = None
    if status != 0:
        # A nonzero exit is the raw status rule, exactly as the whole-log path applies it.
        return "error", line
    if problem is not None:
        connection.diagnostic(f"anjir: seat-run: result file evidence unavailable: {problem}")
    return verdict, line


def _pi_json_verdict(raw, status, result, connection):
    """PI-N1 §4: the run-bound verdict for one managed Pi JSON run; never raises, never rewrites history.

    The terminal classification is `pi_results.terminal_result` on the raw log bytes, and its exit/abort/error
    gates stay first. With no complete result-file pair the final text alone applies. A supplied pair is the
    only evidence: an invalid initial snapshot, an invalid final path/file, a stale (not fresh) file or a final
    nonempty line without a verdict records `none`, never the text. Disagreement exists only between two usable
    non-`none` verdicts, and records `none` with a diagnostic on the client's stderr, never in the log.
    """
    classification, verdict, line = pi_results.terminal_result(raw, status, ended=True)
    if classification != "complete":
        return verdict, line
    supplied, root, path, initial_hash, reason = result if result is not None else (False, None, None, None, None)
    if not supplied:
        # No complete result-file pair was requested: the final-text rule alone applies, as before.
        return verdict, line
    if path is None:
        connection.diagnostic(f"anjir: seat-run: result file evidence unavailable: "
                              f"{reason or 'the result file is unavailable'}")
        return "none", None
    contained = _result_contained(root, path)
    fresh = None if contained else _fresh_result(path, initial_hash)
    if contained is not None or fresh is None:
        connection.diagnostic("anjir: seat-run: result file evidence unavailable: "
                              f"{contained or 'no fresh result-file line'}")
        return "none", None
    file_verdict, file_line = seat_runs.log_verdict(fresh, 0)
    if file_verdict == "none":
        connection.diagnostic("anjir: seat-run: result file evidence unavailable: the fresh result file has "
                              "no verdict")
        return "none", None
    if verdict != "none" and verdict != file_verdict:
        connection.diagnostic(f"anjir: seat-run: final text verdict {verdict} disagrees with the fresh result "
                              f"file verdict {file_verdict}; recorded none")
        return "none", None
    return file_verdict, file_line


def _serve_request(conn):
    """The production handler: `handle_request` for one accepted connection."""
    handle_request(conn.request, conn.fds, conn.peer, conn)



def _prepare_dir(directory):
    """Spec §3: the socket directory is mode 0700 and owned by the uid; a symlink or foreign owner is an
    error, never an opportunistic replacement."""
    if os.path.islink(directory):
        raise AnjirError(f"endpoint directory {directory} is a symlink; refusing to use it", 2)
    expected = _expected_uid()
    if os.path.exists(directory):
        info = os.lstat(directory)
        if not stat.S_ISDIR(info.st_mode):
            raise AnjirError(f"endpoint directory {directory} is not a directory", 2)
        if info.st_uid != expected:
            raise AnjirError(f"endpoint directory {directory} owner uid {info.st_uid} is not {expected}", 2)
        if stat.S_IMODE(info.st_mode) != 0o700:
            os.chmod(directory, 0o700)
    else:
        os.makedirs(directory, mode=0o700, exist_ok=True)
        os.chmod(directory, 0o700)


def _acquire(handle, timeout=READY_TIMEOUT):
    """Acquire the startup flock within `timeout`; a waiter that never gets it raises instead of blocking.

    Spec §3 requires the flock to serialize startup. An unbounded wait would also keep a stopped launcher's
    thread alive forever, so the wait is bounded by the same 5-second readiness budget: exceeding it is an
    explicit error, never a silent hang.
    """
    deadline = time.time() + timeout
    while True:
        try:
            fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
            return
        except OSError as error:
            if time.time() > deadline:
                raise AnjirError(f"runner startup lock is held by another process after {timeout:g} seconds: "
                                 f"{error}", 2) from error
            time.sleep(POLL)


def _claim_endpoint(endpoint):
    """Stale-socket rule: replace a socket only under the lock after liveness fails; never remove a symlink,
    a non-socket or a live runner (spec §3)."""
    if os.path.islink(endpoint):
        raise AnjirError(f"endpoint {endpoint} is a symlink; refusing to replace it", 2)
    if not os.path.lexists(endpoint):
        return
    info = os.lstat(endpoint)
    if not stat.S_ISSOCK(info.st_mode):
        raise AnjirError(f"endpoint {endpoint} exists and is not a socket", 2)
    probe = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    try:
        probe.settimeout(0.5)
        probe.connect(endpoint)
    except OSError:
        os.unlink(endpoint)  # stale: the lock is held by the caller
    else:
        raise AnjirError(f"a runner is already serving {endpoint}", 2)
    finally:
        probe.close()


def _serve_connection(sock, handler, stop):
    fds = ()
    conn = None
    reader = None
    reader_stop = threading.Event()
    try:
        try:
            peer = peer_identity(sock)
            validate_peer(peer, _active_rows())
        except AnjirError as error:
            _log(f"runner: refused connection: {error}")
            return
        try:
            request, fds = recv_frame(sock, descriptors=None)
        except EOFError:
            return
        except AnjirError as error:
            _log(f"runner: refused frame: {error}")
            return
        if "response" in request:
            _log("runner: a response frame is not a request")
            return
        payload = request["payload"]
        needed = 3 if (request["verb"] == "run" and payload.get("mode") == "execute") else 0
        # Spec §3/§13: only an execute-mode seat carries descriptors; a PM registration, a refuse-mode request
        # and a cancel carry none.
        if len(fds) != needed:
            reason = f"expected {needed} descriptors, received {len(fds)}; extra or truncated descriptors are refused"
            _log(f"runner: refused request: {reason}")
            try:
                send_frame(sock, response_frame("refused", {"reason": reason}, request["request_id"]))
            except OSError:
                pass
            return
        conn = Connection(sock, peer, request, fds)
        reader = threading.Thread(target=_read_cancels, args=(conn, reader_stop), daemon=True)
        reader.start()
        try:
            handler(conn)
        except BaseException as error:  # noqa: BLE001 -- a handler bug must not kill the daemon
            _log(f"runner: handler failed: {error!r}")
            try:
                conn.finish({"run_id": conn.run_id, "exit_code": 126, "status": 2, "verdict": "error"})
            except OSError:
                pass
    finally:
        reader_stop.set()
        try:
            sock.shutdown(socket.SHUT_RDWR)
        except OSError:
            pass
        if reader is not None:
            reader.join(5)
        if conn is not None and conn.stdin is not None:
            try:
                conn.stdin.close()
            except OSError:
                pass
        close_fds(fds)
        try:
            sock.close()
        except OSError:
            pass


def _read_cancels(conn, reader_stop):
    """Read cancel frames for this connection only; a disconnect after acceptance sets cancellation."""
    while not reader_stop.is_set():
        try:
            frame, fds = recv_frame(conn.sock, descriptors=None)
        except EOFError:
            break
        except (AnjirError, OSError) as error:
            _log(f"runner: connection reader: {error}")
            break
        close_fds(fds)  # a cancel frame carries no descriptors
        if "response" in frame:
            _log("runner: a response frame is not a request")
            continue
        payload = frame["payload"]
        if conn.run_id is None or payload["run_id"] != conn.run_id:
            reason = (f"foreign connection cannot cancel run {payload['run_id']}")
            try:
                conn._reply("refused", {"reason": reason})
            except OSError:
                break
            continue
        conn.cancel_frames.append(payload["signal"])
        try:
            # The handler can return and trigger connection cleanup as soon as its
            # cancel event is set.  Acknowledge first so a late accepted cancel is
            # on the wire before that cleanup may close the socket (spec §3).
            conn._reply("cancelled", {"run_id": conn.run_id, "signal": payload["signal"]})
        except OSError:
            # A broken caller still cancels the connection-owned run; it merely
            # cannot observe the acknowledgement.
            conn.cancel_event.set(payload["signal"])
            break
        conn.cancel_event.set(payload["signal"])
    if not conn.finished:
        # Keep EOF observed while acceptance is still in flight: the committed row either takes the
        # no-spawn finalization path or a subsequently accepted run's watcher drains it as cancellation.
        conn.cancel_event.set(None)  # spec §3: connection loss is connection-owned cancellation


def _remove_own_identity(endpoint, pid, start, bound_inode):
    """Remove this serving instance's record and socket. The caller holds the startup flock.

    Spec §3: the flock serializes *startup*, so a stopping daemon drains its workers while a replacement may
    start and publish its own identity. An unconditional unlink here would erase a live replacement's record;
    the ownership check and the unlink therefore both run under the same lock. Ownership is proven by the socket
    this process bound: a replacement binds its own socket, so a different inode at the endpoint means this
    instance no longer owns the name and must remove neither it nor the record (the record names a serving
    instance, so a record still naming this pid/start under this instance's own socket is this instance's).
    """
    try:
        mine = os.lstat(endpoint).st_ino == bound_inode
    except OSError:
        mine = False  # the socket is gone: a newer owner's record, if any, is not ours to remove
    if not mine:
        return
    try:
        record = read_runner_record(endpoint)
    except AnjirError as error:
        _log(f"runner: leaving an unreadable record in place: {error}")
        record = None
    if (record or {}).get("pid") == pid and _same_start((record or {}).get("start"), start):
        _remove_record(endpoint)
    try:
        if os.lstat(endpoint).st_ino == bound_inode:
            os.unlink(endpoint)
    except OSError:
        pass


def serve(endpoint, handler, stop, *, lock=True):
    """Serve `handler` on `endpoint` until `stop.is_set()`. The handler is mandatory: there is no permissive
    default.

    Spec §3: the flock on `runner.lock` serializes *startup*, so it is held only until readiness is published
    (the socket is bound and `runner.json` names this process) and released immediately after: a live daemon that
    kept it would make every `ensure_runner` -- today every `pm-launch` -- fail after the 5-second bound.
    `lock` is `True` (take the startup flock here, bounded) or `False` (a fixture seam used only by the
    live-endpoint claim unit test; no CLI path reaches it). Shutdown cleanup takes the same lock again (bounded)
    and removes only the record and the socket this instance published, so a replacement that started during the
    worker drain keeps its identity.
    """
    endpoint = check_endpoint(endpoint)
    directory = os.path.dirname(endpoint)
    _prepare_dir(directory)
    handle = None
    if lock is True:
        handle = open(lock_path(endpoint), "ab")
        _acquire(handle)
    server = None
    threads = []
    pid = os.getpid()
    identity = None  # the (pid, start) this process published; cleanup removes nothing else
    bound_inode = None  # cleanup removes only the socket this process bound (never a newer server's)
    try:
        _claim_endpoint(endpoint)
        server = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        server.bind(endpoint)
        bound_inode = os.lstat(endpoint).st_ino
        os.chmod(endpoint, 0o600)
        server.listen(64)
        server.settimeout(0.2)
        identity = (pid, _start_epoch(pid))
        record = {"pid": pid, "start": identity[1], "protocol": PROTOCOL_VERSION, "endpoint": endpoint}
        digest = runner_code_digest()
        if digest is not None:
            record["code_digest"] = digest  # MP2 revision 4: the build a client compares its own build with
        _write_record(endpoint, record)
        if handle is not None:
            # Readiness is published: the startup flock has done its one job (spec §3) and must not stay held by
            # a live daemon, or every later `ensure_runner` would time out on it.
            fcntl.flock(handle, fcntl.LOCK_UN)
            handle.close()
            handle = None
        while not stop.is_set():
            try:
                client, _ = server.accept()
            except socket.timeout:
                continue
            except OSError:
                break
            thread = threading.Thread(target=_serve_connection, args=(client, handler, stop), daemon=True)
            thread.start()
            threads.append(thread)
    finally:
        if server is not None:
            try:
                server.close()
            except OSError:
                pass
        for thread in threads:
            thread.join(10)
        if bound_inode is not None:
            if handle is None:
                # Readiness was published, so the lock was released: take it again (bounded) for the ownership
                # check and the unlink. A lock that cannot be taken means a starter is mid-flight; leave both
                # names alone, and let that starter (or the next one) reclaim them under the lock.
                try:
                    handle = open(lock_path(endpoint), "ab")
                    _acquire(handle)
                except (AnjirError, OSError) as error:
                    _log(f"runner: shutdown cleanup skipped, startup lock busy: {error}")
                    handle = None
            if handle is not None and identity is not None:
                _remove_own_identity(endpoint, identity[0], identity[1], bound_inode)
        if handle is not None:
            try:
                fcntl.flock(handle, fcntl.LOCK_UN)
            finally:
                handle.close()


# ---------------------------------------------------------------------------------------------------------
# Task 12 (R14, AC11): PM lifetimes -- register, monitor, recover, close (spec §13)
#
# A PM is not a seat: no descriptors cross the socket, no seat tag is set, no seat log or self-test exists, and
# the harness keeps the launcher's terminal because the launcher `exec`s the backend in place. The runner owns
# the row: it derives the peer pid/start identity from the kernel, allocates the run id and area, expands the PM
# list, writes the immutable profile and returns the backend argv prefix the launcher applies itself. It then
# watches the registered pid and closes the row after ingestion when that pid ends; a runner restart recovers
# every still-live row from the persisted ledgers by stored pid/start identity.
# ---------------------------------------------------------------------------------------------------------

PM_POLL = 0.05  # how often a PM monitor re-checks its registered start identity
_pm_monitors = {}
_pm_monitors_lock = threading.Lock()


def _pm_argv_prefix(expanded, run_id, argv, project, platform, capabilities=None):
    """The backend argv prefix the launcher applies to its own terminal (spec §13).

    Mac: `/usr/bin/sandbox-exec -f <area>/seat.sb --`; VPS: the full `bwrap ... strace ... -o <area>/st.txt --`
    shape of spec §7. The trace lives at `<area>/st.txt`, never a fabricated log pointer, and the launcher
    appends the harness argv after the returned prefix. No seat report tag, no control-literal allow.
    """
    if platform == "darwin":
        profile = seat_sandbox.write_profile(
            expanded, project, run_id,
            seat_sandbox.mac_profile(expanded, run_id, seat_sandbox.control_path(expanded, run_id), pm=True))
        return [seat_sandbox.SANDBOX_EXEC, "-f", profile, "--"], profile
    trace = os.path.join(os.path.realpath(expanded["area"]), "st.txt")
    names = list(capabilities if capabilities is not None else seat_sandbox.vps_capabilities())
    # The prefix ends at spec §7's `--`: the launcher appends the harness argv it will exec itself, so the
    # returned prefix never carries a second copy of it.
    return seat_sandbox.vps_argv(expanded, [], trace, names, pm=True), None


def _pm_project(payload):
    """Spec §13/§4: the canonical git-root project of a PM registration, or a refusal.

    The PM runs in its own main repository or worktrees root, so `project_root` must be that git root and
    `sessions.project_id` of it must equal the supplied id. A plain export, projectless checkout or mismatched
    id is a hard refusal: the PM launcher is not a place to guess an identity.
    """
    root = os.path.realpath(payload["project_root"])
    if not os.path.isdir(root):
        raise AnjirError(f"project_root {payload['project_root']} is not a directory", 2)
    top = seat_sandbox.git_root(root)
    if top is None or os.path.realpath(top) != root:
        raise AnjirError(f"project_root {payload['project_root']} is not a git-root work tree", 2)
    project = sessions.project_id(root)
    if project is None:
        raise AnjirError(f"project_root {root} has no project identity", 2)
    if project != payload["project_id"]:
        raise AnjirError(f"project id {payload['project_id']!r} is not the project of {root} "
                         f"({project!r})", 2)
    # The PM runs in its own project: a launcher cwd outside the git root falls back to that root, so a PM
    # never receives a writable grant for an unrelated directory the operator happened to start it from.
    cwd = os.path.realpath(payload["cwd"])
    if cwd != root and not cwd.startswith(root.rstrip("/") + "/"):
        cwd = root
    worktrees = os.path.realpath(payload["worktrees_root"])
    if not os.path.isdir(worktrees):
        raise AnjirError(f"worktrees_root {payload['worktrees_root']} is not a directory", 2)
    return project, root, cwd, worktrees


def _pm_ledger(payload, uid):
    """Spec §4's storage rules for a PM ledger: same shape as a seat's, without the seat-grant exclusion.

    A PM's own list is wider than a seat's, so the exclusion is computed from the PM grants: a ledger inside
    the PM's own writable grants would be a ledger the PM could rewrite.
    """
    path = payload.get("db_path")
    if not isinstance(path, str) or not os.path.isabs(path):
        raise _storage_error(f"ledger {path!r} must be an absolute path")
    canonical = os.path.realpath(path)
    if canonical != os.path.abspath(path):
        raise _storage_error(f"ledger {path} resolves through a symlink to {canonical}")
    if os.path.lexists(path):
        info = os.lstat(path)
        if stat.S_ISLNK(info.st_mode):
            raise _storage_error(f"ledger {path} is a symlink; a shared ledger is never followed")
        if not stat.S_ISREG(info.st_mode):
            raise _storage_error(f"ledger {path} is not a regular file")
        owner = _owner_uid(path)
        if owner != uid:
            raise _storage_error(f"ledger {path} is owned by uid {owner}, not {uid}")
    else:
        parent = os.path.dirname(path) or "."
        if not os.path.isdir(parent):
            raise _storage_error(f"database directory {parent} does not exist")
        owner = _owner_uid(parent)
        if owner != uid:
            raise _storage_error(f"database directory {parent} is owned by uid {owner}, not {uid}")
        if not os.access(parent, os.W_OK | os.X_OK):
            raise _storage_error(f"database directory {parent} is not writable by uid {uid}")
    return canonical


def _pm_insert(conn, payload, run_id, *, project, area, expanded, platform, peer, started):
    """Spec §11/§13: one open `kind=pm-session` row with `slice=''`, `phase=''`, `seat='project-manager'` (ROSTER
    R3: rows an older build wrote say `pm` and stay recognized by `_is_pm`), `log=''`.

    `command` is the harness basename, never the full argv; the model is the supplied one or `unknown`. The
    row's `write_list_hash`/`write_list_json` are the expanded PM policy (no environment values), so a later
    containment query can classify the PM's reports against the policy that was in force.
    """
    command = os.path.basename(payload["argv"][0])
    model = payload.get("model") or "unknown"
    columns = {
        "id": run_id, "slice": "", "phase": "", "seat": "project-manager", "model": model, "project_id": project,
        "command": command, "cwd": os.path.realpath(payload["cwd"]), "log": "", "started_at": started,
        "kind": PM_KIND, "sandbox_backend": (seat_sandbox.MAC_BACKEND if platform == "darwin"
                                             else seat_sandbox.VPS_BACKEND),
        "host_platform": platform, "write_list_hash": seat_sandbox.policy_hash(expanded),
        "write_list_json": json.dumps(expanded, sort_keys=True, separators=(",", ":")),
        "run_area": os.path.realpath(area), "runner_pid": os.getpid(), "leader_pid": int(peer[0]),
        "leader_started_at": float(peer[2]),
    }
    names = list(columns)
    with db.tx(conn):
        conn.execute(f"INSERT INTO seat_runs({', '.join(names)}) VALUES({', '.join('?' for _ in names)})",
                     tuple(columns[name] for name in names))
    return columns


def register_pm(payload, peer):
    """Spec §13: prepare the PM area/profile, record its lifetime and return the backend argv prefix.

    Order: validate the storage, register the served ledger, validate the project, allocate the area, expand
    the PM list, write the profile and insert the open row. No descriptor, pid, area or run id is accepted from
    the caller: the peer identity is the kernel's, and the row/area/profile/marker share one generated run id.
    Returns exactly `{run_id, area, profile_path, sandbox_backend, write_list_hash, argv_prefix}`.
    """
    uid = _expected_uid()
    ledger = _pm_ledger(payload, uid)
    seat_reports.register_database(_anjir_home(), ledger)
    project, root, cwd, worktrees = _pm_project(payload)
    platform = _platform()
    harness = seat_sandbox.validate_pm_harness(payload["argv"], payload.get("env") or {})
    run_id = "r-" + uuid.uuid4().hex[:12]
    policy = seat_sandbox.load_policy()
    area = seat_sandbox.area_path(project, run_id, platform)
    expanded = seat_sandbox.expand_policy(policy, harness=harness, platform=platform, home=_home(), uid=uid,
                                          cwd=cwd, project_id=project, area=area, main_repo=root,
                                          worktrees=worktrees, pm=True)
    allocate_area(project, run_id, platform)
    seat_sandbox.provision_grants(expanded)
    capabilities = None
    if platform != "darwin":
        capabilities = seat_sandbox.vps_capabilities()
    prefix, profile = _pm_argv_prefix(expanded, run_id, payload["argv"], project, platform, capabilities)
    started = _now()
    conn = db.connect(ledger)
    try:
        _pm_insert(conn, payload, run_id, project=project, area=area, expanded=expanded,
                   platform=platform, peer=peer, started=started)
    finally:
        conn.close()
    _start_pm_monitor(run_id, int(peer[0]), float(peer[2]), _anjir_home())
    return {"run_id": run_id, "area": os.path.realpath(area), "profile_path": profile,
            "sandbox_backend": (seat_sandbox.MAC_BACKEND if platform == "darwin" else seat_sandbox.VPS_BACKEND),
            "write_list_hash": seat_sandbox.policy_hash(expanded), "argv_prefix": prefix}


def _close_pm_row(conn, run_id, ended):
    """Spec §13: close one PM row. A private seam, so the ordered `ingest -> close` edge is observable."""
    with db.tx(conn):
        conn.execute("UPDATE seat_runs SET ended_at=? WHERE id=?", (ended, run_id))


def _pm_ingest(ledger, run_id, platform, anjir_home):
    """Spec §13: the PM's own platform ingestion, after identity termination and before `ended_at`.

    Mac: the runner's retained stream. VPS: the PM's own `<area>/st.txt`. A reporting failure is a warning,
    never a reason to keep a dead PM alive.
    """
    warnings = []
    try:
        conn = db.connect(ledger)
    except (OSError, sqlite3.Error, AnjirError) as error:
        return [f"pm-report-unavailable: ledger {ledger} is unreadable: {error}"]
    try:
        row = conn.execute("SELECT run_area, project_id, write_list_json FROM seat_runs WHERE id=?",
                           (run_id,)).fetchone()
        if row is None:
            return [f"pm-report-unavailable: run {run_id} is not in {ledger}"]
        if platform == "darwin":
            warnings.extend(seat_reports.ingest_mac(conn, os.path.join(anjir_home, "runner",
                                                                      "mac-stream.ndjson")) or [])
        else:
            try:
                policy = json.loads(row["write_list_json"] or "{}")
            except ValueError:
                policy = {}
            warnings.extend(seat_reports.ingest_trace(conn, {
                "run_id": run_id, "trace_path": os.path.join(row["run_area"], "st.txt"),
                "policy": policy, "project_id": row["project_id"], "cwd": None}) or [])
    except (OSError, sqlite3.Error) as error:
        warnings.append(f"pm-report-failed: {error}")
    finally:
        conn.close()
    return warnings


def _finish_pm(run_id, ledger, platform, anjir_home):
    """Close one dead PM row: ingest first, then `ended_at` (spec §13's ordering)."""
    for warning in _pm_ingest(ledger, run_id, platform, anjir_home):
        _log(f"runner: pm {run_id}: {warning}")
    try:
        conn = db.connect(ledger)
    except (OSError, sqlite3.Error, AnjirError) as error:
        _log(f"runner: pm {run_id}: cannot close its row: {error}")
        return
    try:
        _close_pm_row(conn, run_id, _now())
    except (OSError, sqlite3.Error) as error:
        _log(f"runner: pm {run_id}: cannot close its row: {error}")
    finally:
        conn.close()


def _start_pm_monitor(run_id, pid, start, anjir_home, ledger=None, platform=None):
    """Watch one registered PM pid and close its row when it ends (spec §13). Idempotent per run id."""
    with _pm_monitors_lock:
        existing = _pm_monitors.get(run_id)
        if existing is not None and existing.is_alive():
            return existing
        stop = threading.Event()
        thread = threading.Thread(target=_pm_watch, args=(run_id, pid, start, anjir_home, ledger, platform, stop),
                                  name=f"pm-{run_id}", daemon=True)
        thread._pm_stop = stop  # the bounded shutdown/stop seam `_stop_pm_monitors` uses
        _pm_monitors[run_id] = thread
        thread.start()
        return thread


def _pm_watch(run_id, pid, start, anjir_home, ledger, platform, stop):
    """Poll the registered start identity; when it is gone, ingest and close, then release this monitor slot."""
    try:
        while not stop.is_set():
            try:
                live = _start_epoch(pid)
            except (OSError, TypeError, ValueError):
                live = None
            if live is None or not _same_start(start, live):
                break
            stop.wait(PM_POLL)
        if not stop.is_set():
            _finish_pm(run_id, ledger or _pm_row_ledger(run_id), platform or _platform(), anjir_home)
    finally:
        with _pm_monitors_lock:
            if _pm_monitors.get(run_id) is threading.current_thread():
                _pm_monitors.pop(run_id, None)


def _pm_row_ledger(run_id):
    """The ledger of one registered PM row, from the served-database list (spec §9)."""
    for path in _served_databases():
        try:
            conn = db.connect(path, readonly=True, timeout=2)
        except (OSError, sqlite3.Error, AnjirError):
            continue
        try:
            if conn.execute("SELECT 1 FROM seat_runs WHERE id=?", (run_id,)).fetchone() is not None:
                return path
        except sqlite3.Error:
            continue
        finally:
            conn.close()
    return None


def recover_pm_sessions(anjir_home):
    """Spec §13: on daemon start, recover every still-open PM row from the persisted ledgers.

    A row is closed only when its stored pid/start identity is gone (ingest first, then `ended_at`); a live
    identity gets exactly one resumed monitor, keyed by run id, so a second recovery adds no second watcher and
    never closes a live PM. A row whose ledger became unreadable is left open with a diagnostic, never guessed.
    """
    recovered = []
    for ledger in _served_databases():
        try:
            conn = db.connect(ledger, readonly=True, timeout=2)
        except (OSError, sqlite3.Error, AnjirError) as error:
            _log(f"runner: cannot recover PM rows from {ledger}: {error}")
            continue
        try:
            rows = [dict(row) for row in conn.execute(
                "SELECT id, leader_pid, leader_started_at, host_platform FROM seat_runs"
                " WHERE kind=? AND ended_at IS NULL ORDER BY started_at, id", (PM_KIND,))]
        except sqlite3.Error as error:
            _log(f"runner: cannot read PM rows from {ledger}: {error}")
            continue
        finally:
            conn.close()
        for row in rows:
            pid, start = row.get("leader_pid"), row.get("leader_started_at")
            platform = row.get("host_platform") or _platform()
            try:
                live = _start_epoch(pid)
            except (OSError, TypeError, ValueError):
                live = None
            if live is None or not _same_start(start, live):
                _finish_pm(row["id"], ledger, platform, anjir_home)
                recovered.append(row["id"])
                continue
            _start_pm_monitor(row["id"], int(pid), float(start), anjir_home, ledger=ledger, platform=platform)
            recovered.append(row["id"])
    return recovered


def _stop_pm_monitors(timeout=5):
    """Stop and join every PM monitor this process started (a bounded test/daemon-shutdown helper)."""
    with _pm_monitors_lock:
        threads = list(_pm_monitors.values())
        _pm_monitors.clear()
    for thread in threads:
        thread_stop = getattr(thread, "_pm_stop", None)
        if thread_stop is not None:
            thread_stop.set()
    for thread in threads:
        thread.join(timeout)
    return threads


# ---------------------------------------------------------------------------------------------------------
# Client and launcher (spec §3)
# ---------------------------------------------------------------------------------------------------------

def connect_runner(endpoint=None):
    """Connect to the runner endpoint; an unreachable runner is an error, never a local fallback."""
    endpoint = check_endpoint(endpoint or default_endpoint())
    sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    try:
        sock.settimeout(READY_TIMEOUT)
        sock.connect(endpoint)
        # The readiness budget applies only to connecting. An accepted run has no client-side deadline:
        # commands may legitimately remain silent longer than READY_TIMEOUT before their finished frame.
        sock.settimeout(None)
    except OSError as error:
        sock.close()
        raise AnjirError(f"runner unreachable at {endpoint}: {error}", 2) from error
    return sock


def _daemon_argv(python, endpoint):
    """Return the detached daemon command (spec §3: `python -B -m anjirlib.core.seat_runner`).

    Each daemon takes the endpoint startup flock itself in `serve`; launchers never pass lock descriptors to
    children. Tests may replace `python` with their fixture wrapper, but retain this product argv shape.
    """
    return [python, "-B", "-m", "anjirlib.core.seat_runner", "--serve", endpoint]


def ensure_runner(*, python, anjir_home, endpoint=None):
    """Spec §3: flock-serialized start/reuse of one uid-wide runner, with a 5-second readiness bound.

    A live identity is reused; a stale socket is replaced only while the lock is held; an unexpected owner,
    symlink, non-socket or protocol mismatch is an error.

    This launcher holds the flock only for record/liveness and stale-socket decisions, then releases it before
    spawning. Each child takes the flock itself for its bounded claim/bind/listen/record section, so a stalled
    child cannot retain its launcher's lock after this caller times out.
    """
    endpoint = check_endpoint(endpoint or default_endpoint())
    directory = os.path.dirname(endpoint)
    _prepare_dir(directory)
    _ensure_recorder(anjir_home)  # spec §3/§9: the Mac recorder exists before the daemon starts or is reused
    handle = open(lock_path(endpoint), "ab")
    _acquire(handle)  # serializes startup, bounded; released only after readiness
    try:
        record = read_runner_record(endpoint)
        if record is not None:
            if record.get("protocol") != PROTOCOL_VERSION:
                raise AnjirError(f"runner protocol {record.get('protocol')!r} at {endpoint} does not match "
                                 f"{PROTOCOL_VERSION}; refusing to run old and new daemons together", 2)
            if record.get("endpoint") != endpoint:
                raise AnjirError(f"runner record at {endpoint} names a different endpoint "
                                 f"{record.get('endpoint')!r}", 2)
            if _alive(record.get("pid")) and _same_start(record.get("start"), _safe_start(record.get("pid"))):
                return connect_runner(endpoint)
            _log(f"runner: replacing a dead runner pid={record.get('pid')} at {endpoint}")
        _claim_endpoint(endpoint)
        _remove_record(endpoint)  # readiness must see the new daemon's identity, never the replaced one
    finally:
        fcntl.flock(handle, fcntl.LOCK_UN)
        handle.close()

    log_dir = os.path.join(anjir_home, "runner")
    os.makedirs(log_dir, mode=0o700, exist_ok=True)
    log = open(os.path.join(log_dir, LOG_NAME), "ab")
    # `-m` otherwise searches the child's cwd first.  Anchor it to the package this caller actually imported,
    # rather than assuming an installed package or deriving anything from cwd.
    source_tree = os.path.dirname(os.path.abspath(anjirlib.__file__))
    source_tree = os.path.dirname(source_tree)
    try:
        subprocess.Popen(_daemon_argv(python, endpoint), stdin=subprocess.DEVNULL,
                         stdout=log, stderr=subprocess.STDOUT, start_new_session=True, close_fds=True,
                         cwd=source_tree)
    finally:
        log.close()
    deadline = time.time() + READY_TIMEOUT
    while time.time() < deadline:
        if os.path.exists(endpoint) and read_runner_record(endpoint) is not None:
            try:
                return connect_runner(endpoint)
            except AnjirError:
                pass
        time.sleep(POLL)
    raise AnjirError(f"runner at {endpoint} did not become ready within {READY_TIMEOUT:g} seconds", 2)


def _ensure_recorder(anjir_home):
    """Spec §3/§9: `ensure_runner` on Mac calls `ensure_mac_recorder(anjir_home)` before daemon start/reuse.

    It runs on **both** branches (a fresh start and a reuse), because a runner restart or an upgrade never kills
    the stream and a missing recorder must be restarted even when the daemon is already live. The VPS has no
    `log stream`; the backend module therefore asks the platform, and a recorder failure is a launch failure,
    never a silent skip. A private seam, so every unit test patches it and no test starts `log stream`.
    """
    if _platform() != "darwin":
        return None
    return seat_reports.ensure_mac_recorder(anjir_home)


def _safe_start(pid):
    try:
        return _start_epoch(pid)
    except (OSError, TypeError, ValueError):
        return None


def main(argv=None):
    """The private daemon entrypoint (spec §3): `python -B -m anjirlib.core.seat_runner --serve ENDPOINT`.

    `--anjir-home HOME` names the **user home** of the installation, not its anjir directory: the daemon's
    anjir home -- the served-ledger list, the recorder stream and the deployment status it reads -- is
    `HOME/.anjir`, exactly what `_anjir_home()` resolves from `_home()` ("The installation's home directory",
    which PM policy expansion also uses). The recorder has its own `--anjir-home` (`seat_reports`) with the
    other convention: that one takes the anjir directory itself. This runner flag is a QA/test seam -- the
    production spawn (`_daemon_argv`) passes no such flag, so a daemon started on a user's behalf resolves that
    user's own home. Before readiness the daemon loads `runner/databases.json` and recovers every still open PM
    row (spec §13: "load runner/databases.json then call recover_pm_sessions(anjir_home) before publishing
    readiness"). No CLI import, no service.
    """
    args = list(sys.argv[1:] if argv is None else argv)
    endpoint, home = None, None
    i = 0
    while i < len(args):
        if args[i] == "--serve" and i + 1 < len(args):
            endpoint = args[i + 1]
            i += 2
        elif args[i] == "--anjir-home" and i + 1 < len(args):
            home = args[i + 1]
            i += 2
        elif args[i].startswith("--anjir-home="):
            home = args[i].split("=", 1)[1]
            i += 1
        else:
            endpoint = None
            break
    if endpoint is None:
        print("usage: python -B -m anjirlib.core.seat_runner --serve ENDPOINT [--anjir-home USER_HOME]\n"
              "       --anjir-home names the installation's user home; the daemon uses USER_HOME/.anjir",
              file=sys.stderr)
        return 2
    if home is not None:
        global _home
        _home = lambda: home  # noqa: E731 -- the daemon's installation home, fixed for its lifetime
    stop = threading.Event()
    try:
        _served_databases()  # spec §13: load the persisted served-database list first
        recover_pm_sessions(_anjir_home())  # ... then recover registered PM lifetimes, before readiness
        serve(endpoint, _serve_request, stop)
    except KeyboardInterrupt:
        stop.set()
    finally:
        _stop_pm_monitors(5)
    return 0


if __name__ == "__main__":
    sys.exit(main())
