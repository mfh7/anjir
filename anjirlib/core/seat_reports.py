"""PX8 (R10, R11, R12; AC7, AC8): report parsing/ingestion and the detached Mac stream recorder.

Task 5 (spec §10): `parse_trace`/`insert_reports`/`ingest_trace` read a VPS strace trace and store the four
approved report classes. That path is pure and in-process: it starts no process, touches the filesystem only to
read the named trace, and returns report warnings, never a verdict.

Task 6 (spec §9): `ensure_mac_recorder`/`recorder_main` own the one detached best-effort Mac `log stream`
recorder at the installation's anjir home; `ingest_mac` decodes its retained ndjson bytes and commits report
rows plus the ending byte offset in one ledger transaction, with the cursor re-read inside that transaction.
`register_database` maintains the served-ledger list. Every condition here (marker, rate, loss, late,
malformed) is a report warning: enforcement and completion are decided by the self-test and the process-tree
bound in `seat_sandbox`, not here.
"""
import json, os, posixpath, re, sqlite3, subprocess, sys, time

from anjirlib.core import process_identity, seat_sandbox
from anjirlib.core.errors import AnjirError
import anjirlib.core.seat_runs as seat_runs

# Spec §7 trace set minus the calls that cannot write. The set is enumerated independently here and
# `tests/test_seat_reports.py` checks it against the backend: the partition equals
# `seat_sandbox.TRACE_SYSCALLS`.
WRITE_SYSCALLS = frozenset((
    "open", "openat", "openat2", "creat", "mkdir", "mkdirat", "mknodat", "unlink", "unlinkat", "rmdir",
    "rename", "renameat", "renameat2", "link", "linkat", "symlink", "symlinkat", "truncate", "ftruncate",
    "chmod", "fchmod", "fchmodat", "fchmodat2", "chown", "fchown", "fchownat", "lchown", "utimensat",
    "utimes", "futimesat", "setxattr", "lsetxattr", "fsetxattr", "removexattr", "lremovexattr",
    "fremovexattr",
))
NON_WRITE_SYSCALLS = frozenset((
    "exit_group", "chdir", "fchdir", "clone", "clone3", "fork", "vfork", "execve",
))

# Spec §11: the four approved report classes. There is no violation, gap or completeness class.
CLASSES = ("denied", "expected-denied", "allowed-shared", "unresolved")

# Spec §10: the refusal results that make a candidate row; every other error is omitted.
REFUSAL_ERRNOS = ("EROFS", "EACCES", "EPERM", "EXDEV")

# The flags that make an `open`-family call a write (spec §10: only these are write calls).
WRITE_OPEN_FLAGS = ("O_WRONLY", "O_RDWR", "O_CREAT", "O_TRUNC", "O_APPEND", "O_TMPFILE")

PID_RE = re.compile(r"^(\d+)\s+(.*)$", re.S)
TS_RE = re.compile(r"^(\d+\.\d+)\s+(.*)$", re.S)
UNFINISHED_RE = re.compile(r"^(.*?)\s*<unfinished \.\.\.>$", re.S)
RESUMED_RE = re.compile(r"^<\.\.\. ([A-Za-z_][A-Za-z0-9_]*) resumed>(.*)$", re.S)
CALL_RE = re.compile(r"^([A-Za-z_][A-Za-z0-9_]*)\((.*)\)\s*=\s*(.*)$", re.S)
ERR_RE = re.compile(r"^-1\s+([A-Z][A-Z0-9_]*)\b")
OK_RE = re.compile(r"^(?:(-?\d+)|(\?))")
AT_FDCWD_RE = re.compile(r"^AT_FDCWD(?:<(.*)>)?$", re.S)
FD_RE = re.compile(r"^(\d+)(?:<(.*)>)?$", re.S)
CLONE_FS_FLAG = "CLONE_FS"


# ---------------------------------------------------------------------------------------------------------
# Token and argument decoding
# ---------------------------------------------------------------------------------------------------------

_ESCAPES = {"n": "\n", "t": "\t", "r": "\r", "0": "\0", "\\": "\\", '"': '"', "'": "'", "a": "\a",
            "b": "\b", "f": "\f", "v": "\v"}


def _decode_string(text, start):
    """Decode the C string literal beginning at `text[start] == '"'`.

    Returns `(value, end, truncated)`: the decoded value, the index just past the closing quote, and whether
    the literal was cut by strace's `-s` limit (a closing quote followed by `...`)."""
    out, i = [], start + 1
    while i < len(text):
        char = text[i]
        if char == "\\":
            if i + 1 >= len(text):
                return "".join(out), len(text), True
            nxt = text[i + 1]
            if nxt == "x":
                digits = text[i + 2:i + 4]
                try:
                    out.append(chr(int(digits, 16)))
                    i += 2 + len(digits)
                    continue
                except ValueError:
                    out.append(nxt)
                    i += 2
                    continue
            if nxt in "01234567":
                digits = text[i + 1:i + 4]
                octal = digits[:3] if all(c in "01234567" for c in digits[:3]) else digits[:1]
                out.append(chr(int(octal, 8)))
                i += 1 + len(octal)
                continue
            out.append(_ESCAPES.get(nxt, nxt))
            i += 2
            continue
        if char == '"':
            truncated = text[i + 1:i + 4] == "..."
            return "".join(out), i + 1, truncated
        out.append(char)
        i += 1
    return "".join(out), len(text), True


def _split_args(text):
    """Split a call's argument text on top-level commas, honouring strings, nesting and `<...>` annotations."""
    args, current = [], []
    depth = 0
    i = 0
    while i < len(text):
        char = text[i]
        if char == '"':
            _value, end, _truncated = _decode_string(text, i)
            current.append(text[i:end])
            i = end
            continue
        if char in "([{":
            depth += 1
        elif char in ")]}":
            depth -= 1
        if char == "," and depth == 0:
            args.append("".join(current).strip())
            current = []
        else:
            current.append(char)
        i += 1
    tail = "".join(current).strip()
    if tail:
        args.append(tail)
    return args


def _token(raw):
    """Classify one raw argument: `string`, `at` (AT_FDCWD), `fd` (an annotated/plain descriptor), `other`."""
    raw = raw.strip()
    if raw.startswith('"'):
        value, end, truncated = _decode_string(raw, 0)
        return {"kind": "string", "value": value, "raw": raw[:end], "truncated": truncated}
    match = AT_FDCWD_RE.match(raw)
    if match:
        return {"kind": "at", "value": match.group(1), "raw": raw, "truncated": False}
    match = FD_RE.match(raw)
    if match:
        return {"kind": "fd", "value": int(match.group(1)), "path": match.group(2), "raw": raw,
                "truncated": False}
    return {"kind": "other", "value": raw, "raw": raw, "truncated": False}


def _flags_of(raw):
    """The uppercase flag names of a flags argument (`O_WRONLY|O_CREAT` or `{flags=O_RDWR, mode=0644}`)."""
    return frozenset(re.findall(r"\b[A-Z][A-Z0-9_]*\b", raw))


# ---------------------------------------------------------------------------------------------------------
# Per-pid state: cwd, descriptor annotations and the process name
# ---------------------------------------------------------------------------------------------------------

class _State:
    """Per-pid cwd, descriptor map and process name; a child inherits all three at creation."""

    def __init__(self, cwd):
        self.pids = {}
        self.default_cwd = cwd
        self.warnings = []

    def of(self, pid):
        if pid not in self.pids:
            self.pids[pid] = {"cwd": self.default_cwd, "fds": {}, "process": None}
        return self.pids[pid]

    def inherit(self, parent, child):
        parent_state = self.of(parent)
        self.pids[child] = {"cwd": parent_state["cwd"], "fds": dict(parent_state["fds"]),
                            "process": parent_state["process"]}

    def base_for(self, pid, token):
        """The directory a relative path is resolved against: an annotated dirfd, else the tracked cwd."""
        if token is not None and token["kind"] == "at" and token.get("value"):
            return posixpath.normpath(token["value"])
        if token is not None and token["kind"] == "fd" and token.get("path"):
            return posixpath.normpath(token["path"])
        return self.of(pid)["cwd"]


