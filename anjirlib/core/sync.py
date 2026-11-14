"""SYNC: move competence events (and read-only seat snapshots) between machines through one hub.

The hub is a directory on a remote host reached over ssh: `events.jsonl` (append-only wire lines, one
event each) and `seats/<machine-id>.json` (one snapshot of that machine's seat and actor definitions). There is
no service and no daemon; `sync_once` is a command the PM runs. The ledger is the only thing sync writes
(through `competence.insert_event`, inside one transaction); `config.db` is never written.

This module holds, in build order: the seat snapshot (Task 1), the hub spec, ssh vector and the two remote
command texts (Task 2), the wire record, the pull parser and the merge (Task 3), the sync run with its
state file and age line (Task 4), and the seat differences and snapshot lookup (Task 6). Nothing here prints;
the CLI (`anjirlib/cli/sync.py`) owns output.
"""
import copy
import dataclasses
import json
import math
import os
import re
import subprocess
import uuid

from anjirlib.core import competence, config, config_codec, config_store, db
from anjirlib.core.errors import AnjirError

VALID, INVALID, NEWER, PARTIAL = "valid", "invalid", "newer", "partial"

HEX32 = re.compile(r"[0-9a-f]{32}")
WIRE_VERSION = 1
MAX_LINE = 8 * 1024
MAX_EVENTS_FILE = 32 * 1024 * 1024
MAX_SNAPSHOT = 256 * 1024
MAX_SNAPSHOTS = 64
SKEW_WARN = 60
SSH_TIMEOUT = 30

HUB_FILE = "sync-hub"
STATE_FILE = "sync-state"


class TransportError(AnjirError):
    """The hub could not be reached or answered something unusable. Exit code 1; the cause is the message."""

    def __init__(self, message):
        super().__init__(message, 1)


def _finite(value):
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        return False
    try:
        return math.isfinite(value)
    except OverflowError:  # an int too large for a float
        return False


def _text_ok(value):
    """True when a string can be stored: a lone surrogate (a JSON `\\ud800` escape) cannot be encoded."""
    try:
        value.encode("utf-8")
    except UnicodeEncodeError:
        return False
    return True


# -- seat snapshot (R9) ------------------------------------------------------------------------------------

SNAPSHOT_V = 1
SNAPSHOT_KEYS = ("v", "at", "machine", "seats", "actors")
SNAPSHOT_NAME_RE = re.compile(r"([0-9a-f]{32})\.json")


def build_snapshot(entities, machine, at):
    """The R9 snapshot object from the records of `config.export_records`: seat and actor kinds only (settings
    such as `team.name` are dropped; shipped defaults and retained rows are not in `export_records` at all).
    Raises `AnjirError` when the machine id or `at` is malformed or the serialised object exceeds 256 KiB."""
    if not isinstance(machine, str) or not HEX32.fullmatch(machine):
        raise AnjirError("snapshot machine must be 32 lowercase hex characters", 2)
    if not _finite(at):
        raise AnjirError("snapshot at must be a finite number", 2)
    snapshot = {"v": SNAPSHOT_V, "at": at, "machine": machine,
                "seats": [copy.deepcopy(r) for r in entities if r["kind"] == "seat"],
                "actors": [copy.deepcopy(r) for r in entities if r["kind"] == "actor"]}
    if len(snapshot_bytes(snapshot)) > MAX_SNAPSHOT:
        raise AnjirError(f"the seat snapshot is over {MAX_SNAPSHOT // 1024} KiB and is not sent", 1)
    return snapshot


def snapshot_bytes(snapshot):
    """The snapshot as written to the hub: keys sorted, compact, UTF-8."""
    return config_codec.canonical_json(snapshot).encode("utf-8")


def snapshot_equal(first, second):
    """True when two snapshots hold the same content, ignoring `at`."""
    return ({k: v for k, v in first.items() if k != "at"}
            == {k: v for k, v in second.items() if k != "at"})


