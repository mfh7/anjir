"""Harness adapters (foundation F4): Claude Code and Codex transcript/rollout parsing, liveness and delivery.
Pure stdlib plus AnjirError; no facade, DB, protocol, session, send, notice, outbox, handover or view dependency."""
import glob
import json
import os
import re
import socket
import subprocess
import time
import uuid
from datetime import datetime

from anjirlib.core.errors import AnjirError
from anjirlib.core import paths

STALE_AFTER = 600  # seconds; a sent message with no reply after this is "stale" (spec §5), diagnostic only


# ---------- adapters (spec §4) ----------
def _home(var, default):
    """SO2a §3.1: compatibility-only. Production harness roots resolve through ``paths`` below; this stays
    for existing callers/tests and preserves its signature and value-or-default behavior."""
    return os.environ.get(var) or os.path.expanduser(default)


def _claude_root():
    """SO2a §3.1: the resolved Claude home (env, then bootstrap, then the default)."""
    return paths.integration("claude_home")


def _codex_root():
    """SO2a §3.1: the resolved Codex home (env, then bootstrap, then the default)."""
    return paths.integration("codex_home")


def _newest(pattern):
    hits = glob.glob(pattern, recursive=True)
    return max(hits, key=os.path.getmtime) if hits else None


def _scan_back(path, pick):
    """First truthy pick(obj) scanning a JSONL file from the end."""
    try:
        with open(path, encoding="utf-8", errors="replace") as f:  # C5: same invalid-UTF-8 risk as saw_in_turn
            lines = f.read().splitlines()
    except (OSError, TypeError):
        return None
    for line in reversed(lines):
        try:
            v = pick(json.loads(line))
        except (ValueError, AttributeError, TypeError, KeyError):
            continue
        if v:
            return v
    return None


def _read_from(path, offset):
    """B2a §4: JSON objects from byte OFFSET on; from 0 if the file is now smaller (replaced or rotated)."""
    try:
        size = os.path.getsize(path)
        with open(path, "rb") as f:
            f.seek(offset if offset is not None and offset <= size else 0)
            data = f.read()
    except (OSError, TypeError):
        return []
    out = []
    for line in data.decode("utf-8", "replace").splitlines():
        try:
            out.append(json.loads(line))
        except ValueError:  # a partial line at the offset, or a line still being written
            continue
    return out


def claude_delivery_state(objs, header):
    """B2a §4. Only enqueue lines and string-content user lines are deliveries; dequeue carries no msg_id."""
    queued = delivered = False
    for o in objs:
        t = o.get("type")
        if t == "queue-operation" and o.get("operation") == "enqueue" and header in (o.get("content") or ""):
            queued = True
        elif t == "user":
            c = (o.get("message") or {}).get("content")
            if isinstance(c, str) and header in c:  # a list is a tool result, never a delivery
                delivered = True
        elif delivered and t == "assistant" and (o.get("message") or {}).get("stop_reason") == "end_turn":
            return "seen"
    return "busy" if delivered else ("queued" if queued else None)


def codex_delivery_state(objs, header):
    """B2a §4. Only a user response_item that starts with the header is a delivery."""
    delivered = False
    for o in objs:
        p = o.get("payload") or {}
        if o.get("type") == "response_item" and p.get("type") == "message" and p.get("role") == "user":
            if any(isinstance(x, dict) and (x.get("text") or "").startswith(header) for x in p.get("content") or []):
                delivered = True
        elif delivered and o.get("type") == "event_msg" and p.get("type") == "task_complete":
            return "seen"
    return "busy" if delivered else None


class PiUnknownLiveness(AnjirError):
    """Invariant 5: liveness that cannot be told, carried so no consumer renders it as dead."""


def _pi_dir(native_id):
    """§3.1.2: paths.pi_home() / pi/<native_id>/ — the one derivation rule, delegated to the path service."""
    return os.path.join(paths.pi_home(), "pi", native_id)

def _own_pid_ns():
    """PI-N1 §5: this reader's own pid-namespace link text, or None where there is no /proc (the Mac)."""
    try:
        return os.readlink("/proc/self/ns/pid")
    except Exception:  # no /proc, no link, or an unreadable one: the seam degrades to None, never raises
        return None


