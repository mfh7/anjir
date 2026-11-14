# ANJIR wrapper v1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the `anjir` CLI so Claude Code and Codex sessions can message each other directly. Each message carries a harness-verified model label, stays within a hop budget, and leaves a verbatim, durable record.

**Architecture:** There is one Python stdlib file, `anjir/anjir.py`, plus one test file. State lives in a global SQLite database (`~/.anjir/state.db`, or `$ANJIR_DB`) in WAL mode.
- Delivery goes through two adapters: `claude` (writes to the inbox socket) and `codex` (runs `codex queue`).
- Codex replies and Codex-initiated messages flow through the Codex `Stop` hook (`anjir codex-stop`), which runs outside the sandbox.
- Codex models only write outbox files.

**Tech Stack:** Python 3.14 (`/opt/homebrew/bin/python3`), stdlib only (`sqlite3`, `json`, `socket`, `subprocess`, `argparse`, `unittest`).

**Spec:** `docs/superpowers/specs/2026-09-22-anjir-wrapper-v1-design.md` (rev 2, approved by Fable, commit `ad12b5e`)

## Global Constraints

- Stdlib only. No third-party packages.
- Defaults: `max_hops` = 6, `peer_extensions` = 1. Cap = `max_hops × batches_granted`.
- Envelope first line: `[anjir conv=<id> msg_id=<id> from=<name> model=<label> tier=<tier|unknown> hop=<n>/<cap> reply_to=<ids|->]`. The wrapper writes it, never a model.
- Delivery uses two short transactions (reserve, then finish). No database lock is held during a socket write or subprocess call.
- `codex-stop` always exits 0, and its errors go to `events`.
- `--by-user` works only when `sys.stdin.isatty()` is true and no harness environment markers are present. Otherwise it exits 4.
- Exit codes: 0 ok, 1 error, 2 bad input (unknown session, conversation, or scope), 3 hop cap reached, 4 `--by-user` refused, 5 peer extensions used up.
- Model labels come from the harness: the Claude transcript `message.model` (found via `CLAUDE_CODE_SESSION_ID`), the Codex `turn_context.model`, or the Codex Stop payload `model`.
- Tests: `cd anjir && python3 -m unittest -v test_anjir`. Every task leaves all tests green.
- Codex sandbox writes are never assumed. Codex models only write files under `<cwd>/.anjir/outbox/`.

**Verified environment facts used by this plan** (checked 2026-09-22):
- Claude Bash has `CLAUDE_CODE_SESSION_ID`, `CLAUDE_PID`, and `CLAUDE_CODE_MESSAGING_SOCKET` set. The transcript is `~/.claude/projects/*/<CLAUDE_CODE_SESSION_ID>.jsonl`, and assistant lines have `.message.model`. For example, this session reads `claude-opus-5`.
- Codex rollouts live at `~/.codex/sessions/YYYY/MM/DD/rollout-<ts>-<thread-uuid>.jsonl`. Turn-context lines are `{"type":"turn_context","payload":{"model":...,"turn_id":...}}`. Events are `{"type":"event_msg","payload":{"type":"task_started","turn_id":...}}`, each line with a top-level ISO `timestamp`.
- The Stop hook payload keys are `cwd`, `hook_event_name`, `last_assistant_message`, `model`, `permission_mode`, `session_id`, `stop_hook_active`, `transcript_path` (null in `exec --ephemeral`), and `turn_id`.

## File Structure

- `anjir/anjir.py`: the whole CLI. It has these sections, in order: db and schema, conversations and hops, envelope and replies, adapters, sessions and send, outbox and codex-stop, CLI.
- `anjir/test_anjir.py`: unittest suite using a temporary database and fake adapters.
- `anjir/README.md`: a one-page usage guide, written in Task 7.

## Tier per task

Execution tier per task, following global CLAUDE.md:

| Task | Tier | Why |
|---|---|---|
| 1 DB layer | Sonnet | small but foundational |
| 2 Hops and extensions | Opus | atomicity and cap logic |
| 3 Envelope and replies | Sonnet | parsing plus validation |
| 4 Adapters | Sonnet | IO glue |
| 5 Sessions and send | Opus | two-transaction flow, scope, retry |
| 6 Outbox and codex-stop | Opus | turn window, recovery |
| 7 CLI and README | Sonnet | wiring |
| 8 Setup and hands-on checks | Opus + user permission | global config, real harnesses |

After all tasks, one batch review by Opus (logic-dominant), per global CLAUDE.md.

---

### Task 1: DB layer, schema, events, project id

**Files:**
- Create: `anjir/anjir.py`
- Create: `anjir/test_anjir.py`

**Interfaces:**
- Produces:
  - `class AnjirError(Exception)` with attribute `code: int`
  - `connect(path: str | None = None, readonly: bool = False) -> sqlite3.Connection` (row_factory `sqlite3.Row`, autocommit mode). A read-only open that cannot create the WAL `-shm` file (Codex sandbox, U4) falls back to `immutable=1`.
  - `tx(conn)` (context manager, `BEGIN IMMEDIATE`, then COMMIT, or ROLLBACK on exception)
  - `event(conn, kind: str, conv_id=None, msg_id=None, **detail) -> None`
  - `project_id(cwd: str) -> str | None`

- [ ] **Step 1: Write the failing test**

```python
# anjir/test_anjir.py
import json, os, socket, sqlite3, subprocess, sys, tempfile, threading, time, unittest
from datetime import datetime
sys.path.insert(0, os.path.dirname(__file__))
import anjir


class Base(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = os.path.join(self.tmp.name, "state.db")
        self.conn = anjir.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()


class TestDb(Base):
    def test_schema_and_wal(self):
        tables = {r[0] for r in self.conn.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        self.assertTrue({"sessions", "conversations", "messages", "events"} <= tables)
        self.assertEqual(self.conn.execute("PRAGMA journal_mode").fetchone()[0], "wal")

    def test_tx_rolls_back_on_error(self):
        with self.assertRaises(RuntimeError):
            with anjir.tx(self.conn):
                anjir.event(self.conn, "x")
                raise RuntimeError("boom")
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0], 0)

    def test_event_detail_is_json(self):
        with anjir.tx(self.conn):
            anjir.event(self.conn, "k", "c1", "m1", a=1)
        row = self.conn.execute("SELECT * FROM events").fetchone()
        self.assertEqual((row["kind"], row["conv_id"], row["msg_id"]), ("k", "c1", "m1"))
        self.assertEqual(json.loads(row["detail"]), {"a": 1})

    def test_readonly_connection_cannot_write(self):
        ro = anjir.connect(self.db, readonly=True)
        with self.assertRaises(sqlite3.OperationalError):
            ro.execute("INSERT INTO events(kind) VALUES('x')")
        ro.close()

    def test_readonly_falls_back_to_immutable(self):
        self.conn.close()
        os.chmod(self.tmp.name, 0o555)  # like the Codex sandbox: no -shm/-wal can be created
        try:
            ro = anjir.connect(self.db, readonly=True)
            self.assertEqual(ro.execute("SELECT COUNT(*) FROM events").fetchone()[0], 0)
            ro.close()
        finally:
            os.chmod(self.tmp.name, 0o755)
            self.conn = anjir.connect(self.db)

    def test_project_id(self):
        repo = os.path.join(self.tmp.name, "r")
        os.makedirs(repo)
        run = lambda *a: subprocess.run(["git", "-C", repo, *a], check=True, capture_output=True)
        run("init", "-q")
        run("-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "root")
        root = subprocess.run(["git", "-C", repo, "rev-list", "--max-parents=0", "HEAD"],
                              capture_output=True, text=True).stdout.strip()
        self.assertEqual(anjir.project_id(repo), root)
        self.assertIsNone(anjir.project_id(self.tmp.name))


if __name__ == "__main__":
    unittest.main()
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: FAIL with `ModuleNotFoundError: No module named 'anjir'`

- [ ] **Step 3: Write minimal implementation**

```python
#!/usr/bin/env python3
"""anjir: cross-session messaging between Claude Code and Codex sessions (ANJIR wrapper v1).

Spec: docs/superpowers/specs/2026-09-22-anjir-wrapper-v1-design.md
"""
import argparse, contextlib, glob, json, os, re, socket, sqlite3, subprocess, sys, time, uuid
from datetime import datetime

SCHEMA = """
CREATE TABLE IF NOT EXISTS sessions(
  name TEXT PRIMARY KEY, harness TEXT NOT NULL, native_id TEXT NOT NULL, socket TEXT, cwd TEXT,
  project_id TEXT, last_model TEXT, model_source TEXT, tier TEXT, last_seen REAL,
  UNIQUE(harness, native_id));
CREATE TABLE IF NOT EXISTS conversations(
  id TEXT PRIMARY KEY, project_id TEXT, cross_project INTEGER NOT NULL DEFAULT 0,
  max_hops INTEGER NOT NULL DEFAULT 6, peer_extensions INTEGER NOT NULL DEFAULT 1,
  hops_used INTEGER NOT NULL DEFAULT 0, batches_granted INTEGER NOT NULL DEFAULT 1,
  peer_extensions_used INTEGER NOT NULL DEFAULT 0, state TEXT NOT NULL DEFAULT 'open', created_at REAL);
CREATE TABLE IF NOT EXISTS messages(
  msg_id TEXT NOT NULL, recipient TEXT NOT NULL, conv_id TEXT NOT NULL, sender TEXT NOT NULL,
  sender_model TEXT, sender_tier TEXT, reply_to TEXT, body TEXT NOT NULL, status TEXT NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0, error TEXT, answered_by TEXT, hop INTEGER, created_at REAL, updated_at REAL,
  PRIMARY KEY(msg_id, recipient));
CREATE TABLE IF NOT EXISTS events(
  id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT, msg_id TEXT, detail TEXT);
"""


