"""SYNC §R1, R5, R9 -- the `anjir sync` subtree, shaped like `anjirlib/cli/config.py`.

`anjir sync hub [SPEC | --clear]`, `anjir sync` (pull, merge, push, report), `anjir sync status` (read-only, no
network) and `anjir sync seats-export MACHINE DIR`. `add_parser` registers the subtree on main's subparsers;
`run` owns the connection, the rendering and the exit code, delegating every rule to `anjirlib.core.sync`.

Authority: setting or clearing the hub needs the user's terminal (`protocol.by_user_allowed`); `sync` and
`seats-export` need the terminal or a caller who occupies `project-manager`, identified the way `whoami` does.
Authority is checked before the ledger is opened for a write or the network is used. Nothing here writes
`config.db`; the only writes are `sync-hub`, `sync-state` and the ledger rows of a merge.

Every expected failure is one stderr diagnostic with empty stdout. Exit 0 on success (even with skipped lines),
1 on a transport failure, 2 on refusal or usage.
"""
import argparse
import os
import shlex
import sqlite3
import sys
import time

import anjirlib.core.config_codec as config_codec
import anjirlib.core.db as db
import anjirlib.core.protocol as protocol
import anjirlib.core.roster as core_roster
import anjirlib.core.seat_names as seat_names
import anjirlib.core.sync as sync
from anjirlib.core.errors import AnjirError

HUB_REFUSAL = "setting or clearing the hub needs the user's terminal"
CALLER_REFUSAL = "anjir sync needs the user's terminal or a caller who occupies project-manager"
CLOCK = time.time  # the local clock; a module attribute so a test can fix it
NO_HUB = "no hub is set; nothing else is affected (set one with `anjir sync hub TARGET:PATH`)"


class _Usage(Exception):
    """One parser diagnostic for this subtree: no usage flood and no traceback."""


class _Grammar(argparse.ArgumentParser):
    def __init__(self, *args, **kwargs):
        kwargs.setdefault("allow_abbrev", False)
        super().__init__(*args, **kwargs)

    def error(self, message):
        raise _Usage(message)

    def exit(self, status=0, message=None):
        raise _Usage((message or "invalid arguments").strip())


def _grammar():
    parser = _Grammar(prog="anjir sync", add_help=False)
    sub = parser.add_subparsers(dest="command")
    hub = sub.add_parser("hub", add_help=False)
    hub.add_argument("spec", nargs="?")
    hub.add_argument("--clear", action="store_true")
    sub.add_parser("status", add_help=False)
    export = sub.add_parser("seats-export", add_help=False)
    export.add_argument("machine")
    export.add_argument("directory")
    return parser


def add_parser(subparsers):
    """Register `anjir sync ...` on main's subparsers; every token after `sync` goes to the strict grammar."""
    parser = subparsers.add_parser("sync", add_help=False)
    parser.prefix_chars = "+"
    parser.add_argument("argv", nargs=argparse.REMAINDER)


# --------------------------------------------------------------------------- authority and connections
def _occupies_project_manager(env):
    """True when the caller is a registered session whose active occupancy is the canonical `project-manager`,
    identified like `whoami` (Codex, then Claude, then Pi) through the same session and roster calls."""
    tid, sid, pid = env.get("CODEX_THREAD_ID"), env.get("CLAUDE_CODE_SESSION_ID"), env.get("PI_SESSION_ID")
    if not (tid or sid or pid):
        return False
    harness, native = ("codex", tid) if tid else (("claude", sid) if sid else ("pi", pid))
    try:
        conn = db.connect(readonly=True)
    except (OSError, sqlite3.Error, AnjirError):
        return False
    try:
        seat = core_roster.whoami_data(conn, {"principal": "session", "harness": harness,
                                              "native_id": native})["seat"]
    except (OSError, sqlite3.Error, AnjirError):
        return False
    finally:
        conn.close()
    return seat is not None and seat_names.canonical(seat["name"]) == "project-manager"


def _require_caller():
    if not (protocol.by_user_allowed() or _occupies_project_manager(os.environ)):
        raise AnjirError(CALLER_REFUSAL, 2)


def _read_connection():
    """main's writable-then-readonly convention for reads (a read-only sandbox still reads)."""
    try:
        return db.connect()
    except (OSError, sqlite3.Error, AnjirError):
        return db.connect(readonly=True)


def _write_connection():
    return db.connect()


# --------------------------------------------------------------------------- rendering
def _numbered(count, numbers):
    return f"{count} (lines {', '.join(str(n) for n in numbers)})" if numbers else str(count)


