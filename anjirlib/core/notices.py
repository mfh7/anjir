"""Notice tracking/delivery and the watcher loop (foundation F8): pending notice rows, notice flushes,
waivers, and the detached watcher.

Extracted verbatim from anjir.py; anjir.py remains the compatibility facade that re-exports every name
here. This module imports its core collaborators by module alias, read at call time (``db.tx``,
``db.event``, ``db.db_path``, ``adapters_module.ADAPTERS``, ``envelope.new_msg_id``,
``protocol.by_user_allowed``, ``protocol._put_message``, ``protocol.finish``, ``sessions.get_session``),
so patching them on those modules is observed. It never imports the facade, ``anjirlib.core.send``, any
API module, or F9--F13 modules.

Three one-way seams bind the collaborators that live in slices this module must not import: the facade
stores ``anjir.delivery_state`` (F7 ``send``) through ``_bind_delivery_state``, the facade handover
callable (F11 ``handover``) through ``_bind_handover_checks``, and the facade entry-script path through
``_bind_entry_script``. A use before its required binding raises a deterministic ``RuntimeError``; there
is no facade fallback.
"""
import os, re, select, subprocess, sys, time

from anjirlib.core.errors import AnjirError
import anjirlib.core.adapters as adapters_module
import anjirlib.core.db as db
import anjirlib.core.envelope as envelope
import anjirlib.core.protocol as protocol
import anjirlib.core.sessions as sessions

# ---------- notices (B2a §6) ----------
NOTICE_RATE = 300  # seconds; at most one notice per sender session per 5 minutes
BUSY_NOTICE_AFTER = 1800  # seconds; "busy for 30 min" is information, never a cap
NOTICE_SENDER = "anjir"  # B2a §6: the sender of every notice row

# F8 one-way seams: the facade binds each of these before any entry can call conditions/watch/
# notify_codex_seen/start_watcher. A missing binding is an initialisation defect, never a facade fallback.
_delivery_state_callback = None
_handover_checks_callback = None
_entry_script = None


def _bind_delivery_state(fn):
    global _delivery_state_callback
    _delivery_state_callback = fn


def _bind_handover_checks(fn):
    global _handover_checks_callback
    _handover_checks_callback = fn


def _bind_entry_script(path):
    global _entry_script
    _entry_script = path


def _delivery_state(conn, m, adapters):
    if _delivery_state_callback is None:
        raise RuntimeError("notices: delivery_state binding is required")
    return _delivery_state_callback(conn, m, adapters)


def _handover_checks(conn, adapters, now):
    if _handover_checks_callback is None:
        raise RuntimeError("notices: handover_checks binding is required")
    return _handover_checks_callback(conn, adapters, now)


def open_messages(conn, sender):
    """B2a §6: this sender's requests still tracked: unanswered, expecting a reply, sent after B2a (with an offset).
    A reply is tracked only with a deadline (Opus review #1: the last reply of every conversation is not a request).
    A message closes once its final notice went out: expired, dead, or seen-no-reply without a deadline (review #2)."""
    return conn.execute(
        "SELECT m.* FROM messages m WHERE m.sender=? AND m.status='sent' AND m.answered_by IS NULL"
        " AND m.expects_reply=1 AND m.kind='message' AND m.recipient_log_offset IS NOT NULL"
        " AND (m.reply_to IS NULL OR m.deadline_at IS NOT NULL)"
        " AND NOT EXISTS (SELECT 1 FROM notices n WHERE n.msg_id=m.msg_id AND n.recipient=m.recipient"
        " AND n.sent_at IS NOT NULL AND (n.condition IN ('expired', 'dead')"
        " OR (n.condition='seen, no reply' AND m.deadline_at IS NULL))) ORDER BY m.created_at", (sender,)).fetchall()