def _resolve(raw, base):
    """Lexically resolve a path; never touch the filesystem (no symlink or existence lookups)."""
    if raw is None:
        return None
    if raw.startswith("/"):
        return posixpath.normpath(raw)
    if base is None:
        return None
    return posixpath.normpath(posixpath.join(base, raw))


# ---------------------------------------------------------------------------------------------------------
# Candidate extraction: the write targets of one call, in argument order
# ---------------------------------------------------------------------------------------------------------

# Per-syscall write-target argument positions: `(path index, dirfd index or None)`, in argument order.
# `symlink`'s link location is a write target while its target text is not (spec §10). One entry per line so
# each family can be removed independently by the mutation table.
_TARGETS = {
    "open": ((0, None),),
    "openat": ((1, 0),),
    "openat2": ((1, 0),),
    "creat": ((0, None),),
    "mkdir": ((0, None),),
    "mkdirat": ((1, 0),),
    "mknodat": ((1, 0),),
    "unlink": ((0, None),),
    "unlinkat": ((1, 0),),
    "rmdir": ((0, None),),
    "rename": ((0, None), (1, None)),
    "renameat": ((1, 0), (3, 2)),
    "renameat2": ((1, 0), (3, 2)),
    "link": ((0, None), (1, None)),
    "linkat": ((1, 0), (3, 2)),
    "symlink": ((1, None),),
    "symlinkat": ((2, 1),),
    "truncate": ((0, None),),
    "chmod": ((0, None),),
    "fchmodat": ((1, 0),),
    "fchmodat2": ((1, 0),),
    "chown": ((0, None),),
    "fchownat": ((1, 0),),
    "lchown": ((0, None),),
    "utimensat": ((1, 0),),
    "utimes": ((0, None),),
    "futimesat": ((1, 0),),
    "setxattr": ((0, None),),
    "lsetxattr": ((0, None),),
    "removexattr": ((0, None),),
    "lremovexattr": ((0, None),),
}
# Descriptor-only calls: the path comes from the `-y` annotation (or, without one, from the tracked fd map).
_FD_TARGETS = {
    "ftruncate",
    "fchmod",
    "fchown",
    "fsetxattr",
    "fremovexattr",
}


def _decode_args(args):
    """Decoded values of every argument, in order; a non-string argument keeps its raw text."""
    out = []
    for arg in args:
        token = _token(arg)
        out.append(token["value"] if token["kind"] == "string" else token["raw"])
    return out


def _fd_path(token, pid, state):
    """The path behind a descriptor token: its `-y` annotation, else the map an earlier open registered."""
    if token.get("path"):
        return posixpath.normpath(token["path"])
    return state.of(pid)["fds"].get(token["value"])


def _path_targets(name, args, pid, state):
    """`[(raw_text, resolved_or_None, truncated)]` for the write targets of one call, in argument order."""
    toks = [_token(arg) for arg in args]
    if name in _FD_TARGETS:
        if not toks:
            return []
        token = toks[0]
        if token["kind"] != "fd":
            return [(token["raw"], None, False)]
        path = _fd_path(token, pid, state)
        return [(token["raw"], path, False)]
    positions = _TARGETS.get(name)
    if not positions:
        return []
    out = []
    for index, dirfd_index in positions:
        if index >= len(toks):
            continue
        token = toks[index]
        if token["kind"] != "string":
            out.append((token["raw"], None, False))
            continue
        if token["truncated"]:
            # A truncated path stays raw: never guessed and never resolved against a grant.
            out.append((token["value"], None, True))
            continue
        dirfd = toks[dirfd_index] if dirfd_index is not None and dirfd_index < len(toks) else None
        out.append((token["value"], _resolve(token["value"], state.base_for(pid, dirfd)), False))
    return out


def _is_write_open(name, args):
    """Spec §10: only an open-family call with a write flag is a write; read-only opens never are."""
    if name == "creat":
        return True
    if name in ("open", "openat", "openat2"):
        flags = args[1] if name == "open" else args[2]
        return bool(_flags_of(flags) & set(WRITE_OPEN_FLAGS))
    return True


# ---------------------------------------------------------------------------------------------------------
# Policy matching
# ---------------------------------------------------------------------------------------------------------

def _under(path, directory):
    return path == directory or path.startswith(directory.rstrip("/") + "/")


def _pattern_re(pattern):
    star = ("[0-9a-f]+" if posixpath.basename(pattern) in seat_sandbox.HEX_PID_PATTERNS
            else "[^/]*")
    out, i = [], 0
    while i < len(pattern):
        char = pattern[i]
        if char == "*":
            out.append(star)
        else:
            out.append(re.escape(char))
        i += 1
    return re.compile("^" + "".join(out) + "$")


def _entry_matches(entry, path):
    kind = entry.get("kind")
    if kind == "file":
        return path == entry["path"]
    if kind == "pattern":
        return bool(_pattern_re(entry["path"]).match(path))
    return _under(path, entry["path"])


def _null_grants(policy):
    """Spec §5/§10: entries whose VPS grant is null are the `expected-denied` list; they are never widened."""
    return [entry for entry in policy.get("grants", ()) if entry.get("vps_grant") is None]


def _shared_paths(policy):
    """Spec §10: resolved shared harness/cache paths, including an explicit absolute VPS parent grant."""
    out = []
    for entry in policy.get("grants", ()):
        if not entry.get("shared") or entry.get("vps_grant") is None:
            continue
        grant = entry["vps_grant"]
        out.append(posixpath.normpath(grant if grant != "self" else entry["path"]))
    return out


def _own_paths(policy):
    """The run's own cwd, area and /dev grants: their successful writes are omitted, not reported."""
    return [posixpath.normpath(entry["path"]) for entry in policy.get("grants", ())
            if not entry.get("shared") and entry.get("vps_grant") is not None]


def _control_root(policy):
    root = policy.get("control_dir")
    return posixpath.normpath(root) if root else None


def _is_control(path, control):
    if not control or path is None:
        return False
    return _under(path, control)


# ---------------------------------------------------------------------------------------------------------
# Classification (spec §10, verbatim order)
# ---------------------------------------------------------------------------------------------------------

