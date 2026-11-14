"""Handover rules (foundation F11): seat offer/accept/cancel, the open-offer checks and their notices,
moved verbatim from anjir.py.

Extracted from the facade; anjir.py remains the compatibility facade that re-exports every moved name by
identity. This module imports its core collaborators by module alias, read at call time (``db.tx``,
``db.event``, ``db._try_event``, ``adapters_module.ADAPTERS``, ``adapters_module._alive_cached``,
``protocol.by_user_allowed``,
``sessions._caller_row``, ``sessions._bind_session``, ``sessions.session_by_native``), so patching them
on those modules is observed. It reads the F10 handoff helpers (``handoffs._seat_handoff``,
``handoffs._auto_name``, ``handoffs._claim_seat_handoff_text``) through the ``handoffs`` module attribute
and binds the moved check back through ``handoffs._bind_handover_checks``. The facade profile delivery
(``_send_profile``) is reached through the one-way ``_send_profile_callback`` seam, read at call time. This
module never imports the facade, an API module, or F9--F13 modules.
"""
import contextlib
import io
import os, shlex, time, uuid

from anjirlib.core.errors import AnjirError
import anjirlib.core.seat_names as seat_names
from anjirlib.core.seat_names import canonical as canonical_seat
import anjirlib.core.adapters as adapters_module
import anjirlib.core.db as db
import anjirlib.core.handoffs as handoffs
import anjirlib.core.protocol as protocol
import anjirlib.core.sessions as sessions

# F11 one-way seam (mirrors core.notices/core.handoffs): the facade binds its own `_send_profile`
# definition through `_bind_send_profile`; the wrapper reads it at call time and never imports the facade.
_send_profile_callback = None


def _bind_send_profile(fn):
    global _send_profile_callback
    _send_profile_callback = fn


def _send_profile_safely(conn, name, adapters=None):
    """F11: `handover_accept`'s post-commit profile step. A use before the binding is an initialisation
    defect, never a facade fallback."""
    if _send_profile_callback is None:
        raise RuntimeError("handover: send_profile binding is required")
    return _send_profile_callback(conn, name, adapters)


def _open_offer(conn, seat):
    """The address's open offer. ROSTER R3: an offer stored under an old seat spelling is found through the
    canonical one and the reverse (stored offers are never rewritten)."""
    names = seat_names.address_spellings(seat)
    return conn.execute(f"SELECT * FROM handovers WHERE seat IN ({','.join('?' * len(names))}) AND state='open'",
                        names).fetchone()


def _address(conn, seat, me):
    """§3.8: the caller-project address `<seat>@<caller project>`; a no-caller (user) cancel falls back to
    the single open offer for the seat id."""
    project = me.get("project_id") if me else None
    if project:
        return f"{seat}@{project}"
    names = seat_names.spellings(seat)
    marks = ",".join("?" * len(names))
    rows = conn.execute(f"SELECT seat FROM handovers WHERE state='open' AND (seat IN ({marks}) OR "
                        + " OR ".join("seat LIKE ?" for _ in names) + ")",
                        (*names, *[name + "@%" for name in names])).fetchall()
    return rows[0]["seat"] if len(rows) == 1 else seat


def _effective(conn, project_id):
    """§3.2/§3.8: the effective configuration through the call-time occupancy seam (handover may not
    import occupancy directly under the frozen F11 import rule)."""
    return db.occupancy_module().effective(conn, project_id)


def _seat_handoff_for(conn, address):
    return handoffs._seat_handoff(conn, address)


def _identity_env(identity):
    """AD3 §3 (F11 commit b): turn an explicit operation identity into the (harness, native id) environment
    the shared caller resolver reads. It never consults the process environment or the cwd; the name is
    resolved from the recorded sessions row, so the CLI and the operation share one caller lookup. PI-N1: a
    Pi identity maps to `PI_SESSION_ID`, the marker `identity.from_env`/`sessions._caller_row` read last; the
    Claude and Codex cases are unchanged."""
    if identity.get("harness") == "codex":
        return {"CODEX_THREAD_ID": identity.get("native_id")}
    if identity.get("harness") == "pi":
        return {"PI_SESSION_ID": identity.get("native_id")}
    return {"CLAUDE_CODE_SESSION_ID": identity.get("native_id")}


