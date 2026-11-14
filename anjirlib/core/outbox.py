"""Outbox transport and codex-stop processing (foundation F9): the Codex pending-intent spool, the
per-thread delivery-report projection, the drain/stop processing, and the thread-authorisation rule,
moved verbatim from anjir.py.

Extracted from the facade; anjir.py remains the compatibility facade that re-exports every moved name by
identity. This module imports its core collaborators by module alias, read at call time (``db.tx``,
``db.event``, ``sessions.session_by_native``, ``sessions.upsert_session``, ``sessions.get_session``,
``envelope.parse_reply_header``, ``send.send``, ``send.resolve_resend``, ``protocol.extend``,
``protocol.get_conv``, ``protocol.HOP_CEILING``, ``protocol._check_scope``, ``protocol.open_conversation``,
``notices.notify_codex_seen``, ``notices.open_messages``, ``notices.start_watcher``, ``handoffs.AUTO_KEY``,
``handoffs._seat_of``, ``handoffs.write_handoff``, ``handoffs._auto_name``, ``handover._handover_checks_safely``,
``adapters_module.ADAPTERS``), so patching them on those modules is observed. It never imports the facade,
an API module, a CLI/views module, or a later-slice (F12+) module.
"""
import glob, json, os, re, time, uuid

from anjirlib.core.errors import AnjirError
import anjirlib.core.adapters as adapters_module
import anjirlib.core.db as db
import anjirlib.core.envelope as envelope
import anjirlib.core.protocol as protocol
import anjirlib.core.sessions as sessions
import anjirlib.core.send as send
import anjirlib.core.notices as notices
import anjirlib.core.occupancy as occupancy
import anjirlib.core.handoffs as handoffs
import anjirlib.core.handover as handover

# ---------- outbox and codex-stop (spec §4, §7) ----------
OUTBOX_TTL = 1800


def outbox_write(cwd, conv, to, text, reply_to=(), kind="send", thread=None, new=False,
                 max_hops=None, resend_of=None, fyi=False, deadline=None, verdict=False, title=None, unkeyed=False,
                 wrap_key=None, has_wrap_key=False, wrap_name=None):
    """thread: the writing Codex session. Codex sets CODEX_THREAD_ID in tool env (hands-on check 2 verifies)."""
    d = os.path.join(cwd, ".anjir", "outbox")
    os.makedirs(d, exist_ok=True)
    path = os.path.join(d, f"{time.time_ns()}-{uuid.uuid4().hex[:6]}.json")
    tmp = path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump({"conv": conv, "to": list(to), "reply_to": list(reply_to), "kind": kind, "text": text,
                   "thread": thread or os.environ.get("CODEX_THREAD_ID"), "new": bool(new),
                   "max_hops": max_hops, "resend_of": resend_of, "fyi": bool(fyi), "deadline": deadline,
                   "verdict": bool(verdict),
                   "title": title, "unkeyed": bool(unkeyed), "wrap_name": wrap_name,
                   **({"wrap_key": wrap_key} if has_wrap_key else {}),
                   "written_at": time.time()},
                  f, ensure_ascii=False)
    os.replace(tmp, path)  # atomic: the hook never sees a half-written record
    return path


REPORT_VERSION = 1
UUID_RE = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")


def _result(conn, msg_id, conv, to, status, outbox_id, text):
    reason = None
    try:  # plan review M5: a failed lookup must not turn a delivered message into outbox_failed
        if status == "failed":
            row = conn.execute("SELECT error FROM messages WHERE msg_id=? AND recipient=?", (msg_id, to)).fetchone()
            reason = row["error"] if row else None
        elif status == "capped":
            c = protocol.get_conv(conn, conv)
            reason = (f"hop cap {c['max_hops'] * c['batches_granted']} reached; ask for an extension, then "
                      f"resend with --resend-of {msg_id}")
    except Exception as e:
        reason = f"reason unavailable: {e}"
    return {"msg_id": msg_id, "conv": conv, "to": to, "status": status, "reason": reason,
            "outbox_id": outbox_id, "text_head": (text or "")[:80]}