def _classify(name, args, targets, result, *, pid, state, null_entries, shared, own, control):
    """Classify one candidate call. Returns `(rows, diagnostics)` with zero or more report dicts."""
    if not _is_write_open(name, args):
        return [], []
    targets = [t for t in targets if not _is_control(t[1], control) and not _is_control(t[0], control)]
    if not targets:
        return [], []  # control calls are removed before classification
    errno_name = result.get("errno")
    diagnostics = []
    if errno_name in REFUSAL_ERRNOS:
        for raw, resolved, truncated in targets:
            if resolved is not None and any(_entry_matches(e, resolved) for e in null_entries):
                return [_row(cls="expected-denied", path=resolved, resolved=True, name=name, args=args,
                             targets=targets, result=result, pid=pid, state=state,
                             target_index=0)], diagnostics
        raw, resolved, truncated = targets[0]
        return [_row(cls="denied", path=resolved if resolved is not None else raw,
                     resolved=resolved is not None, name=name, args=args, targets=targets, result=result,
                     pid=pid, state=state, target_index=0)], diagnostics
    if errno_name is not None:
        return [], []  # other errors are omitted
    rows = []
    for index, (raw, resolved, truncated) in enumerate(targets):
        if resolved is not None and any(_under(resolved, path) for path in shared):
            rows.append(_row(cls="allowed-shared", path=resolved, resolved=True, name=name, args=args,
                             targets=targets, result=result, pid=pid, state=state, target_index=index))
    if rows:
        return rows, diagnostics
    unresolved = [t for t in targets if t[1] is None]
    if unresolved:
        # Rule 4: a success with an unresolved write path. A truncated or unknown path is never guessed and
        # never resolved against a grant; the raw argument is retained.
        return [_row(cls="unresolved", path=unresolved[0][0], resolved=False, name=name, args=args,
                     targets=targets, result=result, pid=pid, state=state, target_index=0)], diagnostics
    if all(t[1] is not None and any(_under(t[1], path) for path in own) for t in targets):
        return [], []  # rule 5: the run's own successful writes are omitted
    diagnostics.append(f"unexpected-success: {name} wrote {targets[0][1]!r} outside every shared grant; "
                       f"stored as a report diagnostic, not a violation class")
    return [], diagnostics


def _row(*, cls, path, resolved, name, args, targets, result, pid, state, target_index):
    """One §11 report dict (every column except the automatic `id`).

    `detail` retains every call argument (`args` decoded, `raw_args` as printed) plus the resolution facts, so
    a truncated, unknown or unresolved path is visible without becoming a guessed report path."""
    detail = {
        "syscall": name,
        "args": _decode_args(args),
        "raw_args": list(args),
        "write_paths": [t[1] if t[1] is not None else t[0] for t in targets],
        "truncated": any(t[2] for t in targets),
        "unresolved": not resolved,
        "result": result.get("text"),
    }
    if result.get("errno"):
        detail["errno"] = result["errno"]
    return {
        "run_id": None,  # filled by the caller from the run dict
        "project_id": None,
        "class": cls,
        "process": state.of(pid)["process"],
        "pid": pid,
        "operation": name,
        "path": path,
        "at": result.get("at"),
        "late": 0,
        "count": 1,
        "detail": json.dumps(detail, sort_keys=True),
        "source_key": None,
        "target_index": target_index,
    }


# ---------------------------------------------------------------------------------------------------------
# Line parsing
# ---------------------------------------------------------------------------------------------------------

def _parse_result(text):
    """`{"text":..., "errno": name|None, "value": int|None, "unknown": bool}` for the text after `= `."""
    text = text.strip()
    match = ERR_RE.match(text)
    if match:
        return {"text": text, "errno": match.group(1), "value": -1, "unknown": False}
    match = OK_RE.match(text)
    if match:
        if match.group(2):
            return {"text": text, "errno": None, "value": None, "unknown": True}
        return {"text": text, "errno": None, "value": int(match.group(1)), "unknown": False}
    return {"text": text, "errno": None, "value": None, "unknown": True}


def _cwd_change(name, args, pid, state):
    """Apply a successful chdir/fchdir; a failed change never updates the tracked cwd."""
    toks = [_token(arg) for arg in args]
    if name == "chdir":
        raw = toks[0].get("value") if toks[0]["kind"] == "string" else None
        new = _resolve(raw, state.of(pid)["cwd"])
    else:
        token = toks[0]
        new = posixpath.normpath(token["path"]) if token["kind"] == "fd" and token.get("path") else None
    if new is not None:
        state.of(pid)["cwd"] = new


def _creation(name, args, pid, state, result):
    """fork/vfork/clone/clone3: the child inherits cwd, descriptors and process name at creation."""
    if result.get("value") is None or result["value"] <= 0:
        return
    child = result["value"]
    state.inherit(pid, child)
    flags = args[1] if name == "clone" and len(args) > 1 else (args[0] if name == "clone3" else "")
    if CLONE_FS_FLAG in _flags_of(flags):
        state.warnings.append(
            f"CLONE_FS: pid {child} shares its cwd with pid {pid}; a later chdir may make this run's report "
            f"paths inaccurate. This is a report limitation, not an enforcement input.")


def _execve(args, pid, state, result):
    """execve names the process for its pid (and, by inheritance, its later children)."""
    if result.get("value") != 0:
        return
    toks = [_token(arg) for arg in args]
    if not toks or toks[0]["kind"] != "string":
        return
    state.of(pid)["process"] = posixpath.basename(toks[0]["value"]) or None


def _register_fds(name, args, pid, state, result):
    """A successful open-family call maps its returned descriptor to the resolved path for `-y`-less calls."""
    if result.get("value") is None or result["value"] < 0:
        return
    if name not in ("open", "openat", "openat2", "creat"):
        return
    targets = _path_targets(name, args, pid, state)
    if targets and targets[0][1] is not None:
        state.of(pid)["fds"][result["value"]] = targets[0][1]


# ---------------------------------------------------------------------------------------------------------
# Public API
# ---------------------------------------------------------------------------------------------------------

def parse_trace(lines, *, run, policy):
    """Parse `(byte offset, text)` trace lines into §11 report dicts plus report warnings.

    The return value is reports only: no parser result is a containment verdict."""
    run_id = run.get("run_id")
    project_id = run.get("project_id")
    cwd = run.get("cwd")
    now = time.time()
    state = _State(posixpath.normpath(cwd) if cwd else None)
    null_entries = _null_grants(policy)
    shared = _shared_paths(policy)
    own = _own_paths(policy)
    control = _control_root(policy)
    pending = {}
    rows = []
    for offset, text in lines:
        line = text.rstrip("\n")
        if not line.strip():
            continue
        pid = None
        match = PID_RE.match(line)
        if match:
            pid = int(match.group(1))
            line = match.group(2)
        if line.startswith("+++"):
            continue  # `+++ exited with N +++` / `+++ killed by SIG +++` carry no write
        stamp = None
        match = TS_RE.match(line)
        if match:
            stamp = float(match.group(1))
            line = match.group(2)
        match = RESUMED_RE.match(line)
        if match:
            name, tail = match.group(1), match.group(2)
            start = pending.pop((pid, name), None)
            if start is None:
                continue
            line = start + tail
        else:
            match = UNFINISHED_RE.match(line)
            if match:
                pending[(pid, _call_name(match.group(1)))] = match.group(1)
                continue
        match = CALL_RE.match(line)
        if not match:
            continue
        name, arg_text, result_text = match.group(1), match.group(2), match.group(3)
        args = _split_args(arg_text)
        result = _parse_result(result_text)
        result["at"] = stamp if stamp is not None else now
        if result["unknown"]:
            continue
        if name == "execve":
            _execve(args, pid, state, result)
            continue
        if name in ("chdir", "fchdir"):
            if result["value"] == 0:
                _cwd_change(name, args, pid, state)
            continue
        if name in ("clone", "clone3", "fork", "vfork"):
            _creation(name, args, pid, state, result)
            continue
        if name == "exit_group":
            continue
        if name not in WRITE_SYSCALLS:
            continue
        _register_fds(name, args, pid, state, result)
        targets = _path_targets(name, args, pid, state)
        if not targets:
            continue
        call_rows, diagnostics = _classify(name, args, targets, result, pid=pid, state=state,
                                           null_entries=null_entries, shared=shared, own=own,
                                           control=control)
        state.warnings.extend(diagnostics)
        for index, row in enumerate(call_rows):
            row["run_id"] = run_id
            row["project_id"] = project_id
            row["source_key"] = f"{run_id}:trace:{offset}:{row.pop('target_index')}"
            rows.append(row)
    return rows, state.warnings