def _pid_liveness(facts):
    """PI-N1 §5 (decisions 561-565): the one pid-namespace liveness rule over ONE facts snapshot.

    Returns `(decision, cause)` with decision `alive`/`dead`/`unknown`. A bad pid shape is unknown; a
    `pid_ns` that is neither null nor a nonempty string is unknown. When the published namespace and this
    reader's differ, no pid test is made: one endpoint connect decides (a foreign or absent pid would only
    describe the host's slot, not the sandboxed Pi). Otherwise the pid test decides and no endpoint is
    connected. The cause names the branch, so each caller can map the decision by what actually decided.
    """
    pid = facts.get("pid") if isinstance(facts, dict) else None
    if isinstance(pid, bool) or not isinstance(pid, int) or pid <= 0:
        return "unknown", "pid-shape"
    published_ns = facts.get("pid_ns")
    if published_ns is not None and (not isinstance(published_ns, str) or not published_ns):
        return "unknown", "pid-ns"
    own_ns = _own_pid_ns()
    if (isinstance(published_ns, str) and published_ns
            and isinstance(own_ns, str) and own_ns and published_ns != own_ns):
        endpoint = facts.get("endpoint")
        if not isinstance(endpoint, str) or not endpoint:
            return "unknown", "endpoint"
        try:
            with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sk:
                sk.settimeout(2)
                sk.connect(endpoint)
            return "alive", "endpoint"
        except (ConnectionRefusedError, FileNotFoundError):
            return "dead", "endpoint"
        except OSError:
            return "unknown", "endpoint"
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return "dead", "pid-test"
    except OverflowError:  # a positive JSON number the platform PID type cannot represent (CR5-2)
        return "unknown", "pid-overflow"
    except (TypeError, ValueError):
        return "unknown", "pid-error"
    except OSError:  # a foreign process holds the slot: never rendered dead (invariant 5)
        return "unknown", "pid-error"
    return "alive", "pid-test"

def _field(row, name):
    """One session field from a dict or a sqlite3.Row (a Row raises IndexError for a missing column)."""
    try:
        return row[name]
    except (KeyError, IndexError, TypeError):
        return None


def pi_delivery_state(objs, header):
    """PI1 §3.1.3/§3.2, R2-1: the records of one header are read in file order. `accepted` -> queued,
    `injected` -> busy, `turn_done` after an `injected` -> seen; a header-matched `unmatched` cancels
    any earlier `accepted`/`injected` of that header (the idle send failure's rollback) and reads no
    delivery (None) until a later `accepted` (a retry queued while busy) or `injected` (a retry that
    landed while idle) restores queued/busy -- reply_state reads None through its unacked/stale
    fallback. An `accepted` after an `injected` never un-sees the message (delivered wins)."""
    queued = delivered = False
    for o in objs:
        if o.get("header") != header:
            continue
        e = o.get("event")
        if e == "unmatched":
            queued = delivered = False  # the rollback: no delivery is known for this header
        elif e == "injected":
            queued, delivered = False, True
        elif e == "turn_done" and delivered:
            return "seen"
        elif e == "accepted":
            queued = True
    return "busy" if delivered else ("queued" if queued else None)


DELIVERY_PARSERS = {"claude": claude_delivery_state, "codex": codex_delivery_state, "pi": pi_delivery_state}


# PI3 R2: one side-head grammar. An id or seat carries neither whitespace nor `]`, so a head ends at
# its own first closing bracket and never swallows a later `]` in the body.
_HEAD_TOKEN = r"[^\s\]]+"
_SIDE_HEAD_TEMPLATES = {
    "notice": "[anjir notice msg_id={msg_id} to={target}]",
    "profile": "[anjir profile seat={seat}]",
    "handoff": "[anjir handoff seat={seat}]",
}
# Each placeholder's capture name: distinct per alternative, so one group name never serves two forms.
_SIDE_HEAD_GROUPS = {
    "notice": {"msg_id": "notice_id", "target": "target"},
    "profile": {"seat": "profile_seat"},
    "handoff": {"seat": "handoff_seat"},
}
_PLACEHOLDER = re.compile(r"\{(\w+)\}")


def _side_head_alternative(kind):
    """One alternative of the shared grammar, derived from that kind's template: literal text is
    re.escaped and each placeholder becomes its named `_HEAD_TOKEN` capture. The templates, not a
    second handwritten regex, define the three forms."""
    template, groups = _SIDE_HEAD_TEMPLATES[kind], _SIDE_HEAD_GROUPS[kind]
    out, pos = "", 0
    for m in _PLACEHOLDER.finditer(template):
        out += re.escape(template[pos:m.start()]) + f"(?P<{groups[m.group(1)]}>{_HEAD_TOKEN})"
        pos = m.end()
    return out + re.escape(template[pos:])