def _payload_project_id(payload):
    """MP2 R3: the hook payload's own cwd provenance, or None. Never the process/fallback work cwd.

    Accepts only a nonempty absolute string naming an existing directory, resolves it with the same
    existing `sessions.project_id` resolver, and returns its id or null. A missing, empty, malformed,
    nonexistent or unresolvable cwd (including malformed project metadata) is null; attribution never
    raises into the hook's normal result.
    """
    if not isinstance(payload, dict):
        return None
    cwd = payload.get("cwd")
    if not isinstance(cwd, str) or not cwd or not os.path.isabs(cwd):
        return None
    try:
        root = os.path.realpath(cwd)
        if not os.path.isdir(root):
            return None
        return sessions.project_id(root)
    except Exception:
        return None


def write_delivery_report(conn, cwd, thread, results, now, *, event_project_id=None):
    """Spec §6: per-thread file the sandboxed model can read. Unread results are kept; the model renames to .read."""
    if not results:
        return
    if not UUID_RE.match(thread or ""):  # review focus 4: never let a payload value become a path
        with db.tx(conn):
            db.event(conn, "delivery_report_skipped", thread=thread, count=len(results),
                     event_project_id=event_project_id)
        return
    d = os.path.join(cwd, ".anjir", "delivery")
    os.makedirs(d, exist_ok=True)
    path = os.path.join(d, f"{thread}.json")
    try:
        with open(path, encoding="utf-8") as f:
            old = json.load(f).get("results") or []
    except (OSError, ValueError, AttributeError):
        old = []
    tmp = path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump({"version": REPORT_VERSION, "drained_at": now, "results": old + results}, f, ensure_ascii=False)
    os.replace(tmp, path)