def conditions(conn, m, now, adapters, with_seen, alive_cache=None):
    """B2a §6: what a notice may say about row M. with_seen=False for Codex recipients: only codex-stop evaluates
    their seen, after its drain (Fable B-1)."""
    out = []
    if m["deadline_at"] and now >= m["deadline_at"]:
        out.append("expired")
    alive_cache = {} if alive_cache is None else alive_cache  # review #4: one liveness check per recipient per loop
    if m["recipient"] not in alive_cache:
        s = sessions.find_session(conn, m["recipient"], protocol.get_conv(conn, m["conv_id"])["project_id"])
        adapter = adapters.get(s["harness"]) if s else None
        try:
            alive_cache[m["recipient"]] = adapter.is_alive(s) if adapter else None
        except Exception:  # liveness "?" never yields dead (spec §6)
            alive_cache[m["recipient"]] = None
    alive = alive_cache[m["recipient"]]
    if alive is False:
        return out + ["dead"]
    ds = _delivery_state(conn, m, adapters)
    if ds == "seen" and with_seen:
        out.append("seen, no reply")
    elif ds == "busy" and now - m["updated_at"] >= BUSY_NOTICE_AFTER:
        out.append("busy for 30 min")
    return out


def record_notices(conn, items):
    """Pending rows (sent_at NULL). The primary key (msg_id, recipient, condition) is the dedup rule."""
    if not items:  # review #4: no write lock for an empty loop
        return
    with db.tx(conn):
        for m, cond in items:
            conn.execute("INSERT OR IGNORE INTO notices(msg_id, recipient, condition) VALUES(?,?,?)",
                         (m["msg_id"], m["recipient"], cond))


def _pending_rows(conn, target):
    return conn.execute(
        "SELECT n.*, m.conv_id FROM notices n JOIN messages m ON m.msg_id=n.msg_id AND m.recipient=n.recipient"
        " WHERE m.sender=? AND n.sent_at IS NULL AND m.status='sent' AND m.answered_by IS NULL"  # review #3
        " ORDER BY m.created_at, n.recipient, n.condition", (target,)).fetchall()


def pending_notices(conn, target):
    return len(_pending_rows(conn, target))


def _deliver_from_anjir(conn, nid, conv, target, text, adapters):
    """Deliver an anjir-originated row that is already reserved (a notice or a waive note); no hop, no retry loop."""
    s = sessions.get_session(conn, target, protocol.get_conv(conn, conv)["project_id"])
    ok, err = False, None
    try:
        alive = adapters[s["harness"]].is_alive(s)
    except Exception as e:
        alive, err = False, f"is_alive: {e}"
    if not alive:
        err = err or "not_alive"
    else:
        try:
            adapters[s["harness"]].deliver(s, text)
            ok = True
        except (AnjirError, OSError) as e:
            err = str(e)
    protocol.finish(conn, conv, nid, target, ok, err)
    return ok, err


def waive(conn, msg_id, reason, adapters=None, by_user=False, isatty=None, env=None):
    """B2b §5: only the user, from their own terminal, may proceed without an OK."""
    adapters = adapters or adapters_module.ADAPTERS
    if not reason.strip():
        raise AnjirError("--reason is required", 2)
    if not (by_user and protocol.by_user_allowed(isatty, env)):
        with db.tx(conn):
            db.event(conn, "waive_refused_not_tty", None, msg_id)
        raise AnjirError("waive needs --by-user from the user's own terminal", 4)
    rows = conn.execute("SELECT * FROM messages WHERE msg_id=? AND (verdict='blocking' OR asks_verdict=1)",
                        (msg_id,)).fetchall()
    if not rows:
        raise AnjirError(f"{msg_id} is neither a blocking verdict nor a verdict request", 2)
    conv = rows[0]["conv_id"]
    tty = os.ttyname(0) if sys.stdin.isatty() else None
    with db.tx(conn):
        conn.execute("UPDATE messages SET verdict_waived=1 WHERE msg_id=?", (msg_id,))
        db.event(conn, "verdict_waived", conv, msg_id, reason=reason, tty=tty)
    reviewers = sorted({r["sender"] for r in rows if r["verdict"] == "blocking"}
                       | {r["recipient"] for r in rows if r["asks_verdict"]})
    for rv in reviewers:
        if sessions.find_session(conn, rv, protocol.get_conv(conn, conv)["project_id"]) is None:
            continue
        nid, body = envelope.new_msg_id(), f"the user waived your verdict on {msg_id}: {reason}"
        with db.tx(conn):
            protocol._put_message(conn, nid, rv, conv, NOTICE_SENDER, body, None, None, None, "reserved", 1,
                                  expects_reply=0, kind="notice")
        _deliver_from_anjir(conn, nid, conv, rv,
                            adapters_module._side_head_text("notice", msg_id=nid, target=rv)
                            + "\nanjir: information only; do not reply.\n\n" + body, adapters)
    return reviewers


