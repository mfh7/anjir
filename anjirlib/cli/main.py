"""anjir command line (F13): argument parsing, dispatch and the text commands, moved out of anjir.py.
Foundation spec section 4 (anjirlib/cli/main.py). Collaborators are module attributes read at call time;
this module never imports the anjir facade (F13 spec R4-R6)."""
import fcntl
import os
import shlex
import shutil
import sqlite3
import subprocess
import sys
import time
import tomllib
import argparse
import json

from anjirlib.core.errors import AnjirError
from anjirlib.core.roster import RosterError
import anjirlib.core.adapters as adapters_module
import anjirlib.core.db as db
import anjirlib.core.competence as competence
import anjirlib.core.config as config
import anjirlib.core.handoffs as handoffs
import anjirlib.core.notices as notices
import anjirlib.core.occupancy as occupancy
import anjirlib.core.outbox as outbox
import anjirlib.core.paths as paths
import anjirlib.core.pm_launcher as pm_launcher
import anjirlib.core.pm_done as pm_done
import anjirlib.core.pm_start as pm_start
import anjirlib.core.preflight as preflight
import anjirlib.core.protocol as protocol
import anjirlib.core.roster as core_roster
import anjirlib.core.seat_names as seat_names
import anjirlib.core.sessions as sessions
import anjirlib.core.views as views
import anjirlib.core.context as context
import anjirlib.core.handover as handover
import anjirlib.core.refresh as refresh
import anjirlib.core.seat_recorder as seat_recorder
import anjirlib.core.seat_reports as seat_reports
import anjirlib.core.seat_runner as seat_runner
import anjirlib.core.seat_runs as seat_runs
import anjirlib.core.send as send
import anjirlib.cli.render as render
import anjirlib.cli.config as config_cli  # SO2a §3.5: the terminal configuration subtree
import anjirlib.cli.operation as operation  # PI-N1 §3: the one-request JSON operation edge
import anjirlib.cli.competence as competence_cli  # COMPETENCE R7: the `anjir competence` subtree
import anjirlib.cli.sync as sync_cli  # SYNC R5: the hub, sync, status and seats-export subtree
import anjirlib.cli.ui as ui_cli  # R3 R7: `anjir ui`, the link printer next to `serve`

_entry_file = None  # R5: the path of anjir.py, bound by the facade (hook text and version file name the running checkout)


def _bind_entry_file(path):
    global _entry_file
    _entry_file = path


def _entry():
    if _entry_file is None:
        raise RuntimeError("anjirlib.cli.main: entry file not bound; import anjir first")
    return _entry_file


_doctor_callback = None  # R5: bound by the facade; doctor stays in anjir.py for FH1 (I6)


def _bind_doctor(fn):
    global _doctor_callback
    _doctor_callback = fn


def _doctor(*args, **kwargs):
    if _doctor_callback is None:
        raise RuntimeError("anjirlib.cli.main: doctor not bound; import anjir first")
    return _doctor_callback(*args, **kwargs)


def version():
    """FV: the version lives in pyproject.toml next to this file (the checkout the wrapper runs).
    tomllib is imported at module level; the hot path never calls this function."""
    with open(os.path.join(os.path.dirname(_entry()), "pyproject.toml"), "rb") as f:
        return tomllib.load(f)["project"]["version"]


def venv_marker():
    """FU: the wrapper touches this file when the venv is broken (scripts/anjir-wrapper.sh).

    SO2a §3.1: only a resolved file-backed state has a marker beside it. ``ANJIR_DB=:memory:`` (and any
    unresolvable state) returns None, so no caller can derive a marker path by guessing a directory."""
    state = db.db_path()
    if not state or state == ":memory:":
        return None
    return os.path.join(os.path.dirname(os.path.abspath(state)), "venv_was_broken")


def note_venv_was_broken():
    """FU: turn the wrapper's marker into one event, so standup shows the gap. Never fails a command.
    FU review 4: claim the marker atomically first (rename to a pid-suffixed name) so two racing runs never
    double-count; a claim that loses the race (marker already gone) just returns."""
    marker = venv_marker()
    if marker is None:  # SO2a §3.1: no marker path for memory/unresolvable state; nothing to do
        return
    claimed = marker + f".{os.getpid()}"
    try:
        os.rename(marker, claimed)
    except FileNotFoundError:
        return  # nothing to claim: no marker, or another run already claimed it
    try:
        mtime = os.path.getmtime(claimed)
        conn = db.connect(timeout=1)
        try:
            with db.tx(conn):
                db.event(conn, "venv_was_broken", marker_mtime=mtime)
        finally:
            conn.close()  # SO2a Fix 9 (finding 2): the marker note's connection is not kept
        os.remove(claimed)
    except (OSError, sqlite3.Error):
        try:
            os.rename(claimed, marker)  # best effort: give the next writable run another try
        except OSError:
            pass


HOOK_NAMES = ("pre-commit", "pre-merge-commit", "pre-push", "pre-rebase")  # review #4: rebase too


HOOK_MARK = "# anjir-gate (B2b)"


def install_hooks(cwd, anjir_bin=None, python=None):
    """B2b \u00a76: gate hooks in the common git dir (so every worktree is covered); an existing hook runs first.
    Absolute paths (Fable plan B-3): a subprocess with a minimal PATH must not slip through."""
    anjir_bin = anjir_bin or shutil.which("anjir") or _entry()
    python = python or sys.executable

    def git(*a):
        return subprocess.run(["git", "-C", cwd, *a], capture_output=True, text=True, timeout=10)

    hp = git("config", "core.hooksPath")
    if hp.returncode == 0 and hp.stdout.strip():
        raise AnjirError(f"core.hooksPath is set ({hp.stdout.strip()}); add `anjir gate || exit 1` to its "
                         "pre-commit, pre-merge-commit and pre-push hooks instead", 2)
    r = git("rev-parse", "--path-format=absolute", "--git-common-dir")
    if r.returncode != 0:
        raise AnjirError(f"not a git repository: {cwd}", 2)
    d = os.path.join(r.stdout.strip(), "hooks")
    os.makedirs(d, exist_ok=True)
    direct = not os.path.realpath(anjir_bin).endswith(".py")  # FU: the wrapper picks its own Python
    run = ('"$A" gate; rc=$?\n' if direct else '"$PY" "$A" gate; rc=$?\n')
    check = ('if [ ! -x "$A" ]; then\n'
             '  printf \'anjir gate: %s not found; not gating\\n\' "$A" >&2; exit 0\nfi\n' if direct else
             '[ -x "$PY" ] || PY=$(command -v python3)\n'  # Fable plan rev 2 B-2: a removed keg must not
             'if [ ! -e "$A" ] || [ -z "$PY" ]; then\n'      # block every commit, the user's included
             '  printf \'anjir gate: %s or python3 not found; not gating\\n\' "$A" >&2; exit 0\nfi\n')
    text = (f"#!/bin/sh\n{HOOK_MARK}: refuse commits and pushes while this session has an open blocking "
            "verdict\n"
            'if [ -x "$0.local" ]; then "$0.local" "$@" || exit $?; fi\n'
            '[ -z "$CLAUDE_CODE_SESSION_ID$CODEX_THREAD_ID$PI_SESSION_ID" ] && exit 0\n'  # review #1, PI-N2 R1
            + (f"A={shlex.quote(anjir_bin)}\n" if direct
               else f"A={shlex.quote(anjir_bin)}; PY={shlex.quote(python)}\n")
            + check + run +
            '[ "$rc" -eq 10 ] && exit 1\n'  # review #1: only a real refusal blocks; any anjir failure passes
            '[ "$rc" -ne 0 ] && printf \'anjir gate: failed (exit %s); not gating\\n\' "$rc" >&2\n'
            'exit 0\n')
    done = []
    for name in HOOK_NAMES:
        path = os.path.join(d, name)
        if os.path.exists(path):
            with open(path, encoding="utf-8", errors="replace") as f:
                old = f.read()
            if HOOK_MARK in old:
                if old == text:
                    done.append(f"{name}: already installed")
                    continue
                with open(path, "w", encoding="utf-8") as f:  # FU: an older anjir hook; .local stays as it is
                    f.write(text)
                done.append(f"{name}: updated")
                continue
            if os.path.exists(path + ".local"):
                raise AnjirError(f"{path} and {path}.local both exist; merge them by hand first", 2)
            os.rename(path, path + ".local")
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        os.chmod(path, 0o755)
        done.append(f"{name}: installed")
    return done