def _offer_request(conn, seat, file, to, backup, env):
    """C3 §4.1 offer validation shared by the CLI arm and the AD3 `handover_offer` operation: resolve the
    caller (never the sender's cwd), then check seat/roster/--to and resolve the handoff path. `env=None`
    keeps the CLI's environment-resolved caller; the operation passes an explicit identity-derived env. The
    supplied file is made absolute exactly as the CLI does; a null/empty file uses the seat's open handoff.
    §3.8: the caller party key must be `<SEAT>@<caller project>`; the offer stores that address. `--to` and
    `--backup` take session handles through `occupancy.resolve_handle`."""
    me = sessions._caller_row(conn, env)
    address = _address(conn, seat, me)
    if me is None or not seat_names.same_address(me["name"], address):
        raise AnjirError(f"handover: you do not hold seat {seat} in this project", 2)
    address = me["name"]  # the holder's own party key: the offer keeps meaning the address it was made at
    effective = _effective(conn, me["project_id"])
    if canonical_seat(seat) not in effective["seats"]:  # ROSTER compatibility seam: old spelling -> canonical key
        raise AnjirError(f"handover: {seat} is not in the effective configuration of this project; "
                         f"add it with `anjir config export DIR; edit DIR; anjir config import DIR`", 2)
    occupancy = db.occupancy_module()
    if to:
        to = occupancy.resolve_handle(conn, to)  # §3.5: a seat id is refused before any write
        holder = sessions.find_session(conn, to)
        if holder is not None and holder["occupancy"]:
            raise AnjirError(f"handover: --to {to} holds seat {holder['name']}; a session holds one seat", 2)
    if backup:
        backup = occupancy.resolve_handle(conn, backup)
    if file:
        path = os.path.abspath(file)
        if not os.path.exists(path):
            raise AnjirError(f"handover: {path} does not exist", 2)
    else:  # C4 §4.5: the seat's open handoff replaces the file; the offer keeps its id (Fabian plan #4)
        h = _seat_handoff_for(conn, address)
        if h is None:
            raise AnjirError(f"handover needs --file PATH or an open handoff for {seat} (anjir wrap)", 2)
        path = f"handoff:{h['id']}"
    return me, address, path, to, backup


def _offer_insert(conn, me, address, path, model, permission_mode, to, backup):
    """C3 §4.1: the one write of an offer, shared by the CLI arm and the operation; returns the new id."""
    seat_id = address.rsplit("@", 1)[0]
    if backup and sessions.find_session(conn, backup) is None:
        raise AnjirError(f"handover: --backup {backup} is not a registered session", 2)
    oid, now = "h-" + uuid.uuid4().hex[:12], time.time()
    with db.tx(conn):
        if _open_offer(conn, address):
            raise AnjirError(f"handover: seat {seat_id} already has an open offer (anjir handover cancel --seat "
                             f"{seat_id})", 2)
        conn.execute("INSERT INTO handovers(id, seat, from_name, from_harness, from_native, file, model,"
                     " permission_mode, to_name, backup, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)",
                     (oid, address, me["handle"], me["harness"], me["native_id"], path, model, permission_mode, to,
                      backup, now, now))
        db.event(conn, "handover_offered", offer=oid, seat=address, file=path, model=model,
              permission_mode=permission_mode, to=to, backup=backup)
    return oid


def _offer_launch(oid, seat, path, model, permission_mode, file_present, launch_command="claude", *,
                  harness="claude"):
    """C3 §4.1: the CLI-equivalent `launch:` command, shared by the CLI arm and the operation. PX5 R5: an
    optional launcher command (default literal `claude`) is shell-quoted before the existing arguments.
    PI-N1 R2: a Pi launch keeps the quote handling, the model and the accept prompt, and suppresses only the
    Claude-only permission-mode tail (spec §3); `harness="claude"` is byte-identical to the shipped line."""
    # C3 §4.1: one turn; whoami is the first tool call, so the assistant record naming the model is in the
    # transcript while accept (the second tool call) runs
    prompt = (f"Run anjir whoami, then run anjir handover accept --seat {seat}, then "
              + (f"read {path} and continue as {seat}." if file_present else
                 f"continue as {seat} from the handoff it prints."))
    tail = "" if harness == "pi" else f"--permission-mode {shlex.quote(permission_mode)} "
    return (f"{shlex.quote(launch_command)} " + (f"--model {shlex.quote(model)} " if model else "")
            + tail + shlex.quote(prompt))


