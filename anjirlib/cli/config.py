"""SO2a §3.5 — the terminal configuration CLI (R6, R7, R8, R10, R12; AC25–AC27).

`add_parser` registers the `config` subtree on main's subparsers; `run` owns the connection, the rendering
and the exit code, delegating validation and candidates to `anjirlib.core.config`/`config_store`. Reads are
show/export/diff; writes are import/rm/reset/acknowledge/import-roster (ROSTER R8: `acknowledge KIND ID`
records that the user saw the current shipped default of one override; diff and doctor never do). A write
checks terminal authority **before**
the venv marker, readiness, `db.connect` or reading any import input (§3.5/AD8), and the core helper
rechecks it. Reads use main's writable-then-readonly convention: a writable open initializes a missing
store regardless of caller authority; a read-only sandbox falls back to a read-only connection whose
readiness check refuses with the exact §3.2 fix line and writes nothing.

Every expected failure is one stderr diagnostic with empty stdout; the subtree never prints a usage flood,
never returns 1 and never consumes stdin.
"""
import argparse
import json
import os
import sqlite3
import sys

import anjirlib.core.config as config
import anjirlib.core.config_codec as config_codec
import anjirlib.core.config_store as config_store
import anjirlib.core.db as db
import anjirlib.core.protocol as protocol
import anjirlib.core.sessions as sessions
from anjirlib.core.errors import AnjirError

KINDS = ("seat", "actor", "setting")
READ_COMMANDS = ("show", "export", "diff")
WRITE_COMMANDS = ("import", "rm", "reset", "acknowledge", "import-roster")
AUTHORITY_REFUSAL = "config writes need the user's terminal (AD8)"
_PORTABLE_FIELDS = ("kind", "id", "body", "base", "legacy_seat")


class _Usage(Exception):
    """One parser diagnostic for this subtree: no usage flood and no traceback."""


class _Grammar(argparse.ArgumentParser):
    """The strict §3.5 grammar: `error`/`exit` become one diagnostic instead of argparse's usage text.

    `allow_abbrev` defaults to off on every instance, including the ones `add_subparsers`/`add_parser`
    build from this class: argparse does not inherit the root's setting, and the §3.5 grammar is exact.
    """

    def __init__(self, *args, **kwargs):
        kwargs.setdefault("allow_abbrev", False)
        super().__init__(*args, **kwargs)

    def error(self, message):
        raise _Usage(message)

    def exit(self, status=0, message=None):
        raise _Usage((message or "invalid arguments").strip())


def _grammar():
    """The exact §3.5 command grammar (no implicit stdin input, no interactive confirmation, no extra flags)."""
    parser = _Grammar(prog="anjir config", add_help=False)
    sub = parser.add_subparsers(dest="command", required=True)
    show = sub.add_parser("show", add_help=False)
    show.add_argument("--json", action="store_true")
    export = sub.add_parser("export", add_help=False)
    export.add_argument("directory")
    imp = sub.add_parser("import", add_help=False)
    imp.add_argument("directory")
    imp.add_argument("--replace", action="store_true")
    for name in ("rm", "diff", "reset", "acknowledge"):
        arm = sub.add_parser(name, add_help=False)
        arm.add_argument("kind", choices=KINDS)
        arm.add_argument("id")
    repair = sub.add_parser("import-roster", add_help=False)
    repair.add_argument("path", nargs="?")
    repair.add_argument("--force", action="store_true")
    return parser


def add_parser(subparsers):
    """Register `anjir config ...` on main's subparsers.

    Every token after `config` is captured verbatim and handed to `run` (`prefix_chars` leaves option
    parsing to the strict grammar above), so `anjir config --help` or a stray flag is one diagnostic and
    exit 2 rather than a global usage flood.
    """
    parser = subparsers.add_parser("config", add_help=False)
    parser.prefix_chars = "+"
    parser.add_argument("argv", nargs=argparse.REMAINDER)


# --------------------------------------------------------------------------- connections
def _read_connection():
    """main's writable-then-readonly convention for the read arms (show/export/diff).

    A writable open initializes a missing/version-0 store even for a harness session (no terminal
    requirement); when the sandbox forbids writes, the read-only open reports the exact §3.2 fix line.
    """
    try:
        return db.connect()
    except (OSError, sqlite3.Error, AnjirError):
        # The sandbox refuses the writable capability probe; the read-only open then reports readiness
        # with the exact §3.2 fix line (a real store problem stays a problem on both paths).
        return db.connect(readonly=True)


def _write_connection():
    """Authority first, then the writable connection a write arm needs (§3.5/AD8)."""
    if not protocol.by_user_allowed():
        raise AnjirError(AUTHORITY_REFUSAL, 2)
    return db.connect()


# --------------------------------------------------------------------------- rendering
def _source_label(source):
    if source["layer"] == "user" and source["base"] is not None:
        return f"user override of {source['base']}"
    return source["layer"]