def watch_lock(name):
    """B2a §6: one watcher per sender session. The flock lives as long as the returned file stays open."""
    d = os.path.dirname(db.db_path())
    os.makedirs(d, exist_ok=True)
    f = open(os.path.join(d, f"watch-{notices._safe(name)}.lock"), "w")
    try:
        fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        f.close()
        return None
    return f


def _max_hops_error(a):
    if a.max_hops is None:
        return None
    if not a.new:
        return "--max-hops only works with --new"
    if not 1 <= a.max_hops <= protocol.HOP_CEILING:
        return f"--max-hops must be 1-{protocol.HOP_CEILING}"
    return None


def _ids(v):
    return [i for i in (v or "").split(",") if i]


def _caller_ident(conn, env=None):
    """(name, harness, native) of the caller, identified like whoami; the native id stands in for an
    unregistered session's name; all None outside a session."""
    env = os.environ if env is None else env
    row = sessions._caller_row(conn, env)
    if row is not None:
        return row["name"], row["harness"], row["native_id"]
    tid, sid, pid = env.get("CODEX_THREAD_ID"), env.get("CLAUDE_CODE_SESSION_ID"), env.get("PI_SESSION_ID")
    if tid:
        return tid, "codex", tid
    if sid:
        return sid, "claude", sid
    if pid:
        return pid, "pi", pid
    return None, None, None


def _connect_any():
    """(conn, readonly): writable when possible, else the read-only fallback (Codex sandbox)."""
    try:
        return db.connect(), False
    except (OSError, sqlite3.Error):
        return db.connect(readonly=True), True


def wrap_main(a, env=None):
    env = os.environ if env is None else env
    if a.action == "list":
        conn, _ = _connect_any()
        try:
            rows = handoffs.open_handoffs(conn, os.getcwd(), days=None if a.all else handoffs.LIST_DAYS)
        finally:
            conn.close()  # SO2a Fix 9 (finding 2): the read is done, the connection is not kept
        print("\n".join(handoffs._list_lines(rows, time.time())) or "no open handoffs")
        return 0
    if a.action == "claim":
        if not a.id:
            raise AnjirError("wrap claim needs an ID", 2)
        conn, ro = _connect_any()
        try:
            text = handoffs.claim_text(conn, a.id, _caller_ident(conn, env), readonly=ro)
        finally:
            conn.close()  # SO2a Fix 9 (finding 2)
        print(text)
        return 0
    if a.title is None:  # an empty --title reaches _check_handoff and gets the limit message
        raise AnjirError("wrap needs --title TITLE (body on stdin)", 2)
    title, body = handoffs._check_handoff(a.title, "" if sys.stdin.isatty() else sys.stdin.read())
    if env.get("CODEX_THREAD_ID"):  # C4 §4.1: the Codex sandbox cannot write the database; codex-stop drains
        tid, extra, ro = env["CODEX_THREAD_ID"], {}, None
        try:  # decide key and name now (read-only is enough), so a seat moved before the drain keeps its key
            ro = db.connect(readonly=True)
            row = sessions.session_by_native(ro, "codex", tid)
            wname = row["name"] if row else None
            key = handoffs._handoff_key(ro, "codex", tid, wname, a.unkeyed)
            # C4 review #1: a pane key from this view may be stale (immutable=1 ignores the WAL); only a seat
            # key is trusted here, so a pane key is left for the drain to decide instead, with the current name
            if key and key.startswith("seat:"):
                extra = {"wrap_key": key, "has_wrap_key": True, "wrap_name": wname}
        except (OSError, sqlite3.Error):
            pass  # no database at all: the drain decides
        finally:
            if ro is not None:
                ro.close()
        outbox.outbox_write(os.getcwd(), None, (), body, kind="wrap", title=title, unkeyed=a.unkeyed, **extra)
        print("handoff queued; saved at the end of this turn")
        return 0
    conn = db.connect()
    try:
        name, harness, native = _caller_ident(conn, env)
        if harness is None and not a.unkeyed:
            raise AnjirError("wrap runs inside a Claude Code or Codex session, or a Pi session "
                             "(or use --unkeyed)", 2)
        if harness and name == native:
            name = handoffs._auto_name(harness, native)
        hid, key, n = handoffs.write_handoff(conn, harness, native, name, os.getcwd(), title, body,
                                             unkeyed=a.unkeyed)
        db._checkpoint(conn)
    finally:
        conn.close()  # SO2a Fix 9 (finding 2): closed after the write, on the error path too
    print(handoffs._saved_text(hid, key, n))
    return 0


def roster_text(conn, adapters=None, cwd=None):
    """C1 §5, C2, SO §3.12: the caller project's effective seats in roster order; state alive/dead/? as in
    status, or vacant. A seat line appends ` actor=<name>` or ` actor=none`, and ` runs=<n>` only when nonzero.
    A caller without a project sees the installation seats vacant with zero runs."""
    adapters = adapters or adapters_module.ADAPTERS
    proj = sessions.project_id(cwd or os.getcwd())
    data = core_roster.roster_data(conn, proj)
    lines = [f"SEATS  {data['team']}" if data["team"] else "SEATS"]
    width = max([6] + [len(seat["name"]) for seat in data["seats"]])
    for seat in data["seats"]:
        occupant = seat["occupant"]
        actor = occupant["actor"] if occupant else None
        tail = f" actor={actor['name'] if actor else 'none'}" + (f" runs={seat['runs']}" if seat["runs"] else "")
        # ROSTER compatibility seam: the seat may be occupied under an old spelling of its name
        view = next((found for found in (sessions.find_session(conn, f"{spelling}@{proj}")
                                         for spelling in seat_names.spellings(seat["name"]))
                     if found is not None), None) if proj else None
        if view is None:
            lines.append(f"  {seat['name']:<{width}} {seat['nickname']:<14} {seat['position']:<20} -      vacant{tail}")
            continue
        alive, model = views._seat_state(view, adapters)
        lines.append(f"  {seat['name']:<{width}} {seat['nickname']:<14} {seat['position']:<20} {view['harness']:<6} {alive:<5} {model}{tail}"
                     + (f" :: {seat['duties']}" if seat.get("duties") else ""))
    return "\n".join(lines)