def handover_offer(conn, seat, file, model=None, permission_mode="auto", to=None, backup=None, env=None):
    """C3 §4.1: the holder of SEAT offers it. Nothing moves until a ready receiver accepts; the sender keeps SEAT."""
    seat = seat_names.resolve_operand(seat)  # explicit input: an old spelling gets the notice (or exit 2)
    me, address, path, to, backup = _offer_request(conn, seat, file, to, backup, env)
    oid = _offer_insert(conn, me, address, path, model, permission_mode, to, backup)
    launch = _offer_launch(oid, seat, path, model, permission_mode, bool(file))
    return (f"offer {oid} for seat {seat}: open until accepted or cancelled; you still hold {seat}.\n"
            f"launch: {launch}")


def handover_offer_data(conn, seat, file, model, permission_mode, to, backup, identity):
    """AD3 §3 `handover_offer` operation body: explicit identity, no environment/cwd, no sender watcher.
    Validates through the same shared rule as the CLI, writes the same row/event, and returns the closed
    ordered `{id, seat, state, file, launch}` dict. `file` must already be a non-empty absolute path or
    null/empty (the operation refuses a relative path before this runs), and `launch` is the CLI-equivalent
    command. The watcher side effect stays CLI-only (FA carry-over). PI-N1 R2: a Pi caller's launch uses
    launcher `pi` for every seat with no permission-mode tail, and a non-null `to` naming a non-Pi receiver
    is refused before the insert; a null `to` keeps the existing core offer (spec §3)."""
    seat = seat_names.resolve_operand(seat)
    harness = identity.get("harness")
    launch_command = "pi" if harness == "pi" else "claude"
    me, address, path, to, backup = _offer_request(conn, seat, file, to, backup, _identity_env(identity))
    if harness == "pi" and to is not None:
        receiver = sessions.find_session(conn, to)
        if receiver is None or receiver["harness"] != "pi":
            raise AnjirError(f"handover: --to {to} is not a registered Pi session; a Pi offer may only name a "
                             f"Pi receiver", 2)
    oid = _offer_insert(conn, me, address, path, model, permission_mode, to, backup)
    launch = _offer_launch(oid, seat, path, model, permission_mode, bool(file), launch_command, harness=harness)
    return {"id": oid, "seat": seat, "state": "open", "file": path, "launch": launch}


def _cancel_run(conn, seat, by_user, env, isatty):
    """C3 §4.3: close an open offer and return (offer, reason). Shared by the CLI arm (which may pass
    by_user/isatty) and the operation (which never does, so no tty is read). §3.8: the offer is looked up by
    the caller-project address."""
    me = sessions._caller_row(conn, env)
    address = _address(conn, seat, me)
    offer = _open_offer(conn, address)
    if offer is None:
        raise AnjirError(f"handover cancel: no open offer for seat {seat}", 2)
    user = by_user and protocol.by_user_allowed(isatty, env)
    if not user and (me is None or (me["harness"], me["native_id"]) != (offer["from_harness"], offer["from_native"])):
        raise AnjirError(f"handover cancel: only the sender of the {seat} offer, or the user with --by-user, may "
                         "cancel it", 2)
    with db.tx(conn):
        conn.execute("UPDATE handovers SET state='cancelled', reason=?, updated_at=? WHERE id=? AND state='open'",
                     ("cancelled by user" if user else "cancelled by sender", time.time(), offer["id"]))
        db.event(conn, "handover_cancelled", offer=offer["id"], seat=address, reason="by user" if user else "by sender")
    return offer, ("cancelled by user" if user else "cancelled by sender")


def handover_cancel(conn, seat, by_user=False, env=None, isatty=None):
    """C3 §4.3: the sender, or the user from their own terminal with --by-user (like waive), closes the offer."""
    seat = seat_names.resolve_operand(seat)
    offer, _reason = _cancel_run(conn, seat, by_user, env, isatty)
    return f"offer {offer['id']} for seat {seat} cancelled"


def handover_cancel_data(conn, seat, identity):
    """AD3 §3 `handover_cancel` operation body: explicit identity, no tty/user path, no environment/cwd. The
    same sender check and write as the CLI, returning the closed ordered `{id, seat, state}` dict. Terminal
    cancellation stays CLI-only (FA carry-over)."""
    seat = seat_names.resolve_operand(seat)
    offer, _reason = _cancel_run(conn, seat, False, _identity_env(identity), None)
    return {"id": offer["id"], "seat": seat, "state": "cancelled"}