def _call_name(text):
    match = re.match(r"^([A-Za-z_][A-Za-z0-9_]*)\(", text)
    return match.group(1) if match else ""


REPORT_COLUMNS = ("run_id", "project_id", "class", "process", "pid", "operation", "path", "at", "late",
                  "count", "detail", "source_key")


def insert_reports(conn, reports):
    """Insert report rows idempotently: the source key (run, trace offset, target index) is the retry key."""
    placeholders = ", ".join("?" for _ in REPORT_COLUMNS)
    statement = (f"INSERT OR IGNORE INTO seat_write_reports({', '.join(REPORT_COLUMNS)}) "
                 f"VALUES({placeholders})")
    for row in reports:
        conn.execute(statement, tuple(row[column] for column in REPORT_COLUMNS))


def ingest_trace(conn, run):
    """Read a run's trace file and store its reports. Returns report warnings only, never a verdict."""
    path = run.get("trace_path")
    if not path:
        return [f"trace-missing: no trace path for run {run.get('run_id')}; report rows are absent. "
                f"This is a report warning, not an enforcement or completion verdict."]
    try:
        with open(path, "rb") as handle:
            data = handle.read()
    except OSError as error:
        return [f"trace-missing: {path} is unreadable ({error.__class__.__name__}); report rows are absent. "
                f"This is a report warning, not an enforcement or completion verdict."]
    lines, offset = [], 0
    for chunk in data.split(b"\n"):
        if chunk:  # the byte offset advances across empty and trailing lines; they carry no report
            lines.append((offset, chunk.decode("utf-8", "replace")))
        offset += len(chunk) + 1
    reports, warnings = parse_trace(lines, run=run, policy=run.get("policy") or {})
    insert_reports(conn, reports)
    return warnings


# =========================================================================================================
# PX8 Task 6 (spec §9, R10/R12; AC7): the detached Mac recorder, the per-ledger cursor and atomic
# offset ingestion. The recorder is a separate process at the installation's anjir home; this module
# decodes its retained ndjson bytes, classifies them against each run's stored expanded policy and
# commits the report rows and the ending byte offset in one ledger transaction. Every condition here is
# a report warning: no marker, rate, loss, late or malformed condition returns or changes an exit.
# =========================================================================================================
import datetime, fcntl, subprocess, sys, uuid  # noqa: E402

# Spec §9: the exact recorder command and predicate. No other form is accepted for reuse validation.
MAC_STREAM_PREDICATE = 'sender == "Sandbox" AND composedMessage CONTAINS "anjir:"'
MAC_STREAM_ARGV = ("/usr/bin/log", "stream", "--style", "ndjson", "--predicate", MAC_STREAM_PREDICATE)
MAC_TAG_PREFIX = "anjir:"
# The deny/allow head of a Sandbox composed message (spike 19/36/54): `Sandbox: <proc>(<pid>) deny(1) <op> <path>`.
MAC_MESSAGE_RE = re.compile(
    r"^Sandbox:\s+(?P<process>\S+?)\((?P<pid>\d+)\)\s+(?P<action>deny|allow)(?:\((?P<flag>\d+)\))?"
    r"\s+(?P<operation>\S+)(?:\s+(?P<path>.*))?$", re.S)
MAC_CTL_SUFFIX = ":ctl"


def _runner_dir(anjir_home):
    """Spec §9: recorder state is under the *installation's* anjir home, never a request's ledger dir."""
    return os.path.join(anjir_home, "runner")


def _stream_path(anjir_home):
    return os.path.join(_runner_dir(anjir_home), "mac-stream.ndjson")


def _record_path(anjir_home):
    return os.path.join(_runner_dir(anjir_home), "mac-recorder.json")


def _lock_path(anjir_home):
    return os.path.join(_runner_dir(anjir_home), "mac-recorder.lock")


def _private_dir(path):
    os.makedirs(path, mode=0o700, exist_ok=True)
    return path


def _atomic_json(path, value):
    """Replace `path` atomically with `value` as canonical JSON, mode 0600 (spec §9)."""
    tmp = f"{path}.tmp-{os.getpid()}-{uuid.uuid4().hex[:8]}"
    fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    try:
        os.fchmod(fd, 0o600)
        os.write(fd, (json.dumps(value, sort_keys=True) + "\n").encode("utf-8"))
    finally:
        os.close(fd)
    os.replace(tmp, path)
    return path


def _process_start(pid):
    """The pid's ps-compatible start identity (spec §9: reuse is never validated by pid alone)."""
    if sys.platform == "darwin":
        try:
            info = process_identity.process_info(pid)
        except (OSError, ValueError):
            return None
        return None if info is None else " ".join(info["lstart"].split())
    try:
        proc = subprocess.run(["/bin/ps", "-o", "lstart=", "-p", str(int(pid))], capture_output=True,
                              text=True, env={**os.environ, "LC_ALL": "C"})
    except (OSError, ValueError):
        return None
    text = " ".join(proc.stdout.split())
    return text or None