def whoami(conn, env=None):
    """C1 §4, SO §3.12: identify the caller like gate (CODEX_THREAD_ID first, then CLAUDE_CODE_SESSION_ID,
    then PI_SESSION_ID -- PI1 §3.4, Pi last), then its seat through the effective configuration of the
    session's project. `name` stays the handle; a session with no active occupancy (or no effective seat)
    prints the no-seat line."""
    env = os.environ if env is None else env
    tid, sid, pid = env.get("CODEX_THREAD_ID"), env.get("CLAUDE_CODE_SESSION_ID"), env.get("PI_SESSION_ID")
    if not (tid or sid or pid):
        raise AnjirError("whoami runs inside a Claude Code, Codex or Pi session", 2)
    harness, nid = ("codex", tid) if tid else (("claude", sid) if sid else ("pi", pid))
    me = sessions.session_by_native(conn, harness, nid)
    if me is None:
        raise AnjirError("this session is not registered; run `anjir register --name NAME`", 2)
    data = core_roster.whoami_data(conn, {"principal": "session", "harness": harness, "native_id": nid})
    lines = [f"{me['handle']} {me['harness']} model={me['last_model'] or '?'}"]
    seat = data["seat"]
    if seat is None:
        lines.append(f"no seat: name {me['handle']} is not in the effective configuration")
    else:
        lines.append(f"seat: {seat['nickname']} ({seat['position']}) [{seat['address']}]")
        if seat["actor"] is None:
            lines.append("actor: none")
        else:
            lines.append(f"actor: {seat['actor']['name']}")
        if seat.get("duties"):
            lines.append(f"duties: {seat['duties']}")
        if seat.get("profile"):
            lines.append(seat["profile"])
    return "\n".join(lines)


def inbox_text(conn, name):
    """Gap G-2: messages to NAME that still wait for its reply, across conversations."""
    return render.inbox(views.inbox_data(conn, name))


def _needs_attention_lines(conn, conv, all_projects, proj, now):
    """C1 §6: extracted from status_text's NEEDS ATTENTION so standup can reuse it verbatim."""
    return render.needs_attention_lines(views.needs_attention_data(conn, conv, all_projects, proj, now))


def _open_verdicts_lines(conn, conv, all_projects, proj, adapters, now):
    """C1 §6: extracted from status_text's OPEN VERDICTS so standup can reuse it verbatim."""
    return render.open_verdicts_lines(views.open_verdicts_data(conn, conv, all_projects, proj, adapters, now), now)


def _unanswered_lines(conn, conv, all_projects, proj, adapters, now):
    """C1 §6: extracted from status_text's UNANSWERED so standup can reuse it verbatim."""
    return render.unanswered_lines(views.unanswered_data(conn, conv, all_projects, proj, adapters, now), now)


def _handover_status(conn, adapters, now):
    """C3 §4.4, §6: (the HANDOVER section, NEEDS ATTENTION lines) for open offers. Display only: status opens the
    database read-only, sends nothing and changes no state."""
    data = views.handover_status_data(conn, adapters, now)
    return render.handover_section(data), render.handover_attention(data)


def _effective_for_views(conn, proj):
    """SO2a §3.4/§3.6: the caller project's effective seats/actors for the status/standup reports.
    Configuration corruption is never suppressed into an empty roster: effective raises, and the
    caller reports it like any other AnjirError."""
    effective = config.effective(conn, proj)
    return effective["seats"], effective["actors"], None


def status_text(conn, conv=None, all_projects=False, cwd=None, adapters=None, all_sessions=False):
    adapters = adapters or adapters_module.ADAPTERS
    proj = sessions.project_id(cwd or os.getcwd())
    roster, actors, warn = _effective_for_views(conn, proj)  # C1 §5: a broken roster never breaks the report
    return render.status(views.status_data(conn, proj=proj, conv=conv, all_projects=all_projects,
                                           all_sessions=all_sessions, adapters=adapters, roster=roster,
                                           actors=actors, roster_warning=warn),
                         notice=seat_runner.build_notice())


def _team_lines(conn, roster, actors, all_projects, proj, adapters, start, end):
    """C1 §6, C2: every seat (vacant too), then every other session of the scope that is alive or was active.
    Labels are padded to the longest one so the columns after them align."""
    return render.team_lines(views.team_data(conn, roster, actors, all_projects, proj, adapters, start, end))


def _team_line(conn, label, s, adapters, start, end, width=0):
    return render.member_line(label, views.member_data(conn, s, adapters, start, end), width)


def _conversation_lines(conn, all_projects, proj, start, end):
    return render.conversation_lines(views.conversations_data(conn, all_projects, proj, start, end), end)


def standup_text(conn, since=None, all_projects=False, cwd=None, adapters=None, now=None):
    """C1 §6: a digest of anjir's own data over a window; reads the database read-only, like gate."""
    adapters = adapters or adapters_module.ADAPTERS
    now = time.time() if now is None else now
    start = views._parse_since(since, now)
    proj = sessions.project_id(cwd or os.getcwd())
    roster, actors, warn = _effective_for_views(conn, proj)
    team = config.effective(conn, proj)["team"]
    return render.standup(views.standup_data(conn, start=start, now=now, proj=proj, all_projects=all_projects,
                                             adapters=adapters, roster=roster, actors=actors,
                                             roster_warning=warn, team=team))


def log_text(conn, conv, adapters=None):
    adapters = adapters or adapters_module.ADAPTERS
    return render.log(views.log_data(conn, conv, adapters, sessions.project_id(os.getcwd())))


