"""PI-N1 §3 (R2, R3): `anjir operation --request -` — the one-request JSON edge to the operation registry.

The extension's only Python entry point. It reads exactly one UTF-8 JSON request from stdin, resolves the
caller identity in Python (`identity.from_env(conn, inherited_env)`, never from the request), enforces the
PI-N1 operation allow-list and the registry's own input schema, and writes exactly one JSON response plus LF
to stdout. Diagnostics go to stderr only.

The edge never creates or migrates a database. The served state file is opened read-write (`mode=rw`) only
after it exists and is readable; an old state version, or a missing/unmigrated sibling `config.db`, is
refused as CORE_UNAVAILABLE/4 with a named reason; `db.connect` (the creating/migrating path) is never
called, so a missing installation stays missing and no marker, parent directory or store appears.

The request is decoded from its bytes as strict UTF-8 (the edge reads the raw `sys.stdin.buffer`, not its
text view): a surrogateescape text view would carry invalid input bytes into the response. The parsed
request is also required to be free of lone surrogates, and the response line is encoded strictly before it
is written, so no request content can make the one response unencodable or leave stdout without exactly one
UTF-8 line.
"""
import json
import os
import sqlite3
import urllib.parse

import anjirlib.api.http  # noqa: F401  the same registration set `anjir serve --schema` publishes
import anjirlib.api.registry as registry
import anjirlib.core.db as db
import anjirlib.core.identity as identity
import anjirlib.core.paths as paths
from anjirlib.core.errors import AnjirError
from anjirlib.core.roster import RosterError

ALLOWED_READS = ("health", "roster", "sessions", "whoami", "handoffs_list")
ALLOWED_WRITES = ("wrap", "claim", "handover_offer", "handover_accept", "handover_cancel")

API_VERSION = registry.API_VERSION
REQUEST_KEYS = ("api_version", "operation", "args")
CONNECT_TIMEOUT = 10  # the existing reader's bounded wait, unchanged
CONFIG_SCHEMA = 1  # the served sibling config.db version `config_store` owns

INVALID_REQUEST = "INVALID_REQUEST"
DOMAIN_REFUSED = "DOMAIN_REFUSED"
CORE_UNAVAILABLE = "CORE_UNAVAILABLE"
EXIT_CODES = {INVALID_REQUEST: 2, DOMAIN_REFUSED: 3, CORE_UNAVAILABLE: 4}
FIX = "run any anjir command outside the sandbox once"


def _error(code, message, details=None):
    return {"code": code, "message": message, "details": {} if details is None else details}


def _failure(code, message, details=None):
    """(document, exit code) for one closed failure envelope."""
    return {"api_version": API_VERSION, "ok": False, "error": _error(code, message, details)}, EXIT_CODES[code]


def _serialize(document):
    """The one response line, encoded strictly before any byte is written: a document that cannot encode as
    UTF-8 can neither reach stdout nor leave a partial response behind."""
    text = json.dumps(document, ensure_ascii=False) + "\n"
    text.encode("utf-8")
    return text


def _write(stdout, text):
    stdout.write(text)
    stdout.flush()


def _surrogate_free(value):
    """True when no string in the request value carries a lone surrogate (an unencodable code point)."""
    if isinstance(value, str):
        return not any(0xD800 <= ord(char) < 0xE000 for char in value)
    if isinstance(value, dict):
        return all(_surrogate_free(key) and _surrogate_free(item) for key, item in value.items())
    if isinstance(value, list):
        return all(_surrogate_free(item) for item in value)
    return True


def _reject_constant(token):
    """`NaN`/`Infinity`/`-Infinity` are Python extensions, not JSON numbers: refused at the JSON boundary."""
    raise ValueError(f"the JSON constant {token} is not a JSON number")


def _uri(path, mode):
    """A URI-safe file URI: the lexical absolute path is percent-encoded before the open mode."""
    return "file:" + urllib.parse.quote(os.path.abspath(path), safe="/") + "?mode=" + mode