HANDOVER_NOTICE_AFTER = 180  # seconds (C3 §6): a bound on real session-switch time, not a background wait
HANDOVER_CLAIM_STALE = 60  # seconds (C3 §6): a delivery takes a few seconds, so an older claim's owner died
HANDOVER_TAIL = " Information only: do not reply to this message."
HANDOVER_OPEN_ONLY = ("timeout", "sender_dead", "unowned")  # C3 §6: only due while the offer is still open


def _handover_recipient(conn, offer, adapters, cache):
    """C3 §6: the sender, found by (from_harness, from_native) because the seat name moves; else the backup; else
    None (sender dead, backup missing or dead: the seat is unowned). Unknown liveness counts as reachable."""
    s = sessions.session_by_native(conn, offer["from_harness"], offer["from_native"])
    if adapters_module._alive_cached(s, adapters, cache) is not False:
        return s
    b = sessions.find_session(conn, offer["backup"]) if offer["backup"] else None
    return b if adapters_module._alive_cached(b, adapters, cache) is not False else None


def _seat_rebound(conn, offer):
    """C3 §5 (rev 7): True when the address's active occupancy is no longer the sender (from_harness,
    from_native), for example after the sender died and another session took the seat with register --name."""
    seat, project = offer["seat"].rsplit("@", 1)
    occ = db.occupancy_module().address_occupancy(conn, seat, project)
    return occ is None or (occ["harness"], occ["native_id"]) != (offer["from_harness"], offer["from_native"])


def _offer_is_open(conn, offer):
    return conn.execute("SELECT state FROM handovers WHERE id=?", (offer["id"],)).fetchone()["state"] == "open"


def _cancel_offer(conn, offer, reason, now):
    """C3 §5: close an open offer automatically (receiver dead, seat rebound); runs inside the caller's tx().
    True if this call closed it (False: another process closed it first)."""
    if not conn.execute("UPDATE handovers SET state='cancelled', reason=?, updated_at=? WHERE id=? AND state='open'",
                        (reason, now, offer["id"])).rowcount:
        return False
    db.event(conn, "handover_cancelled", offer=offer["id"], seat=offer["seat"], reason=reason)
    return True


def _display(offer):
    """§3.5 display rule: the address renders as the seat id in the offer's own project (the sender's view)."""
    seat, project = offer["seat"].rsplit("@", 1)
    return canonical_seat(seat)  # ROSTER: output is canonical, whatever spelling the stored offer carries


def _cancel_notice(conn, offer, reason, adapters, cache=None, now=None):
    """C3 §5: every automatic cancel tells the sender if alive, else the backup (condition cancelled:<reason>)."""
    seat = _display(offer)
    if reason == "seat rebound":
        seat_id, project = offer["seat"].rsplit("@", 1)
        occ = db.occupancy_module().address_occupancy(conn, seat_id, project)
        text = f"handover of {seat} cancelled: seat rebound to " + (
            f"{occ['harness']} {occ['native_id'][:8]}." if occ else "no session.")
    else:
        text = f"handover of {seat} cancelled: {reason}. You still hold {seat}."
    return _handover_notice(conn, offer, f"cancelled:{reason}", text + HANDOVER_TAIL, adapters, cache, now)


def _accepted_notice_body(offer, recipient, seat, receiver_harness, receiver_native_id):
    """PI-N1 R9 (row 28, AC9): the `accepted` body for the recipient `_handover_recipient` selected, built from
    the committed offer row (its `from_harness`/`from_native` name the sender, `accepted_by` the receiver). A
    session is identified by the pair `(harness, native_id)` — names are unique per harness only — and the
    receiver keeps its own handle: accept transfers the occupancy and never renames the session, so the
    receiver is compared by that stable pair, which `me` supplies to the accepted caller. Routing, the
    `(as backup for <seat>) ` prefix and HANDOVER_TAIL stay as they are. Only this body is selected after the
    commit."""
    if (recipient["harness"], recipient["native_id"]) == (offer["from_harness"], offer["from_native"]):
        return f"handover of {seat} accepted by {receiver_native_id}; you no longer hold {seat}."
    if (recipient["harness"], recipient["native_id"]) == (receiver_harness, receiver_native_id):
        return (f"handover of {seat} accepted by {receiver_native_id}; you are the backup recipient and now "
                f"hold {seat}.")
    return (f"handover of {seat} accepted by {receiver_native_id}; you are the backup recipient and do not "
            f"hold {seat}.")