class AnjirError(Exception):
    def __init__(self, msg, code=1):
        super().__init__(msg)
        self.code = code


def db_path():
    return os.environ.get("ANJIR_DB", os.path.expanduser("~/.anjir/state.db"))


def connect(path=None, readonly=False):
    path = path or db_path()
    if readonly:
        conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True, timeout=10, isolation_level=None)
        try:
            conn.execute("SELECT 1 FROM sqlite_master LIMIT 1")
        except sqlite3.OperationalError:  # WAL db in a dir we cannot write (Codex sandbox, U4)
            conn.close()
            conn = sqlite3.connect(f"file:{path}?mode=ro&immutable=1", uri=True, timeout=10, isolation_level=None)
    else:
        os.makedirs(os.path.dirname(path), exist_ok=True)
        conn = sqlite3.connect(path, timeout=10, isolation_level=None)
        conn.execute("PRAGMA journal_mode=WAL")
        conn.executescript(SCHEMA)
    conn.row_factory = sqlite3.Row
    return conn


@contextlib.contextmanager
def tx(conn):
    conn.execute("BEGIN IMMEDIATE")
    try:
        yield
    except BaseException:
        conn.execute("ROLLBACK")
        raise
    conn.execute("COMMIT")


def event(conn, kind, conv_id=None, msg_id=None, **detail):
    conn.execute("INSERT INTO events(at, kind, conv_id, msg_id, detail) VALUES(?,?,?,?,?)",
                 (time.time(), kind, conv_id, msg_id, json.dumps(detail, ensure_ascii=False)))


def project_id(cwd):
    """Git root-commit sha of cwd (lowest sha if several roots), or None outside a repo."""
    try:
        out = subprocess.run(["git", "-C", cwd, "rev-list", "--max-parents=0", "HEAD"],
                             capture_output=True, text=True, timeout=10)
    except (OSError, subprocess.TimeoutExpired):
        return None
    roots = sorted(out.stdout.split()) if out.returncode == 0 else []
    return roots[0] if roots else None
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: 6 tests, OK

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): db layer, schema, events, project id"
```

---

### Task 2: Conversations, hop reservation, extensions

**Files:**
- Modify: `anjir/anjir.py` (append the section after `project_id`)
- Test: `anjir/test_anjir.py` (append the class before `if __name__`)

**Interfaces:**
- Consumes: `connect`, `tx`, `event`, `AnjirError` (Task 1)
- Produces:
  - `open_conversation(conn, conv_id, project, cross_project=False, max_hops=6, peer_extensions=1) -> None`
  - `get_conv(conn, conv_id) -> sqlite3.Row` (raises `AnjirError(code=2)` if unknown)
  - `reserve(conn, conv_id, msg_id, sender, recipient, body, reply_to, sender_model, sender_tier) -> tuple[str, int, int]`, where status is one of `reserved|capped|duplicate|unknown`, plus `(hop, cap)`
  - `finish(conn, conv_id, msg_id, recipient, ok: bool, error: str | None) -> None`
  - `extend(conn, conv_id, reason, by_user=False, isatty=None, env=None) -> int` (returns the new cap)
  - `HARNESS_ENV_MARKERS: tuple[str, ...]`, `by_user_allowed(isatty=None, env=None) -> bool` (shared by `extend` and the CLI pre-check)
  - `STALE_RESERVED = 300`, `mark_stale_reserved(conn, now=None) -> None` (turns `reserved` rows older than 300 s into `unknown`; spec §7)
  - `messages.hop` stores the hop number of each reserved message; `log` prints it.

- [ ] **Step 1: Write the failing test**

```python
class TestHops(Base):
    def setUp(self):
        super().setUp()
        anjir.open_conversation(self.conn, "c1", "p1", max_hops=3)

    def res(self, mid, rcpt="b"):
        return anjir.reserve(self.conn, "c1", mid, "a", rcpt, "body", None, "m", None)

    def test_reserve_until_cap(self):
        self.assertEqual([self.res(f"m{i}")[0] for i in range(4)], ["reserved"] * 3 + ["capped"])
        row = self.conn.execute("SELECT status, body FROM messages WHERE msg_id='m3'").fetchone()
        self.assertEqual((row["status"], row["body"]), ("capped", "body"))
        self.assertEqual(anjir.get_conv(self.conn, "c1")["state"], "capped")

    def test_unknown_conversation(self):
        with self.assertRaises(anjir.AnjirError) as e:
            anjir.reserve(self.conn, "nope", "m", "a", "b", "x", None, None, None)
        self.assertEqual(e.exception.code, 2)

    def test_duplicate_and_unknown(self):
        self.res("m1")
        self.assertEqual(self.res("m1")[0], "unknown")  # reserved row found again: crash window
        self.res("m2")
        anjir.finish(self.conn, "c1", "m2", "b", True, None)
        self.assertEqual(self.res("m2")[0], "duplicate")

    def test_concurrent_reserve_never_exceeds_cap(self):
        results = []
        def worker(n):
            c = anjir.connect(self.db)
            for i in range(5):
                results.append(anjir.reserve(c, "c1", f"t{n}-{i}", "a", "b", "x", None, None, None)[0])
            c.close()
        threads = [threading.Thread(target=worker, args=(n,)) for n in range(4)]
        [t.start() for t in threads]
        [t.join() for t in threads]
        self.assertEqual(results.count("reserved"), 3)
        self.assertEqual(anjir.get_conv(self.conn, "c1")["hops_used"], 3)

    def test_stale_reserved_becomes_unknown(self):
        self.res("m1")
        self.conn.execute("UPDATE messages SET updated_at=? WHERE msg_id='m1'", (time.time() - 400,))
        anjir.mark_stale_reserved(self.conn)
        self.assertEqual(self.conn.execute("SELECT status FROM messages WHERE msg_id='m1'").fetchone()[0], "unknown")
        self.assertEqual(anjir.get_conv(self.conn, "c1")["hops_used"], 1)  # hop stays consumed

    def test_peer_extension_once(self):
        for i in range(3):
            self.res(f"m{i}")
        self.assertEqual(anjir.extend(self.conn, "c1", "blocking: x", isatty=False, env={}), 6)
        self.assertEqual(self.res("m9")[0], "reserved")
        with self.assertRaises(anjir.AnjirError) as e:
            anjir.extend(self.conn, "c1", "again", isatty=False, env={})
        self.assertEqual(e.exception.code, 5)

    def test_extend_requires_reason(self):
        with self.assertRaises(anjir.AnjirError) as e:
            anjir.extend(self.conn, "c1", "  ", isatty=False, env={})
        self.assertEqual(e.exception.code, 2)

    def test_by_user_needs_tty_and_no_harness_env(self):
        for isatty, env in [(False, {}), (True, {"CLAUDE_CODE_MESSAGING_SOCKET": "/x"})]:
            with self.assertRaises(anjir.AnjirError) as e:
                anjir.extend(self.conn, "c1", "user", by_user=True, isatty=isatty, env=env)
            self.assertEqual(e.exception.code, 4)
        kinds = [r[0] for r in self.conn.execute("SELECT kind FROM events")]
        self.assertEqual(kinds.count("extend_refused_not_tty"), 2)
        self.assertEqual(anjir.extend(self.conn, "c1", "user", by_user=True, isatty=True, env={}), 6)
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: FAIL with `AttributeError: module 'anjir' has no attribute 'open_conversation'`

- [ ] **Step 3: Write minimal implementation**