def _snapshot_class(name, raw):
    """`(class, reason, snapshot or None)`; the one reader of a pulled snapshot file."""
    named = SNAPSHOT_NAME_RE.fullmatch(name) if isinstance(name, str) else None
    if named is None:
        return INVALID, "file name is not <32 hex>.json", None
    if isinstance(raw, str):
        raw = raw.encode("utf-8", "surrogatepass")
    if len(raw) > MAX_SNAPSHOT:
        return INVALID, f"over {MAX_SNAPSHOT // 1024} KiB", None
    try:
        obj = json.loads(raw.decode("utf-8"), parse_constant=_no_constant)
    except (UnicodeDecodeError, ValueError, RecursionError):
        return INVALID, "not JSON", None
    if not isinstance(obj, dict):
        return INVALID, "not a JSON object", None
    version = obj.get("v")
    if isinstance(version, bool) or not isinstance(version, int):
        return INVALID, "v is missing or not an integer", None
    if version > SNAPSHOT_V or set(obj) - set(SNAPSHOT_KEYS):
        return NEWER, "written by a newer build (v or keys)", None
    if version != SNAPSHOT_V:
        return INVALID, f"v {version} is not supported", None
    if set(obj) != set(SNAPSHOT_KEYS):
        return INVALID, "a top-level key is missing", None
    if not _finite(obj["at"]):
        return INVALID, "at is not a finite number", None
    if not isinstance(obj["machine"], str) or obj["machine"] != named.group(1):
        return INVALID, "machine does not equal the file name", None
    records = []
    for key, kind in (("seats", "seat"), ("actors", "actor")):
        if not isinstance(obj[key], list):
            return INVALID, f"{key} is not a list", None
        for record in obj[key]:
            if not isinstance(record, dict) or record.get("kind") != kind:
                return INVALID, f"{key} holds a record that is not a {kind}", None
            records.append(record)
    try:
        # The codec's own record check for the user layer: its key whitelist, bodies and references (a seat may
        # reference a shipped actor, so references resolve against the shipped defaults).
        config_codec.validate(records, layer="user", defaults=config_codec.load_defaults())
    except AnjirError as error:
        return INVALID, str(error), None
    except Exception as error:  # noqa: BLE001 -- any malformed shape is the hub's fault, never ours
        return INVALID, f"malformed record: {error.__class__.__name__}", None
    return VALID, None, obj


def _no_constant(name):
    raise ValueError(f"{name} is not JSON")


def check_snapshot(name, raw):
    """`(valid | invalid | newer, reason)` for the file `name` holding `raw` bytes, by the R9 rules: file name
    `<32 hex>.json`; `machine` equals the name; `v` 1; exactly the five keys; records pass the config codec's
    check. A higher `v` or another top-level key is `newer`; anything else wrong is `invalid`. Reason is None
    for `valid`."""
    verdict, reason, _ = _snapshot_class(name, raw)
    return verdict, reason


def read_snapshot(name, raw):
    """The parsed snapshot of a `valid` file, else None."""
    return _snapshot_class(name, raw)[2]


# -- hub spec and the only network surface (R1) ------------------------------------------------------------

_SPEC_RE = re.compile(r"([A-Za-z0-9._@-]+):([A-Za-z0-9._/-]+)")


def parse_spec(text):
    """`(target, path)` of a `TARGET:PATH` hub spec, or `AnjirError(2)`.

    TARGET is an ssh alias or `user@host`; PATH is the hub directory, relative to the remote home. Nothing
    outside the two character sets is accepted, so a validated value can sit in a single-quoted word of the
    remote command and never reaches the remote shell as syntax."""
    if not isinstance(text, str):
        raise AnjirError("hub spec must be text", 2)
    match = _SPEC_RE.fullmatch(text)
    if match is None:
        raise AnjirError("hub spec must be TARGET:PATH (TARGET [A-Za-z0-9._@-]+, PATH [A-Za-z0-9._/-]+)", 2)
    target, path = match.groups()
    if target.startswith("-"):
        raise AnjirError("hub TARGET must not start with -", 2)
    if path.startswith("-") or path.startswith("/"):
        raise AnjirError("hub PATH must not start with - or /", 2)
    if ".." in path.split("/"):
        raise AnjirError("hub PATH must not hold a .. segment", 2)
    return target, path


def _home(conn):
    return os.path.dirname(competence.machine_path(conn))


def spec_path(conn):
    return os.path.join(_home(conn), HUB_FILE)


def state_path(conn):
    return os.path.join(_home(conn), STATE_FILE)


def _read_small(path, limit=4096):
    fd = os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
    try:
        return os.read(fd, limit)
    finally:
        os.close(fd)


def _atomic_write(path, data):
    """Write DATA to PATH by temporary file and rename, mode 0600; a reader sees the old or the new file."""
    temporary = f"{path}.{os.getpid()}.{uuid.uuid4().hex[:8]}.tmp"
    fd = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    try:
        with os.fdopen(fd, "wb") as handle:
            os.fchmod(handle.fileno(), 0o600)
            handle.write(data)
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(temporary, path)
    except BaseException:
        try:
            os.unlink(temporary)
        except OSError:
            pass
        raise


def _remove(path):
    try:
        os.unlink(path)
        return True
    except FileNotFoundError:
        return False


def read_spec(conn):
    """The stored hub spec, or None with no hub. A file that does not hold a valid spec reads as no hub, so a
    hand-edited value can never reach the remote shell. A ledger whose machine-id directory cannot be
    determined has no hub."""
    try:
        return read_spec_file(spec_path(conn))
    except competence.MachineIdError:
        return None


def read_spec_file(path):
    """The hub spec stored in the file PATH, or None; touches nothing and creates nothing."""
    try:
        text = _read_small(path, 512).decode("ascii", "replace").rstrip("\n")
    except OSError:
        return None
    try:
        parse_spec(text)
    except AnjirError:
        return None
    return text