def _handover_notice(conn, offer, condition, text, adapters, cache=None, now=None, body_for=None):
    """C3 §6: at most one notice per (offer, condition), without a messages row (flush_notices only sends notices
    joined to one). Claim, deliver after the commit, then mark it sent, or delete the claim so the next check
    retries; a claim older than HANDOVER_CLAIM_STALE is reclaimed. Returns None when there is no recipient, True
    when delivered, False otherwise (already sent, in flight in another process, or failed). PI-N1 Task 6: when
    `body_for` is given it supplies the body of every delivered recipient and `text` is unused; every existing
    condition still passes a fixed `text` exactly as before."""
    cache = {} if cache is None else cache
    now = time.time() if now is None else now
    key = (offer["id"], condition)
    row = conn.execute("SELECT state, claimed_at FROM handover_notices WHERE offer_id=? AND condition=?",
                       key).fetchone()
    if row and (row["state"] == "sent" or row["claimed_at"] >= now - HANDOVER_CLAIM_STALE):
        return False  # read first: no liveness check and no write lock for a notice that is done or in flight
    rcpt = _handover_recipient(conn, offer, adapters, cache)
    if rcpt is None:
        return None
    if body_for is not None:
        text = body_for(rcpt)
    if (rcpt["harness"], rcpt["native_id"]) != (offer["from_harness"], offer["from_native"]):
        # C3 review: "you (still/no longer) hold" is false for a backup; the sender may since have been renamed.
        # §3.5 display: the offer's address renders as the seat id in its own project (the backup is in it).
        text = f"(as backup for {_display(offer)}) " + text
    with db.tx(conn):
        claimed = 0
        # C3 §6: re-read the offer in the claim transaction; an accept or cancel in another process may have
        # closed it after the checks read it
        if condition not in HANDOVER_OPEN_ONLY or _offer_is_open(conn, offer):
            claimed = conn.execute("INSERT OR IGNORE INTO handover_notices(offer_id, condition, recipient, state,"
                                   " claimed_at) VALUES(?, ?, ?, 'claimed', ?)", key + (rcpt["name"], now)).rowcount
            if not claimed:  # the owner of this claim died between claim and delivery
                claimed = conn.execute("UPDATE handover_notices SET claimed_at=?, recipient=? WHERE offer_id=? AND"
                                       " condition=? AND state='claimed' AND claimed_at<?",
                                       (now, rcpt["name"]) + key + (now - HANDOVER_CLAIM_STALE,)).rowcount
    if not claimed:
        return False
    ok, err = False, None
    delivery_text = text
    try:  # like _send_profile: no conversation, no hop, no messages row
        if rcpt["harness"] == "pi":
            # PI3 R1: Pi's adapter only accepts an anjir head, so the information-only handover body is carried
            # in the existing notice channel shape; the body itself is unchanged and the id is fresh per attempt.
            # PI3 R2: the head comes from the one shared builder, not a second literal.
            delivery_text = (adapters_module._side_head_text("notice", msg_id=f"m-{uuid.uuid4().hex[:12]}",
                                                             target=rcpt["handle"])
                             + "\n" + text)
        adapters[rcpt["harness"]].deliver(rcpt, delivery_text)
        ok = True
    except Exception as e:
        err = str(e)
    with db.tx(conn):
        if ok:
            conn.execute("UPDATE handover_notices SET state='sent' WHERE offer_id=? AND condition=?", key)
        else:
            conn.execute("DELETE FROM handover_notices WHERE offer_id=? AND condition=?", key)
        db.event(conn, "handover_notice", offer=offer["id"], condition=condition, recipient=rcpt["name"], ok=ok,
              error=err)
    return ok


def _offer_file_text(path):
    """C4 review #3: a fileless offer's internal 'handoff:ID' key rendered for a person, not the raw key."""
    return f"the handoff {path[8:]} (anjir wrap claim {path[8:]})" if path.startswith("handoff:") else path


