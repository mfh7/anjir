"""Message envelope and reply/verdict parsing (spec §6, foundation F3): pure helpers, no persistence."""
import re
import uuid


# ---------- envelope and replies (spec §6) ----------
REPLY_RE = re.compile(r"^\s*\[reply_to=(?P<ids>[A-Za-z0-9_.,-]+)\]\s*")
def new_msg_id():
    return "m-" + uuid.uuid4().hex[:12]
def build_envelope(conv_id, msg_id, sender, model, tier, hop, cap, reply_to, resend_of=None, fyi=False, verdict=False,
                   harness="codex"):
    head = (f"[anjir conv={conv_id} msg_id={msg_id} from={sender} model={model or 'unknown'} "
            f"tier={tier or 'unknown'} hop={hop}/{cap} reply_to={','.join(reply_to) if reply_to else '-'}"
            + (f" resend_of={resend_of}" if resend_of else "") + (" expects_reply=no" if fyi else "") + (" verdict=required" if verdict else "") + "]")
    how = (f"Reply with `anjir send --conv {conv_id} --to {sender} --reply-to {msg_id} TEXT` (Claude), or "
           f"`anjir outbox-write --conv {conv_id} --to {sender} --reply-to {msg_id} TEXT` or a final answer "
           f"starting with [reply_to={msg_id}] (Codex). Never write to a socket or run `codex queue` yourself. "
           "Never retry. Never open a new conversation to continue one that hit its hop cap.")
    if harness == "codex":  # gap G-3: only a Codex recipient has a delivery report
        how += (" Codex: delivery results of your outbox appear in .anjir/delivery/$CODEX_THREAD_ID.json after "
                "your turn ends; after handling them, rename it to $CODEX_THREAD_ID.json.read.")
    if fyi:  # gap G-1
        how += " The sender expects no reply (FYI)."
    if verdict:  # B2b §3
        how += " Your reply must start with `OK` or `blocking: <reason>`; anjir rejects any other reply to this message."
    if hop >= cap:
        how += (f" This is hop {hop}/{cap}: a reply will not be delivered unless you first request an extension "
                "(`anjir extend --conv ID --reason R`, or an outbox file with kind=extend).")
    return head + "\n" + how
def parse_reply_header(text):
    text = text or ""
    m = REPLY_RE.match(text)
    if not m:
        return [], text
    return [i for i in m.group("ids").split(",") if i], text[m.end():]

VERDICT_RE = re.compile(r"^(?:\*\*\s*)?(?:(?P<ok>ok)(?=$|[\s.,:*])|(?P<blocking>blocking)\s*(?:\*\*)?\s*:)", re.I)
NOT_BLOCKING = re.compile(r"\s*(?:\*\*)?\s*(?:none|nothing|no|n/?a|0|-)(?![\w])", re.I)
BLOCKING_ANYWHERE = re.compile(r"\bblocking\s*(?:\*\*)?\s*:", re.I)
def parse_verdict(text):
    """B2b §3: 'ok' or 'blocking' from the start of a reply, else None. Synonyms are not verdicts; `blocking` needs
    its colon, so prose such as "blocking I/O" never opens a block. OK must end at whitespace or . , : * (not "OK?",
    "Ok-ish", "OK—no"), and a first line that also says "blocking:" is ambiguous, so it has no verdict (Fable B-2)."""
    body = parse_reply_header(text)[1].lstrip()
    m = VERDICT_RE.match(body)
    if m is None:
        return None
    if m.group("ok"):
        return None if BLOCKING_ANYWHERE.search(body.split("\n", 1)[0]) else "ok"
    if NOT_BLOCKING.match(body[m.end():]):  # B2b review #2: "Blocking: none" is a common way to say "no blockers"
        return None
    return "blocking"


def envelope_header(conv_id, msg_id):
    """B2a §4: the only text that identifies a delivery line. The trailing space stops m-1 matching m-10."""
    return f"[anjir conv={conv_id} msg_id={msg_id} "