def _drain_outbox(conn, name, thread, cwd, model, started, now, adapters, *, event_project_id=None):
    results = []
    for path in sorted(glob.glob(os.path.join(cwd, ".anjir", "outbox", "*.json"))):
        mtime = os.path.getmtime(path)
        try:
            with open(path, encoding="utf-8") as f:
                rec = json.load(f)
            oid = os.path.basename(path)[:-5]
        except (OSError, ValueError) as e:
            rec = {"error": str(e)}
        # Only this session's own files: another Codex session in the same cwd must not be sent under our name.
        if rec.get("thread") == thread and started is not None and mtime >= started:
            try:
                if rec.get("kind") == "wrap":  # C4 §4.1: a Codex handoff, written where the database is writable
                    # a plain file: use a key and a name only if this thread could have decided them (Fabian plan
                    # #6); otherwise fall back to the current name and a key decided now, never lose the handoff (D1)
                    key = rec["wrap_key"] if "wrap_key" in rec else handoffs.AUTO_KEY
                    wn = rec.get("wrap_name") or name
                    if not isinstance(wn, str):  # C4 review #5: a hand-edited record; never a bind-param crash
                        wn = name
                    if not _thread_may_use(conn, thread, wn, name):
                        wn, key = name, handoffs.AUTO_KEY
                    if key is not handoffs.AUTO_KEY and key is not None and not isinstance(key, str):
                        key = handoffs.AUTO_KEY  # a hand-edited record: reset like any other invalid key
                    if key is not handoffs.AUTO_KEY and key is not None and key.startswith("seat:"):
                        with db.occupancy_module().party_scope(conn):  # §3.9: scope the connectionless `_seat_of`
                            if not (handoffs._seat_of(key[5:])
                                    and _thread_may_use(conn, thread, key[5:].rsplit("@", 1)[0], name)):
                                key = handoffs.AUTO_KEY
                    elif key is not handoffs.AUTO_KEY and key is not None and not key.startswith("pane:codex|"):
                        key = handoffs.AUTO_KEY
                    if key is handoffs.AUTO_KEY and "wrap_key" in rec:
                        with db.tx(conn):
                            db.event(conn, "handoff_key_reset", thread=thread, key=rec.get("wrap_key"),
                                     name=rec.get("wrap_name"))
                    hid, _, _ = handoffs.write_handoff(conn, "codex", thread, wn, cwd, rec.get("title"),
                                                       rec.get("text"),
                                                       unkeyed=bool(rec.get("unkeyed")), key=key)
                    results.append({"msg_id": None, "conv": None, "to": None, "status": "handoff_saved",
                                    "reason": hid, "outbox_id": oid, "text_head": (rec.get("title") or "")[:80]})
                elif rec.get("kind") == "extend":
                    cap = protocol.extend(conn, rec["conv"], rec["text"], by_user=False, isatty=False, env={})
                    results.append({"msg_id": None, "conv": rec["conv"], "to": None, "status": "extended",
                                    "reason": f"cap now {cap}", "outbox_id": oid, "text_head": rec["text"][:80]})
                else:
                    if rec.get("resend_of"):  # spec §7: resolved here, where the database is writable
                        rec["conv"], rec["to"], rec["text"], rt = send.resolve_resend(
                            conn, name, rec["resend_of"], rec.get("to") or [], rec.get("text"))
                        rec["reply_to"] = rec.get("reply_to") or rt
                    if not rec.get("to"):
                        raise ValueError("outbox record has no --to")
                    project = None if rec.get("new") else protocol.get_conv(conn, rec["conv"])["project_id"]
                    sender = sessions.get_session(conn, name, project)
                    # §3.5: outbox --to is resolved at drain time against the sender's project.
                    rec["to"] = [occupancy.resolve(conn, t, sender["project_id"], notice=False)
                                 for t in rec["to"]]  # stored-name resolution: no explicit-input notice
                    if rec.get("new"):  # A4: a Codex session can open a conversation, not only answer one
                        # I1: check every recipient before opening, so a bad one leaves no conversation row
                        for rcpt in rec["to"]:
                            protocol._check_scope({"id": rec["conv"], "cross_project": 0,
                                                   "project_id": sender["project_id"]},
                                                  sender, sessions.get_session(conn, rcpt))
                        mh = rec.get("max_hops")  # the record is a plain file: re-check the 1-30 range
                        if mh is not None and not (isinstance(mh, int) and 1 <= mh <= protocol.HOP_CEILING):
                            raise ValueError(f"max_hops must be 1-{protocol.HOP_CEILING}")
                        protocol.open_conversation(conn, rec["conv"], sender["project_id"], max_hops=mh)
                    mid, res = send.send(conn, rec["conv"], name, rec["to"], rec["text"], rec.get("reply_to") or (),
                                         adapters=adapters, sender_model=model, resend_of=rec.get("resend_of"),
                                         fyi=bool(rec.get("fyi")), deadline=rec.get("deadline"),
                                         verdict=bool(rec.get("verdict")))
                    results += [_result(conn, mid, rec["conv"], to, st, oid, rec["text"]) for to, st in res.items()]
            except Exception as e:  # one bad outbox file must not abort the drain
                with db.tx(conn):
                    db.event(conn, "outbox_failed", rec.get("conv"), detail_path=path, error=str(e),
                             text=rec.get("text"), event_project_id=event_project_id)
                    results.append({"msg_id": None, "conv": rec.get("conv"),
                                    "to": ",".join(rec.get("to") or []) or None,
                                    "status": "outbox_failed", "reason": str(e), "outbox_id": oid,
                                    "text_head": (rec.get("text") or "")[:80]})
            os.remove(path)
        elif now - mtime >= OUTBOX_TTL:
            os.remove(path)
            with db.tx(conn):
                db.event(conn, "outbox_expired", rec.get("conv"), detail_path=path, thread=rec.get("thread"),
                         text=rec.get("text"), event_project_id=event_project_id)
    return results


def _has_own_outbox(cwd, thread):
    for path in glob.glob(os.path.join(cwd, ".anjir", "outbox", "*.json")):
        try:
            with open(path, encoding="utf-8") as f:
                if json.load(f).get("thread") == thread:
                    return True
        except (OSError, ValueError):
            continue
    return False


def _group_replies(conn, ids, name, started, adapters=None, thread=None):
    groups = {}
    for i in ids:
        row = conn.execute("SELECT conv_id, sender, created_at, body FROM messages WHERE msg_id=? AND recipient=?",
                           (i, name)).fetchone()
        if row and started is not None and row["created_at"] >= started and not (
                adapters and thread and adapters["codex"].saw_in_turn(thread, started, i, row["body"])):
            row = None  # spec §6 (U2), C5: unless the model read the id AND the full body through a tool this turn
        groups.setdefault((row["conv_id"], row["sender"]) if row else (None, None), []).append(i)
    return groups