_SIDE_HEAD_ALTERNATIVES = {k: _side_head_alternative(k) for k in _SIDE_HEAD_TEMPLATES}
_ANJIR_SIDE_HEAD_RE = re.compile(
    r"\A(?:" + "|".join(_SIDE_HEAD_ALTERNATIVES[k] for k in ("notice", "profile", "handoff"))
    + r")(?=\n|\Z)")


def _side_head_text(kind, *, msg_id=None, target=None, seat=None):
    """PI3 R2: format one side head from the shared template; the head only, no separator. Argument
    shape is validated (a programming mistake raises); token contents are emitted verbatim, so legacy
    malformed Claude/Codex text is preserved and only Pi's grammar rejects it."""
    if kind not in _SIDE_HEAD_TEMPLATES:
        raise AnjirError("invalid anjir side head")
    given = {k: v for k, v in (("msg_id", msg_id), ("target", target), ("seat", seat)) if v is not None}
    required = _SIDE_HEAD_GROUPS[kind]
    if set(given) != set(required):
        raise AnjirError("invalid anjir side head")
    for value in given.values():
        if not isinstance(value, str) or not value:
            raise AnjirError("invalid anjir side head")
    return _SIDE_HEAD_TEMPLATES[kind].format(**given)


class Pi:
    """PI1 §3.2: the Pi adapter over the extension's published facts.json and events.jsonl."""

    _PI_HEAD_RE = re.compile(r"^\[anjir conv=(" + _HEAD_TOKEN + r") msg_id=(" + _HEAD_TOKEN + r") ")
    _SIDE_HEAD_RE = _ANJIR_SIDE_HEAD_RE  # PI3 R2: the one shared side-head grammar, not a copy

    @staticmethod
    def _side_head(text):
        m = Pi._SIDE_HEAD_RE.match(text)
        if not m:
            return None
        groups = m.groupdict()
        if groups.get("notice_id") is not None:
            return m.group(0) + " ", groups["notice_id"]
        s = groups.get("profile_seat") or groups.get("handoff_seat")
        return m.group(0) + " ", f"head:{s}#m-{uuid.uuid4().hex[:12]}"

    @staticmethod
    def _facts(s):
        try:
            with open(os.path.join(_pi_dir(s["native_id"]), "facts.json"), encoding="utf-8") as f:
                return json.load(f)
        except (OSError, ValueError):
            return None

    @staticmethod
    def log_path(s):
        return os.path.join(_pi_dir(s["native_id"]), "events.jsonl")

    @staticmethod
    def current_model(s):
        """PI-N1 §5: `provider/id` from the validated facts only; never `sessions.last_model`."""
        facts, _ = Pi.context_facts(s)
        return facts["model"] if facts else None

    @staticmethod
    def context_facts(s):
        """PI-N1 §5: the one validated facts reader, `(normalized, None)` or `(None, reason)`.

        `normalized` is `{"model": provider/id, "context": {"used", "window"} | None,
        "observed_at": str | None}`. Schema 1 (the shipped string model, no cwd) stays readable and
        skips the cwd-binding check; schema 2 requires the canonical cwd binding. The published
        session id must be this session's, the pid a positive live pid the platform PID type can
        represent (an unrepresentable one is invalid, never live or dead), and the model nonempty
        strings. Liveness follows the one §5 pid-namespace rule (`_pid_liveness`): a published
        `pid_ns` this reader cannot match is checked by one endpoint connect, never by the host pid
        test; a wrong-type `pid_ns` is invalid. A missing context is a valid fact (Pi supplied none),
        never an invalid model fact. Model facts have no time-based expiry: a model selection is an
        event, not a clock.
        """
        f = Pi._facts(s)
        if not isinstance(f, dict):
            return None, "pi facts unreadable"
        schema = f.get("schema")
        if isinstance(schema, bool) or schema not in (1, 2):
            return None, "pi facts schema invalid"
        native = _field(s, "native_id")
        if not isinstance(f.get("session_id"), str) or f.get("session_id") != native:
            return None, "pi facts session mismatch"
        decision, cause = _pid_liveness(f)
        if decision == "unknown" and cause in ("pid-shape", "pid-overflow"):
            return None, "pi facts pid invalid"
        if decision == "unknown" and cause == "pid-ns":
            return None, "pi facts pid_ns invalid"
        if decision == "dead" and cause == "pid-test":  # an endpoint-cause dead keeps the fact valid
            return None, "pi facts pid dead"
        # an endpoint-cause result and the foreign-slot unknown keep the fact valid (invariant 5):
        # across namespaces no pid liveness test ran, so there is no liveness rejection
        if schema == 2:
            bound = _field(s, "cwd")
            if (not isinstance(f.get("cwd"), str) or not isinstance(bound, str)
                    or os.path.realpath(f["cwd"]) != os.path.realpath(bound)):
                return None, "pi facts cwd mismatch"
        model = f.get("model")
        if schema == 1:
            if not isinstance(model, str) or not model:
                return None, "pi facts model invalid"
            normalized = model
        else:
            provider = model.get("provider") if isinstance(model, dict) else None
            ident = model.get("id") if isinstance(model, dict) else None
            if not isinstance(provider, str) or not provider or not isinstance(ident, str) or not ident:
                return None, "pi facts model invalid"
            normalized = f"{provider}/{ident}"
        context = f.get("context")
        if context is not None:
            if not isinstance(context, dict):
                return None, "pi facts context invalid"
            used, window = context.get("used"), context.get("window")
            if (isinstance(used, bool) or not isinstance(used, int) or used < 0
                    or isinstance(window, bool) or not isinstance(window, int) or window <= 0):
                return None, "pi facts context invalid"
            context = {"used": used, "window": window}
        observed = f.get("observed_at")
        return {"model": normalized, "context": context,
                "observed_at": observed if isinstance(observed, str) else None}, None

    @staticmethod
    def is_mid_turn(s):
        f = Pi._facts(s)
        if not isinstance(f, dict) or "idle" not in f:
            return None
        return f.get("idle") is not True

    @staticmethod
    def is_alive(s):
        """R3, invariant 5, §5: the one pid-namespace rule decides. True only for a live pid with an
        accepting endpoint (same namespace) or an accepting endpoint across namespaces; False for a dead
        pid, a refused/missing socket with a live pid, or a refused/missing endpoint across namespaces;
        PiUnknownLiveness for every unknown decision. Exactly one endpoint connect is made on any path
        that needs one, and the namespace rule's own connect is reused, never repeated."""
        f = Pi._facts(s)
        if not isinstance(f, dict):
            raise PiUnknownLiveness("pi facts unreadable")
        decision, cause = _pid_liveness(f)
        if cause == "endpoint":
            if decision == "alive":
                return True
            if decision == "dead":
                return False
            raise PiUnknownLiveness("pi endpoint not checkable")
        if decision == "dead":
            return False
        if decision == "unknown":
            if cause == "pid-error":
                raise PiUnknownLiveness("pi pid slot held by a foreign process")
            if cause == "pid-overflow":
                raise PiUnknownLiveness("pi pid unreadable: the pid type cannot represent it")
            if cause == "pid-shape":
                raise PiUnknownLiveness("pi pid unreadable: the facts name no usable pid")
            raise PiUnknownLiveness(f"pi pid unreadable: {cause}")
        endpoint = f.get("endpoint")
        if not isinstance(endpoint, str) or not endpoint:
            raise PiUnknownLiveness("pi facts name no endpoint")
        try:
            with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sk:
                sk.settimeout(2)
                sk.connect(endpoint)
            return True
        except (ConnectionRefusedError, FileNotFoundError):
            return False
        except OSError as e:
            raise PiUnknownLiveness(f"pi endpoint not checkable: {e}")

    @staticmethod
    def deliver(s, text):
        """R4: one JSON line {id, header, text} to the extension's socket; sent only on the ack."""
        m = Pi._PI_HEAD_RE.match(text or "")
        if m:
            conv, msg_id = m.group(1), m.group(2)
            header = f"[anjir conv={conv} msg_id={msg_id} "
        else:
            side = Pi._side_head(text or "")
            if not side:
                raise AnjirError("pi deliver needs an anjir envelope head")
            header, msg_id = side
        f = Pi._facts(s)
        endpoint = f.get("endpoint") if isinstance(f, dict) else None
        if not isinstance(endpoint, str) or not endpoint:
            raise AnjirError("pi session has no endpoint")
        line = json.dumps({"id": msg_id, "header": header, "text": text}, ensure_ascii=False)
        deadline = time.monotonic() + 10  # M3/R2-2: one monotonic absolute deadline for connect + send + ack

        def remaining():
            r = deadline - time.monotonic()
            if r <= 0:
                raise OSError("pi ack deadline exceeded")
            return r

        with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sk:
            sk.settimeout(remaining())  # R2-2: the connect gets only the remaining budget
            sk.connect(endpoint)
            sk.settimeout(remaining())  # R2-2: so does the send
            sk.sendall((line + "\n").encode())
            data = b""
            while b"\n" not in data and len(data) < 65536:  # M3: 65536-byte line limit
                sk.settimeout(remaining())
                try:
                    chunk = sk.recv(65536 - len(data))
                except socket.timeout:
                    raise OSError("pi ack deadline exceeded")
                if not chunk:
                    break
                data += chunk
        try:  # M3: decode inside the try; a decode/JSON/type problem is an OSError
            ack = json.loads(data.decode("utf-8"))
        except (ValueError, UnicodeDecodeError):
            ack = None
        if not (isinstance(ack, dict) and ack.get("ok") is True and ack.get("id") == msg_id):
            raise OSError("pi ack missing or mismatched")