def _process_alive(pid):
    """A live, non-zombie process (a zombie has ended and must not count as a recorder)."""
    try:
        os.kill(int(pid), 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    except (OSError, ValueError):
        return False
    if sys.platform == "darwin":
        try:
            info = process_identity.process_info(pid)
        except (OSError, ValueError):
            return False
        return info is not None and not info["zombie"]
    proc = subprocess.run(["/bin/ps", "-o", "stat=", "-p", str(int(pid))], capture_output=True, text=True)
    out = proc.stdout.strip()
    return bool(out) and not out.startswith("Z")


def _spawn_detached(argv, stdout_fd):
    """Start `argv` as a double-forked, own-session process with `/dev/null` stdin and `stdout_fd` as
    stdout, and return its pid (spec §9). The double fork leaves the recorder reparented, so neither a
    runner restart nor the recorder's own exit leaves a zombie in this process, and no `Popen` handle is
    held for a process this launcher must never wait on."""
    read_fd, write_fd = os.pipe()
    middle = os.fork()
    if middle == 0:  # first child: fork the recorder, report its pid, exit
        try:
            os.close(read_fd)
            pid = os.fork()
            if pid == 0:  # the recorder itself
                try:
                    os.setsid()
                    devnull = os.open(os.devnull, os.O_RDONLY)
                    os.dup2(devnull, 0)
                    os.dup2(stdout_fd, 1)
                    os.dup2(devnull, 2)
                    os.close(devnull)
                    os.close(write_fd)
                    os.execv(argv[0], argv)
                finally:
                    os._exit(127)
            os.write(write_fd, str(pid).encode())
        finally:
            os._exit(0)
    os.close(write_fd)
    chunks = []
    while True:
        chunk = os.read(read_fd, 32)
        if not chunk:
            break
        chunks.append(chunk)
    os.close(read_fd)
    os.waitpid(middle, 0)
    text = b"".join(chunks).decode("ascii", "replace").strip()
    if not text.isdigit():
        raise OSError("the detached recorder did not report its pid")
    return int(text)


def _read_record(anjir_home):
    try:
        with open(_record_path(anjir_home), encoding="utf-8") as handle:
            return json.load(handle)
    except (OSError, ValueError):
        return None


def ensure_mac_recorder(anjir_home, *, recorder_argv=None):
    """Spec §9: start or reuse the one detached Mac stream recorder for this installation home.

    Returns the record dict plus `status` (`started`/`reused`) and, on a restart, `reason` and
    `previous_pid`. Reuse requires a live pid whose start identity, argv and predicate all match the
    stored record; a mismatch starts a replacement and leaves the old recorder running, because a
    runner restart or an upgrade never kills the stream. `recorder_argv` is a test seam: production
    uses exactly `MAC_STREAM_ARGV`.
    """
    _private_dir(_runner_dir(anjir_home))
    argv = list(MAC_STREAM_ARGV if recorder_argv is None else recorder_argv)
    predicate = MAC_STREAM_PREDICATE
    stream = _stream_path(anjir_home)
    fd = os.open(stream, os.O_WRONLY | os.O_CREAT | os.O_APPEND, 0o600)
    try:
        os.fchmod(fd, 0o600)
        info = os.fstat(fd)
        lock_fd = os.open(_lock_path(anjir_home), os.O_RDWR | os.O_CREAT, 0o600)
        try:
            fcntl.flock(lock_fd, fcntl.LOCK_EX)
            record = _read_record(anjir_home)
            reason = None
            previous = None
            if record:
                previous = record.get("pid")
                if record.get("argv") != argv or record.get("predicate") != predicate:
                    reason = "argv-mismatch"
                elif not _process_alive(previous):
                    reason = "pid-dead"
                elif record.get("start") != _process_start(previous):
                    reason = "start-mismatch"
                elif record.get("stream") != stream:
                    reason = "stream-mismatch"
            else:
                reason = "no-record"
            if reason is None:
                return {**record, "status": "reused"}
            pid = _spawn_detached(argv, fd)
            record = {"pid": pid, "start": _process_start(pid), "argv": argv,
                      "predicate": predicate, "stream": stream, "home": anjir_home,
                      "device": info.st_dev, "inode": info.st_ino, "protocol": 1}
            _atomic_json(_record_path(anjir_home), record)
            return {**record, "status": "started", "reason": reason, "previous_pid": previous}
        finally:
            fcntl.flock(lock_fd, fcntl.LOCK_UN)
            os.close(lock_fd)
    finally:
        os.close(fd)


def recorder_main(anjir_home, *, argv=None):
    """The private detached recorder entrypoint (`python -B -m anjirlib.core.seat_reports
    --mac-recorder --anjir-home HOME`). It opens the retained append stream mode 0600, redirects its own
    stdin from `/dev/null` and its stdout to the stream, then execs the exact `log stream` argv, so the
    recorder process *is* the stream: a runner restart cannot end it, and it holds no other descriptor.
    Returns 2 only when the stream cannot be started.
    """
    stream = _stream_path(anjir_home)
    _private_dir(_runner_dir(anjir_home))
    command = list(MAC_STREAM_ARGV if argv is None else argv)
    try:
        fd = os.open(stream, os.O_WRONLY | os.O_CREAT | os.O_APPEND, 0o600)
        os.fchmod(fd, 0o600)
        devnull = os.open(os.devnull, os.O_RDONLY)
        os.dup2(devnull, 0)
        os.dup2(fd, 1)
        os.close(fd)
        os.close(devnull)
        os.execv(command[0], command)
    except OSError as error:
        sys.stderr.write(f"anjir: mac recorder: cannot start {command[0]}: {error}\n")
        return 2
    return 0  # unreachable after a successful exec


def register_database(anjir_home, db_path):
    """Spec §9: add one absolute ledger path to `runner/databases.json`, atomically replaced (no secrets)."""
    if not os.path.isabs(db_path):
        raise ValueError(f"a served database path must be absolute, got {db_path!r}")
    runner = _private_dir(_runner_dir(anjir_home))
    path = os.path.join(runner, "databases.json")
    try:
        with open(path, encoding="utf-8") as handle:
            stored = json.load(handle)
    except (OSError, ValueError):
        stored = None
    paths = set()
    if isinstance(stored, dict) and isinstance(stored.get("databases"), list):
        paths = {p for p in stored["databases"] if isinstance(p, str)}
    paths.add(os.path.abspath(db_path))
    _atomic_json(path, {"version": 1, "databases": sorted(paths)})
    return sorted(paths)


# ---------------------------------------------------------------------------------------------------------
# Decoding one stream record (spec §9)
# ---------------------------------------------------------------------------------------------------------

def _event_time(value):
    """A `log stream` timestamp (`2026-10-18 10:01:05.989760+0700`) to an epoch float, or None."""
    if not isinstance(value, str) or not value.strip():
        return None
    try:
        return datetime.datetime.fromisoformat(value.strip()).timestamp()
    except ValueError:
        return None


def _decode_event(line):
    """`(event, warning)` for one ndjson line: a dict, or a diagnostic string instead of a class."""
    try:
        event = json.loads(line)
    except ValueError:
        return None, f"malformed-event: {line[:120]!r} is not JSON"
    if not isinstance(event, dict):
        return None, f"malformed-event: {line[:120]!r} is not a JSON object"
    message = event.get("eventMessage")
    if not isinstance(message, str) or not message:
        return None, f"malformed-event: no eventMessage in {line[:120]!r}"
    lines = message.split("\n")
    tag = None
    for part in reversed(lines[1:]):
        if part.startswith(MAC_TAG_PREFIX) and len(part) > len(MAC_TAG_PREFIX):
            tag = part[len(MAC_TAG_PREFIX):].strip()
            break
    if tag is None:
        return None, f"untagged-event: {message.splitlines()[0][:120]!r} carries no anjir: tag"
    match = MAC_MESSAGE_RE.match(lines[0].strip())
    if not match:
        return None, f"malformed-event: {lines[0][:120]!r} is not a Sandbox message"
    at = _event_time(event.get("timestamp"))
    if at is None:
        return None, f"missing-timestamp: {tag} event {lines[0][:80]!r} has no usable timestamp"
    path = match.group("path")
    return {"run_id": tag.split(MAC_CTL_SUFFIX)[0] if tag.endswith(MAC_CTL_SUFFIX) else tag,
            "tag": tag, "process": match.group("process"), "pid": int(match.group("pid")),
            "action": match.group("action"), "flag": match.group("flag"),
            "operation": match.group("operation"),
            "path": path.strip() if path is not None else None, "at": at,
            "message": message, "identity": (event.get("traceID"), event.get("machTimestamp"),
                                             event.get("processID"))}, None


def _is_ctl(event, control):
    if event["tag"].endswith(MAC_CTL_SUFFIX):
        return True
    return bool(control) and event["path"] is not None and _is_control(event["path"], control)


def _mac_class(event, policy):
    """Spec §9 classification: expected-denied, denied, allowed-shared, unresolved; own success omitted."""
    path = event["path"]
    resolved = posixpath.normpath(path) if path else None
    if event["action"] == "deny":
        if resolved is not None and any(_entry_matches(e, resolved) for e in _null_grants(policy)):
            return "expected-denied", resolved, []
        return "denied", resolved, []
    if resolved is not None and any(_under(resolved, shared) for shared in _shared_paths(policy)):
        return "allowed-shared", resolved, []
    if resolved is None:
        return "unresolved", None, []
    if any(_under(resolved, own) for own in _own_paths(policy)):
        return None, resolved, [f"own-success: {event['operation']} wrote {resolved!r} inside the run's own "
                                f"grant; omitted from report rows"]
    return None, resolved, [f"unexpected-success: {event['operation']} wrote {resolved!r} outside every shared "
                            f"grant; stored as a report diagnostic, not a violation class"]


def _mac_row(event, cls, path, *, run, late, count, unresolved):
    detail = {"run_id": run["id"], "tag": event["tag"], "action": event["action"],
              "syscall": event["operation"], "message": event["message"], "duplicates": count,
              "unresolved": unresolved, "timestamp": event["at"]}
    if event["path"] is not None:
        detail["raw_path"] = event["path"]
    return {"run_id": run["id"], "project_id": run["project_id"], "class": cls,
            "process": event["process"], "pid": event["pid"], "operation": event["operation"],
            "path": path, "at": event["at"], "late": late, "count": count,
            "detail": json.dumps(detail, sort_keys=True)}


def _generation_next(previous, device, inode):
    """Spec §9: the generation changes only on inode replacement or truncation; offsets restart at zero.

    Decision F16d (2): the generation is `<current device>:<current inode>:<seq>`, so every stored key carries
    the physical device:inode the missing-cursor refusal checks, and seq keeps keys unique if an inode number
    returns. The base generation counts as seq 1.
    """
    if not previous:
        return None
    parts = str(previous).split(":")
    seq = int(parts[2]) + 1 if len(parts) > 2 and parts[2].isdigit() else 2
    return f"{device}:{inode}:{seq}"


def _stored_at_or_past(conn, generation, offset):
    """Decision F16d (1): count this generation's stored report rows at or past `offset` bytes.

    A stored row's key ends in the byte offset it was read at, so a row at or past the committed cursor means
    the cursor was rewound behind rows already recorded for the same generation.
    """
    stored = 0
    for row in conn.execute("SELECT source_key FROM seat_write_reports WHERE source_key LIKE ?",
                            (f"%:mac:{generation}:%",)):
        tail = str(row[0]).rsplit(":", 1)[-1]
        if tail.isdigit() and int(tail) >= offset:
            stored += 1
    return stored



def ingest_mac(conn, source):
    """Spec §9: ingest every complete newline byte record of `source` for the served ledgers.

    One ledger transaction re-reads the cursor *inside* it, inserts the report rows and commits the new
    ending byte offset together; a failure rolls both back. An incomplete final line is never consumed.
    Returns report warnings only (malformed/untagged/missing-timestamp lines, ctl suppression, marker
    observation, generation replacement, stream size). No return value is a containment verdict.
    """
    source = os.path.abspath(source)
    warnings = []
    started = time.time()
    conn.execute("BEGIN IMMEDIATE")
    try:
        try:
            stat_now = os.stat(source)
        except OSError:
            conn.execute("ROLLBACK")
            return [f"stream-missing: {source} is unreadable; no report rows were ingested. This is a report "
                    f"warning, not an enforcement or completion verdict."]
        device, inode = stat_now.st_dev, stat_now.st_ino
        cursor = conn.execute("SELECT source, device, inode, generation, byte_offset, updated_at "
                              "FROM seat_recorder_cursors WHERE source=?", (source,)).fetchone()
        generation = f"{device}:{inode}:1"
        offset = 0
        if cursor is None:
            prefix = f":mac:{device}:{inode}:"
            stored = conn.execute("SELECT COUNT(*) FROM seat_write_reports WHERE source_key LIKE ?",
                                  (f"%{prefix}%",)).fetchone()[0]
            if stored:
                conn.execute("ROLLBACK")
                return [f"cursor-missing: {source} has {stored} stored report rows for {device}:{inode} but no "
                        "cursor; no rows ingested. Restore the cursor or remove this source's rows. This is a "
                        "report warning, not an enforcement or completion verdict."]
        if cursor is not None:
            cursor = dict(cursor)
            if (cursor["device"], cursor["inode"]) != (device, inode) or stat_now.st_size < cursor["byte_offset"]:
                generation = _generation_next(cursor["generation"], device, inode) or generation
                offset = 0  # a replaced or truncated file is a new generation read from its first byte
                warnings.append(f"recorder-restart: {source} was replaced or truncated (generation "
                                f"{cursor['generation']} -> {generation}); ingestion restarts at byte 0. This is "
                                f"a report warning, not an enforcement or completion verdict.")
            else:
                generation, offset = cursor["generation"], cursor["byte_offset"]
                stored = _stored_at_or_past(conn, generation, offset)
                if stored:
                    conn.execute("ROLLBACK")
                    return [f"cursor-behind: {source} cursor {generation}@{offset} is behind {stored} stored "
                            "report rows; no rows ingested. Restore the cursor or remove this source's rows. "
                            "This is a report warning, not an enforcement or completion verdict."]
        with open(source, "rb") as handle:
            handle.seek(offset)
            data = handle.read()
        runs = {}
        for row in conn.execute("SELECT id, project_id, started_at, ended_at, write_list_json FROM seat_runs"):
            policy = {}
            if row["write_list_json"]:
                try:
                    policy = json.loads(row["write_list_json"])
                except ValueError:
                    policy = {}
            runs[row["id"]] = {"id": row["id"], "project_id": row["project_id"],
                               "started_at": row["started_at"], "ended_at": row["ended_at"],
                               "policy": policy}
        rows, order, ctl, markers, malformed, untagged, untimed = [], {}, 0, set(), 0, 0, 0
        consumed = offset
        for chunk in data.split(b"\n")[:-1]:  # the split's tail is an incomplete final line
            start = consumed
            text = chunk.decode("utf-8", "replace")
            consumed += len(chunk) + 1
            if not text.strip():
                continue
            event, warning = _decode_event(text)
            if warning is not None:
                if warning.startswith("missing-timestamp:"):
                    untimed += 1
                elif warning.startswith("untagged-event:"):
                    untagged += 1
                else:
                    malformed += 1
                warnings.append(warning)
                continue
            run = runs.get(event["run_id"])
            if run is None:
                warnings.append(f"unknown-run: {event['run_id']} is not in this ledger; the event is a diagnostic "
                                f"only, not a report row")
                continue
            if _is_ctl(event, _control_root(run["policy"])):
                ctl += 1
                if event["path"] and posixpath.basename(event["path"]).startswith(
                        f"{event['run_id']}{MAC_CTL_SUFFIX}-"):
                    markers.add(event["run_id"])
                continue
            cls, path, diagnostics = _mac_class(event, run["policy"])
            warnings.extend(diagnostics)
            if cls is None:
                continue
            late = 1 if run["ended_at"] is not None and started > run["ended_at"] else 0
            key = (event["run_id"], event["identity"], event["message"])
            if key in order:
                rows[order[key]]["count"] += 1
                rows[order[key]]["detail"] = _mac_row(event, cls, path, run=run, late=late,
                                                      count=rows[order[key]]["count"],
                                                      unresolved=path is None)["detail"]
                continue
            order[key] = len(rows)
            row = _mac_row(event, cls, path, run=run, late=late, count=1, unresolved=path is None)
            row["source_key"] = f"{event['run_id']}:mac:{generation}:{start}"
            rows.append(row)
        insert_reports(conn, rows)
        now = time.time()
        if cursor is None:
            conn.execute("INSERT INTO seat_recorder_cursors(source, device, inode, generation, byte_offset, "
                         "updated_at) VALUES(?,?,?,?,?,?)", (source, device, inode, generation, consumed, now))
        else:
            conn.execute("UPDATE seat_recorder_cursors SET device=?, inode=?, generation=?, byte_offset=?, "
                         "updated_at=? WHERE source=?",
                         (device, inode, generation, consumed, now, source))
        _update_peak(conn, runs)
        conn.execute("COMMIT")
    except BaseException:
        if conn.in_transaction:
            conn.execute("ROLLBACK")
        raise
    if ctl:
        warnings.append(f"ctl-suppressed: {ctl} control event(s) excluded from report rows; self-test and marker "
                        f"observation only")
    for run_id in sorted(markers):
        warnings.append(f"marker-seen: {run_id} control marker observed")
    if malformed:
        warnings.append(f"malformed-events: {malformed} stream line(s) were not decodable; they are diagnostic "
                        f"counters, not report classes")
    if untagged:
        warnings.append(f"untagged-events: {untagged} Sandbox line(s) carried no anjir: tag")
    if untimed:
        warnings.append(f"missing-timestamps: {untimed} event(s) had no usable timestamp and were not guessed")
    warnings.append(f"stream-size: {stat_now.st_size} bytes retained; no rotation in PX8")
    return warnings


def _update_peak(conn, runs):
    """Spec §9: the run's peak is the busiest same-second count of *all* matched events (duplicates
    included) whose second overlaps the run interval; a stored maximum never falls, even after closure."""
    per_second = {}
    for row in conn.execute("SELECT at, count FROM seat_write_reports"):
        per_second[int(row[0])] = per_second.get(int(row[0]), 0) + (row[1] or 1)
    if not per_second:
        return
    for run in runs.values():
        start = run["started_at"]
        end = run["ended_at"]
        peak = max((n for second, n in per_second.items()
                    if second + 1 > start and (end is None or second <= end)), default=None)
        if peak is None:
            continue
        conn.execute("UPDATE seat_runs SET recorder_peak_rate=MAX(COALESCE(recorder_peak_rate, 0), ?) WHERE id=?",
                     (peak, run["id"]))


# ---------------------------------------------------------------------------------------------------------
# Task 14 (R1, R12, R13; AC1, AC7, AC8, AC9): the containment query (spec §12)
#
# This is a pure ledger read plus the best-effort Mac ingestion above. It starts no process, opens no
# socket and needs no runner: enforcement and completion are judged from the stored row (backend, host,
# self-test, `ended_at`), never from report content. Every report condition (marker, rate, late rows,
# malformed/lost stream lines) is printed and never changes the exit code.
# ---------------------------------------------------------------------------------------------------------

# Spec §12: the one correct backend per host. It is enumerated independently here and
# `tests/test_seat_reports.py` checks it against the backend: it equals
# `seat_sandbox.BACKEND_PLATFORM` (the same pattern as `WRITE_SYSCALLS` above).
BACKEND_PLATFORM = {"mac-seatbelt": "darwin", "linux-bwrap": "linux"}

QUERY_REQUIRED_COLUMNS = (
    ("seat_runs", "id"), ("seat_runs", "slice"), ("seat_runs", "project_id"),
    ("seat_runs", "started_at"), ("seat_runs", "ended_at"), ("seat_runs", "kind"),
    ("seat_runs", "sandbox_backend"), ("seat_runs", "self_test"), ("seat_runs", "host_platform"),
    ("seat_runs", "recorder_marker"), ("seat_runs", "recorder_peak_rate"),
    ("seat_write_reports", "id"), ("seat_write_reports", "run_id"),
    ("seat_write_reports", "project_id"), ("seat_write_reports", "class"),
    ("seat_write_reports", "process"), ("seat_write_reports", "operation"),
    ("seat_write_reports", "path"), ("seat_write_reports", "at"), ("seat_write_reports", "late"),
    ("seat_write_reports", "count"), ("seat_write_reports", "detail"),
)


def _containment_platform():
    """Spec §12: the host whose backend/ingestion this query judges. A private seam so the query matrix does
    not depend on the interpreter's host; production reads the real platform once."""
    return "darwin" if sys.platform == "darwin" else "linux"


def _containment_anjir_home():
    """The installation's anjir home (spec §9): where the retained Mac stream lives. A private seam."""
    return os.path.join(os.path.expanduser("~"), ".anjir")


def _utc_iso(ts):
    """Spec §12: the header's `since=`/row times in UTC ISO8601 with one trailing `Z`."""
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(ts))