def main(argv=None):
    p = argparse.ArgumentParser(prog="anjir")

    class _Version(argparse.Action):  # FV: lazy, the hot path never reads pyproject.toml
        def __init__(self, option_strings, dest, **kw):
            super().__init__(option_strings, dest, nargs=0, **kw)

        def __call__(self, parser, ns, values, option_string=None):
            print(f"anjir {version()}")
            parser.exit()

    p.add_argument("--version", action=_Version)
    sub = p.add_subparsers(dest="cmd", required=True)
    restore_parser = sub.add_parser('restore'); restore_parser.add_argument('path')
    r = sub.add_parser("register"); r.add_argument("--name"); r.add_argument("--actor"); r.add_argument("--harness", choices=["pi"])  # SO §3.6 actor choice; PI1 §3.4 explicit Pi harness
    n = sub.add_parser("name"); n.add_argument("--codex-thread", required=True); n.add_argument("--actor")
    n.add_argument("name")
    s = sub.add_parser("send")
    s.add_argument("--conv"); s.add_argument("--to", action="append", default=[])
    s.add_argument("--reply-to"); s.add_argument("--new", action="store_true")
    s.add_argument("--cross-project", action="store_true"); s.add_argument("text", nargs="?")
    s.add_argument("--max-hops", type=int); s.add_argument("--resend-of"); s.add_argument("--fyi", action="store_true")
    s.add_argument("--deadline", type=float)
    s.add_argument("--verdict", action="store_true")
    o = sub.add_parser("outbox-write")
    o.add_argument("--conv"); o.add_argument("--to", action="append", default=[])
    o.add_argument("--reply-to"); o.add_argument("--kind", choices=["send", "extend"], default="send")
    o.add_argument("--new", action="store_true"); o.add_argument("text", nargs="?")
    o.add_argument("--max-hops", type=int); o.add_argument("--resend-of"); o.add_argument("--fyi", action="store_true")
    o.add_argument("--deadline", type=float)
    o.add_argument("--verdict", action="store_true")
    sub.add_parser("codex-stop")
    e = sub.add_parser("extend")
    e.add_argument("--conv", required=True); e.add_argument("--reason", required=True)
    e.add_argument("--by-user", action="store_true")
    st = sub.add_parser("status"); st.add_argument("--conv"); st.add_argument("--all-projects", action="store_true")
    st.add_argument("--all-sessions", action="store_true"); st.add_argument("--inbox", action="store_true")
    lg = sub.add_parser("log"); lg.add_argument("--conv", required=True)
    dr = sub.add_parser("doctor"); dr.add_argument("--session")
    w = sub.add_parser("watch"); w.add_argument("--session", required=True)
    wv = sub.add_parser("waive"); wv.add_argument("--msg", required=True); wv.add_argument("--reason", required=True)
    wv.add_argument("--by-user", action="store_true")
    ad_ = sub.add_parser("adopt"); ad_.add_argument("--block", required=True)
    sub.add_parser("roster")
    sub.add_parser("whoami")
    sub.add_parser("context")  # PX2 Task 6: caller context percentage
    sr = sub.add_parser("seat-run", allow_abbrev=False)  # PX3 R3: record one headless seat run; command = everything after the options
    for opt in ("--slice", "--phase", "--seat", "--model", "--log"):
        sr.add_argument(opt, required=True)
    sr.add_argument("command", nargs=argparse.REMAINDER)
    sr.add_argument("--env", action="append", default=[])
    sr.add_argument("--override", action="append", default=[])
    sr.add_argument("--harness-ref", dest="harness_ref", action="append", default=[])  # SO §3.7: one opaque context pointer
    sr.add_argument("--resume-run", dest="resume_run", action="append", default=[])  # PX8 §5: Pi continuation by run id
    sr.add_argument("--stack", action="append", default=[])  # COMPETENCE R1: task labels, both or neither
    sr.add_argument("--tier", action="append", default=[])
    # VERDICT-GUARD C1: the optional task id whose Claude review history is counted per task. `append` keeps every
    # occurrence, so a repeat is the recorded refusal (like `--brief`) instead of a silent last-wins.
    sr.add_argument("--task", action="append", default=[], nargs="?", const="")
    # PF R2: the four raw inputs, before the `--` delimiter. `append` with `nargs='?'`/`const=''` keeps every
    # occurrence (so a repeat is a recorded refusal, not a silent last-wins) and a bare flag as the empty value;
    # no `required=True` and no argparse value conversion, so the order and the exact errors belong to the
    # recorder's PF input check rather than to argparse. PX8 §4 owns `--brief FILE` (exactly one per executable
    # launch): the same flag, parsed here the PF way and then checked by the recorder's PX8 brief rules.
    for opt in ("--brief", "--head", "--estimate", "--basis"):
        sr.add_argument(opt, action="append", default=[], nargs="?", const="")
    # PI-N1 §4: the optional Pi JSON flags, before the `--` REMAINDER. `--result-root`/`--result-file` keep every
    # occurrence (a repeat is the recorded refusal, exactly like `--brief`) and `--pi-json` is the caller's intent
    # only: the runner classifies on the harness argv it authorized.
    sr.add_argument("--pi-json", dest="pi_json", action="store_true")
    for opt in ("--result-root", "--result-file"):
        sr.add_argument(opt, action="append", default=[])
    # PF R9: the named containment check. Exactly one positional RUN_ID and no other flag: there is no mark,
    # verdict, owner, override or force input.
    src = sub.add_parser("seat-run-check", allow_abbrev=False)
    src.add_argument("run_id")
    # ORPHAN-CLOSE C1: close one orphaned run as an error. `--reason` is validated by the close function (one
    # stderr line naming `invalid-reason`), so a missing value is refused there rather than by argparse.
    scl = sub.add_parser("seat-run-close", allow_abbrev=False)
    scl.add_argument("run_id")
    scl.add_argument("--reason")
    me = sub.add_parser("metrics"); me.add_argument("slice")  # PX3 R6: per-slice seat-run report
    # PX8 §12: `anjir containment --root ROOT --slice SLICE --stamp FILE` (Task 15 delegates the shell to it).
    ct = sub.add_parser("containment")
    ct.add_argument("--root", required=True)
    ct.add_argument("--slice", required=True)
    ct.add_argument("--stamp", required=True)
    rf = sub.add_parser("refresh")  # PR1: pm-only one-command session refresh
    rf.add_argument("--title", default="refresh pm"); rf.add_argument("--file"); rf.add_argument("--model")
    rf.add_argument("--permission-mode", default="auto",
                    choices=["auto", "default", "plan", "acceptEdits", "bypassPermissions", "dontAsk", "manual"])
    rf.add_argument("--wait", nargs="?", type=int, const=540, default=None)
    rr = sub.add_parser("refresh-relay")  # PR1: started only by `refresh` in a tmux window
    rr.add_argument("--offer", required=True); rr.add_argument("--pane", required=True)
    rr.add_argument("--tmux-socket", required=True)
    rr.add_argument("--launch-command", default=None)  # PX5 R5: optional launcher replacing literal `claude`
    # PI-N1 §5 (Task 9): the Pi refresh's one Python command and the named relay it starts detached. No default
    # title: the wrap content is required unless a file is named.
    prf = sub.add_parser("pi-refresh", allow_abbrev=False)
    prf.add_argument("--title"); prf.add_argument("--body"); prf.add_argument("--file")
    prr = sub.add_parser("pi-refresh-relay", allow_abbrev=False)  # started only by `pi-refresh` in a tmux window
    prr.add_argument("--offer", required=True); prr.add_argument("--pane", required=True)
    prr.add_argument("--tmux-socket", required=True); prr.add_argument("--tmux-bin", required=True)
    prr.add_argument("--launch-command", default=None)
    su = sub.add_parser("standup"); su.add_argument("--since"); su.add_argument("--all-projects", action="store_true")
    ho = sub.add_parser("handover"); ho.add_argument("action", nargs="?", choices=["accept", "cancel"])
    ho.add_argument("--seat", required=True); ho.add_argument("--file"); ho.add_argument("--model")
    ho.add_argument("--actor")
    ho.add_argument("--permission-mode", default="auto",
                    choices=["auto", "default", "plan", "acceptEdits", "bypassPermissions", "dontAsk", "manual"])
    ho.add_argument("--to"); ho.add_argument("--backup")
    ho.add_argument("--by-user", action="store_true")
    wr = sub.add_parser("wrap"); wr.add_argument("action", nargs="?", choices=["list", "claim"])
    wr.add_argument("id", nargs="?"); wr.add_argument("--title"); wr.add_argument("--unkeyed", action="store_true")
    wr.add_argument("--all", action="store_true")
    g = sub.add_parser("gate"); g.add_argument("--install-hooks", action="store_true")
    config_cli.add_parser(sub)  # SO2a §3.5: `anjir config show|export|import|rm|diff|reset|import-roster`
    competence_cli.add_parser(sub)  # COMPETENCE R7: `anjir competence fit|show|declare|calibration|defect|retire|reinstate`
    sync_cli.add_parser(sub)  # SYNC R5: `anjir sync [hub|status|seats-export]`
    ss = sub.add_parser("session-start"); ss.add_argument("harness", choices=["claude", "codex"])
    # PX8 §13: `anjir pm-launch --project-root ROOT --worktrees-root DIR --model MODEL -- <claude|pi argv...>`.
    # Everything after `--` is the harness argv, forwarded unchanged to the exec'ed sandbox.
    pl = sub.add_parser("pm-launch")
    pl.add_argument("--project-root", dest="project_root", required=True)
    pl.add_argument("--worktrees-root", dest="worktrees_root", required=True)
    pl.add_argument("--model", required=True)
    pl.add_argument("harness_argv", nargs=argparse.REMAINDER)
    # PM-START: `anjir pm start [--harness claude|pi] [--model M] [-- extra harness argv]`, from inside a repo.
    pm = sub.add_parser("pm")
    pm.add_argument("action", choices=["start", "done"])
    pm.add_argument("--harness", choices=["claude", "pi"])
    pm.add_argument("--model")
    pm.add_argument("--title")  # PM-DONE: `pm done --title TITLE` (body on stdin); refused for `start`
    sv = sub.add_parser("serve"); sv.add_argument("--host", default="127.0.0.1")
    sv.add_argument("--port", type=int, default=7788); sv.add_argument("--schema", action="store_true")
    ui_cli.add_parser(sub)  # R3 R7: `anjir ui [--host HOST] [--port PORT] [--open]`, the same defaults as serve
    # PI-N1 §3: `anjir operation --request -` reads exactly one JSON request from stdin. No other request
    # source exists: the flag names stdin, so the edge owns neither a file nor an argument payload.
    op = sub.add_parser("operation", allow_abbrev=False)
    op.add_argument("--request", required=True)
    # PM-START: an argparse REMAINDER swallows the options that precede it, so `pm start` splits its extra
    # harness argv off at the first `--` before parsing; an argument that is not after `--` stays an argparse error.
    raw = list(sys.argv[1:] if argv is None else argv)
    pm_extra = []
    if raw[:1] == ["pm"] and "--" in raw:
        cut = raw.index("--")
        raw, pm_extra = raw[:cut], raw[cut + 1:]
    a = p.parse_args(raw)
    if a.cmd == "config":  # SO2a §3.5/R8: before the venv-marker note and the generic connection path, so a
        return config_cli.run(a)  # refused write never touches a marker, a store or an input file (M11-2)
    if a.cmd == "competence":  # COMPETENCE R7: same placement and the same reason as `config`
        return competence_cli.run(a)
    if a.cmd == "sync":  # SYNC R5: same placement, so a refused caller touches no marker, store or hub
        return sync_cli.run(a)
    if a.cmd == 'restore':  # authority must precede even the normal venv-marker write
        # SO2a Fix 8 (finding 1): the served path is resolved inside the same expected-error boundary as
        # every other ordinary command, so a malformed bootstrap or an invalid location override is one
        # named exit-2 diagnostic, never a traceback escaping `main`. Restore still runs before the marker
        # note, and `db.restore` still checks the user's terminal before any database access.
        try:
            state_path = db.db_path()
        except AnjirError as error:
            print(f"anjir: {error}", file=sys.stderr)
            return 2
        return db.restore(state_path, a.path, isatty=sys.stdin.isatty(), env=os.environ,
                          stderr=sys.stderr, stdout=sys.stdout)
    if a.cmd in ('codex-stop', 'session-start') and os.environ.get('ANJIR_SEAT_RUN'):
        return 0  # PX8 R15: a seat hook is a silent no-op before any input, marker or database access
    if a.cmd == "pm-launch":
        # PX8 §13: before the generic db dispatch. The launcher execs the sandbox in place, so this returns only
        # on a refusal (exit 2); it never opens the ledger itself. Imported at call time like the other
        # subcommand-only collaborators, so the CLI module keeps its single import block.
        harness_argv = a.harness_argv[1:] if a.harness_argv[:1] == ["--"] else a.harness_argv
        try:
            return pm_launcher.launch(harness_argv, project_root=a.project_root,
                                      worktrees_root=a.worktrees_root, model=a.model)
        except AnjirError as ex:
            print(f"anjir: {ex}", file=sys.stderr)
            return ex.code
    if a.cmd == "pm":
        # PM-START: resolves the project, checks the seat policy, then hands over to the same launcher as
        # `pm-launch` (an exec on success, so this returns only on a refusal). Before the generic db dispatch.
        try:
            if a.action == "start":
                if a.title is not None:
                    raise AnjirError("pm start: --title belongs to pm done", 2)
                return pm_start.run(harness=a.harness, model=a.model, extra=pm_extra)
            # PM-DONE: usage is checked before stdin, the ledger or the repository are touched
            if a.harness is not None or a.model is not None or pm_extra:
                raise AnjirError("pm done: takes only --title (body on stdin); no --harness, --model or"
                                 " argv after --", 2)
            if a.title is None:
                raise AnjirError("pm done needs --title TITLE (body on stdin)", 2)
            body = "" if sys.stdin.isatty() else sys.stdin.read()
            return pm_done.run(title=a.title, body=body, caller_ident=_caller_ident)
        except AnjirError as ex:
            print(f"anjir: {ex}", file=sys.stderr)
            return ex.code
        except (OSError, sqlite3.Error) as ex:
            print(f"anjir: {ex}", file=sys.stderr)
            return 1
    if a.cmd == "containment":
        # PX8 §12: the query reads the served ledger itself (bootstrap/ANJIR_DB) and needs no runner, socket or
        # writable ledger. It prints the whole report and returns exactly the §12 exit code.
        return seat_reports.containment_main(root=a.root, slice=a.slice, stamp=a.stamp)
    if a.cmd == "doctor":  # SO2a §3.6: an invalid bootstrap/path is refused before the marker or any
        try:  # connection, so doctor never diagnoses a fallback database: one diagnostic, exit 2
            paths.read_bootstrap(env=os.environ)
            db.db_path()
        except AnjirError as error:
            print(f"anjir: {error}", file=sys.stderr)
            return 2
    if a.cmd == "operation":  # PI-N1 §3/R3: before the venv-marker note and the generic connection path, so
        # a missing or old database is one CORE_UNAVAILABLE/4 response and no marker, store or migration appears.
        return operation.main(sys.stdin, sys.stdout, sys.stderr, os.environ, a.request)
    # SO2a Fix 6: marker/path resolution and the marker note run inside a startup error boundary, so a
    # malformed bootstrap or an invalid location override can never escape as a traceback. An ordinary
    # command gets one named diagnostic and exit 2 and touches neither a marker nor a store; `gate` keeps
    # its fail-open result; the two hook arms keep their own skip/guard handling and never derive a
    # guessed marker path.
    try:
        note_venv_was_broken()
    except AnjirError as error:
        if a.cmd == "gate":
            print(f"anjir gate: could not check ({error}); not gating", file=sys.stderr)
            return 0
        if a.cmd not in ("session-start", "codex-stop"):
            print(f"anjir: {error}", file=sys.stderr)
            return 2

    if a.cmd == "session-start":  # C4 §4.4: its own guards; never reaches the generic error handler
        return handoffs.session_start_main(a.harness)

    if a.cmd == "codex-stop":
        conn = None
        event_project_id = None  # MP2 R3: the outer failure's provenance is initialized before the try
        try:
            with handoffs._deferred_suppressed():  # D14: a hook never prints the deferred-migration warning
                conn = db.connect()
            payload = json.loads(sys.stdin.read() or "{}")
            parsed = payload if isinstance(payload, dict) else {}
            # Resolve only the parsed object's own cwd for this outer failure; invalid JSON, a non-object
            # or a missing cwd stays null, and the CLI cwd is never consulted.
            event_project_id = outbox._payload_project_id(parsed)
            outbox.codex_stop(conn, parsed, adapters=adapters_module.ADAPTERS)
        except Exception as ex:  # spec §4: never block a Codex turn
            try:
                with db.tx(conn):
                    db.event(conn, "codex_stop_error", error=repr(ex), event_project_id=event_project_id)
            except Exception:
                pass
        finally:
            if conn is not None:  # SO2a Fix 9 (finding 2): closed after its consumer, on every path
                conn.close()
        return 0
    if a.cmd == "outbox-write":  # runs inside the Codex sandbox: no database access
        err = _max_hops_error(a)
        if err:
            print(f"anjir: {err}", file=sys.stderr)
            return 2
        if a.new and a.kind != "send":
            print("anjir: --new only works with --kind send", file=sys.stderr)
            return 2
        if a.resend_of and (a.new or a.kind != "send"):  # plan review M4
            print("anjir: --resend-of cannot be combined with --new or --kind extend", file=sys.stderr)
            return 2
        if a.resend_of and a.conv:  # review M9
            print("anjir: --conv is taken from --resend-of; drop it", file=sys.stderr)
            return 2
        if not a.resend_of and not (a.conv and a.text is not None):
            print("anjir: outbox-write needs --conv and TEXT (or --resend-of)", file=sys.stderr)
            return 2
        if a.kind == "send" and not a.to and not a.resend_of:
            print("anjir: outbox-write send requires --to", file=sys.stderr)
            return 2
        if a.deadline is not None and (a.fyi or a.kind != "send" or a.deadline <= 0):
            print("anjir: --deadline needs a positive number of minutes, --kind send, and no --fyi", file=sys.stderr)
            return 2
        if a.verdict and (a.fyi or a.kind != "send"):
            print("anjir: --verdict needs --kind send and no --fyi", file=sys.stderr)
            return 2
        print(outbox.outbox_write(os.getcwd(), a.conv, a.to, a.text, _ids(a.reply_to), a.kind, new=a.new,
                            max_hops=a.max_hops, resend_of=a.resend_of, fyi=a.fyi, deadline=a.deadline,
                            verdict=a.verdict))
        return 0
    if a.cmd == "watch":  # B2a §6: started detached by send or codex-stop; never by a model
        conn = db.connect()
        lock = None
        try:
            caller = sessions._caller_row(conn)
            project = caller["project_id"] if caller else sessions.resolve_project(conn, os.getcwd())
            if "@" in a.session and a.session.rsplit("@", 1)[1] in occupancy._known_project_ids(conn):
                party = a.session  # internal party keys survive roster edits
            else:
                try:
                    party = occupancy.resolve(conn, a.session, project)
                except AnjirError:
                    party = a.session  # keep serving notices even when resolution is unavailable
            lock = watch_lock(party)
            if lock is None:
                return 0  # another watcher already serves this sender
            notices.watch(conn, party)
        finally:
            if lock is not None:
                lock.close()
            conn.close()
        return 0
    if a.cmd == "seat-run":  # PX3 R3: before the generic `try`, so the child's exit status is never remapped
        cmd = a.command[1:] if a.command[:1] == ["--"] else a.command
        if len(a.harness_ref) > 1:  # SO §3.7: single occurrence
            print("anjir: seat-run: --harness-ref given twice", file=sys.stderr)
            return 2
        if len(a.brief) > 1:  # PX8 §4: --brief is a single occurrence
            print("anjir: seat-run: --brief given twice", file=sys.stderr)
            return 2
        if len(a.resume_run) > 1:  # PX8 §5: --resume-run is a single occurrence
            print("anjir: seat-run: --resume-run given twice", file=sys.stderr)
            return 2
        if len(a.result_root) > 1:  # PI-N1 §4: --result-root is a single occurrence, like --brief
            print("anjir: seat-run: --result-root given twice", file=sys.stderr)
            return 2
        if len(a.result_file) > 1:  # PI-N1 §4: --result-file is a single occurrence, like --brief
            print("anjir: seat-run: --result-file given twice", file=sys.stderr)
            return 2
        if len(a.task) > 1:  # VERDICT-GUARD C1: --task is a single occurrence, like --brief
            print("anjir: seat-run: --task given twice", file=sys.stderr)
            return 2
        task = a.task[-1] if a.task else None
        labels, problem = competence.labels_from_args(a.stack, a.tier)  # COMPETENCE R1: before any runner contact
        if problem is not None:
            print(f"anjir: seat-run: {problem}", file=sys.stderr)
            return 2
        return seat_recorder.run_seat(cmd, a.slice, a.phase, a.seat, a.model, a.log, a.override[-1] if a.override else None, a.env, harness_ref=a.harness_ref[-1] if a.harness_ref else None, brief=a.brief[-1] if a.brief else None, resume_run=a.resume_run[-1] if a.resume_run else None,
                                      pf_inputs=preflight.PFInput.from_values(a.brief, a.head, a.estimate, a.basis),
                                      pi_json=a.pi_json,
                                      result_root=a.result_root[-1] if a.result_root else None,
                                      result_file=a.result_file[-1] if a.result_file else None,
                                      competence=labels, task=task)
    if a.cmd == "seat-run-check":  # PF R9: inactive exit 2 before any target, query or mark; no generic remapping
        conn = db.connect()
        try:
            return preflight.check_named_run(a.run_id, conn=conn,
                                             project_id=sessions.project_id(os.getcwd()),
                                             stdout=sys.stdout, stderr=sys.stderr)
        finally:
            conn.close()
    if a.cmd == "seat-run-close":  # ORPHAN-CLOSE C1: exit 0 on success, 2 on any refusal, one stderr line
        try:
            conn = db.connect()
        except (OSError, sqlite3.Error) as ex:
            print(f"anjir: seat-run-close: {ex}", file=sys.stderr)
            return 2
        try:
            code, out, err = seat_runs.close_orphan(conn, a.run_id, a.reason, time.time())
        except (OSError, sqlite3.Error) as ex:
            print(f"anjir: seat-run-close: {ex}", file=sys.stderr)
            return 2
        finally:
            conn.close()
        if out:
            print(out)
        if err:
            print(err, file=sys.stderr)
        return code
    if a.cmd == "extend" and a.by_user and not protocol.by_user_allowed():
        # Checked before any DB access: inside the Codex sandbox the DB is read-only, so no event can be written.
        print("anjir: --by-user only works from the user's own terminal", file=sys.stderr)
        return 4
    if a.cmd == "waive" and not (a.by_user and protocol.by_user_allowed()):  # checked before any DB access, like extend
        print("anjir: waive needs --by-user from the user's own terminal", file=sys.stderr)
        return 4
    try:
        if a.cmd == "doctor":
            ro = False
            try:
                conn = db.connect()
            except (OSError, sqlite3.Error):
                conn, ro = db.connect(readonly=True), True  # inside the Codex sandbox
            try:
                lines, rc = _doctor(conn, os.getcwd(), session=a.session, readonly=ro)
            finally:
                conn.close()  # SO2a Fix 9 (finding 2): doctor's own connection never outlives it
            print("\n".join(lines))
            return rc
        if a.cmd == "serve":  # foundation F2: started by the user only, never by a hook (spec AD3)
            from anjirlib.api import http as api_http
            if a.schema:
                print(json.dumps(api_http.registry.schema(), indent=2, ensure_ascii=False))
                return 0
            try:
                api_http.serve(a.host, a.port)
            except (RuntimeError, ValueError) as ex:
                raise AnjirError(str(ex), 2)
            except KeyboardInterrupt:
                pass
            return 0
        if a.cmd == "ui":  # R3 R7: prints the token-bearing link; writes nothing, so it needs no connection
            return ui_cli.run(a)
        if a.cmd == "wrap":
            return wrap_main(a)
        if a.cmd == "gate":  # B2b §6: run by git hooks; lines go to stderr so git shows them
            if a.install_hooks:
                print("\n".join(install_hooks(os.getcwd())))
                return 0
            if not (os.environ.get("CLAUDE_CODE_SESSION_ID") or os.environ.get("CODEX_THREAD_ID")
                    or os.environ.get("PI_SESSION_ID")):
                return 0  # review #1, PI-N2 R2: the user's own terminal, before any database access
            if not os.path.exists(db.db_path()):
                return 0
            conn = None
            try:  # review #1: any failure fails open; only an open block refuses, with exit code 10
                try:
                    conn = db.connect()
                except (OSError, sqlite3.Error):
                    conn = db.connect(readonly=True)  # inside the Codex sandbox
                rc, lines = protocol.gate(conn, os.getcwd(), adapters=adapters_module.ADAPTERS)
                # PX2 Task 6: the PM refresh rule runs after unchanged protocol.gate; a malformed measurement
                # or any unexpected failure of the rule keeps the prior protocol.gate result and fails open.
                try:
                    pm_rc, pm_lines = context.pm_refresh_gate(conn, os.environ)
                except Exception:
                    pm_rc, pm_lines = 0, ["context percentage unavailable; PM refresh gate not enforced"]
            except Exception as ex:
                print(f"anjir gate: could not check ({ex}); not gating", file=sys.stderr)
                return 0
            finally:
                if conn is not None:  # SO2a Fix 9 (finding 2): after every gate consumer is done
                    conn.close()
            if lines or pm_lines:
                print("\n".join(l if l.startswith("anjir gate") else f"anjir gate: {l}"
                                for l in lines + pm_lines), file=sys.stderr)
            return 10 if rc == 1 or pm_rc == 1 else 0
        if a.cmd in ("status", "log", "roster", "whoami", "standup", "context", "metrics"):
            if not os.path.exists(db.db_path()):
                try:
                    db.connect().close()  # fresh machine: create the empty schema
                except (OSError, sqlite3.Error):
                    pass
            conn = None
            try:
                conn = db.connect(readonly=True)
                if a.cmd == "status" and a.inbox:
                    if a.conv or a.all_projects:
                        raise AnjirError("--inbox cannot be combined with --conv or --all-projects", 2)
                    print(inbox_text(conn, sessions._caller_name(conn)))
                elif a.cmd == "roster":
                    print(roster_text(conn))
                elif a.cmd == "whoami":
                    print(whoami(conn))
                elif a.cmd == "context":  # PX2 Task 6: the line (success or unavailable) is stdout; exit 2
                    rc, line = context.context_line(conn, os.environ)
                    print(line)
                    return rc
                elif a.cmd == "metrics":  # PX3 R6: code 0 and 1 to stdout, code 2 (invalid slice) to stderr
                    rc, text = seat_runs.report_text(conn, a.slice)
                    print(text, file=sys.stderr if rc == 2 else sys.stdout)
                    return rc
                elif a.cmd == "standup":
                    print(standup_text(conn, since=a.since, all_projects=a.all_projects))
                else:
                    print(status_text(conn, a.conv, a.all_projects, all_sessions=a.all_sessions) if a.cmd == "status"
                          else log_text(conn, a.conv))
                return 0
            finally:
                if conn is not None:  # SO2a Fix 9 (finding 2): the read arm never keeps its connection
                    conn.close()
        if a.cmd == "handover":  # C3 §3: no outbox path, so the database must be writable (not the Codex sandbox)
            try:
                conn = db.connect()
                conn.execute("BEGIN IMMEDIATE")
                conn.execute("ROLLBACK")
            except (OSError, sqlite3.Error) as e:
                msg = str(e)
                if "readonly" in msg.lower() or "read-only" in msg.lower():
                    raise AnjirError("handover needs a writable anjir database; run it outside the Codex sandbox", 2)
                raise AnjirError(f"handover: anjir database not writable or busy: {msg}", 2)
            try:
                if a.action == "accept":
                    print(handover.handover_accept(conn, a.seat, adapters=adapters_module.ADAPTERS, actor=a.actor))
                    return 0
                if a.action == "cancel":
                    print(handover.handover_cancel(conn, a.seat, by_user=a.by_user))
                    return 0
                print(handover.handover_offer(conn, a.seat, a.file, model=a.model, permission_mode=a.permission_mode,
                                              to=a.to, backup=a.backup))
                try:  # C3 §6: the sender's watcher starts the same way send starts it
                    notices.start_watcher(a.seat)
                except Exception as ex:
                    with db.tx(conn):
                        db.event(conn, "watcher_start_failed", error=str(ex))
                return 0
            finally:
                conn.close()  # SO2a Fix 9 (finding 2): closed after the offer/accept/cancel work
        if a.cmd == "refresh":  # PR1 §4.1: pm-only; the database must be writable (not the Codex sandbox)
            try:
                conn = db.connect()
                conn.execute("BEGIN IMMEDIATE")
                conn.execute("ROLLBACK")
            except (OSError, sqlite3.Error) as e:
                msg = str(e)
                if "readonly" in msg.lower() or "read-only" in msg.lower():
                    raise AnjirError("refresh needs a writable anjir database; run it outside the Codex sandbox", 2)
                raise AnjirError(f"refresh: anjir database not writable or busy: {msg}", 2)
            try:
                rc, lines = refresh.refresh_main(conn, os.environ, title=a.title, file=a.file, model=a.model,
                                                 permission_mode=a.permission_mode, wait=a.wait,
                                                 entry=_entry(), stdin=sys.stdin)
                print("\n".join(lines))
                return rc
            finally:
                conn.close()  # SO2a Fix 9 (finding 2): refresh_main has returned; the relay opens its own
        if a.cmd == "refresh-relay":  # PR1 §4.3: started only by `refresh` in a tmux window, never by a model
            # SO2a Fix 9 (finding 2): the relay is a long-running consumer, so its connection is
            # closed after relay_main returns, never before.
            conn = db.connect()
            try:
                return refresh.relay_main(conn, a.offer, a.pane, a.tmux_socket,
                                          launch_command=a.launch_command)
            finally:
                conn.close()
        if a.cmd == "pi-refresh":  # PI-N1 §5 (Task 9): the Pi refresh decision point; the database must be writable
            try:
                conn = db.connect()
                conn.execute("BEGIN IMMEDIATE")
                conn.execute("ROLLBACK")
            except (OSError, sqlite3.Error) as e:
                msg = str(e)
                if "readonly" in msg.lower() or "read-only" in msg.lower():
                    raise AnjirError("pi-refresh needs a writable anjir database; run it outside the Codex sandbox", 2)
                raise AnjirError(f"pi-refresh: anjir database not writable or busy: {msg}", 2)
            try:
                rc, lines = refresh.pi_refresh_main(conn, os.environ, title=a.title, body=a.body, file=a.file,
                                                    entry=_entry())
                print("\n".join(lines))
                return rc
            finally:
                conn.close()  # SO2a Fix 9 (finding 2): pi_refresh_main has returned; the relay opens its own
        if a.cmd == "pi-refresh-relay":  # PI-N1 §5: started only by `pi-refresh` in a detached tmux window
            conn = db.connect()
            try:
                return refresh.pi_relay_main(conn, a.offer, a.pane, a.tmux_socket, tmux_bin=a.tmux_bin,
                                             launch_command=a.launch_command)
            finally:
                conn.close()  # SO2a Fix 9 (finding 2): the long-running relay closes after it returns
        conn = db.connect()
        try:
            if a.cmd == "register":
                if getattr(a, "harness", None) == "pi":  # PI1 §3.4/R8: the flag is decided before any env/stdin read
                    pid = os.environ.get("PI_SESSION_ID")
                    if not pid:
                        raise AnjirError("register --harness pi needs PI_SESSION_ID", 2)
                    name = sessions.register_pi(conn, pid, os.getcwd(), a.name, a.actor,
                                                adapters=adapters_module.ADAPTERS)
                else:
                    sid = os.environ.get("CLAUDE_CODE_SESSION_ID")
                    if not sid and not sys.stdin.isatty():  # SessionStart hook: session_id arrives in the stdin payload
                        try:
                            sid = (json.loads(sys.stdin.read() or "{}") or {}).get("session_id")
                        except (ValueError, AttributeError):
                            sid = None
                    if not sid:
                        pid = os.environ.get("PI_SESSION_ID")  # PI1 §3.4: Claude first, then Pi; no Codex arm
                        if pid:
                            name = sessions.register_pi(conn, pid, os.getcwd(), a.name, a.actor,
                                                        adapters=adapters_module.ADAPTERS)
                        else:
                            raise AnjirError("register only works inside a Claude Code or Pi session "
                                             "(no CLAUDE_CODE_SESSION_ID)", 2)
                    else:
                        name = sessions.register_claude(conn, sid, os.environ.get("CLAUDE_CODE_MESSAGING_SOCKET"),
                                                        os.getcwd(), a.name, a.actor,
                                                        adapters=adapters_module.ADAPTERS)
                print(name)
                view = sessions.find_session(conn, name) if a.name else None
                if a.name:  # SO §3.6: a seat command also prints `seat <address> actor=<id or ->`,
                    line = occupancy.seat_line(conn, view)  # then the profile line
                    if line:
                        print(line)
                if view is not None:
                    # Only explicit NAME delivers a profile/handoff; use this runtime's canonical party.
                    occupancy._send_profile(conn, view["name"])
                    handoffs._deliver_seat_handoff(conn, view["name"], adapters=adapters_module.ADAPTERS)
                handover._handover_checks_safely(conn, adapters=adapters_module.ADAPTERS)  # C3 §6: every new session (SessionStart)
                db._checkpoint(conn)
            elif a.cmd == "name":
                rollout = adapters_module.Codex.rollout(a.codex_thread)
                if not rollout:
                    raise AnjirError(f"no rollout for codex thread {a.codex_thread}", 2)
                s_ = {"native_id": a.codex_thread, "socket": None}
                # ponytail: assumes turn_context carries cwd (unverified); None only disables project scoping for this name
                cwd = adapters_module._scan_back(rollout, lambda o: o.get("type") == "turn_context" and o["payload"].get("cwd"))
                model = adapters_module.Codex.current_model(s_)
                take, release = None, False
                if occupancy.is_installation_seat(conn, a.name):  # SO §3.6: a seat NAME keeps the codex handle
                    stored = sessions.handle_for(conn, "codex", a.codex_thread)
                    take = (a.name, a.actor, "name")
                else:
                    if a.actor is not None:
                        raise AnjirError("--actor needs a seat", 2)
                    sessions.validate_new_handle(conn, a.name)
                    stored = a.name
                    release = True  # SO §3.6: a non-seat NAME becomes a handle and releases the occupancy
                sessions.upsert_session(conn, stored, "codex", a.codex_thread, None, cwd, model, "turn_context",
                               adapters=adapters_module.ADAPTERS, take=take, release=release)
                print(stored)
                line = occupancy.seat_line(conn, sessions.session_by_native(conn, "codex", a.codex_thread))
                if take and line:  # SO §3.6: the seat line precedes the profile result line
                    print(line)
                if take:
                    party = sessions.session_by_native(conn, "codex", a.codex_thread)["name"]
                    occupancy._send_profile(conn, party)
                    handoffs._deliver_seat_handoff(conn, party, adapters=adapters_module.ADAPTERS)
            elif a.cmd == "send":
                err = _max_hops_error(a)
                if err:
                    raise AnjirError(err, 2)
                me = sessions.caller_session(conn)
                rt = []
                if a.resend_of:
                    if a.new:
                        raise AnjirError("--resend-of cannot be combined with --new", 2)
                    if a.conv:
                        raise AnjirError("--conv is taken from --resend-of; drop it", 2)
                    a.conv, a.to, a.text, rt = send.resolve_resend(conn, me["name"], a.resend_of, a.to, a.text)
                elif not (a.conv and a.to and a.text is not None):
                    raise AnjirError("send needs --conv, --to and TEXT (or --resend-of)", 2)
                if a.cross_project and not a.new:  # C5: the flag only shapes a new conversation
                    raise AnjirError(f"--cross-project only applies with --new; conversation {a.conv} keeps its scope: "
                                     "open a new one with --new --cross-project --conv NEW_ID", 2)
                if a.new:  # C5: check every recipient first, so a refused first send creates no conversation
                    for rcpt in a.to:
                        protocol._check_scope({"id": a.conv, "cross_project": int(a.cross_project), "project_id": me["project_id"]},
                                     me, sessions.get_session(conn, occupancy.resolve(conn, rcpt, me["project_id"])))
                    protocol.open_conversation(conn, a.conv, me["project_id"], cross_project=a.cross_project,
                                      max_hops=a.max_hops)
                try:
                    mid, res = send.send(conn, a.conv, me["name"],
                                    [occupancy.resolve(conn, r, me["project_id"]) for r in a.to], a.text,
                                    _ids(a.reply_to) or rt,
                                    resend_of=a.resend_of, fyi=a.fyi, deadline=a.deadline, verdict=a.verdict)
                except AnjirError:
                    if a.new:  # C5: a --new conversation refused by send() itself (e.g. --fyi --verdict) is left empty
                        with db.tx(conn):
                            cur = conn.execute("DELETE FROM conversations WHERE id=? AND hops_used=0 AND NOT EXISTS "
                                               "(SELECT 1 FROM messages WHERE conv_id=?)", (a.conv, a.conv))
                            if cur.rowcount:
                                db.event(conn, "conv_rolled_back", a.conv)
                    raise
                print(json.dumps({"msg_id": mid, "results": res}))
                handover._handover_checks_safely(conn, adapters=adapters_module.ADAPTERS)  # C3 §6: any send checks every open offer
                if not a.fyi and "sent" in res.values():  # B2a §6: one watcher per Claude sender
                    try:
                        notices.start_watcher(me["name"])
                    except Exception as ex:
                        with db.tx(conn):
                            db.event(conn, "watcher_start_failed", a.conv, mid, error=str(ex))
                return 3 if "capped" in res.values() else (1 if "failed" in res.values() else 0)
            elif a.cmd == "waive":
                print(", ".join(notices.waive(conn, a.msg, a.reason, by_user=a.by_user)) or "waived")
            elif a.cmd == "adopt":
                protocol.adopt(conn, a.block, sessions._caller_name(conn), adapters=adapters_module.ADAPTERS)
                print(f"adopted {a.block}")
            elif a.cmd == "extend":
                print(protocol.extend(conn, a.conv, a.reason, by_user=a.by_user))
            return 0
        finally:
            conn.close()  # SO2a Fix 9 (finding 2): the generic path closes on every return
    except AnjirError as ex:
        print(f"anjir: {ex}", file=sys.stderr)
        return ex.code
    except (OSError, sqlite3.Error) as ex:
        print(f"anjir: {ex}", file=sys.stderr)
        return 1
