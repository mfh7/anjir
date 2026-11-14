"""F12 text renderers for views data: no I/O, no clock, no SQL."""
from datetime import datetime


def _fmt_full(ts):
    return datetime.fromtimestamp(ts).strftime("%Y-%m-%d %H:%M")


def _fmt_time(ts, now):
    """C1 §6: HH:MM within the last 24 hours, the full date otherwise."""
    return datetime.fromtimestamp(ts).strftime("%H:%M" if now - ts < 86400 else "%Y-%m-%d %H:%M")


def needs_attention_lines(items):
    return [f"  {i['conv_id']} {i['msg_id']} {i['sender']}->{i['recipient']} {i['status']} "
            f"{i['error'] or ''} :: {i['body'][:80]!r}" for i in items]


def open_verdicts_lines(data, now):
    out = []
    for i in data["items"]:
        if i["kind"] == "block":
            out.append(f"  {i['conv_id']} {i['msg_id']} {i['sender']} blocks {i['requester']} "
                       f"{int((now - i['created_at']) // 60)}m :: {i['body'][:80]!r}")
        else:
            out.append(f"  {i['conv_id']} {i['msg_id']} {i['sender']}->{i['recipient']} verdict pending "
                       f"({i['reply_state']}) {int((now - i['updated_at']) // 60)}m")
    if data["not_migrated"]:
        out.append("  (database not migrated for B2b)")
    return out


def unanswered_lines(data, now):
    out = [f"  {i['conv_id']} {i['msg_id']} {i['sender']}->{i['recipient']} {i['state']} "
           f"{int((now - i['updated_at']) // 60)}m :: {i['body'][:80]!r}" for i in data["items"]]
    if data["more"]:
        out.append(f"  (more: {data['more']} older unanswered messages; use anjir log --conv C)")
    return out


def handover_section(data):
    section = [f"  {o['seat']}  from {o['from_name']} ({o['from_harness']} {o['from_native_short']})  "
               f"open {int((data['now'] - o['created_at']) // 60)} min  model~{o['model'] or 'any'} "
               f"mode={o['permission_mode']}  to={o['to_name'] or 'any'}  backup={o['backup'] or '-'}"
               for o in data["offers"]]
    return ["HANDOVER"] + section if section else []


def handover_attention(data):
    return [f"  handover of {o['seat']}: sender dead, no live backup, seat unowned"
            for o in data["offers"] if o["unowned"]]


def member_line(label, member, width):
    return (f"  {label:<{width}}  {member['harness']:<6} {member['alive']:<5} {member['model']}"
            f"  sent {member['sent']} received {member['received']}")


def team_lines(members):
    seat_w = max((len(m["name"]) for m in members if m["nickname"] is not None), default=0)
    labels = [f"{m['name']:<{seat_w}}  {m['nickname']} ({m['position']})" if m["nickname"] is not None else m["name"]
              for m in members]
    width = max((len(label) for label in labels), default=0)
    out = []
    for label, m in zip(labels, members):
        out.append(f"  {label:<{width}}  vacant" if m["vacant"] else member_line(label, m["member"], width))
    return out


def conversation_lines(conversations, end):
    return [f"  {c['id']}  {', '.join(c['participants'])}  {c['count']} msgs  "
            f"hops {c['hops_used']}/{c['max_hops'] * c['batches_granted']}  last {_fmt_time(c['last'], end)}  {c['state']}"
            for c in conversations]