def _escape(value):
    """Spec §12: JSON-escape untrusted text so a multiline path/reason cannot forge report structure."""
    return json.dumps("" if value is None else str(value), ensure_ascii=False)


def _paths_json(paths):
    """Spec §12: the unique count-path array, sorted lexically (a null path sorts last)."""
    unique = {}
    for path in paths:
        unique.setdefault((path is None, path or ""), path)
    return json.dumps([unique[key] for key in sorted(unique)], ensure_ascii=False, separators=(",", ":"))


def _schema_error(conn):
    """The first required column this ledger lacks, or None. A malformed required schema is exit 2."""
    for table, column in QUERY_REQUIRED_COLUMNS:
        try:
            names = {row[1] for row in conn.execute(f"PRAGMA table_info({table})")}
        except sqlite3.Error as error:
            return f"{table}: {error}"
        if not names:
            return f"{table} table is absent"
        if column not in names:
            return f"{table}.{column} column is absent"
    return None


def _selected_runs(conn, project_id, slice, since):
    """Spec §12: executed rows of this project and slice with `started_at >= since` (inclusive), ordered
    by started_at,id. Refusal and PM rows never reach this list, so they can never set the exit code."""
    rows = conn.execute(
        "SELECT * FROM seat_runs WHERE project_id IS ? AND slice=? AND started_at>=? AND "
        + seat_runs._executed(conn) + " ORDER BY started_at, id", (project_id, slice, since)).fetchall()
    return [dict(row) for row in rows]