def handover_checks(conn, adapters=None, now=None):
    """C3 §5, §6: for every open offer (not only the caller's): auto-cancel on a rebound seat or a dead --to session, sender_dead
    (to the backup) or unowned, timeout, and reclaim of stale claims (inside _handover_notice). Runs in every
    watcher loop, register, send, codex-stop and accept. One read when no offer is open, so those stay as fast."""
    offers = conn.execute("SELECT * FROM handovers WHERE state='open' ORDER BY created_at").fetchall()
    if not offers:
        return
    adapters = adapters or adapters_module.ADAPTERS
    now = time.time() if now is None else now
    cache = {}
    for o in offers:
        seat, path = o["seat"], o["file"]
        shown = _display(o)  # §3.5: the sender's view shows the seat id, not the address
        reason = None
        if _seat_rebound(conn, o):  # C3 §5: SEAT is held by a session that never offered it
            reason = "seat rebound"
        elif o["to_name"]:
            to = sessions.find_session(conn, o["to_name"])
            if to is not None and adapters_module._alive_cached(to, adapters, cache) is False:
                reason = "receiver dead"
        if reason:
            with db.tx(conn):
                cancelled = _cancel_offer(conn, o, reason, now)
            if cancelled:
                _cancel_notice(conn, o, reason, adapters, cache, now)
            continue
        sender = sessions.session_by_native(conn, o["from_harness"], o["from_native"])
        if adapters_module._alive_cached(sender, adapters, cache) is False:
            text = (f"sender of the {shown} offer is dead; {shown} has no owner until a session accepts. Continue the "
                    f"work in {_offer_file_text(path)} or launch a receiver." + HANDOVER_TAIL)
            if _handover_notice(conn, o, "sender_dead", text, adapters, cache, now) is None:
                with db.tx(conn):  # no live backup either: recorded once per offer, while it is open; status shows it
                    if _offer_is_open(conn, o) and conn.execute(
                            "INSERT OR IGNORE INTO handover_notices(offer_id, condition, recipient, state, claimed_at)"
                            " VALUES(?, 'unowned', NULL, 'sent', ?)", (o["id"], now)).rowcount:
                        db.event(conn, "handover_unowned", offer=o["id"], seat=seat)
        if now - o["created_at"] >= HANDOVER_NOTICE_AFTER:
            text = (f"handover of {shown} not accepted after {HANDOVER_NOTICE_AFTER // 60} min: you still hold {shown}. "
                    f"Continue the work in {_offer_file_text(path)}, or run anjir handover cancel --seat {shown}."
                    + HANDOVER_TAIL)
            _handover_notice(conn, o, "timeout", text, adapters, cache, now)


def _handover_checks_safely(conn, adapters=None, now=None):
    """C3 §6: a failing handover check never breaks the command that runs it (a watcher, a SessionStart hook, a
    send, a Codex turn, accept); it is recorded as event handover_checks_failed."""
    try:
        handover_checks(conn, adapters, now)
    except Exception as e:
        db._try_event(conn, "handover_checks_failed", error=str(e))




def _accept_refusal(conn, offer, me, seat, adapters):
    """C3 §4.2 checks 1-6, in order: the first failure's reason, or None when the caller is ready. §3.8: the
    receiver's held seat is its active occupancy (party view), not a `sessions.name` roster lookup."""
    if offer is None:
        return f"no open offer for seat {seat}"
    if me is None:
        return "this session is not registered; run anjir register"
    if offer["to_name"] and me["name"] != offer["to_name"]:
        return f"the {seat} offer is for {offer['to_name']}, not {me['name']}"
    if me["occupancy"]:  # §3.8: the receiver must hold no seat; the party view is the occupancy source
        return f"you hold seat {me['name']}; a session holds one seat"
    if (me["harness"], me["native_id"]) == (offer["from_harness"], offer["from_native"]):
        return "you are the sender of this offer"
    if adapters_module._alive_cached(me, adapters, {}) is not True:  # unknown liveness fails closed
        return "not alive"
    adapter = adapters[me["harness"]]
    if offer["model"]:
        try:
            model = adapter.current_model(me)
        except Exception:
            model = None
        model = model or me["last_model"]
        if not model:
            return f"model unknown, need ~{offer['model']}"
        if offer["model"].lower() not in model.lower():
            return f"model is {model}, need ~{offer['model']}"
    if me["harness"] == "claude":  # C3 §3: Codex has no plan mode
        try:
            mode = adapter.permission_mode(me)
        except Exception:
            mode = None
        if mode is None:
            return f"permission mode unknown, need {offer['permission_mode']}"
        if mode != offer["permission_mode"]:
            return f"permission mode is {mode}, need {offer['permission_mode']}"
    return None


