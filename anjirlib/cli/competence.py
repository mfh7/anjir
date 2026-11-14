"""COMPETENCE R7 -- the `anjir competence` subtree, shaped like `anjirlib/cli/config.py`.

`add_parser` registers the subtree on main's subparsers; `run` owns the connection, the rendering and the exit
code, and delegates every judgement to `anjirlib.core.competence` (the same `decide` the host runner refuses
with, so `fit` can never disagree with a refusal). Reads (`fit`, `show`) use main's writable-then-readonly
convention and work against a read-only or an unmigrated ledger. Writes (`declare`, `calibration`, `defect`,
`retire`, `reinstate`) check authority before any ledger access they can avoid: `declare`, `calibration` and
`defect` need the user's terminal or a caller occupying `project-manager`; `retire` and `reinstate` need the
user's terminal only. A refused write exits 2 and writes nothing.

Every expected failure is one stderr diagnostic with empty stdout; the subtree never prints a usage flood and
never consumes stdin.
"""
import argparse
import os
import sqlite3
import sys
import time

import anjirlib.core.competence as competence
import anjirlib.core.config as config
import anjirlib.core.db as db
import anjirlib.core.protocol as protocol
import anjirlib.core.seat_names as seat_names
import anjirlib.core.sessions as sessions
import anjirlib.core.sync as sync
from anjirlib.core.errors import AnjirError

TERMINAL_ONLY = ("retire", "reinstate")
PM_SEAT = "project-manager"


class _Usage(Exception):
    """One parser diagnostic for this subtree: no usage flood and no traceback."""


class _Grammar(argparse.ArgumentParser):
    """`error`/`exit` become one diagnostic; `allow_abbrev` is off on every instance."""

    def __init__(self, *args, **kwargs):
        kwargs.setdefault("allow_abbrev", False)
        super().__init__(*args, **kwargs)

    def error(self, message):
        raise _Usage(message)

    def exit(self, status=0, message=None):
        raise _Usage((message or "invalid arguments").strip())


def _grammar():
    parser = _Grammar(prog="anjir competence", add_help=False)
    sub = parser.add_subparsers(dest="command", required=True)
    fit = sub.add_parser("fit", add_help=False)
    fit.add_argument("--seat", required=True)
    fit.add_argument("--stack", required=True)
    fit.add_argument("--tier", required=True)
    show = sub.add_parser("show", add_help=False)
    show.add_argument("actor", nargs="?")
    declare = sub.add_parser("declare", add_help=False)
    declare.add_argument("actor")
    declare.add_argument("--stack", required=True)
    declare.add_argument("--tier", required=True)
    calibration = sub.add_parser("calibration", add_help=False)
    calibration.add_argument("actor")
    calibration.add_argument("--stack", required=True)
    calibration.add_argument("--tier", required=True)
    calibration.add_argument("--result", required=True, choices=("ok", "fail"))
    defect = sub.add_parser("defect", add_help=False)
    defect.add_argument("actor")
    defect.add_argument("--stack", required=True)
    defect.add_argument("--tier", required=True)
    defect.add_argument("--run")
    for name in TERMINAL_ONLY:
        arm = sub.add_parser(name, add_help=False)
        arm.add_argument("actor")
    return parser


def add_parser(subparsers):
    """Register `anjir competence ...` on main's subparsers. Every token after `competence` is captured
    verbatim and handed to `run`, so a stray flag is one diagnostic and exit 2, not a global usage flood."""
    parser = subparsers.add_parser("competence", add_help=False)
    parser.prefix_chars = "+"
    parser.add_argument("argv", nargs=argparse.REMAINDER)


# --------------------------------------------------------------------------- connections and authority
def _read_connection():
    """main's writable-then-readonly convention: a read-only sandbox falls back to a read-only connection."""
    try:
        return db.connect()
    except (OSError, sqlite3.Error):
        return db.connect(readonly=True)


def _labels(stack, tier):
    labels, problem = competence.labels_from_args([stack], [tier])
    if problem is not None:
        raise AnjirError(problem, 2)
    return labels


def _caller_by(conn, command):
    """`by` of a write: `user` from the user's terminal, else the handle of a caller whose active seat is
    `project-manager` (identified as `whoami` does). Anyone else is refused."""
    if protocol.by_user_allowed():
        return "user"
    caller = sessions._caller_row(conn, os.environ)
    if caller is not None and seat_names.canonical(caller.get("seat")) == PM_SEAT:
        return caller["name"]
    raise AnjirError(f"competence {command} needs the user's terminal or a caller occupying {PM_SEAT}", 2)


def _installation_models(conn):
    return {actor_id: (body or {}).get("model") for actor_id, body in config.effective(conn, None)["actors"].items()}


def _project():
    try:
        return sessions.project_id(os.getcwd())
    except AnjirError:
        return None


# --------------------------------------------------------------------------- rendering
def _text(value):
    return "-" if value is None else str(value)


def _score(value):
    return "-" if value is None else f"{value:.3f}"


def _age(value):
    return "-" if value is None else f"{value:.1f}d"


def _sync_line(conn):
    """SYNC R7: the last line of `fit` and `show`, from the hub files beside the ledger. Reads two small files,
    never the network, never a write; a ledger whose directory cannot be determined has no hub."""
    summary = sync.read_sync_summary(conn)
    state = (None if summary["synced_at"] is None
             else {"hub": summary["hub"], "at": summary["synced_at"], "skew": summary["skew"]})
    return sync.age_line(summary["hub"], state, time.time())


