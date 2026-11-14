#!/usr/bin/env python3
"""anjir: cross-session messaging between Claude Code and Codex sessions (ANJIR wrapper v1).
Spec: docs/specs/2026-09-22-anjir-wrapper-v1-design.md
"""
import sys


def _hook_exit_code():  # hooks never fail a session (foundation spec AD9)
    return 0 if sys.argv[1:2] in (["session-start"], ["codex-stop"], ["gate"]) else 2


if sys.version_info < (3, 12):  # foundation spec AD9: the tested floor
    sys.stderr.write(f"anjir needs Python 3.12+ (this is {sys.version.split()[0]})\n")
    sys.exit(_hook_exit_code())
import tomllib
import argparse, contextlib, fcntl, glob, json, os, re, select, shlex, shutil, signal, socket, sqlite3, subprocess, time, uuid
from datetime import datetime

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
try:
    from anjirlib.core.errors import AnjirError  # noqa: F401  foundation F2: facade re-exports (spec §5)
    from anjirlib.core.db import (SCHEMA, MIGRATIONS, db_path, connect, tx, event, _col, _try_event,  # noqa: F401
                                  _checkpoint, restore)
    from anjirlib.core import adapters
    from anjirlib.core.adapters import (STALE_AFTER, _home, _newest, _scan_back, _read_from,  # noqa: F401
                                        claude_delivery_state, codex_delivery_state, DELIVERY_PARSERS, Claude,
                                        _decode_output_text, Codex, _log_size, _socket_accepts, _alive_cached,
                                        ADAPTERS, pi_delivery_state, Pi, PiUnknownLiveness)
    from anjirlib.core.protocol import (HOP_UNIT, HOP_CEILING, HARNESS_ENV_MARKERS, STALE_RESERVED, COUNTED,  # noqa: F401
                                        by_user_allowed, open_conversation, get_conv, _put_message,
                                        mark_stale_reserved, _participants, reserve, finish, extend, _check_scope,
                                        claim_replies, _block_cleared, open_blocks, adopt, gate)
    from anjirlib.core.sessions import (project_id, get_session, session_by_native, upsert_session,  # noqa: F401
                                        _bind_session, _session_dead, register_claude, register_pi, caller_session,
                                        _caller_row, _caller_name)
    import anjirlib.core.notices as notices  # noqa: F401  F8: notices/watcher moved out of the facade
    import anjirlib.core.send as core_send  # noqa: F401  F7: send rules moved; re-exported below by identity
    from anjirlib.core.send import delivery_state, send, resolve_resend  # noqa: F401
    import anjirlib.core.handoffs as handoffs  # noqa: F401  F10: handoff rules moved; re-exported below
    from anjirlib.core.handoffs import (  # noqa: F401
        HANDOFF_TITLE_MAX, HANDOFF_BODY_MAX, HANDOFF_BODY_WARN, LIST_DAYS, LIST_MAX, DELIM_OPEN, DELIM_CLOSE, AUTO_KEY,
        CODEX_INJECTED_PREFIXES, START_TOKENS, START_CHARS, TMUX_BIN, SESSION_START_BUDGET, HANDOVER_CHECK_BUDGET,
        _delim, _check_handoff, _handoff_key, write_handoff, _key_label, _saved_text, open_handoffs, _age, _list_lines,
        _handoff_source, _inject_handoff, _claim, claim_text, _seat_of, _auto_name, tokens, _rows, _cc_chain,
        cc_messages, codex_messages, _inside, _tail, _fit, _tmux_pane, pane_key, lineage_swap, pred_tail, _Timeout,
        _raise_timeout, _deadline, start_text, session_start, session_start_main, _seat_handoff, _deliver_seat_handoff,
        _claim_seat_handoff_text)
    import anjirlib.core.occupancy as occupancy  # noqa: F401  SO §3.10: `_send_profile` owner (identity alias)
    from anjirlib.core.occupancy import _send_profile  # noqa: F401  SO §3.10: moved profile delivery
    import anjirlib.cli.main as cli_main  # noqa: F401  F13: CLI moved; moved names re-exported below by identity
    from anjirlib.cli.main import (  # noqa: F401
        _max_hops_error, _ids, watch_lock, version, venv_marker, note_venv_was_broken, HOOK_NAMES, HOOK_MARK,
        install_hooks, _caller_ident, _connect_any, wrap_main, roster_text, whoami, inbox_text,
        _needs_attention_lines, _open_verdicts_lines, _unanswered_lines, _handover_status, status_text, _team_lines,
        _team_line, _conversation_lines, standup_text, log_text, main)