```python
# ---------- conversations and hops (spec §6, §7) ----------
HARNESS_ENV_MARKERS = ("CLAUDE_CODE_MESSAGING_SOCKET", "CLAUDE_CODE_SESSION_ID", "CODEX_SANDBOX",
                       "CODEX_THREAD_ID")  # ponytail: Codex markers unverified; hands-on check 3 confirms
STALE_RESERVED = 300  # seconds; a reserved row older than this is a crash window (spec §7)


def by_user_allowed(isatty=None, env=None):
    isatty = sys.stdin.isatty() if isatty is None else isatty
    env = os.environ if env is None else env
    return bool(isatty) and not any(k in env for k in HARNESS_ENV_MARKERS)


def open_conversation(conn, conv_id, project, cross_project=False, max_hops=6, peer_extensions=1):
    with tx(conn):
        if conn.execute("SELECT 1 FROM conversations WHERE id=?", (conv_id,)).fetchone():
            raise AnjirError(f"conversation {conv_id} already exists", 2)
        conn.execute("INSERT INTO conversations(id, project_id, cross_project, max_hops, peer_extensions,"
                     " created_at) VALUES(?,?,?,?,?,?)",
                     (conv_id, project, int(cross_project), max_hops, peer_extensions, time.time()))
        event(conn, "conv_open", conv_id, project=project, cross_project=bool(cross_project))


def get_conv(conn, conv_id):
    row = conn.execute("SELECT * FROM conversations WHERE id=?", (conv_id,)).fetchone()
    if row is None:
        raise AnjirError(f"unknown conversation {conv_id}; start it with --new", 2)
    return row


def _put_message(conn, msg_id, recipient, conv_id, sender, body, reply_to, model, tier, status, attempts, hop=None):
    now = time.time()
    conn.execute("INSERT OR REPLACE INTO messages(msg_id, recipient, conv_id, sender, sender_model, sender_tier,"
                 " reply_to, body, status, attempts, hop, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)",
                 (msg_id, recipient, conv_id, sender, model, tier, reply_to, body, status, attempts, hop, now, now))


def mark_stale_reserved(conn, now=None):
    """Spec §7: a reserved row left by a crash becomes unknown. It is never resent, and its hop stays used."""
    now = time.time() if now is None else now
    with tx(conn):
        for r in conn.execute("SELECT conv_id, msg_id, recipient FROM messages WHERE status='reserved'"
                              " AND updated_at<?", (now - STALE_RESERVED,)).fetchall():
            conn.execute("UPDATE messages SET status='unknown', updated_at=? WHERE msg_id=? AND recipient=?",
                         (now, r["msg_id"], r["recipient"]))
            event(conn, "unknown", r["conv_id"], r["msg_id"], recipient=r["recipient"], stale=True)


def reserve(conn, conv_id, msg_id, sender, recipient, body, reply_to, sender_model, sender_tier):
    """Transaction A of spec §7. Returns (status, hop, cap)."""
    with tx(conn):
        conv = get_conv(conn, conv_id)
        cap = conv["max_hops"] * conv["batches_granted"]
        row = conn.execute("SELECT status, attempts FROM messages WHERE msg_id=? AND recipient=?",
                           (msg_id, recipient)).fetchone()
        if row and row["status"] == "sent":
            event(conn, "duplicate", conv_id, msg_id, recipient=recipient)
            return "duplicate", conv["hops_used"], cap
        if row and row["status"] == "reserved":
            conn.execute("UPDATE messages SET status='unknown', updated_at=? WHERE msg_id=? AND recipient=?",
                         (time.time(), msg_id, recipient))
            event(conn, "unknown", conv_id, msg_id, recipient=recipient)
            return "unknown", conv["hops_used"], cap
        attempts = (row["attempts"] if row else 0) + 1
        if conv["hops_used"] >= cap:
            _put_message(conn, msg_id, recipient, conv_id, sender, body, reply_to, sender_model, sender_tier,
                         "capped", attempts)
            conn.execute("UPDATE conversations SET state='capped' WHERE id=?", (conv_id,))
            event(conn, "capped", conv_id, msg_id, recipient=recipient, cap=cap)
            return "capped", conv["hops_used"], cap
        hop = conv["hops_used"] + 1
        conn.execute("UPDATE conversations SET hops_used=? WHERE id=?", (hop, conv_id))
        _put_message(conn, msg_id, recipient, conv_id, sender, body, reply_to, sender_model, sender_tier,
                     "reserved", attempts, hop)
        event(conn, "reserved", conv_id, msg_id, recipient=recipient, hop=hop, cap=cap)
        return "reserved", hop, cap


def finish(conn, conv_id, msg_id, recipient, ok, error):
    """Transaction B of spec §7."""
    with tx(conn):
        conn.execute("UPDATE messages SET status=?, error=?, updated_at=? WHERE msg_id=? AND recipient=?",
                     ("sent" if ok else "failed", error, time.time(), msg_id, recipient))
        event(conn, "sent" if ok else "failed", conv_id, msg_id, recipient=recipient, error=error)


def extend(conn, conv_id, reason, by_user=False, isatty=None, env=None):
    if not reason.strip():
        raise AnjirError("--reason is required", 2)
    refused = None
    with tx(conn):
        conv = get_conv(conn, conv_id)
        if by_user and not by_user_allowed(isatty, env):
            event(conn, "extend_refused_not_tty", conv_id, reason=reason)
            refused = AnjirError("--by-user only works from the user's own terminal", 4)
        elif not by_user and conv["peer_extensions_used"] >= conv["peer_extensions"]:
            event(conn, "extend_refused_peer_limit", conv_id, reason=reason)
            refused = AnjirError("peer extensions used up; the user must extend with --by-user", 5)
        else:
            conn.execute("UPDATE conversations SET batches_granted=batches_granted+1, state='open',"
                         " peer_extensions_used=peer_extensions_used+? WHERE id=?",
                         (0 if by_user else 1, conv_id))
            tty = os.ttyname(0) if by_user and sys.stdin.isatty() else None
            event(conn, "extend", conv_id, reason=reason, by_user=by_user, tty=tty)
    if refused:
        raise refused
    conv = get_conv(conn, conv_id)
    return conv["max_hops"] * conv["batches_granted"]
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: 14 tests, OK

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): conversations, atomic hop reservation, extensions"
```

---

### Task 3: Envelope, reply header, reply claiming

**Files:**
- Modify: `anjir/anjir.py` (append)
- Test: `anjir/test_anjir.py` (append class)

**Interfaces:**
- Consumes: `tx`, `event`, `reserve`, `finish`, `open_conversation` (Tasks 1–2)
- Produces:
  - `new_msg_id() -> str` (`"m-" + 12 hex`)
  - `build_envelope(conv_id, msg_id, sender, model, tier, hop, cap, reply_to: list[str]) -> str` (two lines, no trailing newline)
  - `parse_reply_header(text: str) -> tuple[list[str], str]`
  - `claim_replies(conn, ids: list[str], replier: str, answer_msg_id: str) -> tuple[list[dict], list[str]]`, returning `(valid rows as {"msg_id","conv_id","sender"}, invalid ids)`

- [ ] **Step 1: Write the failing test**

```python
class TestEnvelope(Base):
    def test_envelope_fields_and_last_hop_warning(self):
        env = anjir.build_envelope("c1", "m-1", "cc", "claude-opus-5", None, 6, 6, ["m-0"])
        first, second = env.split("\n")
        self.assertEqual(first, "[anjir conv=c1 msg_id=m-1 from=cc model=claude-opus-5 tier=unknown hop=6/6 reply_to=m-0]")
        self.assertIn("--reply-to m-1", second)
        self.assertIn("Never retry", second)
        self.assertIn("hop 6/6", second)
        self.assertNotIn("hop 1/6:", anjir.build_envelope("c1", "m", "cc", None, None, 1, 6, []))

    def test_parse_reply_header(self):
        self.assertEqual(anjir.parse_reply_header("[reply_to=m-1,m-2]  answer"), (["m-1", "m-2"], "answer"))
        self.assertEqual(anjir.parse_reply_header("no header"), ([], "no header"))
        self.assertEqual(anjir.parse_reply_header(None), ([], ""))

    def test_claim_replies(self):
        anjir.open_conversation(self.conn, "c1", "p")
        for mid, rcpt in [("m-a", "codex"), ("m-b", "other")]:
            anjir.reserve(self.conn, "c1", mid, "cc", rcpt, "q", None, None, None)
            anjir.finish(self.conn, "c1", mid, rcpt, True, None)
        valid, invalid = anjir.claim_replies(self.conn, ["m-a", "m-b", "m-x"], "codex", "m-r")
        self.assertEqual(valid, [{"msg_id": "m-a", "conv_id": "c1", "sender": "cc"}])
        self.assertEqual(invalid, ["m-b", "m-x"])
        self.assertEqual(anjir.claim_replies(self.conn, ["m-a"], "codex", "m-r2")[1], ["m-a"])  # already answered
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: FAIL with `AttributeError: module 'anjir' has no attribute 'build_envelope'`

- [ ] **Step 3: Write minimal implementation**

```python
# ---------- envelope and replies (spec §6) ----------
REPLY_RE = re.compile(r"^\s*\[reply_to=(?P<ids>[A-Za-z0-9_.,-]+)\]\s*")


def new_msg_id():
    return "m-" + uuid.uuid4().hex[:12]


def build_envelope(conv_id, msg_id, sender, model, tier, hop, cap, reply_to):
    head = (f"[anjir conv={conv_id} msg_id={msg_id} from={sender} model={model or 'unknown'} "
            f"tier={tier or 'unknown'} hop={hop}/{cap} reply_to={','.join(reply_to) if reply_to else '-'}]")
    how = (f"Reply with `anjir send --conv {conv_id} --to {sender} --reply-to {msg_id} TEXT` (Claude), or "
           f"`anjir outbox-write --conv {conv_id} --to {sender} --reply-to {msg_id} TEXT` or a final answer "
           f"starting with [reply_to={msg_id}] (Codex). Never write to a socket or run `codex queue` yourself. "
           "Never retry.")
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


