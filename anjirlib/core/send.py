"""Send rules (foundation F7): delivery classification, the one send/reserve/deliver/finish path, and the
explicit-resend helper.

Extracted verbatim from anjir.py; anjir.py remains the compatibility facade that re-exports every name here.
This module imports only stdlib plus AnjirError, and reaches its other collaborators through the module
attributes of ``anjirlib.core.adapters`` (`adapters_module`), ``anjirlib.core.db`` (`db`),
``anjirlib.core.envelope`` (`envelope_module`), ``anjirlib.core.sessions`` (`sessions`) and
``anjirlib.core.protocol`` (`protocol`) at call time, so patching them on those modules is observed. It never
imports the facade, notices, API/HTTP, outbox, handover, handoffs or views. The envelope module is aliased
``envelope_module`` because ``send`` binds a local ``envelope`` to the built header line.
"""
import time

from anjirlib.core.errors import AnjirError
import anjirlib.core.adapters as adapters_module
import anjirlib.core.db as db
import anjirlib.core.envelope as envelope_module
import anjirlib.core.protocol as protocol
import anjirlib.core.sessions as sessions


def delivery_state(conn, m, adapters):
    """B2a §4: queued/busy/seen from the recipient's own log, or None when it cannot be told."""
    offset = db._col(m, "recipient_log_offset")
    if offset is None:
        return None
    project = protocol.get_conv(conn, m["conv_id"])["project_id"]
    s = sessions.find_session(conn, m["recipient"], project)
    if s is None:
        return None
    log_path = getattr(adapters.get(s["harness"]), "log_path", None)
    parse = adapters_module.DELIVERY_PARSERS.get(s["harness"])
    if not (log_path and parse):
        return None
    try:
        path = log_path(s)
    except Exception:
        return None
    return parse(adapters_module._read_from(path, offset), envelope_module.envelope_header(m["conv_id"], m["msg_id"])) \
        if path else None


