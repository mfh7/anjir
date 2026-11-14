"""Protocol rules (foundation F5/F6): conversations/hops, extension and project scope, reply claiming,
the read-only determination of open verdict blocks, and the liveness-dependent adoption (``adopt``) and
gate (``gate``) rules.

Extracted verbatim from anjir.py; anjir.py remains the compatibility facade that re-exports every name
here. This module imports DB collaborators through anjirlib.core.db at call time (``db.tx``, ``db.event``,
``db._try_event``, ``db._col``), and the session rules through ``anjirlib.core.sessions`` at call time
(``sessions.get_session``, ``sessions.session_by_native``, ``sessions.project_id``,
``sessions._session_dead``), so patching them on those modules is observed. There is no sessions ->
protocol edge, hence no cycle.
"""
import os, sqlite3, sys, time

from anjirlib.core.errors import AnjirError
import anjirlib.core.adapters as adapters_module
import anjirlib.core.db as db
import anjirlib.core.sessions as sessions

HOP_UNIT, HOP_CEILING = 6, 30  # spec §4


# ---------- conversations and hops (spec §6, §7) ----------
HARNESS_ENV_MARKERS = ("CLAUDE_CODE_MESSAGING_SOCKET", "CLAUDE_CODE_SESSION_ID", "CODEX_SANDBOX",
                       "CODEX_THREAD_ID", "PI_SESSION_ID")  # ponytail: Codex markers unverified; hands-on check 3 confirms
# PI1: Pi marker, appended -- by_user_allowed and tests/support.py:230-231 derive mechanically
STALE_RESERVED = 300  # seconds; a reserved row older than this is a crash window (spec §7)


def by_user_allowed(isatty=None, env=None):
    isatty = sys.stdin.isatty() if isatty is None else isatty
    env = os.environ if env is None else env
    return bool(isatty) and not any(k in env for k in HARNESS_ENV_MARKERS)


def open_conversation(conn, conv_id, project, cross_project=False, max_hops=None, peer_extensions=1):
    """max_hops=None: the base grows with the participants (spec §4 rule 1); an int fixes it (rule 2)."""
    with db.tx(conn):
        if conn.execute("SELECT 1 FROM conversations WHERE id=?", (conv_id,)).fetchone():
            raise AnjirError(f"conversation {conv_id} already exists", 2)
        conn.execute("INSERT INTO conversations(id, project_id, cross_project, max_hops, peer_extensions,"
                     " created_at, hops_auto) VALUES(?,?,?,?,?,?,?)",
                     (conv_id, project, int(cross_project), max_hops or HOP_UNIT, peer_extensions,
                      time.time(), int(max_hops is None)))
        db.event(conn, "conv_open", conv_id, project=project, cross_project=bool(cross_project),
                 max_hops=max_hops)


def get_conv(conn, conv_id):
    row = conn.execute("SELECT * FROM conversations WHERE id=?", (conv_id,)).fetchone()
    if row is None:
        raise AnjirError(f"unknown conversation {conv_id}; start it with --new", 2)
    return row


def _put_message(conn, msg_id, recipient, conv_id, sender, body, reply_to, model, tier, status, attempts, hop=None,
                 resend_of=None, expects_reply=1, kind="message", deadline_at=None, sender_occupancy=None):
    now = time.time()
    if sender_occupancy is None:
        sender_occupancy = db.occupancy_module().occupancy_id_for(conn, sender)  # SO §3.11 provenance
    conn.execute("INSERT OR REPLACE INTO messages(msg_id, recipient, conv_id, sender, sender_model, sender_tier,"
                 " reply_to, body, status, attempts, hop, created_at, updated_at, resend_of, expects_reply, kind,"
                 " deadline_at, sender_occupancy) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                 (msg_id, recipient, conv_id, sender, model, tier, reply_to, body, status, attempts, hop, now, now,
                  resend_of, expects_reply, kind, deadline_at, sender_occupancy))


def mark_stale_reserved(conn, now=None):
    """Spec §7: a reserved row left by a crash becomes unknown. It is never resent, and its hop stays used."""
    now = time.time() if now is None else now
    with db.tx(conn):
        for r in conn.execute("SELECT conv_id, msg_id, recipient FROM messages WHERE status='reserved'"
                              " AND updated_at<?", (now - STALE_RESERVED,)).fetchall():
            conn.execute("UPDATE messages SET status='unknown', updated_at=? WHERE msg_id=? AND recipient=?",
                         (now, r["msg_id"], r["recipient"]))
            db.event(conn, "unknown", r["conv_id"], r["msg_id"], recipient=r["recipient"], stale=True)