def read_spec_beside_ledger():
    """The hub spec beside the ledger file the path service names, read without opening or creating the
    ledger, its directory or `config.db`."""
    return read_spec_file(os.path.join(os.path.dirname(os.path.abspath(db.db_path())), HUB_FILE))


def write_spec(conn, spec):
    """Store SPEC byte-exact beside the ledger (mode 0600, atomic replace). A different spec removes
    `sync-state`. An invalid spec raises `AnjirError(2)` and writes nothing."""
    parse_spec(spec)
    previous = read_spec(conn)
    _atomic_write(spec_path(conn), spec.encode("ascii"))
    if previous != spec:
        _remove(state_path(conn))


def clear_spec(conn):
    """Remove `sync-hub` and `sync-state`; True when a hub spec was there."""
    existed = _remove(spec_path(conn))
    _remove(state_path(conn))
    return existed


def ssh_argv(target, command):
    """The one ssh argument vector: `ssh -o BatchMode=yes -o ConnectTimeout=10 -- TARGET COMMAND`."""
    return ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "--", target, command]


def _quote(path):
    """PATH as one single-quoted shell word. PATH was validated by `parse_spec`, whose alphabet holds no
    quote, so the standard `'\\''` escape is never needed; it stays so a future alphabet cannot break out."""
    return "'" + path.replace("'", "'\\''") + "'"


# The remote commands are `sh -c SCRIPT anjir-hub 'PATH'`: the script is fixed text with no single quote in it,
# so the login shell of the hub passes it whole, and the hub directory arrives as "$1".
#
# READ (reads are not locked). Output, on stdout:
#   anjir-hub-clock <epoch>\n
#   then, for events.jsonl and each seats/*.json that is a plain file (not a symlink) with a name of
#   [A-Za-z0-9._/-] only:   anjir-hub-file NAME BYTES\n   followed by exactly BYTES bytes, no separator.
# Each file is copied once to a temporary file first and BYTES is the size of that copy, so a snapshot replaced
# by rename or an append in flight can never make the count disagree with the bytes that follow. An absent
# events.jsonl is simply not listed. NAME is relative to the hub directory.
_READ_SCRIPT = (
    'umask 077; d="$1"; t=; trap "rm -f \\"\\$t\\"" EXIT; t=$(mktemp) || exit 1; echo "anjir-hub-clock $(date +%s)"; '
    'for f in "$d/events.jsonl" "$d"/seats/*.json; do '
    'case "$f" in *[!A-Za-z0-9._/-]*) continue;; esac; '
    'if [ -f "$f" ] && [ ! -L "$f" ]; then '
    'cat "$f" > "$t" || continue; n=$(wc -c < "$t" | tr -d " "); '
    'echo "anjir-hub-file ${f#$d/} $n"; cat "$t"; fi; done')

# PUSH. Payload on stdin:
#   anjir-push EVENT_BYTES SNAPSHOT_NAME SNAPSHOT_BYTES\n     (SNAPSHOT_NAME is - when there is no snapshot)
#   EVENT_BYTES bytes of wire lines, then SNAPSHOT_BYTES bytes of the snapshot file.
# The whole stdin is read to EOF into a temporary file and its size must equal EVENT_BYTES + SNAPSHOT_BYTES
# before the lock is taken, so a connection that drops mid-payload appends nothing and the lock is never held
# while waiting on the network. Under the `flock` on events.lock (beside events.jsonl): a newline first when
# the file is non-empty and does not end in one (a torn earlier write can never merge with a new line), then
# the append; the snapshot is written to a hidden temporary name in seats/ and renamed over seats/NAME, so a
# reader sees the old or the new file, never half of one. `umask 077` gives new files 0600 and new directories
# 0700 (an existing file keeps its mode). The temporary files are removed by an EXIT trap.
_PUSH_SCRIPT = (
    'umask 077; d="$1"; a=; t=; s=; trap "rm -f \\"\\$a\\" \\"\\$t\\" \\"\\$s\\"" EXIT; '
    'IFS=" " read -r tag ne sn ns || exit 3; [ "$tag" = anjir-push ] || exit 3; '
    'a=$(mktemp) || exit 1; t=$(mktemp) || exit 1; s=$(mktemp) || exit 1; '
    'cat > "$a"; [ "$(wc -c < "$a" | tr -d " ")" = "$((ne + ns))" ] || exit 4; '
    'if [ "$ne" -gt 0 ]; then head -c "$ne" "$a" > "$t"; fi; if [ "$ns" -gt 0 ]; then tail -c "$ns" "$a" > "$s"; fi; '
    'mkdir -p "$d" || exit 1; if [ "$sn" != - ]; then mkdir -p "$d/seats" || exit 1; fi; '
    'exec 9>>"$d/events.lock" || exit 1; flock 9 || exit 1; '
    'if [ "$ne" -gt 0 ]; then f="$d/events.jsonl"; '
    'if [ -s "$f" ] && [ -n "$(tail -c 1 "$f")" ]; then echo >> "$f" || exit 1; fi; '
    'cat "$t" >> "$f" || exit 1; fi; '
    'if [ "$sn" != - ]; then m="$d/seats/.$sn.$$.tmp"; cat "$s" > "$m" && mv -f "$m" "$d/seats/$sn" || exit 1; fi; '
    'flock -u 9')