# --------------------------------------------------------------------------- read arms
def _cmd_fit(namespace):
    labels = _labels(namespace.stack, namespace.tier)
    seat = seat_names.resolve_operand(namespace.seat)
    conn = _read_connection()
    try:
        project = _project()
        effective = config.effective(conn, project)
        events = competence.read_events(conn)
        age_line = _sync_line(conn)
    finally:
        conn.close()
    report = competence.fit_report(events, effective, seat, labels["stack"], labels["tier"], time.time())
    if report is None:
        raise AnjirError(f"seat {seat} is not an effective seat of this project", 2)
    rows, fitting = report
    print(f"fit seat={seat} stack={labels['stack']} tier={labels['tier']} project={_text(project)}")
    for row in rows:
        decision = row["decision"] + (" (chosen)" if row["chosen"] else "")
        print(f"{row['actor']} model={row['model']} lane={row['lane']} allowed={'yes' if row['allowed'] else 'no'} "
              f"declared={_text(row['declared'])} effective={_text(row['effective'])} status={row['status']} "
              f"score={_score(row['score'])} age={_age(row['age_days'])} decision={decision} "
              f"reason={_text(row['reason'])}")
    print(f"actors that fit: {', '.join(fitting) or 'none'}")
    print(age_line)
    return 0


def _cmd_show(namespace):
    conn = _read_connection()
    try:
        models = _installation_models(conn)
        events = competence.read_events(conn)
        age_line = _sync_line(conn)
    finally:
        conn.close()
    actor = namespace.actor
    if actor is not None and actor not in models and not any(event.get("actor") == actor for event in events):
        raise AnjirError(f"unknown actor {actor}", 2)
    rows = competence.show_report(events, models, time.time(), actor=actor)
    if not rows:
        print("no competence events")
    for row in rows:
        print(f"{row['actor']} stack={_text(row['stack'])} tier={_text(row['tier'])} model={_text(row['model'])} "
              f"status={row['status']} score={_score(row['score'])} events={row['events']} "
              f"neutral={row['neutral']} age={_age(row['age_days'])} declared={_text(row['declared'])} "
              f"ceiling={_text(row['ceiling'])}")
    print(age_line)
    return 0


# --------------------------------------------------------------------------- write arms
def _write(namespace, kind, *, stack=None, tier=None, result=None, subject_run=None, run_check=False):
    """The shared write path: authority, actor, optional `--run` check, machine id (before the transaction),
    one plain INSERT inside `db.tx`."""
    if kind in TERMINAL_ONLY and not protocol.by_user_allowed():
        raise AnjirError(f"competence {kind} needs the user's terminal", 2)
    conn = db.connect()
    try:
        by = _caller_by(conn, kind)
        models = _installation_models(conn)
        if namespace.actor not in models:
            raise AnjirError(f"unknown actor {namespace.actor}: it is not an installation actor", 2)
        model = models[namespace.actor]
        if model is None:
            raise AnjirError(f"actor {namespace.actor} has no model", 2)
        if run_check and subject_run is not None:
            row = conn.execute("SELECT actor FROM seat_runs WHERE id=?", (subject_run,)).fetchone()
            if row is None:
                raise AnjirError(f"run {subject_run} does not exist", 2)
            if row[0] != namespace.actor:
                raise AnjirError(f"run {subject_run} belongs to actor {_text(row[0])}, not {namespace.actor}", 2)
        try:
            machine = competence.machine_id(conn)
        except competence.MachineIdError as error:
            raise AnjirError(f"the machine id cannot be read: {error}", 2) from error
        with db.tx(conn):
            event = competence.write_event(conn, machine, time.time(), kind, namespace.actor, model, stack=stack,
                                           tier=tier, result=result, project_id=_project(), by=by,
                                           subject_run=subject_run)
    finally:
        conn.close()
    cell = "" if stack is None else f" stack={stack} tier={tier}"
    print(f"recorded {kind} {namespace.actor}{cell}{'' if result is None else f' result={result}'} "
          f"event={event['id']}")
    return 0


def _cmd_declare(namespace):
    problem = competence.declare_problem(namespace.stack, namespace.tier)
    if problem is not None:
        raise AnjirError(problem, 2)
    return _write(namespace, "declare", stack=namespace.stack, tier=namespace.tier)


def _cmd_calibration(namespace):
    labels = _labels(namespace.stack, namespace.tier)
    return _write(namespace, "calibration", stack=labels["stack"], tier=labels["tier"], result=namespace.result)


def _cmd_defect(namespace):
    labels = _labels(namespace.stack, namespace.tier)
    return _write(namespace, "defect", stack=labels["stack"], tier=labels["tier"], result="fail",
                  subject_run=namespace.run, run_check=True)


def _cmd_retire(namespace):
    return _write(namespace, "retire")


def _cmd_reinstate(namespace):
    return _write(namespace, "reinstate")


_HANDLERS = {
    "fit": _cmd_fit,
    "show": _cmd_show,
    "declare": _cmd_declare,
    "calibration": _cmd_calibration,
    "defect": _cmd_defect,
    "retire": _cmd_retire,
    "reinstate": _cmd_reinstate,
}


def run(args):
    """Execute one `anjir competence ...` invocation and return its exit code."""
    try:
        namespace = _grammar().parse_args(list(getattr(args, "argv", None) or []))
    except _Usage as usage:
        print(f"anjir competence: {usage}", file=sys.stderr)
        return 2
    try:
        return _HANDLERS[namespace.command](namespace)
    except AnjirError as error:
        print(f"anjir: {error}", file=sys.stderr)
        return error.code
    except (OSError, sqlite3.Error) as error:
        print(f"anjir: {error}", file=sys.stderr)
        return 2