except ImportError as e:
    sys.stderr.write(f"anjir: cannot import anjirlib ({e})\n")
    sys.exit(_hook_exit_code())

import anjirlib.core.handover as handover  # noqa: E402,F401  F11: handover rules moved; re-exported below
import anjirlib.core.context as context  # noqa: E402,F401  PX2 Task 6: caller context and PM refresh gate
from anjirlib.core import paths  # noqa: E402,F401  SO2a §3.1: installation-path resolution
import anjirlib.core.seat_recorder as seat_recorder  # noqa: E402,F401  PX3 Task 4: `seat-run` recorder
import anjirlib.core.seat_runs as seat_runs  # noqa: E402,F401  PX3 Task 6: `metrics` report
import anjirlib.core.refresh as refresh  # noqa: E402,F401  PR1: anjir refresh
import anjirlib.core.occupancy as occupancy  # noqa: E402,F401  SO §3.12: doctor findings
import anjirlib.core.config as config  # noqa: E402,F401  SO2a §3.6: configuration doctor findings
import anjirlib.core.sessions as sessions  # noqa: E402,F401  SO §3.5: party lookup

# F11: the moved handover names are re-exported by direct identity aliases (no facade wrappers/definitions).
from anjirlib.core.handover import (  # noqa: E402,F401
    HANDOVER_NOTICE_AFTER, HANDOVER_CLAIM_STALE, HANDOVER_TAIL, HANDOVER_OPEN_ONLY, HANDOVER_ACCEPTED_WAIT,
    HANDOVER_ACCEPTED_POLL, _open_offer, handover_offer, handover_cancel, _handover_recipient, _seat_rebound,
    _offer_is_open, _cancel_offer, _cancel_notice, _handover_notice, _offer_file_text, handover_checks,
    _handover_checks_safely, _accept_refusal, _wait_for_claims, handover_accept)


# ---------- roster (C1 §3, F3: moved to anjirlib.core.roster; facade re-exports) ----------
from anjirlib.core.roster import (ROSTER_REQUIRED, ROSTER_OPTIONAL, SEAT_NAME_RE, RosterError,  # noqa: E402,F401
                                  roster_path, _read_roster_file, team_name, load_roster, _roster_or_warn)


# ---------- conversations and hops (spec §6, §7; F4: adapters moved to anjirlib.core.adapters;
# F5: ledger rules moved to anjirlib.core.protocol; F6: session rules moved to anjirlib.core.sessions;
# facade re-exports all three) ----------


# ---------- envelope and replies (spec §6, F3: pure helpers moved to anjirlib.core.envelope) ----------
from anjirlib.core.envelope import (REPLY_RE, new_msg_id, build_envelope, parse_reply_header,  # noqa: E402,F401
                                    VERDICT_RE, NOT_BLOCKING, BLOCKING_ANYWHERE, parse_verdict, envelope_header)


# ---------- notices (B2a §6; F8: notice and watcher rules moved to anjirlib.core.notices;
# facade re-exports by identity, no wrapper or fallback) ----------
from anjirlib.core.notices import (NOTICE_SENDER, NOTICE_RATE, BUSY_NOTICE_AFTER, open_messages,  # noqa: E402,F401
                                   conditions, record_notices, _pending_rows, pending_notices, _deliver_from_anjir,
                                   waive, flush_notices, _safe, _wait_for_logs, watch, notify_codex_seen,
                                   start_watcher)