assert "'" not in _READ_SCRIPT and "'" not in _PUSH_SCRIPT  # the scripts travel inside one single-quoted word


def read_command(path):
    return f"sh -c {_quote(_READ_SCRIPT)} anjir-hub {_quote(path)}"


def push_command(path):
    return f"sh -c {_quote(_PUSH_SCRIPT)} anjir-hub {_quote(path)}"


def push_payload(events, snapshot_name=None, snapshot=b""):
    """The stdin of the push command: header line, then the event bytes, then the snapshot bytes."""
    if snapshot_name is None:
        snapshot_name, snapshot = "-", b""
    elif not SNAPSHOT_NAME_RE.fullmatch(snapshot_name):
        raise AnjirError("snapshot file name must be <32 hex>.json", 2)
    return f"anjir-push {len(events)} {snapshot_name} {len(snapshot)}\n".encode("ascii") + events + snapshot


def default_run(argv, stdin, timeout):
    """The real transport seam: `(returncode, stdout, stderr)` of ARGV, STDIN being bytes or None."""
    kwargs = {"stdin": subprocess.DEVNULL} if stdin is None else {"input": stdin}
    done = subprocess.run(argv, capture_output=True, timeout=timeout, **kwargs)
    return done.returncode, done.stdout, done.stderr


def _printable(data, limit=200):
    text = data.decode("utf-8", "replace") if isinstance(data, bytes) else str(data)
    return re.sub(r"[^\x20-\x7e]+", " ", text).strip()[:limit]


class Hub:
    """One hub: a validated spec and an injectable `run(argv, stdin, timeout)`. Every network use goes through
    `call`, so a missing ssh, a non-zero exit and a timeout are one `TransportError` with the cause."""

    def __init__(self, spec, run=None, timeout=SSH_TIMEOUT):
        self.target, self.path = parse_spec(spec)
        self.spec = spec
        self.timeout = timeout
        self._run = run or default_run

    def call(self, command, stdin=None):
        argv = ssh_argv(self.target, command)
        try:
            code, stdout, stderr = self._run(argv, stdin, self.timeout)
        except FileNotFoundError as error:
            raise TransportError(f"ssh is not available: {error.strerror or error}") from error
        except subprocess.TimeoutExpired as error:
            raise TransportError(f"ssh to {self.target} timed out after {self.timeout} s") from error
        except OSError as error:
            raise TransportError(f"ssh could not run: {error.strerror or error}") from error
        if code != 0:
            detail = _printable(stderr or b"")
            raise TransportError(f"ssh to {self.target} exited {code}" + (f": {detail}" if detail else ""))
        return stdout

    def pull(self):
        """The raw stdout of the read command."""
        return self.call(read_command(self.path))

    def push(self, payload):
        """Run the push command with PAYLOAD (see `push_payload`) on stdin."""
        self.call(push_command(self.path), payload)


# -- wire record and pull (R2, R3) -------------------------------------------------------------------------

EVENT_KEYS = frozenset(competence.EVENT_FIELDS)
_KINDS = ("run", "review", "calibration", "defect", "declare", "retire", "reinstate")
_RESULTS = ("ok", "fail", "neutral")
_PLAIN = tuple(name for name in competence.EVENT_FIELDS
               if name not in ("id", "machine", "at", "kind", "actor", "model", "tier", "stack", "result", "detail"))


def to_wire(event):
    """The wire line of one local event: the 18 `EVENT_FIELDS` plus integer `v` 1, sorted compact keys,
    newline-terminated (bytes). Raises `AnjirError` when the line would exceed 8 KiB."""
    wire = {name: event[name] for name in competence.EVENT_FIELDS}
    wire["v"] = WIRE_VERSION
    line = (json.dumps(wire, sort_keys=True, separators=(",", ":"), ensure_ascii=True, allow_nan=False)
            + "\n").encode("ascii")
    if len(line) > MAX_LINE:
        raise AnjirError(f"event {event['id']} is over {MAX_LINE // 1024} KiB on the wire", 1)
    return line


def _string_or_none(value):
    return value is None or (isinstance(value, str) and _text_ok(value))