def report_lines(result, extra=None):
    """The `anjir sync` report: one line (hub, lines read, `valid` added and `known`, `invalid`, `newer`,
    `partial`, events pushed, skew), then the skew warning when there is one, then EXTRA lines as given."""
    merged = result.merge
    parts = [f"sync: hub {result.hub}", f"read {result.lines} lines",
             f"added {merged.valid}, known {merged.known}",
             f"invalid {_numbered(merged.invalid, merged.invalid_lines)}, "
             f"newer {_numbered(merged.newer, merged.newer_lines)}, partial {merged.partial}",
             f"pushed {result.pushed}"]
    if result.unsendable:
        parts.append(f"unsendable {result.unsendable}")
    if result.snapshot_sent:
        parts.append("seat snapshot sent")
    if result.snapshot_invalid_count or result.snapshot_newer_count:
        parts.append(f"seat snapshots invalid {result.snapshot_invalid_count}"
                     + (f" ({', '.join(result.snapshot_invalid)})" if result.snapshot_invalid else "")
                     + f", newer {result.snapshot_newer_count}"
                     + (f" ({', '.join(result.snapshot_newer)})" if result.snapshot_newer else ""))
    parts.append(f"skew {round(result.skew):+d} s")
    lines = ["; ".join(parts)]
    if result.warning:
        lines.append(result.warning)
    return lines + list(extra or [])


def status_lines(data, now):
    """The read-only `anjir sync status` lines from `sync.status_data`."""
    spec, state = data["spec"], data["state"]
    lines = [f"hub: {spec if spec else 'no hub'}"]
    if spec is None or state is None or state.get("hub") != spec:
        lines.append("last sync: never")
    else:
        lines.append(f"last sync: {sync.format_age(now - state['at'])} ago, hub clock skew {round(state['skew']):+d} s")
    lines.append(f"events: {data['events']} from {len(data['machines'])} machines")
    for machine, count in data["machines"].items():
        lines.append(f"machine {machine}: {count} events")
    return lines


# --------------------------------------------------------------------------- arms
def _cmd_hub(namespace):
    if namespace.clear and namespace.spec is not None:
        raise _Usage("hub takes either SPEC or --clear, not both")
    if namespace.clear or namespace.spec is not None:
        if not protocol.by_user_allowed():  # before any validation of the value, any connection or any write
            raise AnjirError(HUB_REFUSAL, 2)
        if namespace.spec is not None:
            sync.parse_spec(namespace.spec)  # an invalid value exits 2 before the ledger is touched
        conn = _write_connection()
        try:
            if namespace.clear:
                print("hub cleared" if sync.clear_spec(conn) else "no hub was set")
            else:
                sync.write_spec(conn, namespace.spec)
                print(f"hub set: {namespace.spec}")
        finally:
            conn.close()
        return 0
    conn = _read_connection()
    try:
        spec = sync.read_spec(conn)
    finally:
        conn.close()
    print(spec if spec else "no hub")
    return 0


def _cmd_sync(namespace):
    _require_caller()
    spec = sync.read_spec_beside_ledger()  # before any writable open: no hub creates nothing
    if spec is None:
        raise AnjirError(NO_HUB, 2)
    conn = _write_connection()
    try:
        result = sync.sync_once(conn, sync.Hub(spec), CLOCK)
    finally:
        conn.close()
    result_lines = report_lines(result, list(result.notes) + list(result.seat_lines))
    print("\n".join(result_lines))
    return 0


def _cmd_status(namespace):
    conn = _read_connection()
    try:
        data = sync.status_data(conn)
    finally:
        conn.close()
    print("\n".join(status_lines(data, CLOCK())))
    return 0


def _cmd_seats_export(namespace):
    _require_caller()
    directory = namespace.directory
    if os.path.islink(directory) or (os.path.exists(directory)
                                     and (not os.path.isdir(directory) or os.listdir(directory))):
        raise AnjirError(f"{directory}: seats-export writes only to a new or empty directory", 2)
    if not sync.MACHINE_PREFIX_RE.fullmatch(namespace.machine):
        raise AnjirError("MACHINE must be a machine id or a prefix of at least 8 lowercase hex characters", 2)
    conn = _read_connection()
    try:
        spec = sync.read_spec(conn)
    finally:
        conn.close()
    if spec is None:
        raise AnjirError(NO_HUB, 2)
    snapshot = sync.find_snapshot(sync.parse_pull(sync.Hub(spec).pull()), namespace.machine)
    records = snapshot["seats"] + snapshot["actors"]
    config_codec.write_dir(directory, records)  # refuses a non-empty destination itself; imports nothing
    print(f"exported {len(snapshot['seats'])} seats and {len(snapshot['actors'])} actors of machine "
          f"{snapshot['machine']} to {directory}")
    print(f"to adopt them, run from your terminal: anjir config import {shlex.quote(directory)}")
    return 0


_HANDLERS = {None: _cmd_sync, "hub": _cmd_hub, "status": _cmd_status, "seats-export": _cmd_seats_export}


def run(args):
    """Execute one `anjir sync ...` invocation and return its exit code."""
    try:
        namespace = _grammar().parse_args(list(getattr(args, "argv", None) or []))
        return _HANDLERS[namespace.command](namespace)
    except _Usage as usage:
        print(f"anjir sync: {usage}", file=sys.stderr)
        return 2
    except AnjirError as error:
        print(f"anjir: {error}", file=sys.stderr)
        return error.code
    except (OSError, sqlite3.Error) as error:
        print(f"anjir: {error}", file=sys.stderr)
        return 2