# ---------- sessions and send (spec §4, §7, §8; F6: session rules moved to anjirlib.core.sessions;
# F7: delivery_state/send/resolve_resend moved to anjirlib.core.send) ----------


# ---------- notices (B2a §6; F8: moved to anjirlib.core.notices; facade re-exports) ----------


def venv_dir():
    """FU (spec AD9): the uv-managed venv the wrapper runs anjir with (SO2a §3.1: resolved via paths)."""
    return paths.integration("venv")


def _old_form_gate_hook_warn(cwd):
    """FU review 1b: an old (pre-wrapper) hook still runs python on a non-.py A (the wrapper) -- it needs
    `anjir gate --install-hooks` to move to the direct wrapper form."""
    try:
        r = subprocess.run(["git", "-C", cwd, "rev-parse", "--path-format=absolute", "--git-common-dir"],
                           capture_output=True, text=True, timeout=10)
    except (OSError, subprocess.TimeoutExpired):
        return None
    if r.returncode != 0:
        return None
    path = os.path.join(r.stdout.strip(), "hooks", "pre-commit")
    try:
        with open(path, encoding="utf-8", errors="replace") as f:
            text = f.read()
    except OSError:
        return None
    if cli_main.HOOK_MARK not in text or '"$PY" "$A" gate' not in text:
        return None
    a_line = next((l for l in text.splitlines() if l.startswith("A=")), None)
    if a_line is None:
        return None
    try:
        token = shlex.split(a_line.split(";", 1)[0])[0]
        a_val = token.split("=", 1)[1]
    except (ValueError, IndexError):
        return None
    if not os.path.realpath(a_val).endswith(".py"):
        return "old hook form calls python on the wrapper; run `anjir gate --install-hooks` here"
    return None


# ---------- outbox and codex-stop (spec §4, §7; F9: moved to anjirlib.core.outbox; facade re-exports) ----------
import anjirlib.core.outbox as outbox  # noqa: E402,F401
from anjirlib.core.outbox import (OUTBOX_TTL, REPORT_VERSION, UUID_RE, outbox_write, _result,  # noqa: E402,F401
                                  write_delivery_report, _drain_outbox, _has_own_outbox, _group_replies,
                                  codex_stop, _thread_may_use)

# ---------- views and render (F12: read models moved to anjirlib.core.views, text renderers to
# anjirlib.cli.render; the facade re-exports the moved names by identity) ----------
import anjirlib.core.views as views  # noqa: E402,F401
import anjirlib.cli.render as render  # noqa: E402,F401
from anjirlib.core.views import (UNDELIVERED_EVENTS, _is_default_name, _resent, reply_state, _scope,  # noqa: E402,F401
                                 SINCE_RE, SINCE_ERR, _parse_since, _seat_state)
from anjirlib.cli.render import _fmt_full, _fmt_time  # noqa: E402,F401


def _hook_commands(path, event_name):
    try:
        with open(path, encoding="utf-8") as f:
            groups = (json.load(f).get("hooks") or {}).get(event_name) or []
    except (OSError, ValueError, AttributeError):
        return []
    return [h.get("command", "") for g in groups for h in (g.get("hooks") or [])]


def _probe_host(path, timeout=5):
    """Spec §8: launch the Codex code-mode host with stdin at EOF; kill its whole process group on timeout."""
    if not path or not os.path.exists(path):
        return "missing"
    try:
        p = subprocess.Popen([path], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                             start_new_session=True)
    except OSError:  # review M6: EACCES/ENOEXEC must not hide the other doctor lines
        return "timeout"
    try:
        rc = p.wait(timeout=timeout)
        return "ok" if rc >= 0 else "timeout"  # plan review I4: killed by a signal (e.g. a signing rejection)
    except subprocess.TimeoutExpired:
        try:
            os.killpg(p.pid, signal.SIGKILL)
        except OSError:
            pass
        p.wait()
        return "timeout"