def status(data, notice=None):
    lines = ["SESSIONS"] + ([data["roster_warning"]] if data["roster_warning"] else [])
    for s in data["sessions"]:
        name_field = s["name"] + (f" seat={s['seat']}" if s.get("seat") else "")
        name_field += f" ({s['nickname']}, {s['position']})" if s["nickname"] is not None else ""
        if s.get("actor") is not None:
            name_field += f" actor={s['actor']}"
        lines.append(f"  {name_field:<20} {s['harness']:<6} {s['alive']:<5} model={s['model'] or '?'} "
                     f"({s['model_source'] or '?'}) project={(s['project_id'] or '-')[:10]}")
    if data["hidden_dead_auto"]:
        lines.append(f"  ({data['hidden_dead_auto']} dead auto-named sessions hidden; --all-sessions shows them)")
    lines += handover_section(data["handover"])
    lines.append("CONVERSATIONS")
    for c in data["conversations"]:
        lines.append(f"  {c['id']:<20} {c['state']:<7} hops={c['hops_used']}/{c['max_hops'] * c['batches_granted']} "
                     f"peer_ext={c['peer_extensions_used']}/{c['peer_extensions']}")
    lines.append("NEEDS ATTENTION")
    lines += needs_attention_lines(data["needs_attention"])
    lines += handover_attention(data["handover"])
    lines.append("OPEN VERDICTS")
    lines += open_verdicts_lines(data["open_verdicts"], data["now"])
    lines.append("UNANSWERED")
    lines += unanswered_lines(data["unanswered"], data["now"])
    lines.append("UNDELIVERED EVENTS")
    for e in data["undelivered_events"]:
        lines.append(f"  {e['kind']} {e['conv_id'] or '-'} {e['detail'][:160]}")
    if notice:
        # MP2 revision 4: the same fact a client's one stderr line carries, so `status` alone answers it.
        lines.append("RUNNER  " + notice.split(": ", 1)[-1])
    return "\n".join(lines)


def log(data):
    out = []
    for m in data["messages"]:
        st = m["status"]
        if st == "sent":
            st += f" answered_by={m['answered_by']}" if m["reply_state"] == "answered" else f" {m['reply_state']}"
            st += " late" if m["late"] else ""
        out.append(f"--- {datetime.fromtimestamp(m['created_at']).isoformat(timespec='seconds')} msg_id={m['msg_id']} "
                   f"from={m['sender']} to={m['recipient']} model={m['sender_model'] or '?'} status={st} "
                   f"hop={m['hop'] or '-'} reply_to={m['reply_to'] or '-'}"
                   + (f" resend_of={m['resend_of']}" if m["resend_of"] else "")
                   + (" asks_verdict" if m["asks_verdict"] else "")
                   + (f" verdict={m['verdict']}" if m["verdict"] else "")
                   + (f" superseded_by={m['superseded_by']}" if m["superseded_by"] else "")
                   + (" waived" if m["waived"] else "")
                   + (f" adopted_by={m['adopted_by']}" if m["adopted_by"] else ""))
        out.append(m["body"])
    return "\n".join(out)


def inbox(data):
    out = [f"INBOX {data['name']}"]
    for b in data["blocks"]:
        out.append(f"  BLOCKED {b['conv_id']} {b['msg_id']} by {b['sender']}: send the revision with --verdict "
                   f"and wait for OK :: {b['body'][:100]!r}")
    for m in data["messages"]:
        out.append(f"  {m['conv_id']} {m['msg_id']} from={m['sender']}" + (" LATE" if m["late"] else "")
                   + (" VERDICT REQUESTED" if m["asks_verdict"] else "")
                   + f" {int((data['now'] - m['updated_at']) // 60)}m :: {m['body'][:120]!r}")
    if data["more"]:
        out.append(f"  (more: {data['more']} older; use anjir log --conv C)")
    if len(out) == 1:
        out.append("  (nothing waiting for a reply)")
    return "\n".join(out)


def standup(data):
    now = data["now"]
    proj = data["project"]
    label = "(all projects)" if data["all_projects"] else (f"(project {proj[:10]})" if proj else "(no project)")
    team = data["team"]
    lines = [f"STANDUP {team + ' ' if team else ''}{_fmt_full(data['start'])} .. {_fmt_full(now)} {label}"]
    if data["roster_warning"]:
        lines.append(data["roster_warning"])
    lines.append("TEAM")
    lines += team_lines(data["members"])
    if data["messages"]:
        lines.append("CONVERSATIONS")
        lines += conversation_lines(data["conversations"], now)
    lines.append("NEEDS ATTENTION")
    items = (needs_attention_lines(data["needs_attention"]) + open_verdicts_lines(data["open_verdicts"], now)
             + unanswered_lines(data["unanswered"], now))
    if data["venv_broken_at"]:
        items.append(f"  venv was broken (hooks and gate skipped), noticed {_fmt_full(data['venv_broken_at'])}")
    lines += items if items else ["  (none)"]
    if data["messages"]:
        t = data["totals"]
        lines.append("TOTALS")
        lines.append(f"  messages {data['messages']}  notices {t['notices']}  verdicts ok {t['verdicts_ok']} "
                     f"blocking {t['verdicts_blocking']}")
    else:
        lines.append("nothing happened in this window")
    return "\n".join(lines)
