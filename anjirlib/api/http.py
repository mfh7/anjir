"""`anjir serve` (foundation spec AD3/AD4/AD8): localhost HTTP over the operation registry.
The disk token grants reads and the event stream only; every write answers 403 until the principal slice (FA)."""
import fcntl, hmac, json, os, re, secrets, tempfile, threading, time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

from anjirlib.api import (ops_config, ops_core, ops_handoffs, ops_handover, ops_roster, ops_send,  # noqa: F401  ops_* register their operations
                       ops_records, ops_sessions, ops_views, registry)
from anjirlib.core import db, identity
import anjirlib.ui
from anjirlib.core.roster import RosterError

LOCAL_HOSTS = ("127.0.0.1", "localhost")
EVENTS_POLL_S = 0.5  # ponytail: polls max(events.id) every 0.5 s (spec AD4 rev 9); kqueue only if latency matters
HEARTBEAT_S = 15
UI_STATIC = os.path.join(os.path.dirname(anjirlib.ui.__file__), "static")  # read at request time (tests patch it)
ASSET_RE = re.compile(r"[A-Za-z0-9][A-Za-z0-9_-]*\.(js|css|woff2)")  # R5 (R3.1): fonts are token-free static too
UI_TYPES = {"js": "text/javascript; charset=utf-8", "css": "text/css; charset=utf-8",
            "woff2": "font/woff2"}
UI_CSP = ("default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self' 'unsafe-inline'; "
          "font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")  # R5, m5 literal
WRITE_REFUSED = "write operations need a paired principal (FA)"


def anjir_dir():
    return os.path.dirname(db.db_path())


def token_path():
    return os.path.join(anjir_dir(), "api-token")


def lock_path():
    return os.path.join(anjir_dir(), "serve.lock")


MIN_TOKEN_LEN = 32  # a token shorter than this is never valid (e.g. serve died between create and write)


def read_token(create=False):
    """The read token (AD3): mode 0600, rewritten only when missing or invalid (empty/short).
    Refused if group or others can read it, or (without create) if its content is invalid."""
    path = token_path()
    if create:
        os.makedirs(os.path.dirname(path), exist_ok=True)
        try:
            with open(path) as f:
                valid = len(f.read().strip()) >= MIN_TOKEN_LEN
        except FileNotFoundError:
            valid = False
        if not valid:
            d = os.path.dirname(path)
            fd, tmp = tempfile.mkstemp(dir=d)
            os.fchmod(fd, 0o600)
            with os.fdopen(fd, "w") as f:
                f.write(secrets.token_urlsafe(32))
            os.replace(tmp, path)  # atomic: a half-written file is never visible
    if os.stat(path).st_mode & 0o077:
        raise RuntimeError(f"{path} must be mode 0600 (chmod 600 {path})")
    with open(path) as f:
        token = f.read().strip()
    if len(token) < MIN_TOKEN_LEN:
        raise RuntimeError("api-token is invalid; restart `anjir serve` to replace it")
    return token


def acquire_lock():
    """One server per machine (AD3). Returns the open lock file; a second caller gets RuntimeError with the pid."""
    os.makedirs(anjir_dir(), exist_ok=True)
    f = open(lock_path(), "a+")
    try:
        fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except OSError:
        f.seek(0)
        pid = f.read().strip() or "?"
        f.close()
        raise RuntimeError(f"anjir serve is already running (pid {pid})")
    f.seek(0)
    f.truncate()
    f.write(str(os.getpid()))
    f.flush()
    return f


def server_state():
    """('running', pid), ('stopped', None) or ('unknown', reason), for doctor; never keeps the lock.
    Opens the lock read-only, so doctor works in a read-only ~/.anjir (the Codex sandbox)."""
    if not os.path.exists(lock_path()):
        return "stopped", None
    try:
        with open(lock_path(), "r") as f:
            try:
                fcntl.flock(f, fcntl.LOCK_SH | fcntl.LOCK_NB)
            except BlockingIOError:
                return "running", f.read().strip() or None
            fcntl.flock(f, fcntl.LOCK_UN)
    except OSError as e:
        return "unknown", str(e)
    return "stopped", None


MAX_BODY = 1 << 20  # 1 MB