def _overlapping_pm_rows(conn, project_id, since):
    """Spec §12: this project's PM rows overlapping the window (`started_at >= since`, or still active)."""
    rows = conn.execute(
        "SELECT * FROM seat_runs WHERE project_id IS ? AND kind='pm-session' "
        "AND (started_at>=? OR ended_at IS NULL) ORDER BY started_at, id", (project_id, since)).fetchall()
    return [dict(row) for row in rows]


def _refusal_rows(conn, project_id, since):
    """Spec §12: this project's refusal rows inside the window, printed and never judged."""
    rows = conn.execute(
        "SELECT id, refusal_reason FROM seat_runs WHERE project_id IS ? AND kind='refusal' "
        "AND started_at>=? ORDER BY started_at, id", (project_id, since)).fetchall()
    return [dict(row) for row in rows]


def _report_rows(conn, project_id, run_id, since):
    """One run's report rows since the stamp, ordered by at,id (spec §12: denied rows by at,id)."""
    return [dict(row) for row in conn.execute(
        "SELECT class, process, operation, path, at, late, count, detail FROM seat_write_reports "
        "WHERE project_id IS ? AND run_id=? AND at>=? ORDER BY at, id", (project_id, run_id, since))]


def _run_lines(row, reports, *, heading, indent):
    """Spec §12's per-run block: the run line, marker/peak, then all four classes and their paths."""
    out = [f"{indent}{heading}"]
    marker = row.get("recorder_marker") or "-"
    peak = row.get("recorder_peak_rate")
    out.append(f"{indent}  marker={marker} peak-events-per-second={'-' if peak is None else int(peak)}")
    denied = [r for r in reports if r["class"] == "denied"]
    out.append(f"{indent}  denied count={len(denied)}")
    for report in denied:
        detail = {}
        if report.get("detail"):
            try:
                detail = json.loads(report["detail"])
            except ValueError:
                detail = {}
        path = report.get("path")
        shown = _escape(path if path is not None else detail.get("raw_path"))
        out.append(f"{indent}    {_utc_iso(report['at'])} process={_escape(report.get('process'))} "
                   f"operation={_escape(report.get('operation'))} path={shown} "
                   f"late={int(report.get('late') or 0)} count={int(report.get('count') or 1)}")
    for cls in ("expected-denied", "allowed-shared", "unresolved"):
        picked = [r for r in reports if r["class"] == cls]
        paths = []
        for report in picked:
            if report.get("path") is not None:
                paths.append(report["path"])
            else:
                detail = {}
                if report.get("detail"):
                    try:
                        detail = json.loads(report["detail"])
                    except ValueError:
                        detail = {}
                paths.append(detail.get("raw_path"))
        out.append(f"{indent}  {cls} count={len(picked)} paths={_paths_json(paths)}")
    return out