def claim_replies(conn, ids, replier, answer_msg_id):
    """Spec §6: a reply id is valid if status='sent', recipient=replier, answered_by IS NULL."""
    valid, invalid = [], []
    with tx(conn):
        for i in ids:
            r = conn.execute("SELECT msg_id, conv_id, sender FROM messages WHERE msg_id=? AND recipient=?"
                             " AND status='sent' AND answered_by IS NULL", (i, replier)).fetchone()
            if r is None:
                invalid.append(i)
                continue
            conn.execute("UPDATE messages SET answered_by=?, updated_at=? WHERE msg_id=? AND recipient=?",
                         (answer_msg_id, time.time(), i, replier))
            valid.append(dict(r))
    return valid, invalid
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: 17 tests, OK

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): envelope, reply header parsing, reply claiming"
```

---

### Task 4: Harness adapters (claude, codex)

**Files:**
- Modify: `anjir/anjir.py` (append)
- Test: `anjir/test_anjir.py` (append class)

**Interfaces:**
- Consumes: `AnjirError` (Task 1)
- Produces:
  - `class Claude` and `class Codex`, each with static methods `deliver(session, text)`, `is_alive(session) -> bool`, `current_model(session) -> str | None`. `session` is a mapping with `native_id` and `socket`.
  - `Codex.rollout(thread) -> str | None`
  - `Codex.turn_started_at(thread, turn_id) -> float | None` (epoch seconds)
  - `Claude.transcript(session_id) -> str | None`
  - `ADAPTERS = {"claude": Claude, "codex": Codex}`
  - Every glob root comes from `CLAUDE_HOME` (default `~/.claude`) and `CODEX_HOME` (default `~/.codex`), so tests can point them at a temp dir.

- [ ] **Step 1: Write the failing test**

```python
class TestAdapters(Base):
    def setUp(self):
        super().setUp()
        os.environ["CLAUDE_HOME"] = os.path.join(self.tmp.name, "claude")
        os.environ["CODEX_HOME"] = os.path.join(self.tmp.name, "codex")

    def tearDown(self):
        os.environ.pop("CLAUDE_HOME")
        os.environ.pop("CODEX_HOME")
        super().tearDown()

    def write(self, path, objs):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w") as f:
            f.write("\n".join(json.dumps(o) for o in objs) + "\n")

    def test_claude_model_from_transcript(self):
        self.write(os.path.join(os.environ["CLAUDE_HOME"], "projects", "-x", "sid1.jsonl"),
                   [{"type": "assistant", "message": {"model": "claude-sonnet-5"}},
                    {"type": "assistant", "message": {"model": "<synthetic>"}},
                    {"type": "assistant", "message": {"model": "claude-opus-5"}},
                    {"type": "user", "message": {}}])
        self.assertEqual(anjir.Claude.current_model({"native_id": "sid1"}), "claude-opus-5")
        self.assertIsNone(anjir.Claude.current_model({"native_id": "none"}))

    def test_codex_model_and_turn_start(self):
        tid = "01a0c6d4-dd40-7472-85b5-d6294e240f66"
        self.write(os.path.join(os.environ["CODEX_HOME"], "sessions", "2026", "09", "22", f"rollout-x-{tid}.jsonl"),
                   [{"timestamp": "2026-09-22T02:09:20.000Z", "type": "event_msg",
                     "payload": {"type": "task_started", "turn_id": "t1"}},
                    {"type": "turn_context", "payload": {"model": "gpt-5.6-terra", "turn_id": "t1"}}])
        self.assertEqual(anjir.Codex.current_model({"native_id": tid}), "gpt-5.6-terra")
        started = anjir.Codex.turn_started_at(tid, "t1")
        self.assertAlmostEqual(started, datetime.fromisoformat("2026-09-22T02:09:20+00:00").timestamp())
        self.assertIsNone(anjir.Codex.turn_started_at(tid, "t2"))

    def test_claude_deliver_over_socket(self):
        path = os.path.join("/tmp", f"anjir-test-{os.getpid()}.sock")  # short path: AF_UNIX limit ~104 bytes
        srv = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        srv.bind(path)
        srv.listen(1)
        got = []
        t = threading.Thread(target=lambda: got.append(srv.accept()[0].recv(65536)))
        t.start()
        s = {"native_id": "x", "socket": path}
        self.assertTrue(anjir.Claude.is_alive(s))
        anjir.Claude.deliver(s, "hello")
        t.join(5)
        srv.close()
        os.unlink(path)
        self.assertEqual(json.loads(got[0]), {"type": "user", "message": {"role": "user", "content": "hello"}})
        self.assertFalse(anjir.Claude.is_alive(s))

    def test_codex_deliver_timeout_is_anjir_error(self):
        def boom(*a, **k):
            raise subprocess.TimeoutExpired(a[0], k.get("timeout"))
        orig, anjir.subprocess.run = anjir.subprocess.run, boom
        try:
            with self.assertRaises(anjir.AnjirError):
                anjir.Codex.deliver({"native_id": "x", "socket": None}, "hi")
        finally:
            anjir.subprocess.run = orig
```


- [ ] **Step 2: Run test to verify it fails**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: FAIL with `AttributeError: module 'anjir' has no attribute 'Claude'`

- [ ] **Step 3: Write minimal implementation**

```python
# ---------- adapters (spec §4) ----------
def _home(var, default):
    return os.environ.get(var) or os.path.expanduser(default)


def _newest(pattern):
    hits = glob.glob(pattern, recursive=True)
    return max(hits, key=os.path.getmtime) if hits else None


def _scan_back(path, pick):
    """First truthy pick(obj) scanning a JSONL file from the end."""
    try:
        with open(path, encoding="utf-8") as f:
            lines = f.read().splitlines()
    except (OSError, TypeError):
        return None
    for line in reversed(lines):
        try:
            v = pick(json.loads(line))
        except (ValueError, AttributeError, TypeError, KeyError):
            continue
        if v:
            return v
    return None


class Claude:
    @staticmethod
    def transcript(session_id):
        return _newest(os.path.join(_home("CLAUDE_HOME", "~/.claude"), "projects", "*", f"{session_id}.jsonl"))

    @staticmethod
    def current_model(s):
        def pick(o):
            m = o.get("type") == "assistant" and o["message"].get("model")
            return m if m and not m.startswith("<") else None
        return _scan_back(Claude.transcript(s["native_id"]), pick)

    @staticmethod
    def is_alive(s):
        return bool(s["socket"]) and os.path.exists(s["socket"])

    @staticmethod
    def deliver(s, text):
        line = json.dumps({"type": "user", "message": {"role": "user", "content": text}}, ensure_ascii=False)
        with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sk:
            sk.settimeout(10)
            sk.connect(s["socket"])
            sk.sendall((line + "\n").encode())


class Codex:
    @staticmethod
    def rollout(thread):
        return _newest(os.path.join(_home("CODEX_HOME", "~/.codex"), "sessions", "**", f"rollout-*-{thread}.jsonl"))

    @staticmethod
    def current_model(s):
        return _scan_back(Codex.rollout(s["native_id"]),
                          lambda o: o.get("type") == "turn_context" and o["payload"].get("model"))

    @staticmethod
    def turn_started_at(thread, turn_id):
        def pick(o):
            p = o.get("payload") or {}
            if o.get("type") == "event_msg" and p.get("type") == "task_started" and p.get("turn_id") == turn_id:
                return datetime.fromisoformat(o["timestamp"].replace("Z", "+00:00")).timestamp()
        return _scan_back(Codex.rollout(thread), pick)

    @staticmethod
    def is_alive(s):
        path = Codex.rollout(s["native_id"])
        if not path:
            return False
        out = subprocess.run(["lsof", "-t", path], capture_output=True, text=True)
        return out.returncode == 0 and bool(out.stdout.strip())

    @staticmethod
    def deliver(s, text):
        try:  # timeout below the Stop hook's 30 s, so the hook is not killed mid-drain
            r = subprocess.run(["codex", "queue", "--thread", s["native_id"], "--message", text],
                               stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=20)
        except subprocess.TimeoutExpired:
            raise AnjirError("codex queue timeout after 20s")
        if r.returncode != 0 or "Queued message" not in r.stdout:
            raise AnjirError(f"codex queue failed: {(r.stderr or r.stdout).strip()[:300]}")


ADAPTERS = {"claude": Claude, "codex": Codex}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: 21 tests, OK

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): claude and codex adapters"
```

---

### Task 5: Sessions, scope, send

**Files:**
- Modify: `anjir/anjir.py` (append)
- Test: `anjir/test_anjir.py` (append `Fake` helper and class)

**Interfaces:**
- Consumes: everything from Tasks 1–4
- Produces:
  - `upsert_session(conn, name, harness, native_id, socket_path, cwd, model, model_source, adapters=None) -> None`
  - `get_session(conn, name) -> sqlite3.Row` (`AnjirError(code=2)` if unknown)
  - `session_by_native(conn, harness, native_id) -> sqlite3.Row | None`
  - `send(conn, conv_id, sender_name, recipients, text, reply_to=(), adapters=None, sender_model=None, msg_id=None) -> tuple[str, dict[str, str]]`, returning the msg_id and per-recipient status: `sent|failed|capped|duplicate|unknown`
  - Scope rule: with `cross_project` = 0, the sender project, recipient project, and conversation project must all be equal (NULL matches only NULL). Otherwise `AnjirError(code=2)`.
  - Invalid `reply_to`: records an `unmatched` row for each recipient with the body kept, delivers nothing, and raises `AnjirError(code=2)`.
  - A reply that reaches no recipient (`capped` or `failed`) releases its claim (`answered_by=NULL`), so it can be re-sent after an extension.
  - `send` first calls `mark_stale_reserved`.
  - `upsert_session` allows rebinding a name when the old row has the same socket (Claude `/clear`: new session id, same process).

- [ ] **Step 1: Write the failing test**

```python
class Fake:
    """Adapter double: records deliveries; alive/model/failure configurable per native_id."""
    def __init__(self, model="fake-model", dead=(), fail=(), conn_err=()):
        self.sent, self.model, self.dead, self.fail, self.conn_err = [], model, set(dead), set(fail), set(conn_err)
        self.calls = 0

    def current_model(self, s):
        return self.model

    def is_alive(self, s):
        return s["native_id"] not in self.dead

    def deliver(self, s, text):
        self.calls += 1
        if s["native_id"] in self.conn_err:
            raise ConnectionRefusedError("refused")
        if s["native_id"] in self.fail:
            raise anjir.AnjirError("codex queue failed: x")
        self.sent.append((s["native_id"], text))