class Claude:
    @staticmethod
    def transcript(session_id):
        return _newest(os.path.join(_claude_root(), "projects", "*", f"{session_id}.jsonl"))

    @staticmethod
    def log_path(s):
        return Claude.transcript(s["native_id"])

    @staticmethod
    def current_model(s):
        def pick(o):
            m = o.get("type") == "assistant" and o["message"].get("model")
            return m if m and not m.startswith("<") else None
        return _scan_back(Claude.transcript(s["native_id"]), pick)

    @staticmethod
    def permission_mode(s):
        """C3 §8: the permissionMode of the last user record that carries one (plan, auto, default), else None."""
        return _scan_back(Claude.transcript(s["native_id"]),
                          lambda o: o.get("permissionMode") if o.get("type") == "user" else None)

    @staticmethod
    def is_mid_turn(s):
        """Spec §5: mid-turn unless the last user/assistant record is an assistant end_turn. None = unknown."""
        path = Claude.transcript(s["native_id"])
        try:  # review I2: an Esc-interrupted or aborted turn can look busy forever; no writes = not working
            if path and time.time() - os.path.getmtime(path) >= STALE_AFTER:
                return False
        except OSError:
            pass
        def pick(o):
            if o.get("type") not in ("user", "assistant"):
                return None
            return "idle" if o["type"] == "assistant" and o["message"].get("stop_reason") == "end_turn" else "busy"
        v = _scan_back(path, pick)
        return None if v is None else v == "busy"

    @staticmethod
    def is_alive(s):
        return bool(s["socket"]) and os.path.exists(s["socket"])

    @staticmethod
    def deliver(s, text):
        line = json.dumps({"type": "user", "message": {"role": "user", "content": text}}, ensure_ascii=False)
        with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sk:
            sk.settimeout(10)
            sk.connect(s["socket"])
            sk.sendall((line + "\n").encode())