def send(conn, conv_id, sender_name, recipients, text, reply_to=(), adapters=None, sender_model=None, msg_id=None,
          resend_of=None, fyi=False, deadline=None, verdict=False):
    adapters = adapters or adapters_module.ADAPTERS
    protocol.mark_stale_reserved(conn)
    if deadline is not None:  # B2a §5: optional, no default, counted from this send (for the outbox: the drain)
        if fyi:
            raise AnjirError("--deadline needs an answer; drop --fyi", 2)
        if not isinstance(deadline, (int, float)) or not 0 < deadline < float("inf"):  # nan and inf too (review #7)
            raise AnjirError("--deadline must be a positive number of minutes", 2)
    deadline_at = time.time() + deadline * 60 if deadline is not None else None
    if verdict and fyi:  # B2b §3
        raise AnjirError("--verdict and --fyi exclude each other", 2)
    conv = protocol.get_conv(conn, conv_id)
    sender = sessions.get_session(conn, sender_name, conv["project_id"])
    if sender_name and "@" in sender_name:
        sender_name = sender["name"]  # ROSTER R3: a typed seat address is recorded as the holder's own party key
    rcpts = [sessions.get_session(conn, r, conv["project_id"]) for r in recipients]
    for r in rcpts:
        protocol._check_scope(conv, sender, r)
    msg_id = msg_id or envelope_module.new_msg_id()
    if resend_of and not fyi:  # review M2: a resend keeps the original's FYI flag
        o = conn.execute("SELECT * FROM messages WHERE msg_id=? LIMIT 1", (resend_of,)).fetchone()
        fyi = bool(o) and db._col(o, "expects_reply") == 0
    if fyi:  # B2b §4 rule 1: never --fyi while a reviewer's block on this sender is open here
        blocks = protocol.open_blocks(conn, requester=sender_name, conv_id=conv_id)
        if blocks:
            b = blocks[0]
            with db.tx(conn):
                db.event(conn, "verdict_refused", conv_id, msg_id, rule="fyi_while_blocked", block=b["msg_id"])
            raise AnjirError(f"{b['sender']} answered blocking ({b['msg_id']}); send the revision with --verdict and "
                             f"wait for {b['sender']}'s OK, or ask the user to waive it", 2)
    if verdict:  # B2b §4 rule 2: room for every answer, with the cap the conversation will have
        base = conv["max_hops"]
        if db._col(conv, "hops_auto"):
            names = (sender_name,) + tuple(r["name"] for r in rcpts)
            base = max(base, min(protocol.HOP_CEILING,
                                 protocol.HOP_UNIT * max(1, len(protocol._participants(conn, conv_id, names)) - 1)))
        cap = base * conv["batches_granted"]
        if conv["hops_used"] + 2 * len(rcpts) > cap:
            with db.tx(conn):
                db.event(conn, "verdict_refused", conv_id, msg_id, rule="hop_room", used=conv["hops_used"], cap=cap)
            raise AnjirError(f"not enough hops for the answers (used {conv['hops_used']} of {cap}); run anjir extend "
                             f"--conv {conv_id} --reason R first", 2)
    reply_verdict = envelope_module.parse_verdict(text) if reply_to else None
    if reply_to and reply_verdict is None:  # B2b §3: a reply to a verdict request must carry a verdict
        ids = list(reply_to)
        asked = conn.execute(f"SELECT msg_id FROM messages WHERE msg_id IN ({','.join('?' * len(ids))})"
                             " AND recipient=? AND asks_verdict=1", (*ids, sender_name)).fetchone()
        if asked:
            with db.tx(conn):
                db.event(conn, "verdict_refused", conv_id, msg_id, rule="format", request=asked[0])
            raise AnjirError(f"a reply to verdict request {asked[0]} must start with OK or blocking: <reason>", 2)
    model = sender_model or adapters[sender["harness"]].current_model(sender) or sender["last_model"]
    valid = []
    reply_to = list(reply_to)
    if reply_to:
        valid, invalid = protocol.claim_replies(conn, reply_to, sender_name, msg_id)
        if invalid:
            with db.tx(conn):
                for r in rcpts:
                    protocol._put_message(conn, msg_id, r["name"], conv_id, sender_name, text, ",".join(reply_to),
                                          model, sender["tier"], "unmatched", 0, resend_of=resend_of,
                                          expects_reply=0 if fyi else 1)
                db.event(conn, "reply_unmatched", conv_id, msg_id, invalid=invalid)
                # a partly valid --reply-to must not permanently lock the ids that WERE valid
                conn.execute("UPDATE messages SET answered_by=NULL WHERE answered_by=?", (msg_id,))
            raise AnjirError(f"reply_to not pending for {sender_name}: {','.join(invalid)}", 2)
    results = {}
    for r in rcpts:
        status, hop, cap = protocol.reserve(conn, conv_id, msg_id, sender_name, r["name"], text,
                                            ",".join(reply_to) or None, model, sender["tier"], resend_of=resend_of,
                                            extra=[x["name"] for x in rcpts], expects_reply=0 if fyi else 1,
                                            deadline_at=deadline_at)
        if status != "reserved":
            results[r["name"]] = status
            continue
        adapter = adapters[r["harness"]]
        if verdict:
            conn.execute("UPDATE messages SET asks_verdict=1 WHERE msg_id=? AND recipient=?", (msg_id, r["name"]))
        offset = adapters_module._log_size(adapter, r)
        if offset is not None:
            conn.execute("UPDATE messages SET recipient_log_offset=? WHERE msg_id=? AND recipient=?",
                         (offset, msg_id, r["name"]))
        envelope = envelope_module.build_envelope(conv_id, msg_id, sender_name, model, sender["tier"], hop, cap,
                                                  reply_to, resend_of=resend_of, fyi=fyi, verdict=verdict,
                                                  harness=r["harness"])
        ok, err = False, None
        try:  # I4: a hung or denied lsof reports as not deliverable, like a dead session
            alive = adapter.is_alive(r)
        except Exception as e:
            alive, err = False, f"is_alive: {e}"
        if not alive:
            err = err or "not_alive"
        else:
            for _ in range(2):  # spec §7: retry once, only on connection failure
                try:
                    adapter.deliver(r, envelope + "\n\n" + text)
                    ok, err = True, None
                    break
                except AnjirError as e:
                    err = str(e)
                    break
                except OSError as e:
                    err = str(e)
        protocol.finish(conn, conv_id, msg_id, r["name"], ok, err)
        results[r["name"]] = "sent" if ok else "failed"
    if reply_to and "sent" not in results.values():  # capped/failed reply: the question stays answerable
        with db.tx(conn):
            conn.execute("UPDATE messages SET answered_by=NULL WHERE answered_by=?", (msg_id,))
    if "sent" in results.values() and (verdict or reply_verdict):  # B2b §3
        with db.tx(conn):
            if verdict:
                for r in rcpts:
                    if results.get(r["name"]) != "sent":
                        continue
                    cur = conn.execute("UPDATE messages SET verdict_superseded_by=? WHERE conv_id=? AND sender=?"
                                       " AND recipient=? AND asks_verdict=1 AND answered_by IS NULL"
                                       " AND verdict_superseded_by IS NULL AND msg_id!=?",
                                       (msg_id, conv_id, sender_name, r["name"], msg_id))
                    if cur.rowcount:
                        db.event(conn, "verdict_superseded", conv_id, msg_id, recipient=r["name"], count=cur.rowcount)
            if reply_verdict:
                conn.execute("UPDATE messages SET verdict=? WHERE msg_id=?", (reply_verdict, msg_id))
                db.event(conn, "verdict_recorded", conv_id, msg_id, verdict=reply_verdict, answers=list(reply_to))
    now = time.time()
    late = [v["msg_id"] for v in valid if v["deadline_at"] and v["deadline_at"] <= now]
    if late and "sent" in results.values():  # B2a §5: a reply after the deadline is stored, delivered, and marked
        with db.tx(conn):
            conn.execute("UPDATE messages SET late=1 WHERE msg_id=?", (msg_id,))
            db.event(conn, "late_reply", conv_id, msg_id, answers=late)
    db._checkpoint(conn)
    return msg_id, results