class Handler(BaseHTTPRequestHandler):
    server_version = "anjir"
    timeout = 30  # socket timeout: a client that stalls cannot hold a thread forever

    def log_message(self, fmt, *args):  # quiet: the events table is the audit trail
        pass

    def _send(self, code, obj):
        body = json.dumps(obj, ensure_ascii=False).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("X-Content-Type-Options", "nosniff")
        try:
            self.end_headers()
            self.wfile.write(body)
        except OSError:
            pass  # the client went away mid-answer

    def _static(self, method, path):
        """R6: the only token-free routes. `path` is url.path, undecoded; nothing is joined to a file path
        before ASSET_RE.fullmatch, and no error body names a file path."""
        if method != "GET":
            return self._send(405, {"error": "method not allowed"})
        if path == "/ui":
            fname, ctype = "index.html", "text/html; charset=utf-8"
        else:
            name = path[len("/ui/assets/"):] if path.startswith("/ui/assets/") else ""
            m = ASSET_RE.fullmatch(name)
            if not m:
                return self._send(404, {"error": f"no route {path}"})
            fname, ctype = os.path.join("assets", name), UI_TYPES[m.group(1)]
        full = os.path.join(UI_STATIC, fname)
        body = None
        try:
            root = os.path.realpath(os.path.join(UI_STATIC, "assets" if fname != "index.html" else ""))
            real = os.path.realpath(full)
            if os.path.isfile(full) and os.path.dirname(real) == root:
                with open(real, "rb") as f:
                    body = f.read()
        except OSError:
            body = None
        if body is None:
            return self._send(404, {"error": f"no route {path}"})
        try:
            self.send_response(200)
            for k, v in (("Content-Type", ctype), ("Content-Length", str(len(body))), ("Cache-Control", "no-store"),
                         ("X-Content-Type-Options", "nosniff"), ("Referrer-Policy", "no-referrer"),
                         ("Content-Security-Policy", UI_CSP)):
                self.send_header(k, v)
            self.end_headers()
            self.wfile.write(body)
        except OSError:  # the client is gone
            pass

    def _route(self, method):
        url = urlparse(self.path)
        host = (self.headers.get("Host") or "").rsplit(":", 1)[0]
        if host not in LOCAL_HOSTS:  # DNS rebinding: only localhost names reach the API
            return self._send(403, {"error": "host not allowed"})
        if url.path == "/ui" or url.path.startswith("/ui/"):
            return self._static(method, url.path)
        got = self.headers.get("Authorization", "").encode("utf-8", "replace")
        if not hmac.compare_digest(got, f"Bearer {self.server.token}".encode()):
            return self._send(401, {"error": "missing or wrong bearer token"})
        parts = url.path.strip("/").split("/")
        if len(parts) != 2 or parts[0] != "v1":
            return self._send(404, {"error": f"no route {url.path}"})
        if parts[1] == "events" and method == "GET":
            return self._events(parse_qs(url.query))
        op = registry.get(parts[1])
        if op is None:
            return self._send(404, {"error": f"unknown operation {parts[1]}"})
        if op.kind == registry.WRITE:
            return self._send(403, {"error": WRITE_REFUSED})
        args = {}
        if method == "POST":
            try:
                size = int(self.headers.get("Content-Length") or 0)
            except ValueError:
                return self._send(400, {"error": "bad Content-Length"})
            if size < 0 or size > MAX_BODY:  # -1 would read until the client closes (Fabian rev 4)
                return self._send(413, {"error": f"body over {MAX_BODY} bytes"})
            try:
                args = json.loads(self.rfile.read(size) or b"{}")
            except ValueError:
                return self._send(400, {"error": "body is not JSON"})
        conn = db.connect(self.server.db, readonly=True)
        try:
            result = registry.call(op.name, conn, identity.http_agent(), args)
        except RosterError as e:
            return self._send(422, {"error": str(e)})
        except ValueError as e:
            return self._send(400, {"error": str(e)})
        except Exception as e:
            return self._send(500, {"error": f"{type(e).__name__}: {e}"})
        finally:
            conn.close()
        self._send(200, result)

    def do_GET(self):
        self._route("GET")

    def do_POST(self):
        self._route("POST")

    def _events(self, query):
        try:
            last = int((query.get("after") or ["0"])[0])
        except ValueError:
            return self._send(400, {"error": "after must be an integer"})
        if not self.server.streams.acquire(blocking=False):
            return self._send(503, {"error": "too many event streams"})
        try:
            self._stream_events(last)
        finally:
            self.server.streams.release()

    def _stream_events(self, last):
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-cache")
        self.end_headers()
        conn = db.connect(self.server.db, readonly=True)
        beat = time.monotonic()
        try:
            while not self.server.stopping:
                rows = conn.execute("SELECT id, at, kind, conv_id, msg_id, detail FROM events WHERE id>? "
                                    "ORDER BY id LIMIT 500", (last,)).fetchall()
                for r in rows:
                    last = r["id"]
                    data = json.dumps({"id": r["id"], "at": r["at"], "kind": r["kind"], "conv_id": r["conv_id"],
                                       "msg_id": r["msg_id"], "detail": json.loads(r["detail"] or "{}")},
                                      ensure_ascii=False)
                    self.wfile.write(f"id: {last}\nevent: {r['kind']}\ndata: {data}\n\n".encode())
                if rows:
                    self.wfile.flush()
                    beat = time.monotonic()
                elif time.monotonic() - beat > HEARTBEAT_S:
                    self.wfile.write(b": ping\n\n")
                    self.wfile.flush()
                    beat = time.monotonic()
                else:
                    time.sleep(EVENTS_POLL_S)
        except OSError:  # BrokenPipe, ConnectionReset, TimeoutError: the client is gone
            pass
        finally:
            conn.close()


class Server(ThreadingHTTPServer):
    daemon_threads = True

    MAX_STREAMS = 16  # ponytail: fixed cap, make configurable if a real client ever needs more

    def __init__(self, addr, token, db_file):
        super().__init__(addr, Handler)
        self.token, self.db, self.stopping = token, db_file, False
        self.streams = threading.BoundedSemaphore(self.MAX_STREAMS)

    def shutdown(self):
        self.stopping = True
        super().shutdown()


def make_server(host="127.0.0.1", port=7788):
    if host not in LOCAL_HOSTS:
        raise ValueError(f"anjir serve binds to localhost only, not {host}")
    path = db.db_path()
    db.connect(path).close()  # create or migrate the schema before read-only readers attach
    return Server((host, port), read_token(create=True), path)


def serve(host, port):
    lock = acquire_lock()
    try:
        srv = make_server(host, port)
        print(f"anjir serve on http://{host}:{srv.server_address[1]} (read token: {token_path()})", flush=True)
        srv.serve_forever()
    finally:
        lock.close()