def flush_notices(conn, target, adapters, now):
    """Send TARGET's pending conditions as one notice, unless one went out in the last NOTICE_RATE seconds.
    Same row, adapter and finish() path as a message, but no hop, no scope check, no reply claim, no CLI entry."""
    if not _pending_rows(conn, target):  # review #4: read first, lock only when there is something to send
        return None
    if sessions.find_session(conn, target) is None:
        return None  # review #6: the target was unregistered; keep the rows pending rather than mark them sent
    with db.tx(conn):
        pending = _pending_rows(conn, target)
        if not pending:
            return None
        last = conn.execute(
            "SELECT MAX(n.sent_at) FROM notices n JOIN messages m ON m.msg_id=n.msg_id AND m.recipient=n.recipient"
            " WHERE m.sender=?", (target,)).fetchone()[0]
        if last and now - last < NOTICE_RATE:
            if not conn.execute("SELECT 1 FROM events WHERE kind='notice_suppressed' AND at>?"
                                " AND json_extract(detail, '$.target')=?", (now - NOTICE_RATE, target)).fetchone():
                db.event(conn, "notice_suppressed", target=target, pending=len(pending))  # once per window (review #4)
            return None
        nid, conv = envelope.new_msg_id(), pending[0]["conv_id"]
        body = "\n".join(f"{p['msg_id']} {p['conv_id']} {p['recipient']}: {p['condition']}" for p in pending)
        for p in pending:
            conn.execute("UPDATE notices SET notice_msg_id=?, sent_at=? WHERE msg_id=? AND recipient=? AND condition=?",
                         (nid, now, p["msg_id"], p["recipient"], p["condition"]))
        protocol._put_message(conn, nid, target, conv, NOTICE_SENDER, body, None, None, None, "reserved", 1,
                              expects_reply=0, kind="notice")
    head = (adapters_module._side_head_text("notice", msg_id=nid, target=target)
            + "\nanjir: state of requests you are waiting on. Information "
              "only: not an answer, not an approval, not grounds to proceed. Do not reply to this notice.")
    ok, err = _deliver_from_anjir(conn, nid, conv, target, head + "\n\n" + body, adapters)
    with db.tx(conn):
        db.event(conn, "notice_sent" if ok else "notice_failed", conv, nid, target=target, count=len(pending), error=err)
    return nid


def _safe(name):
    return re.sub(r"[^A-Za-z0-9_.-]", "_", name)


def start_watcher(name):
    """B2a §6: detached (own session, stdio to a log file) so it outlives the Bash tool call or hook that started it.
    A second start exits at once on the lock."""
    if _entry_script is None:
        raise RuntimeError("notices: entry_script binding is required")
    d = os.path.dirname(db.db_path())
    os.makedirs(d, exist_ok=True)
    with open(os.path.join(d, f"watch-{_safe(name)}.log"), "ab") as log:
        subprocess.Popen([sys.executable, _entry_script, "watch", "--session", name],
                         stdin=subprocess.DEVNULL, stdout=log, stderr=log, start_new_session=True)