def doctor(conn, cwd, adapters=None, session=None, which=shutil.which, readonly=False):
    """Spec §8: local checks only; no message is delivered and no model turn is spent."""
    adapters = adapters or ADAPTERS
    lines = []
    add = lambda level, check, reason="": lines.append(f"{level:<5} {check}" + (f": {reason}" if reason else ""))
    # SO2a §3.6: the bootstrap is validated before any external-root probe or connection fallback. With an
    # explicit served connection its problem becomes a finding beside the other warnings (config owns it);
    # without one, path validation in the caller refuses before any fallback, so nothing here guesses a DB.
    bootstrap_problem = None
    try:
        paths.read_bootstrap(env=os.environ)
    except AnjirError as error:
        bootstrap_problem = str(error)

    def integration(kind):
        """A resolved integration location, or "" when a recorded bootstrap problem would raise again.

        Doctor validates the bootstrap once, before its external-root probes. When that validation already
        failed, an unresolvable location is a recorded finding, not a second exception, so the other
        doctor checks still print.
        """
        try:
            return paths.integration(kind)
        except AnjirError:
            if bootstrap_problem is None:
                raise
            return ""

    try:  # the served path is resolved once, safely, so a bootstrap problem is never a second exception
        state_path = db_path()
    except AnjirError:
        if bootstrap_problem is None:
            raise
        state_path = None

    try:
        conn.execute("SELECT 1 FROM sessions LIMIT 1")
        if readonly:
            add("warn", "database", "read-only (inside a sandbox?); sends and extends need a writable database")
        else:
            conn.execute("BEGIN IMMEDIATE")
            conn.execute("ROLLBACK")
            add("ok", "database", state_path or "served state path unavailable (bootstrap problem)")
    except sqlite3.Error as e:
        add("fail", "database", str(e))
    codex_hooks = os.path.join(integration("codex_home"), "hooks.json")
    add(*(("ok", "codex Stop hook") if any("anjir codex-stop" in c for c in _hook_commands(codex_hooks, "Stop"))
          else ("fail", "codex Stop hook", f"`anjir codex-stop` not found under Stop in {codex_hooks}")))
    claude_settings = os.path.join(integration("claude_home"), "settings.json")
    add(*(("ok", "claude SessionStart hook")
          if any("anjir session-start claude" in c or "anjir register" in c
                 for c in _hook_commands(claude_settings, "SessionStart"))
          else ("fail", "claude SessionStart hook",
                f"`anjir session-start claude` not found under SessionStart in {claude_settings}")))
    add(*(("ok", "codex SessionStart hook")
          if any("anjir session-start codex" in c for c in _hook_commands(codex_hooks, "SessionStart"))
          else ("warn", "codex SessionStart hook",
                f"`anjir session-start codex` not found under SessionStart in {codex_hooks}")))
    gate_hook_warn = _old_form_gate_hook_warn(cwd)  # FU review 1b
    if gate_hook_warn:
        add("warn", "gate hooks", gate_hook_warn)
    venv = integration("venv")
    vpy = os.path.join(venv, "bin", "python")
    if not os.access(vpy, os.X_OK):
        add("fail", "venv", f"{vpy} missing or not executable; run `uv sync` (see scripts/install.sh)")
    elif os.path.realpath(sys.prefix) != os.path.realpath(venv):
        add("warn", "venv", f"this run uses {sys.executable}, not the venv (fine for hands-on tests)")
    else:
        add("ok", "venv", f"{venv} (Python {sys.version.split()[0]})")
    from anjirlib.api import http as api_http
    try:
        state, info = api_http.server_state()
    except AnjirError as error:  # §3.6: a bootstrap problem is a finding, never a crash mid-doctor
        if bootstrap_problem is None:
            raise
        state, info = "unknown", str(error)
    add(*(("ok", "api server", f"running (pid {info})") if state == "running"
          else ("warn", "api server", f"state unknown: {info}") if state == "unknown"
          else ("warn", "api server", "not running; start it with `anjir serve` (nothing depends on it)")))
    codex_bin = which("codex")
    host = os.path.join(os.path.dirname(os.path.realpath(codex_bin)), "codex-code-mode-host") if codex_bin else None
    probe = _probe_host(host)
    if probe == "ok":
        add("ok", "codex code-mode host", host)
    elif probe == "missing":
        add("warn", "codex code-mode host", "host binary not found next to codex")
    else:
        add("fail", "codex code-mode host", "did not start within 5 s. macOS may still be assessing a freshly "
            "upgraded binary; run `anjir doctor` again in a minute. A first fail right after an upgrade often "
            "turns into ok on the next run")
    proj, seen, auto_dead = project_id(cwd), 0, 0
    if session:
        party = occupancy.resolve(conn, session, proj)
        selected = sessions.find_session(conn, party)
        session = selected["handle"] if selected is not None else party
    for s in conn.execute("SELECT * FROM sessions ORDER BY name"):
        if (session and s["name"] != session) or (not session and s["project_id"] != proj):
            continue
        seen += 1
        try:
            alive = adapters[s["harness"]].is_alive(s)
        except Exception as e:
            add("warn", f"session {s['name']}", f"liveness unknown: {e}")
            continue
        if not alive:
            if not session and views._is_default_name(s):
                auto_dead += 1  # summarised below: dead headless runs are noise, not problems
            else:
                add("warn", f"session {s['name']}", "dead")
            continue
        if s["harness"] == "claude":
            try:  # connect and close; nothing is written to the socket
                with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sk:
                    sk.settimeout(2)
                    sk.connect(s["socket"])
            except PermissionError:  # hands-on: a sandbox denies AF_UNIX connect; the session may be fine
                add("warn", f"session {s['name']}", "socket not checkable from inside a sandbox")
                continue
            except ConnectionRefusedError:
                add("warn", f"session {s['name']}", "dead (stale socket file)")
                continue
            except OSError as e:
                add("fail", f"session {s['name']}", f"socket refuses connections: {e}")
                continue
        add("ok", f"session {s['name']}", "alive")
    if auto_dead:
        add("ok", "dead auto-named sessions", f"{auto_dead} hidden (anjir status --all-sessions lists them)")
    if session and not seen:
        add("warn", f"session {session}", "no such session")
    old = [p for p in glob.glob(os.path.join(cwd, ".anjir", "outbox", "*.json"))
           if time.time() - os.path.getmtime(p) >= outbox.OUTBOX_TTL]
    if old:
        add("warn", "outbox", f"{len(old)} file(s) older than {outbox.OUTBOX_TTL} s in {cwd}/.anjir/outbox")
    try:
        r = subprocess.run(["git", "-C", cwd, "check-ignore", "-q", ".anjir/x"], capture_output=True, timeout=5)
        if r.returncode == 1:
            add("warn", "gitignore", f".anjir/ is not ignored by git in {cwd}")
    except (OSError, subprocess.TimeoutExpired):
        pass
    for finding in occupancy.doctor_findings(conn):  # SO §3.12: warning-only, never changes the exit code
        where = f" [{finding['project_id'] or '-'} {finding['seat_address'] or '-'}]"
        add("warn", f"so:{finding['kind']}{where}", finding["detail"] or "")
    for finding in config.doctor_findings(conn):  # SO2a §3.6: configuration findings beside occupancy's
        where = f" [{finding['project_id'] or '-'} {finding['seat_address'] or '-'}]"
        add("warn", f"config:{finding['kind']}{where}", finding["detail"] or "")
    return lines, 1 if any(l.startswith("fail") for l in lines) else 0


# F8 one-way seams: after the facade's delivery_state and _handover_checks_safely names exist and before
# any entry can call main, store the current callables and the facade entry-script path in core.notices.
notices._bind_delivery_state(delivery_state)
notices._bind_handover_checks(handover._handover_checks_safely)
notices._bind_entry_script(os.path.realpath(__file__))
cli_main._bind_entry_file(os.path.abspath(__file__))
handover._bind_send_profile(occupancy._send_profile)
cli_main._bind_doctor(doctor)


if __name__ == "__main__":
    sys.exit(main())