def resolve_resend(conn, sender_name, resend_of, to, text):
    """Spec §7: (conv, recipients, body, open reply ids) of an explicit resend. Never called automatically."""
    rows = conn.execute("SELECT * FROM messages WHERE msg_id=?", (resend_of,)).fetchall()
    if not rows:
        raise AnjirError(f"unknown message {resend_of}", 2)
    if rows[0]["sender"] != sender_name:
        raise AnjirError(f"{resend_of} was sent by {rows[0]['sender']}, not {sender_name}", 2)
    original = {r["recipient"] for r in rows}
    if to:
        bad = [t for t in to if t not in original]
        if bad:
            raise AnjirError(f"{','.join(bad)} is not a recipient of {resend_of}", 2)
        rcpts = list(to)
    else:
        rcpts = sorted(r["recipient"] for r in rows if r["status"] not in ("sent", "reserved"))
        if not rcpts:
            raise AnjirError(f"nothing to resend: every recipient of {resend_of} got it; name one with --to", 2)
    # plan review I1: a resent reply must still answer the question(s) the original named, if still open
    rt = [i for i in (rows[0]["reply_to"] or "").split(",") if i and conn.execute(
        "SELECT 1 FROM messages WHERE msg_id=? AND recipient=? AND status='sent' AND answered_by IS NULL",
        (i, sender_name)).fetchone()]
    return rows[0]["conv_id"], rcpts, text if text is not None else rows[0]["body"], rt
