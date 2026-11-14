"""PM-DONE: `anjir pm done --title TITLE` (body on stdin), from inside the repo, by the session that holds
`project-manager` there.

It writes the handoff with `handoffs.write_handoff` under the explicit key `seat:project-manager@<project>` taken
from the occupancy being released, then ends the caller's `project-manager` occupancy with reason `released` in a second
transaction. The next holder's `anjir register project-manager` is delivered the handoff. Nothing else changes: no
worktree, branch, process, schema or `pm-start.json`.
"""
import os
import sqlite3

from anjirlib.core import db, handoffs, occupancy, seat_names, seat_sandbox, sessions
from anjirlib.core.errors import AnjirError

SEAT = "project-manager"


class _Ended(Exception):
    """The occupancy row was already ended when the release ran (rowcount 0)."""


def _refuse(conn, harness, native, project):
    """The exit-2 reason line when the caller does not hold the seat in this project."""
    holder = occupancy.address_occupancy(conn, SEAT, project)
    if holder is not None and (holder["harness"], holder["native_id"]) != (harness, native):
        return f"pm done: the {SEAT} seat of project {occupancy.project_key(project)} is held by another session"
    return f"pm done: this session holds no {SEAT} seat in project {occupancy.project_key(project)}"


def run(*, title, body, caller_ident, cwd=None, env=None, connect=None):
    """Write the handoff, release the seat, print the two result lines. Returns 0.

    Every refusal is an `AnjirError` with code 2 raised before any write. A `sqlite3.Error` or `OSError` becomes an
    `AnjirError` with code 1: before the handoff commit nothing was written; after it the message names the handoff.
    """
    title, body = handoffs._check_handoff(title, body)
    cwd = os.getcwd() if cwd is None else cwd
    root = seat_sandbox.git_root(cwd)
    if root is None:
        raise AnjirError("pm done: run it from inside a git repository", 2)
    project = sessions.project_id(root)
    if project is None:
        raise AnjirError(f"pm done: project root {root} has no project identity", 2)
    hid = None
    conn = None
    try:
        conn = (connect or db.connect)()
        name, harness, native = caller_ident(conn, env)
        if harness is None:
            raise AnjirError("pm done: run it inside a Claude Code, Codex or Pi session (no session id in the"
                             " environment)", 2)
        occ = occupancy.runtime_seat_occupancy(conn, harness, native, SEAT, project)
        if occ is None:
            raise AnjirError(_refuse(conn, harness, native, project), 2)
        if name == native:
            name = handoffs._auto_name(harness, native)
        # R3: the key comes from the occupancy being released, never from the caller's name (which may resolve to
        # another active seat); the canonical spelling is one of the `_key_variants` that delivery matches.
        key = "seat:" + seat_names.canonical_address(f"{occ['seat']}@{occ['project_id']}")
        hid, key, n = handoffs.write_handoff(conn, harness, native, name, cwd, title, body, key=key)
        if not occupancy.release_occupancy(conn, occ, "released"):
            raise _Ended()
        db._checkpoint(conn)
    except _Ended as ex:  # not retryable: the row is no longer active, so a rerun would be refused
        raise AnjirError(f"pm done: handoff {hid} saved, but the {SEAT} seat was already ended before this command"
                         " released it; the handoff waits for the next holder's register", 1) from ex
    except (sqlite3.Error, OSError, AnjirError) as ex:
        if isinstance(ex, AnjirError) and (ex.code == 2 or hid is None):
            raise
        if hid is None:
            raise AnjirError(f"pm done: {ex}; nothing was written", 1) from ex
        raise AnjirError(f"pm done: handoff {hid} saved but the seat was not released: {ex}; run pm done again"
                         " to write a new handoff and retry the release", 1) from ex
    finally:
        if conn is not None:
            conn.close()
    print(handoffs._saved_text(hid, key, n))
    print(f"seat {SEAT}@{occupancy.project_key(project)} released; close this session when ready")
    return 0