def _parse_request(stdin, request):
    """(refusal, name, args, op): the request refused as INVALID_REQUEST/DOMAIN_REFUSED, or one allowed op."""
    if request != "-":
        return (INVALID_REQUEST, f"operation: --request only reads the one request on stdin ('-')"), None, None, None
    stream = getattr(stdin, "buffer", None)  # the real CLI's raw bytes, never its surrogateescape text view
    try:
        raw = (stdin if stream is None else stream).read()
    except (OSError, UnicodeDecodeError) as error:
        return (INVALID_REQUEST, f"operation: the request cannot be read: {error}"), None, None, None
    if isinstance(raw, bytes):
        try:
            raw = raw.decode("utf-8")
        except UnicodeDecodeError:
            return (INVALID_REQUEST, "operation: the request is not UTF-8"), None, None, None
    text = raw.strip()
    if not text:
        return (INVALID_REQUEST, "operation: the request is empty"), None, None, None
    try:
        document, end = json.JSONDecoder(parse_constant=_reject_constant).raw_decode(text)
    except ValueError as error:
        return (INVALID_REQUEST, f"operation: malformed JSON: {error}"), None, None, None
    if text[end:].strip():
        return (INVALID_REQUEST, "operation: extra input after the one request"), None, None, None
    if not isinstance(document, dict):
        return (INVALID_REQUEST, "operation: the request must be a JSON object"), None, None, None
    if not _surrogate_free(document):  # a JSON escape can carry one, so the parsed value is checked too
        return (INVALID_REQUEST, "operation: the request contains an unpaired surrogate"), None, None, None
    if tuple(sorted(document)) != tuple(sorted(REQUEST_KEYS)):
        return (INVALID_REQUEST, f"operation: the request must have exactly the keys {list(REQUEST_KEYS)}"), \
            None, None, None
    version = document["api_version"]
    if isinstance(version, bool) or not isinstance(version, int) or version != API_VERSION:
        return (INVALID_REQUEST, f"operation: api_version must be the integer {API_VERSION}"), None, None, None
    name = document["operation"]
    if not isinstance(name, str) or not name:
        return (INVALID_REQUEST, "operation: operation must be a nonempty string"), None, None, None
    args = document["args"]
    if not isinstance(args, dict):
        return (INVALID_REQUEST, "operation: args must be a JSON object"), None, None, None
    op = registry.get(name)
    if op is None:
        return (INVALID_REQUEST, f"operation: unknown operation {name!r}"), None, None, None
    if name not in ALLOWED_READS and name not in ALLOWED_WRITES:
        return (DOMAIN_REFUSED, f"operation: {name!r} is not an allow-listed operation"), None, None, None
    errors = registry.check(op.input, args)
    if errors:
        return (INVALID_REQUEST, f"operation: {name}: " + "; ".join(errors)), None, None, None
    if "cwd" in op.input.get("properties", {}) and "cwd" in args:
        given = args["cwd"]
        if not isinstance(given, str) or os.path.realpath(given) != os.path.realpath(os.getcwd()):
            return (INVALID_REQUEST, "operation: cwd must be the caller's cwd"), None, None, None
    return None, name, args, op


def _check_config(conn):
    """A refusal when the sibling config.db is missing or not migrated; it is read once, read-only, and
    closed before any operation body runs."""
    path = paths.config_file(conn)
    if path is None or not os.path.exists(path):
        return (CORE_UNAVAILABLE, "anjir database unavailable: config.db is missing",
                {"reason": f"config.db missing beside the served state file: {path}"})
    try:
        config = sqlite3.connect(db.readonly_uri(path), uri=True, timeout=CONNECT_TIMEOUT,
                                 isolation_level=None)
    except (sqlite3.Error, OSError) as error:
        return (CORE_UNAVAILABLE, "anjir database unavailable: config.db is unreadable",
                {"reason": f"config.db unreadable: {type(error).__name__}: {error}"})
    try:
        version = config.execute("PRAGMA user_version").fetchone()[0]
    except sqlite3.Error as error:
        return (CORE_UNAVAILABLE, "anjir database unavailable: config.db is unreadable",
                {"reason": f"config.db unreadable: {type(error).__name__}: {error}"})
    finally:
        config.close()
    if version != CONFIG_SCHEMA:
        return (CORE_UNAVAILABLE, "anjir database unavailable: config.db is not migrated",
                {"reason": f"config.db unmigrated: schema version {version}, expected {CONFIG_SCHEMA}; {FIX}"})
    return None