class TestSend(Base):
    def setUp(self):
        super().setUp()
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid, proj in [("cc", "claude", "sid", "p"), ("terra", "codex", "t1", "p"),
                                   ("atria", "codex", "t2", "p"), ("far", "codex", "t3", "q")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "test", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id=? WHERE name=?", (proj, name))
        anjir.open_conversation(self.conn, "c1", "p", max_hops=6)

    def test_send_two_recipients_two_hops_label_from_harness(self):
        mid, res = anjir.send(self.conn, "c1", "cc", ["terra", "atria"], "hi", adapters=self.ad)
        self.assertEqual(res, {"terra": "sent", "atria": "sent"})
        self.assertEqual(anjir.get_conv(self.conn, "c1")["hops_used"], 2)
        first = self.fake.sent[0][1].split("\n")[0]
        self.assertEqual(first, f"[anjir conv=c1 msg_id={mid} from=cc model=fake-model tier=unknown hop=1/6 reply_to=-]")
        self.assertTrue(self.fake.sent[0][1].endswith("\n\nhi"))

    def test_scope_refused_without_cross_project(self):
        with self.assertRaises(anjir.AnjirError) as e:
            anjir.send(self.conn, "c1", "cc", ["far"], "x", adapters=self.ad)
        self.assertEqual(e.exception.code, 2)

    def test_dead_recipient_fails_without_delivery(self):
        self.fake.dead.add("t1")
        _, res = anjir.send(self.conn, "c1", "cc", ["terra"], "x", adapters=self.ad)
        self.assertEqual(res, {"terra": "failed"})
        self.assertEqual(self.fake.calls, 0)
        row = self.conn.execute("SELECT error FROM messages").fetchone()
        self.assertEqual(row["error"], "not_alive")

    def test_connection_error_retried_once_harness_error_not(self):
        self.fake.conn_err.add("t1")
        anjir.send(self.conn, "c1", "cc", ["terra"], "x", adapters=self.ad)
        self.assertEqual(self.fake.calls, 2)
        self.fake.calls = 0
        self.fake.fail.add("t2")
        _, res = anjir.send(self.conn, "c1", "cc", ["atria"], "x", adapters=self.ad)
        self.assertEqual((self.fake.calls, res), (1, {"atria": "failed"}))

    def test_reply_to_invalid_records_unmatched(self):
        with self.assertRaises(anjir.AnjirError):
            anjir.send(self.conn, "c1", "terra", ["cc"], "ans", reply_to=["m-nope"], adapters=self.ad)
        row = self.conn.execute("SELECT status, body FROM messages WHERE recipient='cc'").fetchone()
        self.assertEqual((row["status"], row["body"]), ("unmatched", "ans"))
        self.assertEqual(self.fake.sent, [])

    def test_reply_to_valid(self):
        q, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "q", adapters=self.ad)
        a, res = anjir.send(self.conn, "c1", "terra", ["cc"], "a", reply_to=[q], adapters=self.ad)
        self.assertEqual(res, {"cc": "sent"})
        self.assertIn(f"reply_to={q}]", self.fake.sent[-1][1].split("\n")[0])
        self.assertEqual(self.conn.execute("SELECT answered_by FROM messages WHERE msg_id=?", (q,)).fetchone()[0], a)

    def test_capped_reply_can_be_resent_after_extend(self):
        anjir.open_conversation(self.conn, "c2", "p", max_hops=1)
        q, _ = anjir.send(self.conn, "c2", "cc", ["terra"], "q", adapters=self.ad)
        _, res = anjir.send(self.conn, "c2", "terra", ["cc"], "a", reply_to=[q], adapters=self.ad)
        self.assertEqual(res, {"cc": "capped"})
        anjir.extend(self.conn, "c2", "blocking: answer", isatty=False, env={})
        _, res = anjir.send(self.conn, "c2", "terra", ["cc"], "a", reply_to=[q], adapters=self.ad)
        self.assertEqual(res, {"cc": "sent"})

    def test_send_marks_stale_reserved_unknown(self):
        anjir.reserve(self.conn, "c1", "m-old", "cc", "terra", "b", None, None, None)
        self.conn.execute("UPDATE messages SET updated_at=? WHERE msg_id='m-old'", (time.time() - 400,))
        anjir.send(self.conn, "c1", "cc", ["terra"], "x", adapters=self.ad)
        self.assertEqual(self.conn.execute("SELECT status FROM messages WHERE msg_id='m-old'").fetchone()[0], "unknown")

    def test_name_rebinding_refused_while_alive(self):
        with self.assertRaises(anjir.AnjirError) as e:
            anjir.upsert_session(self.conn, "terra", "codex", "t9", None, "/w", None, "t", adapters=self.ad)
        self.assertEqual(e.exception.code, 2)
        self.fake.dead.add("t1")
        anjir.upsert_session(self.conn, "terra", "codex", "t9", None, "/w", None, "t", adapters=self.ad)
        self.assertEqual(anjir.get_session(self.conn, "terra")["native_id"], "t9")

    def test_same_socket_rebinding_allowed(self):  # Claude /clear: new session id, same process
        anjir.upsert_session(self.conn, "me", "claude", "s1", "/tmp/x.sock", "/w", None, "t", adapters=self.ad)
        anjir.upsert_session(self.conn, "me", "claude", "s2", "/tmp/x.sock", "/w", None, "t", adapters=self.ad)
        self.assertEqual(anjir.get_session(self.conn, "me")["native_id"], "s2")
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: FAIL with `AttributeError: module 'anjir' has no attribute 'upsert_session'`

- [ ] **Step 3: Write minimal implementation**

```python
# ---------- sessions and send (spec §4, §7, §8) ----------
def get_session(conn, name):
    row = conn.execute("SELECT * FROM sessions WHERE name=?", (name,)).fetchone()
    if row is None:
        raise AnjirError(f"unknown session {name}; register it first", 2)
    return row


def session_by_native(conn, harness, native_id):
    return conn.execute("SELECT * FROM sessions WHERE harness=? AND native_id=?", (harness, native_id)).fetchone()


def upsert_session(conn, name, harness, native_id, socket_path, cwd, model, model_source, adapters=None):
    adapters = adapters or ADAPTERS
    old = conn.execute("SELECT * FROM sessions WHERE name=?", (name,)).fetchone()
    same_process = bool(old and socket_path and old["socket"] == socket_path)  # Claude /clear: new sid, same socket
    if (old and (old["harness"], old["native_id"]) != (harness, native_id) and not same_process
            and adapters[old["harness"]].is_alive(old)):
        raise AnjirError(f"name {name} is bound to a live session ({old['harness']} {old['native_id']})", 2)
    with tx(conn):
        conn.execute("DELETE FROM sessions WHERE name=? OR (harness=? AND native_id=?)", (name, harness, native_id))
        conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id, last_model,"
                     " model_source, last_seen) VALUES(?,?,?,?,?,?,?,?,?)",
                     (name, harness, native_id, socket_path, cwd, project_id(cwd) if cwd else None,
                      model, model_source, time.time()))
        event(conn, "session_bound", name=name, harness=harness, native_id=native_id)


def _check_scope(conv, sender, rcpt):
    if conv["cross_project"]:
        return
    if not (sender["project_id"] == rcpt["project_id"] == conv["project_id"]):
        raise AnjirError(f"{sender['name']} -> {rcpt['name']} crosses projects; the user must start the "
                         "conversation with --cross-project", 2)


def send(conn, conv_id, sender_name, recipients, text, reply_to=(), adapters=None, sender_model=None, msg_id=None):
    adapters = adapters or ADAPTERS
    mark_stale_reserved(conn)
    sender = get_session(conn, sender_name)
    conv = get_conv(conn, conv_id)
    rcpts = [get_session(conn, r) for r in recipients]
    for r in rcpts:
        _check_scope(conv, sender, r)
    msg_id = msg_id or new_msg_id()
    model = sender_model or adapters[sender["harness"]].current_model(sender) or sender["last_model"]
    reply_to = list(reply_to)
    if reply_to:
        _, invalid = claim_replies(conn, reply_to, sender_name, msg_id)
        if invalid:
            with tx(conn):
                for r in rcpts:
                    _put_message(conn, msg_id, r["name"], conv_id, sender_name, text, ",".join(reply_to),
                                 model, sender["tier"], "unmatched", 0)
                event(conn, "reply_unmatched", conv_id, msg_id, invalid=invalid)
            raise AnjirError(f"reply_to not pending for {sender_name}: {','.join(invalid)}", 2)
    results = {}
    for r in rcpts:
        status, hop, cap = reserve(conn, conv_id, msg_id, sender_name, r["name"], text,
                                   ",".join(reply_to) or None, model, sender["tier"])
        if status != "reserved":
            results[r["name"]] = status
            continue
        envelope = build_envelope(conv_id, msg_id, sender_name, model, sender["tier"], hop, cap, reply_to)
        ok, err, adapter = False, None, adapters[r["harness"]]
        if not adapter.is_alive(r):
            err = "not_alive"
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
        finish(conn, conv_id, msg_id, r["name"], ok, err)
        results[r["name"]] = "sent" if ok else "failed"
    if reply_to and "sent" not in results.values():  # capped/failed reply: the question stays answerable
        with tx(conn):
            conn.execute("UPDATE messages SET answered_by=NULL WHERE answered_by=?", (msg_id,))
    return msg_id, results
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: 31 tests, OK

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): sessions, project scope, send with two-transaction delivery"
```

---

### Task 6: Outbox and codex-stop

**Files:**
- Modify: `anjir/anjir.py` (append)
- Test: `anjir/test_anjir.py` (append class)

**Interfaces:**
- Consumes: `send`, `extend`, `upsert_session`, `session_by_native`, `parse_reply_header`, `ADAPTERS`, `Codex.turn_started_at`
- Produces:
  - `outbox_write(cwd, conv, to: list[str], text, reply_to: list[str] = (), kind="send", thread=None) -> str` (returns the file path). Record JSON: `{"conv","to","reply_to","kind","text","thread","written_at"}`. `thread` defaults to `$CODEX_THREAD_ID`.
  - `codex_stop(conn, payload: dict, adapters=None, now=None) -> None` (never raises for payload problems; records events)
  - The drain delivers only files whose `thread` equals the payload `session_id`. Files from other sessions in the same cwd are left for their own hook (or expiry), so nothing is sent under the wrong name or model. A file with no `thread` is never delivered, only expired. If hands-on check 2 shows `CODEX_THREAD_ID` is absent from the Codex tool environment, revisit this.
  - A final-message reply may only answer messages whose `sent` time is before this turn's start (spec §6, U2). When the turn start is unknown, this filter is skipped.
  - `outbox_failed`, `outbox_expired`, and `reply_failed` events carry the body text, so `status` can show it.
  - `OUTBOX_TTL = 1800`
  - Default Codex session name: `codex-<first 8 chars of thread>`.