COUNTED = ("reserved", "sent", "capped", "failed", "unknown")  # spec §4: real delivery rows only


def _participants(conn, conv_id, extra):
    known = {r["name"] for r in conn.execute("SELECT name FROM sessions")}
    names = set(extra)  # the hop being reserved: send() already resolved both names
    for r in conn.execute("SELECT sender, recipient FROM messages WHERE conv_id=? AND status IN"
                          f" ({','.join('?' * len(COUNTED))})", (conv_id,) + COUNTED):
        names.update(n for n in (r["sender"], r["recipient"]) if n in known)
    return names


def reserve(conn, conv_id, msg_id, sender, recipient, body, reply_to, sender_model, sender_tier, resend_of=None,
            extra=(), expects_reply=1, deadline_at=None, sender_occupancy=None):
    """Transaction A of spec §7. Returns (status, hop, cap). SO §3.11: a new message captures the
    sender's active occupancy id (null when unseated) unless the caller supplies one."""
    if sender_occupancy is None:
        sender_occupancy = db.occupancy_module().occupancy_id_for(conn, sender)
    with db.tx(conn):
        conv = get_conv(conn, conv_id)
        if db._col(conv, "hops_auto"):  # spec §4 rule 1: grow the base, never shrink it
            base = min(HOP_CEILING, HOP_UNIT * max(1, len(_participants(conn, conv_id, (sender, recipient) + tuple(extra))) - 1))
            if base > conv["max_hops"]:
                conn.execute("UPDATE conversations SET max_hops=?, state=CASE WHEN hops_used<?*batches_granted"
                             " THEN 'open' ELSE state END WHERE id=?", (base, base, conv_id))
                db.event(conn, "hops_grown", conv_id, base=base)
                conv = get_conv(conn, conv_id)
        cap = conv["max_hops"] * conv["batches_granted"]
        row = conn.execute("SELECT status, attempts FROM messages WHERE msg_id=? AND recipient=?",
                           (msg_id, recipient)).fetchone()
        if row and row["status"] == "sent":
            db.event(conn, "duplicate", conv_id, msg_id, recipient=recipient)
            return "duplicate", conv["hops_used"], cap
        if row and row["status"] == "reserved":
            conn.execute("UPDATE messages SET status='unknown', updated_at=? WHERE msg_id=? AND recipient=?",
                         (time.time(), msg_id, recipient))
            db.event(conn, "unknown", conv_id, msg_id, recipient=recipient)
            return "unknown", conv["hops_used"], cap
        attempts = (row["attempts"] if row else 0) + 1
        if conv["hops_used"] >= cap:
            _put_message(conn, msg_id, recipient, conv_id, sender, body, reply_to, sender_model, sender_tier,
                         "capped", attempts, resend_of=resend_of, expects_reply=expects_reply,
                         deadline_at=deadline_at, sender_occupancy=sender_occupancy)
            conn.execute("UPDATE conversations SET state='capped' WHERE id=?", (conv_id,))
            db.event(conn, "capped", conv_id, msg_id, recipient=recipient, cap=cap)
            return "capped", conv["hops_used"], cap
        hop = conv["hops_used"] + 1
        conn.execute("UPDATE conversations SET hops_used=? WHERE id=?", (hop, conv_id))
        _put_message(conn, msg_id, recipient, conv_id, sender, body, reply_to, sender_model, sender_tier,
                     "reserved", attempts, hop, resend_of=resend_of, expects_reply=expects_reply,
                     deadline_at=deadline_at, sender_occupancy=sender_occupancy)
        db.event(conn, "reserved", conv_id, msg_id, recipient=recipient, hop=hop, cap=cap)
        return "reserved", hop, cap


def finish(conn, conv_id, msg_id, recipient, ok, error):
    """Transaction B of spec §7."""
    with db.tx(conn):
        conn.execute("UPDATE messages SET status=?, error=?, updated_at=? WHERE msg_id=? AND recipient=?",
                     ("sent" if ok else "failed", error, time.time(), msg_id, recipient))
        db.event(conn, "sent" if ok else "failed", conv_id, msg_id, recipient=recipient, error=error)