def _open_state(env):
    """(conn, refusal): the existing served state file, readiness checked, never created or migrated."""
    try:
        state = db.db_path()
    except AnjirError as error:
        return None, (CORE_UNAVAILABLE, "anjir database unavailable: the served state path is invalid",
                      {"reason": str(error)})
    if not state or state == ":memory:":
        return None, (CORE_UNAVAILABLE, "anjir database unavailable: there is no served state file",
                      {"reason": ":memory:" if state else "no served state file"})
    if not os.path.exists(state):
        return None, (CORE_UNAVAILABLE, "anjir database unavailable: the served state file is missing",
                      {"reason": f"state database missing: {state}"})
    if not os.access(state, os.R_OK):
        return None, (CORE_UNAVAILABLE, "anjir database unavailable: the served state file is not readable",
                      {"reason": f"state database unreadable: {state}"})
    try:
        conn = sqlite3.connect(_uri(state, "rw"), uri=True, timeout=CONNECT_TIMEOUT, isolation_level=None)
    except (sqlite3.Error, OSError) as error:
        return None, (CORE_UNAVAILABLE, "anjir database unavailable: the served state file cannot be opened",
                      {"reason": f"state database unopenable: {type(error).__name__}: {error}"})
    conn.row_factory = sqlite3.Row
    try:
        version = conn.execute("PRAGMA user_version").fetchone()[0]
        if not isinstance(version, int) or version < db.SO_SCHEMA_2:
            conn.close()
            return None, (CORE_UNAVAILABLE, "anjir database unavailable: the served state file predates this command",
                          {"reason": f"state database schema version {version} is older than {db.SO_SCHEMA_2}; {FIX}"})
        refusal = _check_config(conn)
    except BaseException:
        conn.close()
        raise
    if refusal is not None:
        conn.close()
        return None, refusal
    return conn, None


def _paired_pi(ident):
    """A write caller: a registered session with a nonempty name that is a Pi session."""
    return (isinstance(ident, dict) and ident.get("principal") == "session" and ident.get("harness") == "pi"
            and isinstance(ident.get("name"), str) and ident.get("name") != "")


def _handle(stdin, stderr, env, request):
    refusal, name, args, op = _parse_request(stdin, request)
    if refusal is not None:
        return _failure(*refusal)
    conn, refusal = _open_state(env)
    if refusal is not None:
        return _failure(*refusal)
    try:
        ident = identity.from_env(conn, env)
        if op.kind == registry.WRITE and not _paired_pi(ident):
            return _failure(DOMAIN_REFUSED, f"operation: {name}: a write needs a registered Pi session")
        try:
            result = registry.call(name, conn, ident, args)
        except (ValueError, AnjirError, RosterError) as error:
            return _failure(DOMAIN_REFUSED, f"operation: {name}: {error}")
        return {"api_version": API_VERSION, "ok": True, "result": result}, 0
    finally:
        conn.close()


def main(stdin, stdout, stderr, env, request="-"):
    """Read one request, write one response plus LF, return the closed exit code (0/2/3/4)."""
    try:
        document, rc = _handle(stdin, stderr, env, request)
    except Exception as error:  # never a traceback, an exception repr or a request value on stdout
        stderr.write(f"anjir operation: internal error ({type(error).__name__})\n")
        document, rc = _failure(CORE_UNAVAILABLE, "operation: internal error", {"kind": type(error).__name__})
    try:
        text = _serialize(document)
    except (UnicodeEncodeError, ValueError):  # last guard: the response line is pure ASCII and always encodes
        stderr.write("anjir operation: the response cannot be encoded\n")
        document, rc = _failure(CORE_UNAVAILABLE, "operation: the response cannot be encoded")
        text = _serialize(document)
    _write(stdout, text)
    return rc