- [ ] **Step 1: Write the failing test**

```python
class FakeCodex(Fake):
    def __init__(self, started=None, **kw):
        super().__init__(**kw)
        self.started = started

    def turn_started_at(self, thread, turn_id):
        return self.started


class TestCodexStop(Base):
    def setUp(self):
        super().setUp()
        self.work = os.path.join(self.tmp.name, "w")
        os.makedirs(self.work)
        self.fake = FakeCodex(started=time.time() - 60, model="unused")
        self.ad = {"claude": self.fake, "codex": self.fake}
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, self.work, None, "t", adapters=self.ad)
        anjir.open_conversation(self.conn, "c1", None, max_hops=6)
        self.thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"

    def payload(self, msg=""):
        return {"session_id": self.thread, "turn_id": "t1", "cwd": self.work,
                "model": "gpt-5.6-terra", "last_assistant_message": msg}

    def test_upsert_default_name_and_payload_model(self):
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        s = anjir.get_session(self.conn, "codex-01a0c6d4")
        self.assertEqual((s["last_model"], s["model_source"]), ("gpt-5.6-terra", "stop_payload"))

    def test_outbox_in_turn_is_delivered_and_removed(self):
        p = anjir.outbox_write(self.work, "c1", ["cc"], "hello from codex", thread=self.thread)
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertFalse(os.path.exists(p))
        self.assertIn("model=gpt-5.6-terra", self.fake.sent[0][1].split("\n")[0])  # payload label, not adapter

    def test_outbox_before_turn_kept_then_expired(self):
        p = anjir.outbox_write(self.work, "c1", ["cc"], "old", thread=self.thread)
        os.utime(p, (time.time() - 120, time.time() - 120))
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertTrue(os.path.exists(p))
        self.assertEqual(self.fake.sent, [])
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad, now=time.time() + anjir.OUTBOX_TTL)
        self.assertFalse(os.path.exists(p))
        kinds = [r[0] for r in self.conn.execute("SELECT kind FROM events")]
        self.assertIn("outbox_expired", kinds)

    def test_unknown_turn_window_sends_nothing(self):
        self.fake.started = None
        p = anjir.outbox_write(self.work, "c1", ["cc"], "x", thread=self.thread)
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertTrue(os.path.exists(p))
        self.assertEqual(self.fake.sent, [])

    def test_reply_header_delivers_to_original_sender(self):
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)  # registers codex-01a0c6d4
        q, _ = anjir.send(self.conn, "c1", "cc", ["codex-01a0c6d4"], "question?", adapters=self.ad)
        self.fake.started = time.time() + 1  # the question was delivered before the answering turn started
        anjir.codex_stop(self.conn, self.payload(f"[reply_to={q}] the answer"), adapters=self.ad)
        target, text = self.fake.sent[-1]
        self.assertEqual(target, "sid")
        self.assertTrue(text.endswith("\n\nthe answer"))
        self.assertIn(f"reply_to={q}]", text.split("\n")[0])

    def test_reply_to_message_delivered_during_turn_refused(self):  # U2
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        q, _ = anjir.send(self.conn, "c1", "cc", ["codex-01a0c6d4"], "late?", adapters=self.ad)
        n = len(self.fake.sent)
        anjir.codex_stop(self.conn, self.payload(f"[reply_to={q}] too early"), adapters=self.ad)  # started < q
        self.assertEqual(len(self.fake.sent), n)
        ev = self.conn.execute("SELECT detail FROM events WHERE kind='reply_failed'").fetchone()
        self.assertEqual(json.loads(ev[0])["text"], "too early")

    def test_other_threads_outbox_is_skipped(self):
        p = anjir.outbox_write(self.work, "c1", ["cc"], "atria's", thread="another-thread")
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertTrue(os.path.exists(p))
        self.assertEqual(self.fake.sent, [])

    def test_extend_kind_and_bad_payload(self):
        anjir.outbox_write(self.work, "c1", [], "blocking: need one more batch", kind="extend", thread=self.thread)
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertEqual(anjir.get_conv(self.conn, "c1")["batches_granted"], 2)
        anjir.codex_stop(self.conn, {"nope": 1}, adapters=self.ad)  # must not raise
        kinds = [r[0] for r in self.conn.execute("SELECT kind FROM events")]
        self.assertIn("stop_payload_invalid", kinds)
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: FAIL with `AttributeError: module 'anjir' has no attribute 'outbox_write'`

- [ ] **Step 3: Write minimal implementation**

```python
# ---------- outbox and codex-stop (spec §4, §7) ----------
OUTBOX_TTL = 1800


def outbox_write(cwd, conv, to, text, reply_to=(), kind="send", thread=None):
    """thread: the writing Codex session. Codex sets CODEX_THREAD_ID in tool env (hands-on check 2 verifies)."""
    d = os.path.join(cwd, ".anjir", "outbox")
    os.makedirs(d, exist_ok=True)
    path = os.path.join(d, f"{time.time_ns()}-{uuid.uuid4().hex[:6]}.json")
    tmp = path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump({"conv": conv, "to": list(to), "reply_to": list(reply_to), "kind": kind, "text": text,
                   "thread": thread or os.environ.get("CODEX_THREAD_ID"), "written_at": time.time()},
                  f, ensure_ascii=False)
    os.replace(tmp, path)  # atomic: the hook never sees a half-written record
    return path


def _drain_outbox(conn, name, thread, cwd, model, started, now, adapters):
    for path in sorted(glob.glob(os.path.join(cwd, ".anjir", "outbox", "*.json"))):
        mtime = os.path.getmtime(path)
        try:
            with open(path, encoding="utf-8") as f:
                rec = json.load(f)
        except (OSError, ValueError) as e:
            rec = {"error": str(e)}
        # Only this session's own files: another Codex session in the same cwd must not be sent under our name.
        if rec.get("thread") == thread and started is not None and mtime >= started:
            try:
                if rec.get("kind") == "extend":
                    extend(conn, rec["conv"], rec["text"], by_user=False, isatty=False, env={})
                else:
                    send(conn, rec["conv"], name, rec["to"], rec["text"], rec.get("reply_to") or (),
                         adapters=adapters, sender_model=model)
            except (AnjirError, KeyError, ValueError, TypeError) as e:
                with tx(conn):
                    event(conn, "outbox_failed", rec.get("conv"), detail_path=path, error=str(e),
                          text=rec.get("text"))
            os.remove(path)
        elif now - mtime >= OUTBOX_TTL:
            os.remove(path)
            with tx(conn):
                event(conn, "outbox_expired", rec.get("conv"), detail_path=path, thread=rec.get("thread"),
                      text=rec.get("text"))