def _seat_result(row, platform):
    """Spec §12's exit precedence for one selected row: 2 active, 1 unprotected, else 0."""
    if row.get("ended_at") is None:
        return 2
    expected = BACKEND_PLATFORM.get(row.get("sandbox_backend"))
    if expected is None or expected != row.get("host_platform") or row.get("host_platform") != platform:
        return 1
    if row.get("self_test") != "pass":
        return 1
    return 0


def _ingest_mac_warning(home):
    """Spec §12: best-effort Mac ingestion before the read snapshot. Any failure is a warning, never a
    verdict, and an absent stream is only informational."""
    source = _stream_path(home)
    if not os.path.isfile(source):
        return [f"stream-missing: {source} is unreadable; no Mac report rows were ingested. This is a report "
                f"warning, not an enforcement or completion verdict."]
    conn = None
    try:
        import anjirlib.core.db as db
        conn = db.connect()
        return list(ingest_mac(conn, source) or [])
    except BaseException as error:  # noqa: BLE001 -- a report failure never changes the query exit
        return [f"ingest-failed: {error}"]
    finally:
        if conn is not None:
            conn.close()


def containment(conn, *, project_id, slice, since):
    """Spec §12: `(exit_code, text)` for one project+slice window. Exit 2 for an unusable ledger or any
    selected active row, else 1 for a row without a correct host backend and self-test pass, else 0.
    Report content (classes, late flags, marker, rate, refusals, PM rows) never changes the exit code."""
    platform = _containment_platform()
    warnings = []
    error = _schema_error(conn)
    if error is not None:
        return 2, (f"containment project={project_id} slice={slice} since={_utc_iso(since)} seats=0 "
                   f"result=error\nledger-schema {_escape(error)}\nwarnings []")
    # One deferred read transaction: every SELECT below sees the same snapshot even if a runner commits
    # a row or a report meanwhile (spec §12: "query a consistent database snapshot").
    own_snapshot = not conn.in_transaction
    if own_snapshot:
        conn.execute("BEGIN")
    try:
        runs = _selected_runs(conn, project_id, slice, since)
        pm_rows = _overlapping_pm_rows(conn, project_id, since)
        refusals = _refusal_rows(conn, project_id, since)
        results = [_seat_result(row, platform) for row in runs]
        code = 2 if 2 in results else (1 if 1 in results else 0)
        result = {0: "pass", 1: "fail", 2: "error"}[code]
        out = [f"containment project={project_id} slice={slice} since={_utc_iso(since)} "
               f"seats={len(runs)} result={result}"]
        for row in runs:
            backend = row.get("sandbox_backend") or "-"
            self_test = row.get("self_test") or "-"
            state = "ended" if row.get("ended_at") is not None else "active"
            out.extend(_run_lines(row, _report_rows(conn, project_id, row["id"], since),
                                  heading=f"run {row['id']} kind={row.get('kind') or 'seat'} backend={backend} "
                                          f"self-test={self_test} state={state}", indent=""))
        out.append("refusals")
        for row in refusals:
            out.append(f"  {row['id']} reason={_escape(row.get('refusal_reason'))}")
        out.append("pm-sessions")
        for row in pm_rows:
            backend = row.get("sandbox_backend") or "-"
            self_test = row.get("self_test") or "-"
            state = "ended" if row.get("ended_at") is not None else "active"
            block = _run_lines(row, _report_rows(conn, project_id, row["id"], since),
                               heading=f"pm-session {row['id']} kind=pm-session backend={backend} "
                                       f"self-test={self_test} state={state}", indent="  ")
            out.append(block[0])
            out.extend(block[1:])
        out.append(f"warnings {json.dumps(warnings, ensure_ascii=False)}")
        return code, "\n".join(out)
    except sqlite3.Error as error_text:
        return 2, (f"containment project={project_id} slice={slice} since={_utc_iso(since)} seats=0 "
                   f"result=error\nledger-error {_escape(error_text)}\nwarnings []")
    finally:
        if own_snapshot and conn.in_transaction:
            conn.execute("ROLLBACK")


def _resolve_project(root):
    """Spec §12: `sessions.project_id(ROOT)` after requiring ROOT itself to be the git worktree root."""
    import subprocess
    from anjirlib.core import sessions
    real = os.path.realpath(root)
    if not os.path.isdir(real):
        raise ValueError(f"root {root} is not a directory")
    proc = subprocess.run(["git", "-C", real, "rev-parse", "--show-toplevel"], capture_output=True,
                          text=True, stdin=subprocess.DEVNULL)
    top = proc.stdout.strip() if proc.returncode == 0 else ""
    if not top or os.path.realpath(top) != real:
        raise ValueError(f"root {root} is not a git worktree root")
    project = sessions.project_id(real)
    if not project:
        raise ValueError(f"root {root} has no project id")
    return project


def _stamp_mtime(stamp):
    """Spec §12: STAMP must be a regular readable file, and its mtime (inclusive) is the cutoff."""
    if not os.path.exists(stamp):
        raise ValueError(f"stamp {stamp} is absent")
    if not os.path.isfile(stamp):
        raise ValueError(f"stamp {stamp} is not a regular file")
    if not os.access(stamp, os.R_OK):
        raise ValueError(f"stamp {stamp} is not readable")
    since = os.path.getmtime(stamp)
    now = time.time()
    if since > now:
        raise ValueError(f"stamp {stamp} is in the future ({_utc_iso(since)} > {_utc_iso(now)})")
    return since


def containment_main(*, root, slice, stamp):
    """Spec §12: `anjir containment --root ROOT --slice SLICE --stamp FILE`. Resolve the project, validate
    the stamp, ingest the retained Mac stream best-effort, then query one consistent snapshot. Every bad
    input or unusable ledger is exit 2 with an explicit stderr message."""
    import anjirlib.core.db as db
    out, err = sys.stdout, sys.stderr
    try:
        if not seat_runs.SLICE_RE.fullmatch(slice or ""):
            raise ValueError(f"invalid slice {slice!r}")
        project = _resolve_project(root)
        since = _stamp_mtime(stamp)
        warnings = []
        if _containment_platform() == "darwin":
            warnings = _ingest_mac_warning(_containment_anjir_home())
        conn = db.connect()
        try:
            code, text = containment(conn, project_id=project, slice=slice, since=since)
        finally:
            conn.close()
        lines = text.split("\n")
        if warnings:
            existing = []
            if lines and lines[-1].startswith("warnings "):
                try:
                    existing = json.loads(lines[-1][len("warnings "):])
                except ValueError:
                    existing = []
                lines = lines[:-1]
            lines.append("warnings " + json.dumps(list(existing) + list(warnings), ensure_ascii=False))
        out.write("\n".join(lines) + "\n")
        out.flush()
        return code
    except (ValueError, OSError, sqlite3.Error, AnjirError) as error:
        message = f"anjir: containment: {error}"
        if isinstance(error, sqlite3.Error):
            message = f"anjir: containment: ledger is unreadable: {error}"
        err.write(message + "\n")
        err.flush()
        return 2


def main(argv=None):
    """`python -B -m anjirlib.core.seat_reports --mac-recorder --anjir-home HOME` (spec §9)."""
    argv = list(sys.argv[1:] if argv is None else argv)
    if "--mac-recorder" not in argv:
        sys.stderr.write("anjir: seat_reports: only the private --mac-recorder entrypoint is supported\n")
        return 2
    home = None
    for index, value in enumerate(argv):
        if value == "--anjir-home" and index + 1 < len(argv):
            home = argv[index + 1]
        elif value.startswith("--anjir-home="):
            home = value.split("=", 1)[1]
    if not home:
        sys.stderr.write("anjir: seat_reports: --mac-recorder needs --anjir-home HOME\n")
        return 2
    return recorder_main(home)


if __name__ == "__main__":
    sys.exit(main())