def extend(conn, conv_id, reason, by_user=False, isatty=None, env=None):
    if not reason.strip():
        raise AnjirError("--reason is required", 2)
    refused = None
    with db.tx(conn):
        conv = get_conv(conn, conv_id)
        if by_user and not by_user_allowed(isatty, env):
            db.event(conn, "extend_refused_not_tty", conv_id, reason=reason)
            refused = AnjirError("--by-user only works from the user's own terminal", 4)
        elif not by_user and conv["peer_extensions_used"] >= conv["peer_extensions"]:
            db.event(conn, "extend_refused_peer_limit", conv_id, reason=reason)
            refused = AnjirError("peer extensions used up; the user must extend with --by-user", 5)
        else:
            conn.execute("UPDATE conversations SET batches_granted=batches_granted+1, state='open',"
                         " peer_extensions_used=peer_extensions_used+? WHERE id=?",
                         (0 if by_user else 1, conv_id))
            tty = os.ttyname(0) if by_user and sys.stdin.isatty() else None
            db.event(conn, "extend", conv_id, reason=reason, by_user=by_user, tty=tty)
    if refused:
        raise refused
    conv = get_conv(conn, conv_id)
    return conv["max_hops"] * conv["batches_granted"]


def claim_replies(conn, ids, replier, answer_msg_id):
    """Spec §6: a reply id is valid if status='sent', recipient=replier, answered_by IS NULL."""
    valid, invalid = [], []
    with db.tx(conn):
        for i in ids:
            r = conn.execute("SELECT msg_id, conv_id, sender, deadline_at FROM messages WHERE msg_id=? AND recipient=?"
                             " AND status='sent' AND answered_by IS NULL AND kind='message'", (i, replier)).fetchone()
            if r is None:
                invalid.append(i)
                continue
            conn.execute("UPDATE messages SET answered_by=?, updated_at=? WHERE msg_id=? AND recipient=?",
                         (answer_msg_id, time.time(), i, replier))
            valid.append(dict(r))
    return valid, invalid


def _block_cleared(conn, b):
    """B2b §4: R's OK on a verdict request that the requester sent to R after block B."""
    for ok in conn.execute("SELECT reply_to FROM messages WHERE conv_id=? AND sender=? AND recipient=?"
                           " AND verdict='ok' AND created_at>?",
                           (b["conv_id"], b["sender"], b["requester"], b["created_at"])).fetchall():
        ids = [i for i in (ok["reply_to"] or "").split(",") if i]
        if ids and conn.execute(f"SELECT 1 FROM messages WHERE msg_id IN ({','.join('?' * len(ids))})"
                                " AND sender=? AND recipient=? AND asks_verdict=1 AND created_at>?",
                                (*ids, b["requester"], b["sender"], b["created_at"])).fetchone():
            return True
    return False

def open_blocks(conn, requester=None, conv_id=None):
    """B2b §4/§8: delivered blocking replies that are neither waived nor cleared. `requester` is the adopter if
    the block was adopted, else the original recipient."""
    q = ("SELECT b.*, COALESCE(b.verdict_adopted_by, b.recipient) AS requester FROM messages b"
         " WHERE b.verdict='blocking' AND b.verdict_waived=0 AND b.status='sent'")
    args = []
    if conv_id:
        q += " AND b.conv_id=?"
        args.append(conv_id)
    out = []
    for b in conn.execute(q + " ORDER BY b.created_at", args).fetchall():
        if b["verdict_adopted_by"] is None:  # Fable plan N-8: only a recipient whose own message B answers is blocked
            ids = [i for i in (b["reply_to"] or "").split(",") if i]
            if not ids or not conn.execute(f"SELECT 1 FROM messages WHERE msg_id IN ({','.join('?' * len(ids))})"
                                           " AND sender=?", (*ids, b["recipient"])).fetchone():
                continue
            # B2b review #3: a blocking answer to a revision that was already superseded does not block; the
            # newer revision's own verdict counts
            if not conn.execute(f"SELECT 1 FROM messages WHERE msg_id IN ({','.join('?' * len(ids))})"
                                " AND sender=? AND verdict_superseded_by IS NULL", (*ids, b["recipient"])).fetchone():
                continue
        if (requester is None or b["requester"] == requester) and not _block_cleared(conn, b):
            out.append(b)
    return out


def _check_scope(conv, sender, rcpt):
    if conv["cross_project"]:
        return
    for row in (sender, rcpt):  # D12: every null project is refused, not only a non-null mismatch
        if row["project_id"] is None:
            raise AnjirError("this send needs a project (a git repository or a tracked .anjir/project.toml)", 2)
    if conv["project_id"] is None:
        raise AnjirError("this send needs a project (a git repository or a tracked .anjir/project.toml)", 2)
    if not (sender["project_id"] == rcpt["project_id"] == conv["project_id"]):
        raise AnjirError(f"{sender['name']} -> {rcpt['name']} crosses projects and conversation {conv['id']} is "
                         "project-scoped; open a new conversation with --new --cross-project (only when the user "
                         "asked for a cross-project conversation)", 2)