HANDOVER_ACCEPTED_WAIT = 10  # seconds (C3 §4.2): the bound on waiting for in-flight claims before `accepted`
HANDOVER_ACCEPTED_POLL = 0.2  # seconds


def _wait_for_claims(conn, offer, sleep=time.sleep, clock=time.monotonic):
    """C3 §4.2: wait until no other claim of this offer is in flight (claimed, not yet stale), at most
    HANDOVER_ACCEPTED_WAIT seconds, so a timeout or sender_dead claimed before the accept committed is delivered
    before `accepted`. True if none is left; False when the bound was reached (the caller sends anyway)."""
    end = clock() + HANDOVER_ACCEPTED_WAIT
    while conn.execute("SELECT 1 FROM handover_notices WHERE offer_id=? AND state='claimed' AND condition!='accepted'"
                       " AND claimed_at>=? LIMIT 1", (offer["id"], time.time() - HANDOVER_CLAIM_STALE)).fetchone():
        if clock() >= end:
            return False
        sleep(HANDOVER_ACCEPTED_POLL)
    return True


def _accept_run(conn, seat, adapters, env, sleep, clock, actor=None, suppress_profile_stdout=False):
    """C3 §4.2 accept body shared by the CLI arm and the AD3 `handover_accept` operation: the rebound check,
    refusal event/notice, the single accept transaction, and the best-effort post-commit steps. Returns
    `(oid, seat, old, text)` where `text` is exactly the CLI core return. `suppress_profile_stdout` wraps
    only the profile step in `contextlib.redirect_stdout` so the operation never prints (spec §3); the CLI
    keeps the profile's own stdout line. The wait loop is unchanged and bounded by HANDOVER_ACCEPTED_WAIT.
    §3.8: the offer is looked up by the caller-project address; accept transfers occupancy in one
    transaction (end the sender `handover:<offer>`, start the receiver `handover:<offer>`), never renames."""
    me = sessions._caller_row(conn, env)
    address = _address(conn, seat, me)
    offer = _open_offer(conn, address)
    if offer is not None:  # C3 §4.2 check 1, first and inside a transaction: a rebound offer is cancelled
        with db.tx(conn):
            rebound = _seat_rebound(conn, offer) and _cancel_offer(conn, offer, "seat rebound", time.time())
        if rebound:
            _cancel_notice(conn, offer, "seat rebound", adapters)
            offer = None  # refused below with "no open offer for seat SEAT"
    caller = me["name"] if me else (env.get("CODEX_THREAD_ID") or env.get("CLAUDE_CODE_SESSION_ID") or "?")
    reason = _accept_refusal(conn, offer, me, seat, adapters)
    if reason:
        with db.tx(conn):
            db.event(conn, "handover_refused", offer=offer["id"] if offer else None, seat=seat, caller=caller,
                  reason=reason)
        if offer is not None:  # C3 §6: accept sends the refusal notice itself, without waiting for a watcher
            _handover_notice(conn, offer, f"refused:{reason}", f"handover of {seat} refused for {caller}: {reason}. "
                             f"You still hold {seat}." + HANDOVER_TAIL, adapters)
        _handover_checks_safely(conn, adapters)
        raise AnjirError(f"handover accept: {reason}", 2)
    try:
        model = adapters[me["harness"]].current_model(me) or me["last_model"]
    except Exception:
        model = me["last_model"]
    old = handoffs._auto_name(offer["from_harness"], offer["from_native"])
    seat_id, project = address.rsplit("@", 1)
    occupancy = db.occupancy_module()
    with db.tx(conn):  # C3 §4.2: the only transaction; if any step raises, the sender still holds SEAT
        # a rebind or a concurrent accept since the checks: refuse; the next handover_checks cancels a rebound offer
        if _seat_rebound(conn, offer) or not conn.execute(
                "UPDATE handovers SET state='accepted', accepted_by=?, updated_at=? WHERE id=? AND state='open'",
                (me["native_id"], time.time(), offer["id"])).rowcount:
            raise AnjirError(f"handover accept: no open offer for seat {seat}", 2)
        # §3.8: no session rename. End the sender's occupancy, re-bind the receiver under its own handle
        # (recording its model), then start its occupancy `handover:<offer>`. Messages/blocks/pending
        # requests/seat handoff retain the address.
        occupancy.handover_release(conn, seat_id, project, offer["id"])
        sessions._bind_session(conn, me["handle"], me["harness"], me["native_id"], me["socket"], me["cwd"],
                               model, me["model_source"])
        receiver = sessions.find_session(conn, me["handle"])
        occupancy.occupy(conn, receiver, seat_id, actor, f"handover:{offer['id']}")
        db.event(conn, "handover_accepted", offer=offer["id"], seat=address, sender=old, receiver=me["native_id"])
    # C3 review: none of these three may hide that the seat already moved; each is best-effort on its own
    handoff = []

    def _profile_step():
        if suppress_profile_stdout:  # AD3 §3: the operation never prints; only the profile line is suppressed
            with contextlib.redirect_stdout(io.StringIO()):
                return _send_profile_safely(conn, address, adapters)
        return _send_profile_safely(conn, address, adapters)

    def _accepted_notice():
        # PI-N1 Task 6: the pre-accept `offer` object is stale, so re-read the committed row (its accepted_by is
        # the receiver's native id) and let `_accepted_notice_body` pick the body for the recipient routing
        # selects. The receiver's harness is the accepting session's own (`me`), so the body compares the full
        # `(harness, native_id)` identity: another harness may reuse the same native id. dict() keeps the
        # column lookups exact where a sqlite3.Row would resolve any casing.
        committed = dict(conn.execute("SELECT * FROM handovers WHERE id=?", (offer["id"],)).fetchone())
        return _handover_notice(
            conn, committed, "accepted", None, adapters,
            body_for=lambda rcpt: _accepted_notice_body(committed, rcpt, seat, me["harness"],
                                                        committed["accepted_by"])
            + HANDOVER_TAIL)

    for step, fn in (
        ("send_profile", _profile_step),
        ("wait_for_claims", lambda: _wait_for_claims(conn, offer, sleep, clock)),
        ("accepted_notice", _accepted_notice),
        ("claim_handoff", lambda: handoff.append(handoffs._claim_seat_handoff_text(conn, offer, me))),
    ):
        try:
            fn()
        except Exception as e:
            db._try_event(conn, "handover_post_commit_failed", step=step, error=str(e))
    _handover_checks_safely(conn, adapters)  # after the commit: a failing check never hides the new seat
    out = f"you now hold seat {seat} (from {old})"
    return offer["id"], seat, old, (out + "\n" + handoff[0] if handoff and handoff[0] else out)