def _problem(obj):
    """The reason an object with exactly the 19 keys is not a valid event, or None."""
    for name in ("id", "machine"):
        if not isinstance(obj[name], str) or not HEX32.fullmatch(obj[name]):
            return f"{name} is not 32 lowercase hex characters"
    if not _finite(obj["at"]):
        return "at is not a finite number"
    if obj["kind"] not in _KINDS:
        return "kind is not a known kind"
    for name in ("actor", "model"):
        if not isinstance(obj[name], str) or not obj[name] or not _text_ok(obj[name]):
            return f"{name} is not a non-empty string"
    if obj["tier"] is not None and obj["tier"] not in competence.TIERS:
        return "tier is not low, mid, high or null"
    stack = obj["stack"]
    if stack is not None and not (isinstance(stack, str) and (stack == "*" or competence.STACK_RE.fullmatch(stack))):
        return "stack is not null, * or a stack name"
    if obj["result"] is not None and obj["result"] not in _RESULTS:
        return "result is not ok, fail, neutral or null"
    for name in _PLAIN:
        if not _string_or_none(obj[name]):
            return f"{name} is not a string or null"
    detail = obj["detail"]
    if detail is not None:
        if not isinstance(detail, str) or not _text_ok(detail):
            return "detail is not a string or null"
        try:
            parsed = json.loads(detail, parse_constant=_no_constant)
        except (ValueError, RecursionError):
            return "detail is not JSON"
        if not isinstance(parsed, dict):
            return "detail is not a JSON object"
    return None


def classify(line):
    """`(class, event | reason)` for one complete hub line (bytes or str, no trailing newline).

    `valid`: the event dict (the 18 fields). `invalid`: not JSON or not UTF-8, not an object, over 8 KiB, a
    key missing, a wrong type or value. `newer`: an integer `v` above 1, or a key outside the 18 fields and
    `v` (checked first, so a build that renames a field is never misread as damaged)."""
    if isinstance(line, str):
        try:
            line = line.encode("utf-8")
        except UnicodeEncodeError:
            return INVALID, "not UTF-8"
    if len(line) + 1 > MAX_LINE:
        return INVALID, f"line over {MAX_LINE // 1024} KiB"
    try:
        obj = json.loads(line.decode("utf-8"), parse_constant=_no_constant)
    except (UnicodeDecodeError, ValueError, RecursionError):
        return INVALID, "not JSON"
    if not isinstance(obj, dict):
        return INVALID, "not a JSON object"
    version = obj.get("v")
    if (not isinstance(version, bool) and isinstance(version, int) and version > WIRE_VERSION) \
            or set(obj) - EVENT_KEYS - {"v"}:
        return NEWER, "written by a newer build (v or keys)"
    if isinstance(version, bool) or version != WIRE_VERSION or not isinstance(version, int):
        return INVALID, "v is missing or not 1"
    if EVENT_KEYS - set(obj):
        return INVALID, f"key {sorted(EVENT_KEYS - set(obj))[0]} is missing"
    reason = _problem(obj)
    if reason is not None:
        return INVALID, reason
    return VALID, {name: obj[name] for name in competence.EVENT_FIELDS}


@dataclasses.dataclass
class Pull:
    clock: int
    events: bytes
    snapshots: dict  # file name inside seats/ -> bytes


_SEAT_FRAME_RE = re.compile(r"seats/([A-Za-z0-9._-]+\.json)")


def parse_pull(stdout):
    """Parse the read command's stdout into a `Pull`, or raise `TransportError`: the pull is refused whole
    (nothing is merged) for a malformed frame, `events.jsonl` over 32 MiB, more than 64 snapshot files or any
    over 256 KiB."""
    if not stdout.startswith(b"anjir-hub-clock "):
        raise TransportError("hub answer is malformed: no anjir-hub-clock line")
    end = stdout.find(b"\n")
    if end < 0:
        raise TransportError("hub answer is malformed: unterminated clock line")
    try:
        clock = int(stdout[len(b"anjir-hub-clock "):end].decode("ascii"))
    except ValueError:
        raise TransportError("hub answer is malformed: bad clock value") from None
    events, snapshots, position = b"", {}, end + 1
    seen = set()
    while position < len(stdout):
        end = stdout.find(b"\n", position)
        if end < 0 or not stdout.startswith(b"anjir-hub-file ", position):
            raise TransportError("hub answer is malformed: expected an anjir-hub-file frame")
        try:
            head = stdout[position + len(b"anjir-hub-file "):end].decode("ascii")
            name, _, count = head.rpartition(" ")
            if not count.isascii() or not count.isdigit() or not name:
                raise ValueError(head)
            size = int(count)
        except ValueError:
            raise TransportError("hub answer is malformed: bad anjir-hub-file header") from None
        if name in seen:
            raise TransportError(f"hub answer is malformed: {name} listed twice")
        seen.add(name)
        seat = _SEAT_FRAME_RE.fullmatch(name)
        if name == "events.jsonl":
            if size > MAX_EVENTS_FILE:
                raise TransportError(f"hub events.jsonl is over {MAX_EVENTS_FILE // (1024 * 1024)} MiB")
        elif seat is not None:
            if len(snapshots) >= MAX_SNAPSHOTS:
                raise TransportError(f"hub holds more than {MAX_SNAPSHOTS} seat snapshot files")
            if size > MAX_SNAPSHOT:
                raise TransportError(f"hub seat snapshot {name} is over {MAX_SNAPSHOT // 1024} KiB")
        else:
            raise TransportError(f"hub answer is malformed: unexpected file {name}")
        body = stdout[end + 1:end + 1 + size]
        if len(body) != size:
            raise TransportError(f"hub answer is malformed: {name} is shorter than its header says")
        position = end + 1 + size
        if seat is None:
            events = body
        else:
            snapshots[seat.group(1)] = body
    return Pull(clock, events, snapshots)