def codex_stop(conn, payload, adapters=None, now=None):
    if os.environ.get("ANJIR_SEAT_RUN"):
        return  # PX8 R15: a seat run drains no outbox and touches neither the payload nor the caller's connection
    adapters = adapters or adapters_module.ADAPTERS
    now = time.time() if now is None else now
    # MP2 R3: resolve payload provenance before validating thread/turn, so stop_payload_invalid can be
    # attributed too. `cwd` below remains the operational work cwd and is never used to invent ownership.
    event_project_id = _payload_project_id(payload)
    thread, turn = payload.get("session_id"), payload.get("turn_id")
    if not thread or not turn:
        with db.tx(conn):
            db.event(conn, "stop_payload_invalid", keys=sorted(payload), event_project_id=event_project_id)
        return
    cwd, model = payload.get("cwd") or os.getcwd(), payload.get("model")
    existing = sessions.session_by_native(conn, "codex", thread)
    # SO §3.6: the bind stores the session handle; the party view's `name` may be a seat address.
    name = existing["handle"] if existing else f"codex-{thread[-12:]}"  # UUIDv7: the first 8 hex chars are a timestamp, so the random tail avoids collisions
    sessions.upsert_session(conn, name, "codex", thread, None, cwd, model, "stop_payload", adapters=adapters)
    name = sessions.session_by_native(conn, "codex", thread)["name"]
    started = adapters["codex"].turn_started_at(thread, turn)
    ids, answer = envelope.parse_reply_header(payload.get("last_assistant_message"))
    if started is None and (ids or _has_own_outbox(cwd, thread)):
        with db.tx(conn):
            db.event(conn, "turn_window_unknown", thread=thread, turn=turn, event_project_id=event_project_id)
    results = _drain_outbox(conn, name, thread, cwd, model, started, now, adapters,
                            event_project_id=event_project_id)
    for (conv_id, orig), group in (_group_replies(conn, ids, name, started, adapters, thread) if ids else {}).items():
        try:
            if conv_id is None:
                raise AnjirError(f"reply_to not pending for {name}: {','.join(group)}", 2)
            mid, res = send.send(conn, conv_id, name, [orig], answer, reply_to=group, adapters=adapters,
                                 sender_model=model)
            results += [_result(conn, mid, conv_id, to, st, None, answer) for to, st in res.items()]
        except Exception as e:  # keep the reply text out of the text-less top-level codex_stop_error path
            with db.tx(conn):
                db.event(conn, "reply_failed", conv_id, error=str(e), ids=group, text=answer,
                         event_project_id=event_project_id)
            results.append({"msg_id": None, "conv": conv_id, "to": orig, "status":
                            "unmatched" if "reply_to not pending" in str(e) else "failed", "reason": str(e),
                            "outbox_id": None, "text_head": (answer or "")[:80]})
    try:  # plan review M6: a report failure is recorded, and never blocks the turn
        write_delivery_report(conn, cwd, thread, results, now, event_project_id=event_project_id)
    except Exception as e:
        with db.tx(conn):
            db.event(conn, "delivery_report_failed", thread=thread, error=str(e), count=len(results),
                     event_project_id=event_project_id)
    try:  # B2a §6: never block the turn; after the report, so a slow notice delivery cannot cost it (review #5)
        notices.notify_codex_seen(conn, name, adapters, now)
        if notices.open_messages(conn, name):  # a Codex sender's watcher starts here, outside the sandbox
            notices.start_watcher(name)
    except Exception as e:
        with db.tx(conn):
            db.event(conn, "notice_error", thread=thread, error=str(e), event_project_id=event_project_id)
    handover._handover_checks_safely(conn, adapters, now)  # C3 §6: every Codex turn (host side); its own guard


def _thread_may_use(conn, thread, name, cur):
    """C4 §4.1: a Codex outbox record may name the thread's current or default name, a seat the thread handed
    over (C3 accept renamed it after the wrap), or any name the thread had before a rename (session_renamed)."""
    if name in (cur, handoffs._auto_name("codex", thread)):
        return True
    if conn.execute("SELECT 1 FROM handovers WHERE seat=? AND from_harness='codex' AND from_native=?"
                    " AND state='accepted'", (name, thread)).fetchone():
        return True
    for (d,) in conn.execute("SELECT detail FROM events WHERE kind='session_renamed' AND detail LIKE ?",
                             ("%" + thread + "%",)):  # C4 review #8: narrow in SQL before the json check
        try:
            v = json.loads(d or "{}")
        except ValueError:
            continue
        if v.get("harness") == "codex" and v.get("native_id") == thread and v.get("old") == name:
            return True
    return False