def codex_stop(conn, payload, adapters=None, now=None):
    adapters = adapters or ADAPTERS
    now = time.time() if now is None else now
    thread, turn = payload.get("session_id"), payload.get("turn_id")
    if not thread or not turn:
        with tx(conn):
            event(conn, "stop_payload_invalid", keys=sorted(payload))
        return
    cwd, model = payload.get("cwd") or os.getcwd(), payload.get("model")
    existing = session_by_native(conn, "codex", thread)
    name = existing["name"] if existing else f"codex-{thread[:8]}"
    upsert_session(conn, name, "codex", thread, None, cwd, model, "stop_payload", adapters=adapters)
    started = adapters["codex"].turn_started_at(thread, turn)
    if started is None:
        with tx(conn):
            event(conn, "turn_window_unknown", thread=thread, turn=turn)
    _drain_outbox(conn, name, thread, cwd, model, started, now, adapters)
    ids, answer = parse_reply_header(payload.get("last_assistant_message"))
    if not ids:
        return
    groups = {}
    for i in ids:
        row = conn.execute("SELECT conv_id, sender, updated_at FROM messages WHERE msg_id=? AND recipient=?",
                           (i, name)).fetchone()
        if row and started is not None and row["updated_at"] >= started:
            row = None  # spec §6 (U2): answer only messages delivered before this turn started
        groups.setdefault((row["conv_id"], row["sender"]) if row else (None, None), []).append(i)
    for (conv_id, orig), group in groups.items():
        try:
            if conv_id is None:
                raise AnjirError(f"reply_to not pending for {name}: {','.join(group)}", 2)
            send(conn, conv_id, name, [orig], answer, reply_to=group, adapters=adapters, sender_model=model)
        except AnjirError as e:
            with tx(conn):
                event(conn, "reply_failed", conv_id, error=str(e), ids=group, text=answer)
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: 39 tests, OK

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): outbox files and codex Stop hook handler"
```

---

### Task 7: CLI (register, name, send, outbox-write, codex-stop, extend, status, log) and README

**Files:**
- Modify: `anjir/anjir.py` (append)
- Create: `anjir/README.md`
- Test: `anjir/test_anjir.py` (append class)

**Interfaces:**
- Consumes: everything above
- Produces:
  - `main(argv=None) -> int` (exit code)
  - `status_text(conn, conv=None, all_projects=False, cwd=None) -> str`
  - `log_text(conn, conv) -> str`
  - `caller_session(conn) -> sqlite3.Row` (resolves the calling Claude session from `CLAUDE_CODE_SESSION_ID`, otherwise `AnjirError(code=2)`)
- CLI send resolves the sender with `caller_session`. `--new` creates the conversation with the caller's project, plus `--cross-project` if given.
- `status` opens the database read-only, creating an empty one first if none exists (fresh machine). `reserved` rows older than 300 seconds are shown as `unknown (stale)` without writing; the next `send` converts them (`mark_stale_reserved`).
- `status` filters "needs attention" messages and a new "UNDELIVERED EVENTS" section (`outbox_failed`, `outbox_expired`, `reply_failed`, `codex_stop_error`, `turn_window_unknown`, `stop_payload_invalid`) to the current project unless `--all-projects`.
- `codex-stop` connects before parsing stdin, so malformed JSON is logged as `codex_stop_error`. It always returns 0.
- `extend --by-user` is refused with exit 4 before any database access. Inside the Codex sandbox the database is read-only, so the `extend_refused_not_tty` event is only written when the refusal happens in `extend()` itself.
- `register` without `--name` keeps the name already bound to this session id (a re-fired SessionStart hook must not rename `cc`). With no `CLAUDE_CODE_SESSION_ID` and a non-terminal stdin, it reads `session_id` from the hook's stdin JSON.
- `OSError` and `sqlite3.Error` in `main` return 1 with a one-line message, not a traceback.

- [ ] **Step 1: Write the failing test**

```python
class TestCli(Base):
    def setUp(self):
        super().setUp()
        os.environ["ANJIR_DB"] = self.db
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, "/w", None, "t", adapters=self.ad)
        anjir.upsert_session(self.conn, "terra", "codex", "t1", None, "/w", None, "t", adapters=self.ad)

    def tearDown(self):
        os.environ.pop("ANJIR_DB")
        super().tearDown()

    def test_log_is_verbatim_and_ordered(self):
        anjir.open_conversation(self.conn, "c1", None)
        q, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "line one\nline two", adapters=self.ad)
        anjir.send(self.conn, "c1", "terra", ["cc"], "answer", reply_to=[q], adapters=self.ad)
        out = anjir.log_text(self.conn, "c1")
        self.assertLess(out.index("line one\nline two"), out.index("answer"))
        self.assertIn(f"from=cc to=terra model=fake-model status=sent hop=1 reply_to=-", out)

    def test_status_marks_stale_reserved(self):
        anjir.open_conversation(self.conn, "c1", None)
        anjir.reserve(self.conn, "c1", "m-x", "cc", "terra", "b", None, None, None)
        self.conn.execute("UPDATE messages SET updated_at=? WHERE msg_id='m-x'", (time.time() - 400,))
        ro = anjir.connect(self.db, readonly=True)
        anjir.open_conversation(self.conn, "c2", "zz")
        anjir.reserve(self.conn, "c2", "m-far", "cc", "terra", "far", None, None, None)
        self.conn.execute("UPDATE messages SET updated_at=? WHERE msg_id='m-far'", (time.time() - 400,))
        with anjir.tx(self.conn):
            anjir.event(self.conn, "outbox_failed", "c1", text="lost words")
        ro = anjir.connect(self.db, readonly=True)
        out = anjir.status_text(ro, cwd=self.tmp.name)  # not a repo: project None, like conversation c1
        self.assertIn("unknown (stale)", out)
        self.assertIn("lost words", out)
        self.assertNotIn("m-far", out)
        self.assertIn("m-far", anjir.status_text(ro, all_projects=True))
        ro.close()

    def test_codex_stop_cli_always_exits_zero(self):
        r = subprocess.run([sys.executable, anjir.__file__, "codex-stop"], input="not json",
                           capture_output=True, text=True, env={**os.environ})
        self.assertEqual(r.returncode, 0)

    def run_cli(self, *args, env=None, input=None):
        return subprocess.run([sys.executable, anjir.__file__, *args], capture_output=True, text=True,
                              env=env or {**os.environ}, input=input,
                              stdin=None if input is not None else subprocess.DEVNULL)

    def test_by_user_refused_before_db(self):
        env = {**os.environ, "ANJIR_DB": "/nonexistent-anjir/state.db"}
        self.assertEqual(self.run_cli("extend", "--conv", "c", "--reason", "r", "--by-user", env=env).returncode, 4)

    def test_status_on_missing_db(self):
        env = {**os.environ, "ANJIR_DB": os.path.join(self.tmp.name, "new", "state.db")}
        r = self.run_cli("status", "--all-projects", env=env)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("NEEDS ATTENTION", r.stdout)

    def test_register_keeps_existing_name_and_reads_stdin(self):
        env = {k: v for k, v in os.environ.items() if not k.startswith("CLAUDE_CODE_")}
        self.assertEqual(self.run_cli("register", env={**env, "CLAUDE_CODE_SESSION_ID": "sid"}).stdout.strip(), "cc")
        r = self.run_cli("register", env=env, input=json.dumps({"session_id": "sid"}))
        self.assertEqual(r.stdout.strip(), "cc", r.stderr)

    def test_unregistered_caller(self):
        env = {k: v for k, v in os.environ.items() if k != "CLAUDE_CODE_SESSION_ID"}
        r = subprocess.run([sys.executable, anjir.__file__, "send", "--conv", "c", "--to", "terra", "x"],
                           capture_output=True, text=True, env=env)
        self.assertEqual(r.returncode, 2)
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: FAIL with `AttributeError: module 'anjir' has no attribute 'log_text'`

- [ ] **Step 3: Write minimal implementation**

```python
# ---------- CLI (spec §4) ----------
UNDELIVERED_EVENTS = ("outbox_failed", "outbox_expired", "reply_failed", "codex_stop_error",
                      "turn_window_unknown", "stop_payload_invalid")


def caller_session(conn):
    sid = os.environ.get("CLAUDE_CODE_SESSION_ID")
    row = session_by_native(conn, "claude", sid) if sid else None
    if row is None:
        raise AnjirError("calling session is not registered; run `anjir register --name NAME`", 2)
    return row


def status_text(conn, conv=None, all_projects=False, cwd=None):
    proj = None if all_projects else project_id(cwd or os.getcwd())
    lines = ["SESSIONS"]
    for s in conn.execute("SELECT * FROM sessions ORDER BY name"):
        if all_projects or s["project_id"] == proj:
            lines.append(f"  {s['name']:<20} {s['harness']:<6} model={s['last_model'] or '?'} "
                         f"({s['model_source']}) project={(s['project_id'] or '-')[:10]}")
    lines.append("CONVERSATIONS")
    q = "SELECT * FROM conversations" + (" WHERE id=?" if conv else "")
    for c in conn.execute(q, (conv,) if conv else ()):
        if all_projects or conv or c["project_id"] == proj:
            lines.append(f"  {c['id']:<20} {c['state']:<7} hops={c['hops_used']}/{c['max_hops'] * c['batches_granted']} "
                         f"peer_ext={c['peer_extensions_used']}/{c['peer_extensions']}")
    lines.append("NEEDS ATTENTION")
    now = time.time()
    scope = "(? OR c.project_id IS ?)"  # spec §8: current project only, unless --all-projects
    args = (bool(all_projects or conv), proj) + ((conv,) if conv else ())
    for m in conn.execute("SELECT m.* FROM messages m JOIN conversations c ON c.id=m.conv_id WHERE m.status!='sent'"
                          f" AND {scope}" + (" AND m.conv_id=?" if conv else "") + " ORDER BY m.created_at", args):
        st = m["status"]
        if st == "reserved":
            if now - m["updated_at"] < STALE_RESERVED:
                continue
            st = "unknown (stale)"
        lines.append(f"  {m['conv_id']} {m['msg_id']} {m['sender']}->{m['recipient']} {st} "
                     f"{m['error'] or ''} :: {m['body'][:80]!r}")
    lines.append("UNDELIVERED EVENTS")  # spec §1: nothing is lost silently, even without a messages row
    kinds = ",".join("?" * len(UNDELIVERED_EVENTS))
    for e in conn.execute(f"SELECT e.* FROM events e LEFT JOIN conversations c ON c.id=e.conv_id WHERE e.kind IN"
                          f" ({kinds}) AND (e.conv_id IS NULL OR {scope})" + (" AND e.conv_id=?" if conv else "")
                          + " ORDER BY e.id DESC LIMIT 20", UNDELIVERED_EVENTS + args):
        lines.append(f"  {e['kind']} {e['conv_id'] or '-'} {e['detail'][:160]}")
    return "\n".join(lines)


def log_text(conn, conv):
    get_conv(conn, conv)
    out = []
    for m in conn.execute("SELECT * FROM messages WHERE conv_id=? ORDER BY created_at, msg_id", (conv,)):
        out.append(f"--- {datetime.fromtimestamp(m['created_at']).isoformat(timespec='seconds')} msg_id={m['msg_id']} "
                   f"from={m['sender']} to={m['recipient']} model={m['sender_model'] or '?'} status={m['status']} "
                   f"hop={m['hop'] or '-'} reply_to={m['reply_to'] or '-'}")
        out.append(m["body"])
    return "\n".join(out)


def _ids(v):
    return [i for i in (v or "").split(",") if i]


def main(argv=None):
    p = argparse.ArgumentParser(prog="anjir")
    sub = p.add_subparsers(dest="cmd", required=True)
    r = sub.add_parser("register"); r.add_argument("--name")
    n = sub.add_parser("name"); n.add_argument("--codex-thread", required=True); n.add_argument("name")
    s = sub.add_parser("send")
    s.add_argument("--conv", required=True); s.add_argument("--to", action="append", required=True)
    s.add_argument("--reply-to"); s.add_argument("--new", action="store_true")
    s.add_argument("--cross-project", action="store_true"); s.add_argument("text")
    o = sub.add_parser("outbox-write")
    o.add_argument("--conv", required=True); o.add_argument("--to", action="append", default=[])
    o.add_argument("--reply-to"); o.add_argument("--kind", choices=["send", "extend"], default="send")
    o.add_argument("text")
    sub.add_parser("codex-stop")
    e = sub.add_parser("extend")
    e.add_argument("--conv", required=True); e.add_argument("--reason", required=True)
    e.add_argument("--by-user", action="store_true")
    st = sub.add_parser("status"); st.add_argument("--conv"); st.add_argument("--all-projects", action="store_true")
    lg = sub.add_parser("log"); lg.add_argument("--conv", required=True)
    a = p.parse_args(argv)

    if a.cmd == "codex-stop":
        conn = None
        try:
            conn = connect()
            payload = json.loads(sys.stdin.read() or "{}")
            codex_stop(conn, payload if isinstance(payload, dict) else {})
        except Exception as ex:  # spec §4: never block a Codex turn
            try:
                with tx(conn):
                    event(conn, "codex_stop_error", error=repr(ex))
            except Exception:
                pass
        return 0
    if a.cmd == "outbox-write":  # runs inside the Codex sandbox: no database access
        print(outbox_write(os.getcwd(), a.conv, a.to, a.text, _ids(a.reply_to), a.kind))
        return 0
    if a.cmd == "extend" and a.by_user and not by_user_allowed():
        # Checked before any DB access: inside the Codex sandbox the DB is read-only, so no event can be written.
        print("anjir: --by-user only works from the user's own terminal", file=sys.stderr)
        return 4
    try:
        if a.cmd in ("status", "log"):
            if not os.path.exists(db_path()):
                try:
                    connect().close()  # fresh machine: create the empty schema
                except (OSError, sqlite3.Error):
                    pass
            conn = connect(readonly=True)
            print(status_text(conn, a.conv, a.all_projects) if a.cmd == "status" else log_text(conn, a.conv))
            return 0
        conn = connect()
        if a.cmd == "register":
            sid = os.environ.get("CLAUDE_CODE_SESSION_ID")
            if not sid and not sys.stdin.isatty():  # SessionStart hook: session_id arrives in the stdin payload
                try:
                    sid = (json.loads(sys.stdin.read() or "{}") or {}).get("session_id")
                except (ValueError, AttributeError):
                    sid = None
            if not sid:
                raise AnjirError("register only works inside a Claude Code session (no CLAUDE_CODE_SESSION_ID)", 2)
            old = session_by_native(conn, "claude", sid)
            name = a.name or (old["name"] if old else f"claude-{sid[:8]}")  # a re-fired hook keeps the chosen name
            model = Claude.current_model({"native_id": sid, "socket": None})
            upsert_session(conn, name, "claude", sid, os.environ.get("CLAUDE_CODE_MESSAGING_SOCKET"), os.getcwd(),
                           model, "transcript")
            print(name)
        elif a.cmd == "name":
            rollout = Codex.rollout(a.codex_thread)
            if not rollout:
                raise AnjirError(f"no rollout for codex thread {a.codex_thread}", 2)
            s_ = {"native_id": a.codex_thread, "socket": None}
            # ponytail: assumes turn_context carries cwd (unverified); None only disables project scoping for this name
            cwd = _scan_back(rollout, lambda o: o.get("type") == "turn_context" and o["payload"].get("cwd"))
            upsert_session(conn, a.name, "codex", a.codex_thread, None, cwd, Codex.current_model(s_), "turn_context")
            print(a.name)
        elif a.cmd == "send":
            me = caller_session(conn)
            if a.new:
                open_conversation(conn, a.conv, me["project_id"], cross_project=a.cross_project)
            mid, res = send(conn, a.conv, me["name"], a.to, a.text, _ids(a.reply_to))
            print(json.dumps({"msg_id": mid, "results": res}))
            return 3 if "capped" in res.values() else (1 if "failed" in res.values() else 0)
        elif a.cmd == "extend":
            print(extend(conn, a.conv, a.reason, by_user=a.by_user))
        return 0
    except AnjirError as ex:
        print(f"anjir: {ex}", file=sys.stderr)
        return ex.code
    except (OSError, sqlite3.Error) as ex:
        print(f"anjir: {ex}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
```