def split_lines(data):
    """`(complete lines, partial)`: the newline-terminated lines of DATA as bytes without the newline, and 1
    when a last line has no trailing newline (a push in flight or a torn write: ignored for this sync)."""
    lines = data.split(b"\n")
    last = lines.pop()
    return lines, 1 if last else 0


@dataclasses.dataclass
class MergeResult:
    valid: int = 0           # events added to the ledger
    known: int = 0           # valid lines the ledger already held (by id or by the automatic-event key)
    invalid: int = 0
    newer: int = 0
    partial: int = 0
    invalid_lines: list = dataclasses.field(default_factory=list)  # first three line numbers
    newer_lines: list = dataclasses.field(default_factory=list)
    ids: set = dataclasses.field(default_factory=set)  # ids of the valid and known lines of the pull


def merge(conn, lines, partial=0):
    """Insert the valid events of LINES (complete hub lines, bytes) in one transaction; any error rolls
    everything back. `invalid`, `newer` and the PARTIAL count never change the ledger. Authority is not
    checked here: a forged `retire` with valid fields merges (spec D10)."""
    result = MergeResult(partial=partial)
    events = []
    for number, line in enumerate(lines, 1):
        verdict, payload = classify(line)
        if verdict == VALID:
            events.append(payload)
        elif verdict == INVALID:
            result.invalid += 1
            if len(result.invalid_lines) < 3:
                result.invalid_lines.append(number)
        else:
            result.newer += 1
            if len(result.newer_lines) < 3:
                result.newer_lines.append(number)
    with db.tx(conn):
        for event in events:
            if competence.insert_event(conn, event, ignore=True):
                result.valid += 1
            else:
                result.known += 1
            result.ids.add(event["id"])
    return result


# -- sync run, state and age line (R4, R6, R7) -------------------------------------------------------------

def write_state(conn, spec, epoch, skew):
    """Record a fully successful sync: JSON (hub spec, epoch, skew), atomic replace, mode 0600."""
    body = json.dumps({"at": epoch, "hub": spec, "skew": skew}, sort_keys=True, separators=(",", ":"),
                      allow_nan=False)
    _atomic_write(state_path(conn), (body + "\n").encode("ascii"))


def read_state(conn):
    """`{hub, at, skew}` of the last success, or None ("never synced") for a missing or corrupt file."""
    try:
        obj = json.loads(_read_small(state_path(conn)).decode("utf-8"), parse_constant=_no_constant)
    except (OSError, competence.MachineIdError, UnicodeDecodeError, ValueError, RecursionError):
        return None
    if (not isinstance(obj, dict) or set(obj) != {"at", "hub", "skew"} or not isinstance(obj["hub"], str)
            or not _finite(obj["at"]) or not _finite(obj["skew"])):
        return None
    return obj


def format_age(seconds):
    seconds = max(0, int(seconds))
    if seconds < 60:
        return f"{seconds} s"
    if seconds < 3600:
        return f"{seconds // 60} min"
    if seconds < 86400:
        return f"{seconds // 3600} h"
    return f"{seconds // 86400} d"


def age_line(spec, state, now):
    """The one line `fit`, `show` and the admission notice print. Pure: SPEC is the stored hub spec or None,
    STATE the dict of `read_state` or None, NOW a number."""
    if spec is None:
        return "events: local only (no hub)"
    if state is None or state.get("hub") != spec:
        return f"events: never synced with {spec}"
    line = f"events: synced {format_age(now - state['at'])} ago with {spec}"
    if abs(state["skew"]) > SKEW_WARN:
        line += f" (hub clock skew {state['skew']:+.0f} s)"
    return line


