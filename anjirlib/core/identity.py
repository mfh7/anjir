"""Caller identity (foundation spec AD3/AD8): resolved once at the edge and passed to operations as data.
Operations never read the environment, cwd or tty themselves."""
import anjirlib.core.sessions as sessions


def from_env(conn, env):
    """A harness session, as whoami/_caller_row resolve it (CODEX_THREAD_ID first, then
    CLAUDE_CODE_SESSION_ID, then PI_SESSION_ID (Pi last: an inherited PI_SESSION_ID never overrides an
    inner harness)); else the plain terminal.
    'terminal' is not 'user': nothing here proves a human (AD8). §3.5: the returned `name` is the party key."""
    tid, sid, pid = env.get("CODEX_THREAD_ID"), env.get("CLAUDE_CODE_SESSION_ID"), env.get("PI_SESSION_ID")
    for harness, nid in (("codex", tid), ("claude", sid), ("pi", pid)):
        if nid:
            row = sessions.session_by_native(conn, harness, nid)
            if row is not None:
                return {"principal": "session", "harness": harness, "native_id": nid, "name": row["name"]}
    if tid or sid or pid:
        harness, nid = ("codex", tid) if tid else (("claude", sid) if sid else ("pi", pid))
        return {"principal": "session", "harness": harness, "native_id": nid, "name": None}
    return {"principal": "terminal"}


def http_agent():
    """Anyone holding the disk read token: a local agent at best, never the user (AD8)."""
    return {"principal": "agent_http"}