def _decode_output_text(output):
    """C5 (Opus review): every string inside a tool output, recursively, joined with a real '\\n' -- so a newline
    before an id stays a real newline (matches saw_in_turn's lookbehind), unlike json.dumps which would escape it
    to the two characters '\\' 'n' and defeat the lookbehind."""
    parts = []

    def walk(x):
        if isinstance(x, str):
            parts.append(x)
        elif isinstance(x, list):
            for v in x:
                walk(v)
        elif isinstance(x, dict):
            for v in x.values():
                walk(v)

    walk(output)
    return "\n".join(parts)


class Codex:
    @staticmethod
    def rollout(thread):
        return _newest(os.path.join(_codex_root(), "sessions", "**", f"rollout-*-{thread}.jsonl"))

    @staticmethod
    def log_path(s):
        return Codex.rollout(s["native_id"])

    @staticmethod
    def current_model(s):
        return _scan_back(Codex.rollout(s["native_id"]),
                          lambda o: o.get("type") == "turn_context" and o["payload"].get("model"))

    @staticmethod
    def turn_started_at(thread, turn_id):
        def pick(o):
            p = o.get("payload") or {}
            if o.get("type") == "event_msg" and p.get("type") == "task_started" and p.get("turn_id") == turn_id:
                return datetime.fromisoformat(o["timestamp"].replace("Z", "+00:00")).timestamp()
        return _scan_back(Codex.rollout(thread), pick)

    @staticmethod
    def saw_in_turn(thread, since, msg_id, body):
        """C5 (Opus review): stronger proof than the id alone -- a reviewer's own `anjir status --inbox` call shows
        only body[:120], so seeing just the id could match a different, truncated request. True only if, among tool
        outputs at or after `since`, some output contains msg_id exactly AND some output (possibly a different one)
        contains the full BODY (whitespace-normalized). Empty body or any open error: False (U2 behaviour)."""
        if not body:
            return False
        pat = re.compile(r"(?<![0-9a-zA-Z])" + re.escape(msg_id) + r"(?![0-9a-zA-Z])")  # Fabian C5 #3: both sides
        norm_body = " ".join(body.split())
        id_seen = body_seen = False
        try:
            f = open(Codex.rollout(thread), encoding="utf-8", errors="replace")
        except (OSError, TypeError):
            return False
        with f:
            for line in f:
                try:  # Fabian C5 #2: one bad line never hides a later valid one
                    o = json.loads(line)
                    p = o.get("payload") or {}
                    if (o.get("type") != "response_item"
                            or p.get("type") not in ("function_call_output", "custom_tool_call_output")
                            or datetime.fromisoformat(o["timestamp"].replace("Z", "+00:00")).timestamp() < since):
                        continue
                    text = _decode_output_text(p.get("output"))
                except Exception:
                    continue
                id_seen = id_seen or bool(pat.search(text))
                body_seen = body_seen or norm_body in " ".join(text.split())
                if id_seen and body_seen:
                    return True
        return False

    @staticmethod
    def is_mid_turn(s):
        path = Codex.rollout(s["native_id"])
        try:  # review I2: an Esc-interrupted or aborted turn can look busy forever; no writes = not working
            if path and time.time() - os.path.getmtime(path) >= STALE_AFTER:
                return False
        except OSError:
            pass
        def pick(o):
            t = (o.get("payload") or {}).get("type") if o.get("type") == "event_msg" else None
            return {"task_started": "busy", "task_complete": "idle", "turn_aborted": "idle"}.get(t)
        v = _scan_back(path, pick)
        return None if v is None else v == "busy"

    @staticmethod
    def is_alive(s):
        path = Codex.rollout(s["native_id"])
        if not path:
            return False
        try:
            out = subprocess.run(["/usr/sbin/lsof", "-t", path], capture_output=True, text=True, timeout=5)
        except subprocess.TimeoutExpired:  # I4: a hung lsof is an error, not a silent "dead"
            raise AnjirError("lsof timeout")
        return out.returncode == 0 and bool(out.stdout.strip())

    @staticmethod
    def deliver(s, text):
        try:  # timeout below the Stop hook's 30 s, so the hook is not killed mid-drain
            r = subprocess.run(["codex", "queue", "--thread", s["native_id"], "--message", text],
                               stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=10)
        except subprocess.TimeoutExpired:
            raise AnjirError("codex queue timeout after 10s")
        if r.returncode != 0 or "Queued message" not in r.stdout:
            raise AnjirError(f"codex queue failed: {(r.stderr or r.stdout).strip()[:300]}")


def _log_size(adapter, s):
    """B2a §4: the recipient's log size now; 0 if it has a log path but no file yet, None if it has no log."""
    log_path = getattr(adapter, "log_path", None)
    if not log_path:
        return None
    try:
        path = log_path(s)
        return os.path.getsize(path) if path and os.path.exists(path) else 0
    except Exception:
        return None


def _socket_accepts(path):
    """True if a Claude session's socket accepts a connection; False if refused or missing; None if not checkable."""
    try:
        with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sk:
            sk.settimeout(2)
            sk.connect(path)
        return True
    except (ConnectionRefusedError, FileNotFoundError):
        return False
    except OSError:  # PermissionError inside a sandbox, a timeout: "?"
        return None


def _alive_cached(s, adapters, cache):
    """C3 §6: True/False, or None when liveness cannot be told; a missing row is dead. One adapter call per
    (harness, native_id) per cache, so one handover_checks call asks each session once."""
    if s is None:
        return False
    key = (s["harness"], s["native_id"])
    if key not in cache:
        try:
            cache[key] = bool(adapters[s["harness"]].is_alive(s))
        except Exception:
            cache[key] = None
    return cache[key]


ADAPTERS = {"claude": Claude, "codex": Codex, "pi": Pi}