def _human_lines(data):
    """The §3.5 human `show` layout: project, entities in kind order, ignored selection, hash."""
    lines = [f"project {data['project_id'] if data['project_id'] is not None else '-'}"]
    bodies = {"seat": data["seats"], "actor": data["actors"], "setting": {}}
    if data["team"] is not None:  # team is displayed as the setting `team.name`
        bodies["setting"]["team.name"] = {"value": data["team"]}
    for kind in KINDS:
        for entity_id, body in bodies[kind].items():
            source = data["sources"][kind].get(entity_id) or {"layer": "default", "base": None}
            lines.append(f"{kind} {entity_id} source={_source_label(source)} "
                         f"{config_codec.canonical_json(body)}")
    for ignored in data["ignored"]:
        lines.append(f"ignored {ignored['kind']} {ignored['id']}")
    for diagnostic in data.get("diagnostics", []):
        lines.append(f"diagnostic {diagnostic['kind']} {diagnostic['detail']}")
    lines.append(f"hash {data['hash']}")
    return lines


def _count_line(prefix, counts, *, removed=False):
    line = f"{prefix}: seat={counts['seat']} actor={counts['actor']} setting={counts['setting']}"
    return f"{line} removed={counts['removed']}" if removed else line


# --------------------------------------------------------------------------- read arms
def _cmd_show(namespace):
    conn = _read_connection()
    try:
        project_id = sessions.resolve_project(conn, os.getcwd())  # the cwd project, never a fallback
        data = config.show_data(conn, project_id)
    finally:
        conn.close()
    if namespace.json:  # one document plus a final newline, no warning prefix
        print(json.dumps(data, ensure_ascii=False))
    else:
        for line in _human_lines(data):
            print(line)
    return 0


def _cmd_export(namespace):
    conn = _read_connection()
    try:
        entities = config.export_records(config_store.read(conn))
    finally:
        conn.close()
    # §3.5: export is the user layer only and is not a configuration write, so it needs no terminal.
    # ROSTER R4: one logical canonical override per renamed seat; retained originals stay in `config show`.
    config_codec.write_dir(namespace.directory, entities)
    print(f"exported configuration to {namespace.directory}")
    return 0


def _cmd_diff(namespace):
    conn = _read_connection()
    try:
        data = config.diff_data(conn, namespace.kind, namespace.id)
    finally:
        conn.close()
    # Sorted-key pretty JSON, exit 0 even when the bodies differ: no external diff, no changed status.
    print(json.dumps(data, indent=2, sort_keys=True, ensure_ascii=False))
    return 0


# --------------------------------------------------------------------------- write arms
def _cmd_import(namespace):
    conn = _write_connection()
    try:
        result = config.import_dir(conn, namespace.directory, replace=namespace.replace)
    finally:
        conn.close()
    print(_count_line("imported configuration", result["counts"], removed=True))
    return 0


def _cmd_rm(namespace):
    conn = _write_connection()
    try:
        config.remove(conn, namespace.kind, namespace.id)
    finally:
        conn.close()
    print(f"removed {namespace.kind} {namespace.id}")
    return 0


def _cmd_reset(namespace):
    conn = _write_connection()
    try:
        config.reset(conn, namespace.kind, namespace.id)
    finally:
        conn.close()
    print(f"reset {namespace.kind} {namespace.id}")
    return 0


def _cmd_acknowledge(namespace):
    conn = _write_connection()
    try:
        result = config.acknowledge(conn, namespace.kind, namespace.id)
    finally:
        conn.close()
    print(f"acknowledged {result['kind']} {result['id']} at default version {result['version']}")
    return 0


def _cmd_import_roster(namespace):
    conn = _write_connection()
    try:
        result = config.import_roster(conn, namespace.path, force=namespace.force)
    finally:
        conn.close()
    print(_count_line("imported roster", result["counts"]))
    return 0


_HANDLERS = {
    "show": _cmd_show,
    "export": _cmd_export,
    "diff": _cmd_diff,
    "import": _cmd_import,
    "rm": _cmd_rm,
    "reset": _cmd_reset,
    "acknowledge": _cmd_acknowledge,
    "import-roster": _cmd_import_roster,
}


def run(args):
    """Execute one `anjir config ...` invocation and return its exit code.

    Expected failures (an invalid grammar, an `AnjirError` from the core helpers or the store, a SQLite/IO
    failure) are one stderr diagnostic with empty stdout; nothing here raises for them or prompts.
    """
    try:
        namespace = _grammar().parse_args(list(getattr(args, "argv", None) or []))
    except _Usage as usage:
        print(f"anjir config: {usage}", file=sys.stderr)
        return 2
    try:
        return _HANDLERS[namespace.command](namespace)
    except AnjirError as error:
        print(f"anjir: {error}", file=sys.stderr)
        return error.code
    except (OSError, sqlite3.Error) as error:
        print(f"anjir: {error}", file=sys.stderr)
        return 2