def read_sync_summary(conn):
    """`{hub, synced_at, skew}` for a read operation: the stored hub spec (None with no hub) and the last
    success's `at` and `skew`, but only while the state belongs to that spec (else both are None, the CLI's
    "never synced" case). Reads the two files beside the ledger, never the network, never a write; an
    `AnjirError` reading either gives three nulls."""
    try:
        spec, state = read_spec(conn), read_state(conn)
    except AnjirError:
        return {"hub": None, "synced_at": None, "skew": None}
    if spec is not None and state is not None and state.get("hub") == spec:
        return {"hub": spec, "synced_at": state["at"], "skew": state["skew"]}
    return {"hub": spec, "synced_at": None, "skew": None}


@dataclasses.dataclass
class SyncResult:
    hub: str
    lines: int          # complete lines read from events.jsonl, plus a partial one
    merge: MergeResult
    pushed: int         # events sent to the hub
    unsendable: int     # local events skipped because their wire line is over 8 KiB
    skew: float
    warning: str = None
    snapshot_sent: bool = False  # this machine's own seat snapshot was replaced on the hub
    snapshots: int = 0           # valid seat snapshots of other machines that were compared
    snapshot_invalid: list = dataclasses.field(default_factory=list)  # first three file names
    snapshot_newer: list = dataclasses.field(default_factory=list)
    snapshot_invalid_count: int = 0
    snapshot_newer_count: int = 0
    seat_lines: list = dataclasses.field(default_factory=list)  # R9 differences, at most 40 plus `+N more`
    notes: list = dataclasses.field(default_factory=list)       # why a snapshot was not sent or compared


# -- seat differences (R9) ---------------------------------------------------------------------------------

SEAT_LINES_MAX = 40
VALUE_MAX = 60


def local_records(conn):
    """`(seat and actor records of this machine's user layer, None)`, or `(None, reason)` when the configuration
    cannot be read. Read-only: `config_store.read` opens the sibling store without writing."""
    try:
        exported = config.export_records(config_store.read(conn))
    except AnjirError as error:
        return None, f"seat snapshot skipped: {error}"
    return [r for r in exported if r["kind"] in ("seat", "actor")], None


def _peek_machine(conn):
    """This machine's id when `machine-id` already exists and is valid, else None; never creates the file."""
    try:
        text = _read_small(competence.machine_path(conn), 256).decode("ascii", "replace").strip()
    except (OSError, competence.MachineIdError):
        return None
    return text if HEX32.fullmatch(text) else None


def _short(value):
    """VALUE as compact ASCII JSON of at most 60 characters (every control and non-ASCII character escaped, so
    a hub value can never reach the terminal as a control sequence)."""
    text = json.dumps(value, sort_keys=True, ensure_ascii=True, separators=(",", ":"))
    return text if len(text) <= VALUE_MAX else text[:VALUE_MAX - 3] + "..."


def _fields(record):
    fields = dict(record["body"])
    fields["base"], fields["legacy_seat"] = record.get("base"), record.get("legacy_seat")
    return fields


def seat_differences(local, foreign):
    """Every difference between this machine's records LOCAL and the valid snapshots FOREIGN (machine id ->
    snapshot object), as lines `KIND ID FIELD: machine <8 hex> THERE here HERE` for a differing field and
    `KIND ID *: machine <8 hex> present, here absent` (or the reverse) for an id on one side only. Nothing is
    written. Machines in id order, seats before actors, ids and fields sorted."""
    here = {(r["kind"], r["id"]): r for r in local}
    lines = []
    for machine in sorted(foreign):
        snapshot = foreign[machine]
        there = {(r["kind"], r["id"]): r for r in snapshot["seats"] + snapshot["actors"]}
        for key in sorted(set(here) | set(there), key=lambda k: (k[0] != "seat", k[1])):
            kind, entity = key
            head = f"{kind} {entity}"
            if key not in here:
                lines.append(f"{head} *: machine {machine[:8]} present, here absent")
            elif key not in there:
                lines.append(f"{head} *: machine {machine[:8]} absent, here present")
            else:
                theirs, mine = _fields(there[key]), _fields(here[key])
                for field in sorted(set(theirs) | set(mine)):
                    if theirs.get(field) != mine.get(field):
                        lines.append(f"{head} {field}: machine {machine[:8]} {_short(theirs.get(field))} "
                                     f"here {_short(mine.get(field))}")
    if len(lines) > SEAT_LINES_MAX:
        lines = lines[:SEAT_LINES_MAX] + [f"+{len(lines) - SEAT_LINES_MAX} more"]
    return lines


MACHINE_PREFIX_RE = re.compile(r"[0-9a-f]{8,32}")