Write `anjir/README.md`:

```markdown
# anjir

Cross-session messaging between Claude Code and Codex sessions (ANJIR wrapper v1).
Spec: `docs/superpowers/specs/2026-09-22-anjir-wrapper-v1-design.md`.

- Claude session: `anjir register --name cc`, then `anjir send --new --conv C --to terra "question"`.
- Name a Codex session: `anjir name --codex-thread <uuid> terra`. Codex sessions also self-register through the Stop hook as `codex-<uuid8>`.
- Codex model inside its sandbox: `anjir outbox-write --conv C --to cc "text"`, or start the final answer with `[reply_to=<msg_id>]`.
- `anjir status` shows sessions, hops, and messages that need attention. `anjir log --conv C` prints the conversation verbatim.
- Limits: `max_hops` 6 per batch, 1 peer extension (`anjir extend --conv C --reason R`). After that, only the user can extend, from a normal terminal (not through Claude Code's `!` prefix, which runs inside the session's environment): `anjir extend --conv C --reason R --by-user`.
- Tests: `cd anjir && python3 -m unittest -v test_anjir`.
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd anjir && python3 -m unittest -v test_anjir`
Expected: 46 tests, OK

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py anjir/README.md
git commit -m "feat(anjir): CLI, status, verbatim log, README"
```

---

### Task 8: Setup and hands-on checks (REQUIRES EXPLICIT USER PERMISSION before Step 2)

**Files:**
- Modify: `research/2026-09-22-harness-native-orchestration-comparison.md` (append results)
- Global (permission required): `~/.local/bin/anjir` (symlink), `~/.codex/hooks.json` (merge one Stop hook), `$(chezmoi source-path)/dot_claude/settings.json.tmpl` (merge one SessionStart hook), `~/.gitignore_global` (add `.anjir/`)

- [ ] **Step 1: Ask the user for permission.** Show the exact list below in one message and wait for an explicit yes. Do not run anything in Step 2 before that.

```
B=/private/tmp/claude-501/-Users-user-VSCode-agent-orchestrator/f8b8f352-50da-4863-8674-0f719492114b/scratchpad/anjir-setup-bak && mkdir -p $B && cp ~/.codex/hooks.json $B/hooks.json.bak && cp ~/.local/share/chezmoi/dot_claude/settings.json.tmpl $B/settings.json.tmpl.bak && { cp ~/.gitignore_global $B/gitignore_global.bak 2>/dev/null || true; }
chmod +x /Users/user/VSCode/agent-orchestrator/anjir/anjir.py && ln -s /Users/user/VSCode/agent-orchestrator/anjir/anjir.py ~/.local/bin/anjir
python3 -c "import json,os;p=os.path.expanduser('~/.codex/hooks.json');d=json.load(open(p));d.setdefault('hooks',{}).setdefault('Stop',[]).append({'hooks':[{'type':'command','command':os.path.expanduser('~/.local/bin/anjir')+' codex-stop','timeout':30}]});json.dump(d,open(p,'w'),indent=2)"
python3 -c "import json,os;p=os.path.expanduser('~/.local/share/chezmoi/dot_claude/settings.json.tmpl');T='{{ eq .machine \"mini\" }}';P='\"__CHEZMOI_MINI__\"';d=json.loads(open(p).read().replace(T,P));d.setdefault('hooks',{}).setdefault('SessionStart',[]).append({'hooks':[{'type':'command','command':'anjir register >/dev/null 2>&1 || true'}]});open(p,'w').write(json.dumps(d,indent=2,ensure_ascii=False).replace(P,T)+'\n')" && chezmoi apply ~/.claude/settings.json && git -C ~/.local/share/chezmoi commit -qam "claude: register sessions with anjir on start" && git -C ~/.local/share/chezmoi push -q origin main:main
grep -qxF '.anjir/' ~/.gitignore_global || echo '.anjir/' >> ~/.gitignore_global
```

- [ ] **Step 2: Apply setup.** Run each command. The first line keeps a `.bak` of every edited file in the session scratchpad (`anjir-setup-bak/`). Verify:
  - `anjir status --all-projects` prints four headers (SESSIONS, CONVERSATIONS, NEEDS ATTENTION, UNDELIVERED EVENTS), even before any session has registered.
  - `jq '.hooks.Stop' ~/.codex/hooks.json` shows exactly one entry.
  - `chezmoi execute-template < …settings.json.tmpl | python3 -m json.tool` succeeds.

- [ ] **Step 3: One-time trust.** Ask the user to open any Codex session and trust the new Stop hook. This is the only human step.

- [ ] **Step 4: Hands-on checks 1–8 from spec §10.** Run each with the live sessions, Claude `cc`, Codex Terra, and Codex Atria. Name the Codex sessions first with `anjir name --codex-thread <uuid> terra` and `anjir name --codex-thread <uuid> atria`. For each check, record the command, the expected result, the observed result, and pass or fail in the comparison doc. Check 3 includes `anjir extend --by-user` from Claude Bash and from a Codex tool call, where exit 4 is expected. If Claude Bash has a terminal, check that `HARNESS_ENV_MARKERS` refuses it.
  - Check 1 also covers the SessionStart auto-registration. After starting a new Claude session, `anjir status` must list it with a socket. If the socket is missing (the hook env lacks `CLAUDE_CODE_MESSAGING_SOCKET`), or the session is missing (no `CLAUDE_CODE_SESSION_ID` and no stdin `session_id`), record that and register from Claude Bash with `anjir register --name cc`.
  - Check 2 also verifies that `CODEX_THREAD_ID` is set in the Codex tool environment. The outbox record's `thread` must equal the thread uuid. If it is absent, the outbox drain delivers nothing; record this as a blocker for the thread-match rule in Task 6.
  - Check 7 (U4) expects `status` to work through the `immutable=1` fallback; record which open path was used.

- [ ] **Step 5: Commit**

```bash
git add research/2026-09-22-harness-native-orchestration-comparison.md
git commit -m "docs: anjir v1 hands-on verification results"
```