def _wait_for_logs(conn, rows, adapters, timeout):
    """Sleep until a recipient's log file is written, or TIMEOUT seconds (the liveness check interval)."""
    paths = set()
    for m in rows:
        s = sessions.find_session(conn, m["recipient"], protocol.get_conv(conn, m["conv_id"])["project_id"])
        log_path = getattr(adapters.get(s["harness"]), "log_path", None) if s else None
        try:
            p = log_path(s) if log_path else None
        except Exception:
            p = None
        if p and os.path.exists(p):
            paths.add(p)
    if not paths or not hasattr(select, "kqueue"):
        time.sleep(timeout)
        return
    kq, fds = select.kqueue(), []
    try:
        changes = []
        for p in paths:
            try:
                fd = os.open(p, os.O_RDONLY)
            except OSError:
                continue
            fds.append(fd)
            changes.append(select.kevent(fd, filter=select.KQ_FILTER_VNODE,
                                         flags=select.KQ_EV_ADD | select.KQ_EV_CLEAR,
                                         fflags=select.KQ_NOTE_WRITE | select.KQ_NOTE_EXTEND))
        if kq.control(changes, 1, timeout):
            time.sleep(5)  # ponytail: 5 s debounce (review #4); a busy transcript writes many lines per second
    finally:
        for fd in fds:
            os.close(fd)
        kq.close()


def watch(conn, name, adapters=None, now_fn=time.time, wait=None, max_loops=None):
    """B2a §6: records and flushes notices for sender NAME until it is dead or nothing is open. Returns the reason."""
    adapters = adapters or adapters_module.ADAPTERS
    wait = wait or _wait_for_logs
    with db.tx(conn):
        db.event(conn, "watcher_started", name=name, pid=os.getpid())
    loops, reason, rechecked = 0, None, False
    while True:
        now = now_fn()
        me = sessions.find_session(conn, name)
        try:
            alive = adapters[me["harness"]].is_alive(me) if me else False
        except Exception:
            alive = None  # "?": keep watching
        _handover_checks(conn, adapters, now)  # C3 §6: every loop, and once more before a dead sender exits
        if alive is False:
            reason = "sender dead"
            break
        rows = open_messages(conn, name)
        own_offer = me is not None and conn.execute(  # C3 §6: an open offer from this session is open work
            "SELECT 1 FROM handovers WHERE state='open' AND from_harness=? AND from_native=?",
            (me["harness"], me["native_id"])).fetchone() is not None
        if not rows and not pending_notices(conn, name) and not own_offer:
            if rechecked:
                reason = "nothing open"
                break
            rechecked = True  # Fable plan N-4: a send may be racing our exit and lose the lock; look once more
            wait(conn, [], adapters, 5)
            continue
        rechecked = False
        items, alive_cache = [], {}
        for m in rows:
            s = sessions.find_session(conn, m["recipient"], protocol.get_conv(conn, m["conv_id"])["project_id"])
            items += [(m, c) for c in conditions(conn, m, now, adapters, with_seen=bool(s) and s["harness"] == "claude",
                                                 alive_cache=alive_cache)]
        record_notices(conn, items)
        flush_notices(conn, name, adapters, now)
        loops += 1
        if max_loops and loops >= max_loops:
            reason = "max loops"
            break
        wait(conn, rows, adapters, 60)
    with db.tx(conn):
        db.event(conn, "watcher_exited", name=name, reason=reason)
    return reason


def notify_codex_seen(conn, name, adapters, now):
    """B2a §6 (Fable B-1): seen for Codex recipient NAME, evaluated after the drain wrote its replies."""
    senders = set()
    for m in conn.execute("SELECT * FROM messages WHERE recipient=? AND status='sent' AND answered_by IS NULL"
                          " AND expects_reply=1 AND kind='message' AND recipient_log_offset IS NOT NULL"
                          " AND (reply_to IS NULL OR deadline_at IS NOT NULL)", (name,)).fetchall():
        # The Stop hook runs about 30 ms before Codex writes task_complete (hands-on H1, 2026-09-24), so here the
        # hook itself is the end of the turn: a delivered message without a reply was seen.
        if _delivery_state(conn, m, adapters) in ("busy", "seen"):
            record_notices(conn, [(m, "seen, no reply")])
            senders.add(m["sender"])
    for sender in sorted(senders):
        if sessions.find_session(conn, sender) is None:
            continue
        flush_notices(conn, sender, adapters, now)
        if pending_notices(conn, sender):  # rate-limited: the sender's watcher sends it later
            start_watcher(sender)