def find_snapshot(pulled, prefix):
    """The valid snapshot of the one machine whose id starts with PREFIX (8 to 32 lowercase hex), from a `Pull`.
    Raises `AnjirError(2)` for a bad prefix, no machine, several machines, or a snapshot that is not valid."""
    if not isinstance(prefix, str) or not MACHINE_PREFIX_RE.fullmatch(prefix):
        raise AnjirError("MACHINE must be a machine id or a prefix of at least 8 lowercase hex characters", 2)
    names = [name for name in sorted(pulled.snapshots) if name.startswith(prefix)]
    if not names:
        raise AnjirError(f"the hub holds no seat snapshot for machine {prefix}", 2)
    if len(names) > 1:
        raise AnjirError(f"machine prefix {prefix} matches {len(names)} snapshots; give more of the id", 2)
    verdict, reason, snapshot = _snapshot_class(names[0], pulled.snapshots[names[0]])
    if verdict != VALID:
        raise AnjirError(f"the seat snapshot of machine {prefix} is {verdict}: {reason}", 2)
    return snapshot


def sync_once(conn, hub, now):
    """Pull, merge, push, then record success. HUB is a `Hub`; NOW is a callable returning local epoch seconds
    (read before and after the pull and once more at success).

    A failure before the merge commits leaves the ledger and `sync-state` untouched; a push failure keeps the
    merge, raises its `TransportError` and leaves `sync-state` untouched. The push sends every local event whose
    id the pull did not return, in (`at`, `id`) order, so a hub that lost events is refilled and a restored
    machine gets its own history back. It also carries this machine's seat snapshot when that differs from its
    own file as just pulled (R9); pulled snapshots of other machines are compared with the local export and
    reported, never applied, and `config.db` is only read."""
    records, note = local_records(conn)
    machine = None
    if records:  # a machine with no seat or actor record sends no snapshot and needs no id for it
        try:
            machine = competence.machine_id(conn)
        except competence.MachineIdError as error:
            raise AnjirError(str(error), 1) from error
    own = machine or _peek_machine(conn)
    t0 = now()
    raw = hub.pull()
    t1 = now()
    pulled = parse_pull(raw)
    lines, partial = split_lines(pulled.events)
    merged = merge(conn, lines, partial)
    outgoing, unsendable = [], 0
    for event in competence.read_events(conn):
        if event["id"] in merged.ids:
            continue
        try:
            outgoing.append(to_wire(event))
        except AnjirError:
            unsendable += 1
    notes = [note] if note else []
    own_name = own + ".json" if own else None
    held, foreign, bad = None, {}, {INVALID: [], NEWER: []}
    for name in sorted(pulled.snapshots):
        verdict, _, parsed = _snapshot_class(name, pulled.snapshots[name])
        if name == own_name:
            held = (verdict, parsed)
        elif verdict == VALID:
            foreign[parsed["machine"]] = parsed
        else:
            bad[verdict].append(name)
    snapshot = None
    if records:
        try:
            snapshot = build_snapshot(records, machine, t0)
        except AnjirError as error:
            notes.append(f"seat snapshot not sent: {error}")
    # held absent, damaged or different: replace; a `newer` file was written by a newer build: leave it alone
    send_snapshot = snapshot is not None and (
        held is None or held[0] == INVALID or (held[0] == VALID and not snapshot_equal(held[1], snapshot)))
    if outgoing or send_snapshot:
        if send_snapshot:
            payload = push_payload(b"".join(outgoing), own_name, snapshot_bytes(snapshot))
        else:
            payload = push_payload(b"".join(outgoing))
        hub.push(payload)
    skew = pulled.clock - (t0 + t1) / 2
    warning = None
    if abs(skew) > SKEW_WARN:
        warning = (f"warning: the hub clock differs from this machine by {skew:+.0f} s (over {SKEW_WARN} s); "
                   f"event order is unchanged")
    try:
        write_state(conn, hub.spec, now(), skew)
    except (OSError, competence.MachineIdError) as error:
        # the push succeeded and the merge is kept; only the record of success is missing (R5: exit 1, not a refusal)
        raise AnjirError(f"sync-state could not be written after a successful sync: "
                         f"{getattr(error, 'strerror', None) or error}", 1) from error
    return SyncResult(hub.spec, len(lines) + partial, merged, len(outgoing), unsendable, skew, warning,
                      snapshot_sent=send_snapshot, snapshots=len(foreign),
                      snapshot_invalid=bad[INVALID][:3], snapshot_newer=bad[NEWER][:3],
                      snapshot_invalid_count=len(bad[INVALID]), snapshot_newer_count=len(bad[NEWER]),
                      seat_lines=seat_differences(records, foreign) if records is not None else [],
                      notes=notes)


def status_data(conn):
    """Read-only: `{spec, state, events, machines}` with the number of events and, per machine, its count. Opens
    no transport and writes nothing; a ledger without the events table has none."""
    machines = {}
    if conn.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name=?",
                    (competence.TABLE,)).fetchone() is not None:
        for machine, count in conn.execute(
                f"SELECT machine, COUNT(*) FROM {competence.TABLE} GROUP BY machine ORDER BY machine"):
            machines[machine] = count
    return {"spec": read_spec(conn), "state": read_state(conn), "events": sum(machines.values()),
            "machines": machines}