def adopt(conn, block_id, caller, adapters=None, env=None):
    """B2b §4 rule 4: a live session takes over the open block of a requester that is definitely dead."""
    adapters = adapters or adapters_module.ADAPTERS
    b = next((x for x in open_blocks(conn) if x["msg_id"] == block_id), None)
    if b is None:
        raise AnjirError(f"{block_id} is not an open block", 2)
    project = get_conv(conn, b["conv_id"])["project_id"]
    if sessions._session_dead(conn, b["requester"], adapters, {}, env, project) is not True:
        raise AnjirError(f"requester {b['requester']} is alive or its liveness is unknown; only a dead requester's "
                         "block can be adopted", 2)
    me, conv = sessions.get_session(conn, caller, project), get_conv(conn, b["conv_id"])
    if not conv["cross_project"] and me["project_id"] != conv["project_id"]:
        raise AnjirError("adopt only works from the conversation's project", 2)
    with db.tx(conn):
        conn.execute("UPDATE messages SET verdict_adopted_by=? WHERE msg_id=? AND recipient=?",
                     (caller, block_id, b["recipient"]))
        db.event(conn, "verdict_adopted", b["conv_id"], block_id, old=b["requester"], new=caller)


def gate(conn, cwd, env=None, adapters=None):
    """B2b \u00a76: exit 1 while the calling session has an open block, or any requester's block in this project is
    orphaned. Pending requests are listed but never gate. Not a security boundary (spec \u00a72)."""
    env = os.environ if env is None else env
    adapters = adapters or adapters_module.ADAPTERS
    tid, sid, pid = env.get("CODEX_THREAD_ID"), env.get("CLAUDE_CODE_SESSION_ID"), env.get("PI_SESSION_ID")
    if not (tid or sid or pid):
        return 0, []  # the user's own terminal
    try:  # PI-N2 R3: Codex, then Claude, then Pi by lookup result, as sessions._caller_row (PI1 §3.4)
        me = ((sessions.session_by_native(conn, "codex", tid) if tid else None)
              or (sessions.session_by_native(conn, "claude", sid) if sid else None)
              or (sessions.session_by_native(conn, "pi", pid) if pid else None))
        proj = sessions.resolve_project(conn, cwd)
        blocks = [b for b in open_blocks(conn) if get_conv(conn, b["conv_id"])["project_id"] == proj]
    except sqlite3.OperationalError:
        return 0, ["anjir gate: the database is not migrated for B2b; not gating"]
    except AnjirError as error:  # §3.4: a bad project file fails open with the stated line
        return 0, [f"anjir gate: {error}; not gating"]
    lines, cache = [], {}
    if me is None:
        lines.append("anjir gate: this session is not registered, so its blocks cannot be found; not gating")
        db._try_event(conn, "gate_unregistered", cwd=cwd)
    mine = [b for b in blocks if me is not None and b["requester"] == me["name"]]
    keys = {(b["msg_id"], b["recipient"]) for b in mine}
    orphans = [b for b in blocks if (b["msg_id"], b["recipient"]) not in keys
               and sessions._session_dead(conn, b["requester"], adapters, cache, env, proj) is True]
    for b in mine:
        lines.append(f"open block {b['conv_id']} {b['msg_id']}: {b['sender']} answered blocking to you :: "
                     f"{b['body'][:120]!r}")
    for b in orphans:
        lines.append(f"orphaned block {b['conv_id']} {b['msg_id']}: {b['sender']} answered blocking to "
                     f"{b['requester']} (dead) :: {b['body'][:120]!r}; take it over with anjir adopt --block "
                     f"{b['msg_id']}")
    if mine or orphans:
        lines.append("commits and pushes are refused until the reviewer answers OK to a revision sent with --verdict, "
                     "or the user runs anjir waive --msg M --reason R --by-user")
        db._try_event(conn, "gate_blocked", blocks=[b["msg_id"] for b in mine + orphans])
        return 1, lines
    if me is not None:
        for p in conn.execute("SELECT msg_id, conv_id, recipient FROM messages WHERE sender=? AND asks_verdict=1"
                              " AND status='sent' AND answered_by IS NULL AND verdict_superseded_by IS NULL"
                              " AND verdict_waived=0", (me["name"],)).fetchall():
            lines.append(f"pending verdict request {p['conv_id']} {p['msg_id']} -> {p['recipient']} (not gating)")
    return 0, lines