def handover_accept(conn, seat, adapters=None, env=None, sleep=time.sleep, clock=time.monotonic, actor=None):
    """C3 §4.2: a ready receiver takes SEAT in one transaction; the profile and the notice follow the commit."""
    adapters = adapters or adapters_module.ADAPTERS
    env = os.environ if env is None else env
    seat = seat_names.resolve_operand(seat)  # already-issued `--seat pm` input works during the window
    _oid, _seat, _old, text = _accept_run(conn, seat, adapters, env, sleep, clock, actor)
    return text


def handover_accept_data(conn, seat, identity, adapters=None, sleep=time.sleep, clock=time.monotonic, actor=None):
    """AD3 §3 `handover_accept` operation body: explicit identity, no environment/cwd facade state. Performs
    the same effects as the CLI (profile, bounded wait, accepted notice, claim, handover checks), but the
    profile stdout line is suppressed through `contextlib.redirect_stdout` so the operation never prints.
    Returns the closed ordered `{id, seat, state, text}` dict with `text` exactly the CLI core return. The
    caller may inject `sleep`/`clock` to prove the unchanged wait loop's contractual bound."""
    adapters = adapters or adapters_module.ADAPTERS
    seat = seat_names.resolve_operand(seat)
    oid, seat, _old, text = _accept_run(conn, seat, adapters, _identity_env(identity), sleep, clock, actor,
                                        suppress_profile_stdout=True)
    return {"id": oid, "seat": seat, "state": "accepted", "text": text}


# F11: after handover is defined, core binds the moved check back into the F10 handoffs wrapper. The
# facade separately binds notices._bind_handover_checks(handover._handover_checks_safely). No callback is
# captured; both wrappers read their binding at call time.
handoffs._bind_handover_checks(_handover_checks_safely)
