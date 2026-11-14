# ANJIR B2a: waiting for answers — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A sender waiting for a decision learns, without polling, when a recipient processed the request without answering, died, stayed busy for 30 minutes, or missed a deadline. Each case arrives as an informational notice delivered through anjir's own delivery path.

**Architecture:** Everything stays in the single module `anjir/anjir.py` and its test file `anjir/test_anjir.py`, as in v1 and B1.
- **Recipient state:** new `messages` columns (`deadline_at`, `late`, `recipient_log_offset`, `kind`) and a `notices` table. A message's state is read from the recipient's own harness log (Claude transcript, Codex rollout), starting at the log size recorded at send time.
- **Notices:** first recorded as pending rows in `notices`, then flushed as a single `kind='notice'` message, limited to one per sender every 5 minutes.
- **Watcher:** one detached process per sender session (`anjir watch --session NAME`, guarded by a `flock`) records and flushes notices. It wakes on `kqueue` events on the recipients' log files.
- **`codex-stop`:** evaluates `seen` for Codex recipients after its drain, and starts the watcher for Codex senders.

**Tech Stack:** Python 3 stdlib only (`sqlite3`, `select.kqueue`, `fcntl`, `subprocess`), `unittest`.

**Spec:** `docs/superpowers/specs/2026-09-24-anjir-b2a-waiting-for-answers-design.md` (rev 3, `dab7aa3`; OK from Terra, Fable, Opus and the user).

**Executor:** Atria, one task at a time. Each task's anchors (the exact lines to replace) are verified before dispatch; do a dry run on a copy first, and diff the result against the dry run. There is no wall-clock cap. Opus reviews the whole branch at the end (Task 9).

## Global Constraints

- stdlib only; no new dependency.
- `--deadline` is optional and has **no default**; nothing may add one (user rule: no wall-clock caps).
- Silence, `seen` and notices are never consent; a notice is information only.
- Notices go through anjir's own row + adapter delivery path; never write to a socket or run `codex queue` outside the adapters.
- `?` liveness never yields a `dead` notice.
- Claude delivery lines are matched with **contains** `[anjir conv=C msg_id=ID ` (the line starts with `Another Claude session sent a message:\n`); Codex delivery lines with **starts with**.
- `anjir/anjir.py` is live on this machine through `~/.local/bin/anjir` (a symlink into this repo). All work happens in the worktree `~/work/worktrees/agent-orchestrator/b2a` on branch `b2a`; `master` changes only at the final merge, after the hands-on (Task 9).
- Tests: `cd anjir && python3 -m unittest test_anjir` — 126 pass before this plan starts.
- Known behaviour, accepted: `busy for 30 min` counts from the send, not from the delivery line (Fable plan N-3); a notice row carries the conversation of its first pending line even when it lists lines from several conversations (Fable plan N-6).
- tmux for hands-on: only `/opt/homebrew/bin/tmux -S /tmp/<x>.sock -f /dev/null`; never `tmux -L`, never `kill-server`.

## Spec corrections found while planning (reviewers: please check these)

1. **Notice dedup key.** Spec §7 keys `notices` on `(msg_id, condition)`. One message sent to two recipients (the normal review case: Terra and Fable) produces two `seen, no reply` conditions with the same key, so the second one would be dropped. The plan keys on `(msg_id, recipient, condition)`.
2. **Pending notices.** Spec §6 says conditions that hit the rate limit "go into the next notice". The watcher re-derives its own conditions every loop, but `seen` for a Codex recipient is only evaluated by `codex-stop`, which may never run again. The plan therefore records every condition as a `notices` row with `sent_at IS NULL` (pending) first, and any flush for that sender sends it: the watcher's or `codex-stop`'s. `codex-stop` starts the sender's watcher when a pending row remains.
3. **Old messages.** Only messages that carry `recipient_log_offset` are tracked. That excludes messages sent before B2a, so the first watcher does not flood the sender with notices about old requests.
4. **The name `anjir`.** `anjir register --name anjir` would let a session send as `anjir`, and would make notice rows count as a participant. `upsert_session` now refuses that name.
5. **Notice delivery helper.** Spec §6 says notices go "through `send()` with an internal flag". `send()` reserves hops, checks scope and claims replies, and none of that applies to a notice. The plan adds `flush_notices`, which reuses the same building blocks (`_put_message`, the adapter's `is_alive`/`deliver`, `finish`) without a hop. There is no CLI entry, which is what the internal flag was meant to guarantee.

## Review Focus

1. A message to two recipients where only one answers: the other one's `seen, no reply` must still reach the sender (Task 5, `test_two_recipients_get_separate_notices`).
2. A sender with old unanswered messages from before B2a: starting the watcher must send nothing about them (Task 5, `test_messages_without_offset_are_not_tracked`).
3. A recipient's log file replaced after a restart (smaller than the offset): the state is read from 0, not reported as missing (Task 2, `test_offset_beyond_size_scans_from_zero`).
4. A read-only, unmigrated database (Codex sandbox): `status`, `log` and `--inbox` must not crash on the missing columns and table (Task 1, `test_readonly_unmigrated_reader_copes`).
5. Replies to a notice: a model that answers a notice must not make the watcher treat the notice as a request (Task 5, `test_notice_rows_are_never_tracked`).

---

### Task 0: Worktree

- [ ] **Step 1: Create the worktree**

```bash
git -C /Users/user/VSCode/agent-orchestrator worktree add ~/work/worktrees/agent-orchestrator/b2a -b b2a
cd ~/work/worktrees/agent-orchestrator/b2a/anjir && python3 -m unittest test_anjir 2>&1 | tail -3
```
Expected: `Ran 126 tests` and `OK`. All later paths are relative to `~/work/worktrees/agent-orchestrator/b2a`.

---

### Task 1: Schema, migration, reserved name, test guard

**Files:**
- Modify: `anjir/anjir.py` (`SCHEMA`, `MIGRATIONS`, `_put_message`, `upsert_session`)
- Test: `anjir/test_anjir.py` (`Base.setUp`, new class `TestB2aSchema`)

**Interfaces:**
- Produces: `messages` columns `deadline_at REAL`, `late INTEGER NOT NULL DEFAULT 0`, `recipient_log_offset INTEGER`, `kind TEXT NOT NULL DEFAULT 'message'`; table `notices(msg_id, recipient, condition, notice_msg_id, sent_at)` with `PRIMARY KEY(msg_id, recipient, condition)`; `_put_message(..., kind="message", deadline_at=None)`.

- [ ] **Step 1: Guard tests against spawning watchers, and write the failing tests**

In `Base.setUp`, after `self.conn = anjir.connect(self.db)`, add:

```python
        # B2a: never start a real detached watcher from a unit test
        p = mock.patch.object(anjir, "start_watcher", create=True)
        self.start_watcher = p.start()
        self.addCleanup(p.stop)
```

Append to `anjir/test_anjir.py`:

```python
B2A_COLS = "\n  deadline_at REAL, late INTEGER NOT NULL DEFAULT 0, recipient_log_offset INTEGER, kind TEXT NOT NULL DEFAULT 'message',"


class TestB2aSchema(Base):
    def test_new_columns_and_notices_table(self):
        cols = {r[1] for r in self.conn.execute("PRAGMA table_info(messages)")}
        self.assertTrue({"deadline_at", "late", "recipient_log_offset", "kind"} <= cols)
        pk = [r[1] for r in sorted(self.conn.execute("PRAGMA table_info(notices)"), key=lambda r: r[5]) if r[5]]
        self.assertEqual(pk, ["msg_id", "recipient", "condition"])

    def old_db(self):
        path = os.path.join(self.tmp.name, "b1.db")
        old = sqlite3.connect(path)
        old.executescript(anjir.SCHEMA.replace(B2A_COLS, "").split("CREATE TABLE IF NOT EXISTS notices")[0])
        old.execute("INSERT INTO conversations(id, max_hops) VALUES('old', 6)")
        old.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at, updated_at)"
                    " VALUES('m','b','old','a','hi','sent',1,1)")
        old.commit(); old.close()
        return path

    def test_b1_database_is_migrated(self):
        path = self.old_db()
        rw = anjir.connect(path)
        cols = {r[1] for r in rw.execute("PRAGMA table_info(messages)")}
        self.assertTrue({"deadline_at", "late", "recipient_log_offset", "kind"} <= cols)
        self.assertEqual(tuple(rw.execute("SELECT kind, late FROM messages").fetchone()), ("message", 0))
        self.assertIsNotNone(rw.execute("SELECT name FROM sqlite_master WHERE name='notices'").fetchone())
        rw.close()

    def test_readonly_unmigrated_reader_copes(self):  # review focus 4
        path = self.old_db()
        ro = anjir.connect(path, readonly=True)
        self.assertIn("old", anjir.status_text(ro, all_projects=True))
        self.assertIn("msg_id=m", anjir.log_text(ro, "old"))
        self.assertIn("INBOX b", anjir.inbox_text(ro, "b"))
        ro.close()

    def test_name_anjir_is_reserved(self):  # plan correction 4
        with self.assertRaises(anjir.AnjirError):
            anjir.upsert_session(self.conn, "anjir", "claude", "sid", None, "/w", None, "t",
                                 adapters={"claude": Fake(), "codex": Fake()})
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestB2aSchema -v`
Expected: FAIL, because the new columns and the `notices` table do not exist and `anjir` is accepted as a name.

- [ ] **Step 3: Implement**

In `SCHEMA`, change the `messages` line
`  attempts INTEGER NOT NULL DEFAULT 0, error TEXT, answered_by TEXT, hop INTEGER, created_at REAL, updated_at REAL, resend_of TEXT, expects_reply INTEGER NOT NULL DEFAULT 1,`
to that same line followed by exactly the text of `B2A_COLS` (a newline, two spaces, then the four columns and a trailing comma):

```
  attempts INTEGER NOT NULL DEFAULT 0, error TEXT, answered_by TEXT, hop INTEGER, created_at REAL, updated_at REAL, resend_of TEXT, expects_reply INTEGER NOT NULL DEFAULT 1,
  deadline_at REAL, late INTEGER NOT NULL DEFAULT 0, recipient_log_offset INTEGER, kind TEXT NOT NULL DEFAULT 'message',
  PRIMARY KEY(msg_id, recipient));
```

Append to `SCHEMA`, after the `events` table, before the closing `"""`:

```
CREATE TABLE IF NOT EXISTS notices(
  msg_id TEXT NOT NULL, recipient TEXT NOT NULL, condition TEXT NOT NULL, notice_msg_id TEXT, sent_at REAL,
  PRIMARY KEY(msg_id, recipient, condition));
```

Replace `MIGRATIONS` with:

```python
MIGRATIONS = (("conversations", "hops_auto", "INTEGER NOT NULL DEFAULT 1"),  # spec §9
              ("messages", "resend_of", "TEXT"), ("messages", "expects_reply", "INTEGER NOT NULL DEFAULT 1"),
              ("messages", "deadline_at", "REAL"), ("messages", "late", "INTEGER NOT NULL DEFAULT 0"),  # B2a §7
              ("messages", "recipient_log_offset", "INTEGER"), ("messages", "kind", "TEXT NOT NULL DEFAULT 'message'"))
```

Replace `_put_message` with:

```python
def _put_message(conn, msg_id, recipient, conv_id, sender, body, reply_to, model, tier, status, attempts, hop=None,
                 resend_of=None, expects_reply=1, kind="message", deadline_at=None):
    now = time.time()
    conn.execute("INSERT OR REPLACE INTO messages(msg_id, recipient, conv_id, sender, sender_model, sender_tier,"
                 " reply_to, body, status, attempts, hop, created_at, updated_at, resend_of, expects_reply, kind,"
                 " deadline_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                 (msg_id, recipient, conv_id, sender, model, tier, reply_to, body, status, attempts, hop, now, now,
                  resend_of, expects_reply, kind, deadline_at))
```

At the top of `upsert_session`, after `adapters = adapters or ADAPTERS`, add:

```python
    if name == NOTICE_SENDER:  # B2a plan correction 4: only notices may carry this sender
        raise AnjirError(f"the name {NOTICE_SENDER} is reserved for notices", 2)
```

and define it directly above the line `def upsert_session(`:

```python
NOTICE_SENDER = "anjir"  # B2a §6: the sender of every notice row
```

- [ ] **Step 4: Run all tests**

Run: `cd anjir && python3 -m unittest test_anjir 2>&1 | tail -3`
Expected: `Ran 130 tests`, `OK`.

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): B2a schema - deadline, late, log offset, kind, notices table"
```

---

### Task 2: Recipient state from harness logs

**Files:**
- Modify: `anjir/anjir.py` (new helpers after `_scan_back`; `log_path` on `Claude` and `Codex`)
- Test: `anjir/test_anjir.py` (new `FakeLog`, new class `TestDeliveryState`)

**Interfaces:**
- Consumes: `messages.recipient_log_offset` (Task 1).
- Produces:
  - `envelope_header(conv_id, msg_id) -> str`
  - `claude_delivery_state(objs, header) -> "queued" | "busy" | "seen" | None`
  - `codex_delivery_state(objs, header) -> "busy" | "seen" | None`
  - `delivery_state(conn, m, adapters) -> "queued" | "busy" | "seen" | None`
  - adapter method `log_path(s) -> str | None`

- [ ] **Step 1: Write the failing tests**

Append to `anjir/test_anjir.py`:

```python
CLAUDE_PREFIX = "Another Claude session sent a message:\n"


class FakeLog(Fake):
    """Fake adapter whose sessions have a harness log file: <dir>/<native_id>.jsonl."""
    def __init__(self, logdir, **kw):
        super().__init__(**kw)
        self.logdir = logdir

    def log_path(self, s):
        return os.path.join(self.logdir, s["native_id"] + ".jsonl")


def jl(*objs):
    return "".join(json.dumps(o) + "\n" for o in objs)


def c_enqueue(h):
    return {"type": "queue-operation", "operation": "enqueue", "content": h + " rest"}


def c_user(h):
    return {"type": "user", "message": {"role": "user", "content": CLAUDE_PREFIX + h + " rest"}}


C_DEQUEUE = {"type": "queue-operation", "operation": "dequeue", "timestamp": "t", "sessionId": "s"}
C_END = {"type": "assistant", "message": {"stop_reason": "end_turn", "content": []}}


def x_user(h):
    return {"type": "response_item", "payload": {"type": "message", "role": "user",
                                                 "content": [{"type": "input_text", "text": h + " rest"}]}}


X_DONE = {"type": "event_msg", "payload": {"type": "task_complete", "turn_id": "u"}}


class TestDeliveryState(Base):
    H = "[anjir conv=c1 msg_id=m-1 "

    def test_claude_states(self):
        st = anjir.claude_delivery_state
        self.assertIsNone(st([], self.H))
        self.assertEqual(st([c_enqueue(self.H)], self.H), "queued")
        self.assertEqual(st([c_enqueue(self.H), C_DEQUEUE, c_user(self.H)], self.H), "busy")
        self.assertEqual(st([c_enqueue(self.H), C_DEQUEUE, c_user(self.H), C_END], self.H), "seen")

    def test_claude_end_turn_of_an_earlier_turn_does_not_count(self):  # spec §4, Fable N-2
        objs = [c_enqueue(self.H), C_END, C_DEQUEUE, c_user(self.H)]
        self.assertEqual(anjir.claude_delivery_state(objs, self.H), "busy")

    def test_claude_ignores_non_delivery_lines(self):  # spec §4 rev 3
        tool_use = {"type": "assistant", "message": {"stop_reason": "tool_use", "content": [
            {"type": "tool_use", "input": {"command": "anjir send --reply-to m-1 " + self.H}}]}}
        tool_result = {"type": "user", "message": {"role": "user", "content": [
            {"type": "tool_result", "content": self.H}]}}
        other = {"type": "user", "message": {"role": "user",
                                             "content": CLAUDE_PREFIX + "[anjir conv=c1 msg_id=m-2 reply_to=m-1]"}}
        self.assertIsNone(anjir.claude_delivery_state([tool_use, tool_result, other, C_END], self.H))

    def test_codex_states(self):
        st = anjir.codex_delivery_state
        self.assertEqual(st([x_user(self.H)], self.H), "busy")
        self.assertEqual(st([x_user(self.H), X_DONE], self.H), "seen")

    def test_codex_ignores_events_and_task_complete_payload(self):  # spec §4 rev 3 (Terra's rollout)
        item = {"type": "event_msg", "payload": {"type": "item_completed", "item": {"text": self.H}}}
        done = {"type": "event_msg", "payload": {"type": "task_complete",
                                                 "last_agent_message": "[reply_to=m-1] " + self.H}}
        self.assertIsNone(anjir.codex_delivery_state([item, done], self.H))

    def setup_msg(self, offset):
        logdir = os.path.join(self.tmp.name, "logs"); os.makedirs(logdir)
        ad = FakeLog(logdir)
        ads = {"claude": ad, "codex": ad}
        anjir.upsert_session(self.conn, "fab", "claude", "fid", None, "/w", None, "t", adapters=ads)
        anjir.open_conversation(self.conn, "c1", None)
        anjir._put_message(self.conn, "m-1", "fab", "c1", "cc", "q", None, None, None, "sent", 1)
        self.conn.execute("UPDATE messages SET recipient_log_offset=? WHERE msg_id='m-1'", (offset,))
        return ads, os.path.join(logdir, "fid.jsonl")

    def test_delivery_state_reads_from_offset(self):
        ads, path = self.setup_msg(0)
        with open(path, "w") as f:
            f.write(jl(c_enqueue(self.H), C_DEQUEUE, c_user(self.H), C_END))
        m = self.conn.execute("SELECT * FROM messages WHERE msg_id='m-1'").fetchone()
        self.assertEqual(anjir.delivery_state(self.conn, m, ads), "seen")
        self.conn.execute("UPDATE messages SET recipient_log_offset=? WHERE msg_id='m-1'", (os.path.getsize(path),))
        m = self.conn.execute("SELECT * FROM messages WHERE msg_id='m-1'").fetchone()
        self.assertIsNone(anjir.delivery_state(self.conn, m, ads))  # nothing after the offset yet

    def test_offset_beyond_size_scans_from_zero(self):  # review focus 3
        ads, path = self.setup_msg(10 ** 6)
        with open(path, "w") as f:
            f.write(jl(c_enqueue(self.H)))
        m = self.conn.execute("SELECT * FROM messages WHERE msg_id='m-1'").fetchone()
        self.assertEqual(anjir.delivery_state(self.conn, m, ads), "queued")

    def test_no_offset_or_no_log_path_means_unknown(self):
        ads, path = self.setup_msg(None)
        m = self.conn.execute("SELECT * FROM messages WHERE msg_id='m-1'").fetchone()
        self.assertIsNone(anjir.delivery_state(self.conn, m, ads))
        self.assertIsNone(anjir.delivery_state(self.conn, m, {"claude": Fake(), "codex": Fake()}))
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestDeliveryState -v`
Expected: FAIL with `AttributeError: module 'anjir' has no attribute 'claude_delivery_state'`.

- [ ] **Step 3: Implement**

After `_scan_back` in `anjir/anjir.py`, add:

```python
def _read_from(path, offset):
    """B2a §4: JSON objects from byte OFFSET on; from 0 if the file is now smaller (replaced or rotated)."""
    try:
        size = os.path.getsize(path)
        with open(path, "rb") as f:
            f.seek(offset if offset is not None and offset <= size else 0)
            data = f.read()
    except (OSError, TypeError):
        return []
    out = []
    for line in data.decode("utf-8", "replace").splitlines():
        try:
            out.append(json.loads(line))
        except ValueError:  # a partial line at the offset, or a line still being written
            continue
    return out


def envelope_header(conv_id, msg_id):
    """B2a §4: the only text that identifies a delivery line. The trailing space stops m-1 matching m-10."""
    return f"[anjir conv={conv_id} msg_id={msg_id} "


def claude_delivery_state(objs, header):
    """B2a §4. Only enqueue lines and string-content user lines are deliveries; dequeue carries no msg_id."""
    queued = delivered = False
    for o in objs:
        t = o.get("type")
        if t == "queue-operation" and o.get("operation") == "enqueue" and header in (o.get("content") or ""):
            queued = True
        elif t == "user":
            c = (o.get("message") or {}).get("content")
            if isinstance(c, str) and header in c:  # a list is a tool result, never a delivery
                delivered = True
        elif delivered and t == "assistant" and (o.get("message") or {}).get("stop_reason") == "end_turn":
            return "seen"
    return "busy" if delivered else ("queued" if queued else None)


def codex_delivery_state(objs, header):
    """B2a §4. Only a user response_item that starts with the header is a delivery."""
    delivered = False
    for o in objs:
        p = o.get("payload") or {}
        if o.get("type") == "response_item" and p.get("type") == "message" and p.get("role") == "user":
            if any(isinstance(x, dict) and (x.get("text") or "").startswith(header) for x in p.get("content") or []):
                delivered = True
        elif delivered and o.get("type") == "event_msg" and p.get("type") == "task_complete":
            return "seen"
    return "busy" if delivered else None


DELIVERY_PARSERS = {"claude": claude_delivery_state, "codex": codex_delivery_state}


def delivery_state(conn, m, adapters):
    """B2a §4: queued/busy/seen from the recipient's own log, or None when it cannot be told."""
    offset = _col(m, "recipient_log_offset")
    if offset is None:
        return None
    s = conn.execute("SELECT * FROM sessions WHERE name=?", (m["recipient"],)).fetchone()
    if s is None:
        return None
    log_path = getattr(adapters.get(s["harness"]), "log_path", None)
    parse = DELIVERY_PARSERS.get(s["harness"])
    if not (log_path and parse):
        return None
    try:
        path = log_path(s)
    except Exception:
        return None
    return parse(_read_from(path, offset), envelope_header(m["conv_id"], m["msg_id"])) if path else None
```

In `class Claude`, after `transcript`, add:

```python
    @staticmethod
    def log_path(s):
        return Claude.transcript(s["native_id"])
```

In `class Codex`, after `rollout`, add:

```python
    @staticmethod
    def log_path(s):
        return Codex.rollout(s["native_id"])
```

- [ ] **Step 4: Run all tests**

Run: `cd anjir && python3 -m unittest test_anjir 2>&1 | tail -3`
Expected: `Ran 138 tests`, `OK`.

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): B2a recipient state from Claude transcript and Codex rollout"
```

---

### Task 3: Deadline, log offset and late replies in send

**Files:**
- Modify: `anjir/anjir.py` (`reserve`, `claim_replies`, `send`, `outbox_write`, `_drain_outbox`, `main`)
- Test: `anjir/test_anjir.py` (new class `TestDeadline`)

**Interfaces:**
- Consumes: `_put_message(..., deadline_at=)` (Task 1); adapter `log_path` (Task 2).
- Produces:
  - `send(..., deadline=None)`, where `deadline` is minutes (int or float);
  - `reserve(..., deadline_at=None)`;
  - `outbox_write(..., deadline=None)`, with the record key `"deadline"`;
  - `claim_replies` returns rows that include `deadline_at`;
  - events `late_reply` and `watcher_start_failed`.

- [ ] **Step 1: Write the failing tests**

```python
class TestDeadline(Base):
    def setUp(self):
        super().setUp()
        self.logdir = os.path.join(self.tmp.name, "logs"); os.makedirs(self.logdir)
        self.fake = FakeLog(self.logdir)
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("terra", "codex", "t1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
        anjir.open_conversation(self.conn, "c1", None)

    def row(self, mid, rcpt="terra"):
        return self.conn.execute("SELECT * FROM messages WHERE msg_id=? AND recipient=?", (mid, rcpt)).fetchone()

    def test_send_records_offset_and_deadline(self):
        with open(os.path.join(self.logdir, "t1.jsonl"), "w") as f:
            f.write("x" * 17)
        t0 = time.time()
        mid, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "q", adapters=self.ad, deadline=5)
        r = self.row(mid)
        self.assertEqual(r["recipient_log_offset"], 17)
        self.assertAlmostEqual(r["deadline_at"], t0 + 300, delta=5)

    def test_missing_log_file_records_offset_zero_and_no_log_path_records_none(self):
        mid, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "q", adapters=self.ad)
        self.assertEqual(self.row(mid)["recipient_log_offset"], 0)
        plain = {"claude": Fake(), "codex": Fake()}
        mid, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "q2", adapters=plain)
        self.assertIsNone(self.row(mid)["recipient_log_offset"])

    def test_bad_deadlines_are_refused(self):
        for kw in ({"deadline": 0}, {"deadline": -1}, {"deadline": 5, "fyi": True}):
            with self.assertRaises(anjir.AnjirError):
                anjir.send(self.conn, "c1", "cc", ["terra"], "q", adapters=self.ad, **kw)

    def test_reply_after_deadline_is_late_and_shows_in_inbox(self):
        mid, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "q", adapters=self.ad, deadline=1)
        self.conn.execute("UPDATE messages SET deadline_at=? WHERE msg_id=?", (time.time() - 1, mid))
        rid, _ = anjir.send(self.conn, "c1", "terra", ["cc"], "answer", reply_to=[mid], adapters=self.ad)
        self.assertEqual(self.row(rid, "cc")["late"], 1)
        self.assertIn("LATE", anjir.inbox_text(self.conn, "cc"))
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='late_reply'").fetchone()[0], 1)

    def test_reply_in_time_is_not_late(self):
        mid, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "q", adapters=self.ad, deadline=10)
        rid, _ = anjir.send(self.conn, "c1", "terra", ["cc"], "answer", reply_to=[mid], adapters=self.ad)
        self.assertEqual(self.row(rid, "cc")["late"], 0)

    def test_outbox_deadline_counts_from_the_drain(self):  # spec §5 rev 2
        work = os.path.join(self.tmp.name, "w"); os.makedirs(work)
        thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"
        path = anjir.outbox_write(work, "c1", ["cc"], "q", thread=thread, deadline=2)
        with open(path) as f:
            self.assertEqual(json.load(f)["deadline"], 2)
        with open(path) as f:
            rec = json.load(f)
        rec["written_at"] = time.time() - 1800  # written 30 min before the drain
        with open(path, "w") as f:
            json.dump(rec, f)
        fake = FakeCodex(started=time.time() - 3600)
        t0 = time.time()
        anjir.codex_stop(self.conn, {"session_id": thread, "turn_id": "u", "cwd": work, "model": "m",
                                     "last_assistant_message": ""}, adapters={"claude": fake, "codex": fake})
        r = self.conn.execute("SELECT * FROM messages WHERE body='q' AND recipient='cc'").fetchone()
        self.assertAlmostEqual(r["deadline_at"], t0 + 120, delta=5)

    def test_cli_rejects_deadline_with_fyi_or_extend(self):
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        self.assertEqual(anjir.main(["outbox-write", "--conv", "c1", "--to", "cc", "--deadline", "5", "--fyi", "x"]), 2)
        self.assertEqual(anjir.main(["outbox-write", "--conv", "c1", "--kind", "extend", "--deadline", "5", "x"]), 2)
        self.assertEqual(anjir.main(["outbox-write", "--conv", "c1", "--to", "cc", "--deadline", "0", "x"]), 2)
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestDeadline -v`
Expected: FAIL with `TypeError: send() got an unexpected keyword argument 'deadline'`.

- [ ] **Step 3: Implement**

`reserve`: add the parameter `deadline_at=None` at the end of the signature, and pass `deadline_at=deadline_at` in **both** of its `_put_message` calls (the `"capped"` call and the `"reserved"` call).

`claim_replies`: change its query from
`"SELECT msg_id, conv_id, sender FROM messages WHERE msg_id=? AND recipient=?"`
to
`"SELECT msg_id, conv_id, sender, deadline_at FROM messages WHERE msg_id=? AND recipient=?"`.
`send` always runs on a writable, migrated connection, so the column exists. In the same query, add ` AND kind='message'` after `answered_by IS NULL`, so a notice can never be claimed as a question (Fable plan N-1). The query becomes:

```python
            r = conn.execute("SELECT msg_id, conv_id, sender, deadline_at FROM messages WHERE msg_id=? AND recipient=?"
                             " AND status='sent' AND answered_by IS NULL AND kind='message'", (i, replier)).fetchone()
```

Update the existing test `TestEnvelope.test_claim_replies` in `anjir/test_anjir.py`, whose expected row now includes the new key (Fable plan B-2):

```python
        self.assertEqual(valid, [{"msg_id": "m-a", "conv_id": "c1", "sender": "cc", "deadline_at": None}])
```

Add, above `send`:

```python
def _log_size(adapter, s):
    """B2a §4: the recipient's log size now; 0 if it has a log path but no file yet, None if it has no log."""
    log_path = getattr(adapter, "log_path", None)
    if not log_path:
        return None
    try:
        path = log_path(s)
        return os.path.getsize(path) if path and os.path.exists(path) else 0
    except Exception:
        return None
```

`send`:
- Change the signature to end with `resend_of=None, fyi=False, deadline=None):`.
- Right after `mark_stale_reserved(conn)`, insert:

```python
    if deadline is not None:  # B2a §5: optional, no default, counted from this send (for the outbox: the drain)
        if fyi:
            raise AnjirError("--deadline needs an answer; drop --fyi", 2)
        if not isinstance(deadline, (int, float)) or deadline <= 0:
            raise AnjirError("--deadline must be a positive number of minutes", 2)
    deadline_at = time.time() + deadline * 60 if deadline is not None else None
```

- Change `_, invalid = claim_replies(conn, reply_to, sender_name, msg_id)` to `valid, invalid = claim_replies(conn, reply_to, sender_name, msg_id)`. Before `reply_to = list(reply_to)`, add `valid = []`.
- In the `reserve(...)` call inside the recipients loop, add the argument `deadline_at=deadline_at`.
- Right after `if status != "reserved": ... continue`, insert:

```python
        adapter = adapters[r["harness"]]
        offset = _log_size(adapter, r)
        if offset is not None:
            conn.execute("UPDATE messages SET recipient_log_offset=? WHERE msg_id=? AND recipient=?",
                         (offset, msg_id, r["name"]))
```

  and change the later line `ok, err, adapter = False, None, adapters[r["harness"]]` to `ok, err = False, None`.
- After the `if reply_to and "sent" not in results.values(): ...` block, before `_checkpoint(conn)`, insert:

```python
    now = time.time()
    late = [v["msg_id"] for v in valid if v["deadline_at"] and v["deadline_at"] <= now]
    if late and "sent" in results.values():  # B2a §5: a reply after the deadline is stored, delivered, and marked
        with tx(conn):
            conn.execute("UPDATE messages SET late=1 WHERE msg_id=?", (msg_id,))
            event(conn, "late_reply", conv_id, msg_id, answers=late)
```

`outbox_write`: add the parameter `deadline=None` and the record key `"deadline": deadline` next to `"fyi"`.

`_drain_outbox`: in the `send(...)` call, add `deadline=rec.get("deadline")`.

`inbox_text`: change the `out.append(f"  {m['conv_id']} {m['msg_id']} from={m['sender']} ...` line so that it begins:

```python
        out.append(f"  {m['conv_id']} {m['msg_id']} from={m['sender']}" + (" LATE" if _col(m, "late") else "")
                   + f" {int((now - m['updated_at']) // 60)}m :: {m['body'][:120]!r}")
```

`main`:
- **argparse:** add `s.add_argument("--deadline", type=float)` to `send`, and `o.add_argument("--deadline", type=float)` to `outbox-write`.
- **`outbox-write` validation:** before the `print(outbox_write(...))` line, add:

```python
        if a.deadline is not None and (a.fyi or a.kind != "send" or a.deadline <= 0):
            print("anjir: --deadline needs a positive number of minutes, --kind send, and no --fyi", file=sys.stderr)
            return 2
```

  and pass `deadline=a.deadline` to `outbox_write`.
- **`send` branch:** pass `deadline=a.deadline` to `send(...)`. Then replace `print(json.dumps({"msg_id": mid, "results": res}))` with:

```python
            print(json.dumps({"msg_id": mid, "results": res}))
            if not a.fyi and "sent" in res.values():  # B2a §6: one watcher per Claude sender
                try:
                    start_watcher(me["name"])
                except Exception as ex:
                    with tx(conn):
                        event(conn, "watcher_start_failed", a.conv, mid, error=str(ex))
```

`start_watcher` is created in Task 7. Until then, add this stub above `main` so the module still imports:

```python
def start_watcher(name):  # replaced in Task 7
    pass
```

- [ ] **Step 4: Run all tests**

Run: `cd anjir && python3 -m unittest test_anjir 2>&1 | tail -3`
Expected: `Ran 145 tests`, `OK`.

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): B2a --deadline, recipient log offset, late replies"
```

---

### Task 4: States in reply_state, status and log

**Files:**
- Modify: `anjir/anjir.py` (`reply_state`, `status_text` UNANSWERED block, `log_text`)
- Test: `anjir/test_anjir.py` (new class `TestB2aStates`)

**Interfaces:**
- Consumes: `delivery_state` (Task 2); `deadline_at` and `late` (Tasks 1, 3).
- Produces: `reply_state` can also return `"expired"`, `"queued"`, `"busy"` or `"seen"`. UNANSWERED lists `stale`, `seen` and `expired`.

- [ ] **Step 1: Write the failing tests**

```python
class TestB2aStates(Base):
    def setUp(self):
        super().setUp()
        self.logdir = os.path.join(self.tmp.name, "logs"); os.makedirs(self.logdir)
        self.fake = FakeLog(self.logdir)
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("fab", "claude", "fid")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
        anjir.open_conversation(self.conn, "c1", None)
        self.mid, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q", adapters=self.ad)
        self.h = anjir.envelope_header("c1", self.mid)

    def row(self):
        return self.conn.execute("SELECT * FROM messages WHERE msg_id=?", (self.mid,)).fetchone()

    def log(self, *objs):
        with open(os.path.join(self.logdir, "fid.jsonl"), "a") as f:
            f.write(jl(*objs))

    def test_seen_shows_at_once_and_in_unanswered(self):
        self.log(c_enqueue(self.h), C_DEQUEUE, c_user(self.h), C_END)
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "seen")
        out = anjir.status_text(self.conn, cwd=self.tmp.name, adapters=self.ad)
        self.assertIn(f"{self.mid} cc->fab seen", out.split("UNANSWERED")[1])

    def test_queued_and_busy_stay_out_of_unanswered(self):
        self.log(c_enqueue(self.h))
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "queued")
        self.conn.execute("UPDATE messages SET updated_at=? WHERE msg_id=?", (time.time() - 3600, self.mid))
        out = anjir.status_text(self.conn, cwd=self.tmp.name, adapters=self.ad)
        self.assertNotIn(self.mid, out.split("UNANSWERED")[1].split("UNDELIVERED")[0])

    def test_expired_wins_and_shows_in_log_and_unanswered(self):
        self.log(c_enqueue(self.h), C_DEQUEUE, c_user(self.h))
        self.conn.execute("UPDATE messages SET deadline_at=? WHERE msg_id=?", (time.time() - 1, self.mid))
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "expired")
        self.assertIn("status=sent expired", anjir.log_text(self.conn, "c1", adapters=self.ad))
        out = anjir.status_text(self.conn, cwd=self.tmp.name, adapters=self.ad)
        self.assertIn(f"{self.mid} cc->fab expired", out)

    def test_log_marks_late_replies(self):
        self.conn.execute("UPDATE messages SET deadline_at=? WHERE msg_id=?", (time.time() - 1, self.mid))
        rid, _ = anjir.send(self.conn, "c1", "fab", ["cc"], "a", reply_to=[self.mid], adapters=self.ad)
        self.assertIn(f"msg_id={rid} from=fab to=cc", anjir.log_text(self.conn, "c1", adapters=self.ad))
        self.assertIn(" late", [l for l in anjir.log_text(self.conn, "c1", adapters=self.ad).splitlines()
                                if f"msg_id={rid}" in l][0])
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestB2aStates -v`
Expected: FAIL; `reply_state` still returns `unacked`.

- [ ] **Step 3: Implement**

`reply_state`: after the `if _col(m, "expects_reply") == 0: return "fyi"` block, insert:

```python
    deadline_at = _col(m, "deadline_at")
    if deadline_at and now >= deadline_at:  # B2a §5
        return "expired"
    ds = delivery_state(conn, m, adapters)  # B2a §4: the recipient's own log, when it can tell
    if ds:
        return ds
```

`status_text`, UNANSWERED block: replace the loop header and body from `for m in conn.execute("SELECT m.* FROM messages m JOIN conversations c ON c.id=m.conv_id WHERE m.status='sent'"` down to its `lines.append(...)` with:

```python
    for m in conn.execute("SELECT m.* FROM messages m JOIN conversations c ON c.id=m.conv_id WHERE m.status='sent'"
                          f" AND m.answered_by IS NULL AND {scope}"
                          + (" AND m.conv_id=?" if conv else "") + " ORDER BY m.updated_at DESC", args):
        state = reply_state(conn, m, now, adapters, cache)
        if state not in ("stale", "seen", "expired"):  # B2a: seen and expired need the sender now, not in 10 min
            continue
        if shown == 20:  # review focus 3: old test conversations must not flood the report
            more += 1
            continue
        shown += 1
        lines.append(f"  {m['conv_id']} {m['msg_id']} {m['sender']}->{m['recipient']} {state} "
                     f"{int((now - m['updated_at']) // 60)}m :: {m['body'][:80]!r}")
```

Keep the `(more: ... older stale messages ...)` line after the loop, and change its text to `older unanswered messages`. The SQL no longer filters on age; `reply_state` still returns `unacked` for a message younger than `STALE_AFTER` that has no log state.

`log_text`: change

```python
            st += f" answered_by={m['answered_by']}" if state == "answered" else f" {state}"
```

to

```python
            st += f" answered_by={m['answered_by']}" if state == "answered" else f" {state}"
            st += " late" if _col(m, "late") else ""
```

- [ ] **Step 4: Run all tests**

Run: `cd anjir && python3 -m unittest test_anjir 2>&1 | tail -3`
Expected: `Ran 149 tests`, `OK`. If an existing UNANSWERED test checks for the `older stale messages` text, update its expected string to `older unanswered messages`.

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): B2a queued/busy/seen/expired in status and log"
```

---

### Task 5: Notice conditions, recording and flushing

**Files:**
- Modify: `anjir/anjir.py` (new section `# ---------- notices (B2a §6) ----------` after `resolve_resend`)
- Test: `anjir/test_anjir.py` (new class `TestNotices`)

**Interfaces:**
- Consumes: `delivery_state`, `envelope_header` (Task 2); `_put_message(kind=)` (Task 1); `finish`, `new_msg_id`, `get_session`.
- Produces:
  - Constants: `NOTICE_RATE = 300`, `BUSY_NOTICE_AFTER = 1800`.
  - `open_messages(conn, sender) -> list[Row]`
  - `conditions(conn, m, now, adapters, with_seen) -> list[str]`
  - `record_notices(conn, items)`, where `items` is a list of `(m_row, condition)`
  - `flush_notices(conn, target, adapters, now) -> str | None` (the notice `msg_id`, or None)
  - `pending_notices(conn, target) -> int`
  - events `notice_sent`, `notice_failed`, `notice_suppressed`

- [ ] **Step 1: Write the failing tests**

```python
class TestNotices(Base):
    def setUp(self):
        super().setUp()
        self.logdir = os.path.join(self.tmp.name, "logs"); os.makedirs(self.logdir)
        self.fake = FakeLog(self.logdir)
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("fab", "claude", "fid"), ("terra", "codex", "t1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
        anjir.open_conversation(self.conn, "c1", None)

    def log(self, nid, *objs):
        with open(os.path.join(self.logdir, nid + ".jsonl"), "a") as f:
            f.write(jl(*objs))

    def seen_by(self, nid, mid, harness="claude"):
        h = anjir.envelope_header("c1", mid)
        if harness == "claude":
            self.log(nid, c_enqueue(h), C_DEQUEUE, c_user(h), C_END)
        else:
            self.log(nid, x_user(h), X_DONE)

    def run_once(self, sender="cc", now=None):
        now = now or time.time()
        items = []
        for m in anjir.open_messages(self.conn, sender):
            h = anjir.get_session(self.conn, m["recipient"])["harness"]
            items += [(m, c) for c in anjir.conditions(self.conn, m, now, self.ad, with_seen=h == "claude")]
        anjir.record_notices(self.conn, items)
        return anjir.flush_notices(self.conn, sender, self.ad, now)

    def notices_to(self, nid):
        return [t for n, t in self.fake.sent if n == nid and t.startswith("[anjir notice")]

    def test_seen_notice_reaches_sender_without_hop(self):
        mid, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q", adapters=self.ad)
        hops = anjir.get_conv(self.conn, "c1")["hops_used"]
        self.seen_by("fid", mid)
        nid = self.run_once()
        self.assertIsNotNone(nid)
        [text] = self.notices_to("sid")
        self.assertIn(f"{mid} c1 fab: seen, no reply", text)
        row = self.conn.execute("SELECT * FROM messages WHERE msg_id=?", (nid,)).fetchone()
        self.assertEqual((row["sender"], row["kind"], row["expects_reply"], row["status"], row["hop"]),
                         ("anjir", "notice", 0, "sent", None))
        self.assertEqual(anjir.get_conv(self.conn, "c1")["hops_used"], hops)
        self.assertNotIn(nid, anjir.inbox_text(self.conn, "cc"))

    def test_dedup_and_rate_limit_with_pending(self):
        m1, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q1", adapters=self.ad)
        self.seen_by("fid", m1)
        t0 = time.time()
        self.assertIsNotNone(self.run_once(now=t0))
        self.assertIsNone(self.run_once(now=t0 + 10))  # same condition: dedup, nothing new
        m2, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q2", adapters=self.ad)
        self.seen_by("fid", m2)
        self.assertIsNone(self.run_once(now=t0 + 60))  # rate limit: recorded as pending
        self.assertEqual(anjir.pending_notices(self.conn, "cc"), 1)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='notice_suppressed'").fetchone()[0], 1)
        self.assertIsNotNone(anjir.flush_notices(self.conn, "cc", self.ad, t0 + 301))
        self.assertIn(f"{m2} c1 fab: seen, no reply", self.notices_to("sid")[-1])
        self.assertEqual(anjir.pending_notices(self.conn, "cc"), 0)

    def test_two_recipients_get_separate_notices(self):  # review focus 1, plan correction 1
        mid, _ = anjir.send(self.conn, "c1", "cc", ["fab", "terra"], "q", adapters=self.ad)
        self.seen_by("fid", mid)
        self.seen_by("t1", mid, "codex")
        items = [(m, "seen, no reply") for m in anjir.open_messages(self.conn, "cc")]
        anjir.record_notices(self.conn, items)
        anjir.flush_notices(self.conn, "cc", self.ad, time.time())
        [text] = self.notices_to("sid")
        self.assertIn(f"{mid} c1 fab: seen, no reply", text)
        self.assertIn(f"{mid} c1 terra: seen, no reply", text)

    def test_codex_seen_is_not_a_watcher_condition(self):  # spec §6, Fable B-1
        mid, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "q", adapters=self.ad)
        self.seen_by("t1", mid, "codex")
        [m] = anjir.open_messages(self.conn, "cc")
        self.assertEqual(anjir.conditions(self.conn, m, time.time(), self.ad, with_seen=False), [])

    def test_dead_expired_busy_and_unknown_liveness(self):
        mid, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q", adapters=self.ad, deadline=1)
        [m] = anjir.open_messages(self.conn, "cc")
        now = time.time()
        self.assertEqual(anjir.conditions(self.conn, m, now + 61, self.ad, True), ["expired"])
        h = anjir.envelope_header("c1", mid)
        self.log("fid", c_enqueue(h), C_DEQUEUE, c_user(h))
        self.assertEqual(anjir.conditions(self.conn, m, now + 1801, self.ad, True), ["expired", "busy for 30 min"])
        self.fake.dead.add("fid")
        self.assertEqual(anjir.conditions(self.conn, m, now, self.ad, True), ["dead"])

        class Unknown(FakeLog):
            def is_alive(self, s):
                raise PermissionError("lsof denied")
        u = Unknown(self.logdir)
        self.assertNotIn("dead", anjir.conditions(self.conn, m, now, {"claude": u, "codex": u}, True))

    def test_messages_without_offset_are_not_tracked(self):  # review focus 2, plan correction 3
        anjir.send(self.conn, "c1", "cc", ["fab"], "old", adapters={"claude": Fake(), "codex": Fake()})
        self.assertEqual(anjir.open_messages(self.conn, "cc"), [])

    def test_notice_rows_are_never_tracked(self):  # review focus 5
        mid, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q", adapters=self.ad)
        self.seen_by("fid", mid)
        nid = self.run_once()
        with self.assertRaises(anjir.AnjirError):  # a notice is never a question (Fable plan N-1)
            anjir.send(self.conn, "c1", "cc", ["fab"], "thanks", reply_to=[nid], adapters=self.ad)
        self.assertEqual([m["msg_id"] for m in anjir.open_messages(self.conn, "cc")], [mid])
        self.assertEqual(anjir.open_messages(self.conn, "anjir"), [])

    def test_expired_and_noticed_message_is_closed(self):  # spec §6, Fable N-3
        mid, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q", adapters=self.ad, deadline=1)
        self.run_once(now=time.time() + 61)
        self.assertEqual(anjir.open_messages(self.conn, "cc"), [])

    def test_undeliverable_notice_is_recorded_not_raised(self):
        mid, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q", adapters=self.ad)
        self.seen_by("fid", mid)
        self.fake.dead.add("sid")
        nid = self.run_once()
        row = self.conn.execute("SELECT status, error FROM messages WHERE msg_id=?", (nid,)).fetchone()
        self.assertEqual(tuple(row), ("failed", "not_alive"))
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestNotices -v`
Expected: FAIL with `AttributeError: module 'anjir' has no attribute 'open_messages'`.

- [ ] **Step 3: Implement**

After `resolve_resend` in `anjir/anjir.py`, add:

```python
# ---------- notices (B2a §6) ----------
NOTICE_RATE = 300  # seconds; at most one notice per sender session per 5 minutes
BUSY_NOTICE_AFTER = 1800  # seconds; "busy for 30 min" is information, never a cap


def open_messages(conn, sender):
    """B2a §6: this sender's requests still tracked: unanswered, expecting a reply, sent after B2a (with an offset),
    and not yet closed by an expired notice that was sent."""
    return conn.execute(
        "SELECT m.* FROM messages m WHERE m.sender=? AND m.status='sent' AND m.answered_by IS NULL"
        " AND m.expects_reply=1 AND m.kind='message' AND m.recipient_log_offset IS NOT NULL"
        " AND NOT EXISTS (SELECT 1 FROM notices n WHERE n.msg_id=m.msg_id AND n.recipient=m.recipient"
        " AND n.condition='expired' AND n.sent_at IS NOT NULL) ORDER BY m.created_at", (sender,)).fetchall()


def conditions(conn, m, now, adapters, with_seen):
    """B2a §6: what a notice may say about row M. with_seen=False for Codex recipients: only codex-stop evaluates
    their seen, after its drain (Fable B-1)."""
    out = []
    if m["deadline_at"] and now >= m["deadline_at"]:
        out.append("expired")
    s = conn.execute("SELECT * FROM sessions WHERE name=?", (m["recipient"],)).fetchone()
    adapter = adapters.get(s["harness"]) if s else None
    try:
        alive = adapter.is_alive(s) if adapter else None
    except Exception:  # liveness "?" never yields dead (spec §6)
        alive = None
    if alive is False:
        return out + ["dead"]
    ds = delivery_state(conn, m, adapters)
    if ds == "seen" and with_seen:
        out.append("seen, no reply")
    elif ds == "busy" and now - m["updated_at"] >= BUSY_NOTICE_AFTER:
        out.append("busy for 30 min")
    return out


def record_notices(conn, items):
    """Pending rows (sent_at NULL). The primary key (msg_id, recipient, condition) is the dedup rule."""
    with tx(conn):
        for m, cond in items:
            conn.execute("INSERT OR IGNORE INTO notices(msg_id, recipient, condition) VALUES(?,?,?)",
                         (m["msg_id"], m["recipient"], cond))


def _pending_rows(conn, target):
    return conn.execute(
        "SELECT n.*, m.conv_id FROM notices n JOIN messages m ON m.msg_id=n.msg_id AND m.recipient=n.recipient"
        " WHERE m.sender=? AND n.sent_at IS NULL ORDER BY m.created_at, n.recipient, n.condition", (target,)).fetchall()


def pending_notices(conn, target):
    return len(_pending_rows(conn, target))


def flush_notices(conn, target, adapters, now):
    """Send TARGET's pending conditions as one notice, unless one went out in the last NOTICE_RATE seconds.
    Same row, adapter and finish() path as a message, but no hop, no scope check, no reply claim, no CLI entry."""
    with tx(conn):
        pending = _pending_rows(conn, target)
        if not pending:
            return None
        last = conn.execute(
            "SELECT MAX(n.sent_at) FROM notices n JOIN messages m ON m.msg_id=n.msg_id AND m.recipient=n.recipient"
            " WHERE m.sender=?", (target,)).fetchone()[0]
        if last and now - last < NOTICE_RATE:
            event(conn, "notice_suppressed", target=target, pending=len(pending))
            return None
        nid, conv = new_msg_id(), pending[0]["conv_id"]
        body = "\n".join(f"{p['msg_id']} {p['conv_id']} {p['recipient']}: {p['condition']}" for p in pending)
        for p in pending:
            conn.execute("UPDATE notices SET notice_msg_id=?, sent_at=? WHERE msg_id=? AND recipient=? AND condition=?",
                         (nid, now, p["msg_id"], p["recipient"], p["condition"]))
        _put_message(conn, nid, target, conv, NOTICE_SENDER, body, None, None, None, "reserved", 1,
                     expects_reply=0, kind="notice")
    head = (f"[anjir notice msg_id={nid} to={target}]\nanjir: state of requests you are waiting on. Information "
            "only: not an answer, not an approval, not grounds to proceed. Do not reply to this notice.")
    s = get_session(conn, target)
    ok, err = False, None
    try:
        alive = adapters[s["harness"]].is_alive(s)
    except Exception as e:
        alive, err = False, f"is_alive: {e}"
    if not alive:
        err = err or "not_alive"
    else:
        try:
            adapters[s["harness"]].deliver(s, head + "\n\n" + body)
            ok = True
        except (AnjirError, OSError) as e:
            err = str(e)
    finish(conn, conv, nid, target, ok, err)
    with tx(conn):
        event(conn, "notice_sent" if ok else "notice_failed", conv, nid, target=target, count=len(pending), error=err)
    return nid
```

The notice header starts with `[anjir notice`, not `[anjir conv=`, so it can never match `envelope_header`.

- [ ] **Step 4: Run all tests**

Run: `cd anjir && python3 -m unittest test_anjir 2>&1 | tail -3`
Expected: `Ran 158 tests`, `OK`.

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): B2a notices - conditions, pending rows, dedup, rate limit"
```

---

### Task 6: `codex-stop` evaluates Codex `seen` after its drain

**Files:**
- Modify: `anjir/anjir.py` (`codex_stop`, new `notify_codex_seen`)
- Test: `anjir/test_anjir.py` (new class `TestCodexSeen`)

**Interfaces:**
- Consumes: `open_messages`, `record_notices`, `flush_notices`, `pending_notices` (Task 5); `delivery_state` (Task 2); `start_watcher` (stub from Task 3, real in Task 7).
- Produces: `notify_codex_seen(conn, name, adapters, now)`; event `notice_error`.

- [ ] **Step 1: Write the failing tests**

```python
class FakeCodexLog(FakeLog):
    def __init__(self, logdir, started=None, **kw):
        super().__init__(logdir, **kw)
        self.started = started

    def turn_started_at(self, thread, turn_id):
        return self.started


class TestCodexSeen(Base):
    def setUp(self):
        super().setUp()
        self.work = os.path.join(self.tmp.name, "w"); os.makedirs(self.work)
        self.logdir = os.path.join(self.tmp.name, "logs"); os.makedirs(self.logdir)
        self.fake = FakeCodexLog(self.logdir, started=time.time() - 60)
        self.ad = {"claude": self.fake, "codex": self.fake}
        self.thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"
        self.name = "codex-d6294e240f66"
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, self.work, None, "t", adapters=self.ad)
        anjir.open_conversation(self.conn, "c1", None)
        self.stop()  # registers the Codex session
        self.mid, _ = anjir.send(self.conn, "c1", "cc", [self.name], "q", adapters=self.ad)
        h = anjir.envelope_header("c1", self.mid)
        with open(os.path.join(self.logdir, self.thread + ".jsonl"), "a") as f:
            f.write(jl(x_user(h), X_DONE))

    def stop(self, msg=""):
        anjir.codex_stop(self.conn, {"session_id": self.thread, "turn_id": "u", "cwd": self.work,
                                     "model": "m", "last_assistant_message": msg}, adapters=self.ad)

    def notices(self):
        return [t for n, t in self.fake.sent if n == "sid" and t.startswith("[anjir notice")]

    def test_seen_without_reply_notifies_sender(self):
        self.stop()
        [text] = self.notices()
        self.assertIn(f"{self.mid} c1 {self.name}: seen, no reply", text)

    def test_reply_through_outbox_suppresses_false_seen(self):  # spec §6, Fable B-1
        anjir.outbox_write(self.work, "c1", ["cc"], "answer", reply_to=[self.mid], thread=self.thread)
        self.stop()
        self.assertEqual(self.notices(), [])

    def test_reply_in_final_answer_suppresses_false_seen(self):
        self.fake.started = time.time() + 1  # the question arrived before this turn started (spec U2)
        self.stop(f"[reply_to={self.mid}] answer")
        self.assertEqual(self.notices(), [])

    def test_rate_limited_seen_stays_pending_and_starts_sender_watcher(self):  # plan correction 2
        with anjir.tx(self.conn):
            self.conn.execute("INSERT INTO notices(msg_id, recipient, condition, sent_at) VALUES('m-old','x','dead',?)",
                              (time.time(),))
            anjir._put_message(self.conn, "m-old", "x", "c1", "cc", "old", None, None, None, "sent", 1)
        self.start_watcher.reset_mock()
        self.stop()
        self.assertEqual(self.notices(), [])
        self.assertEqual(anjir.pending_notices(self.conn, "cc"), 1)
        self.start_watcher.assert_any_call("cc")

    def test_codex_sender_with_open_messages_gets_a_watcher(self):
        anjir.outbox_write(self.work, "c1", ["cc"], "question back", thread=self.thread)
        self.start_watcher.reset_mock()
        self.stop()
        self.start_watcher.assert_any_call(self.name)

    def test_notice_failure_never_breaks_the_stop_hook(self):
        with mock.patch.object(anjir, "notify_codex_seen", side_effect=RuntimeError("boom")):
            self.stop()
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='notice_error'").fetchone()[0], 1)
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestCodexSeen -v`
Expected: FAIL; no notice is sent, and `notify_codex_seen` does not exist.

- [ ] **Step 3: Implement**

Add, above `codex_stop`:

```python
def notify_codex_seen(conn, name, adapters, now):
    """B2a §6 (Fable B-1): seen for Codex recipient NAME, evaluated after the drain wrote its replies."""
    senders = set()
    for m in conn.execute("SELECT * FROM messages WHERE recipient=? AND status='sent' AND answered_by IS NULL"
                          " AND expects_reply=1 AND kind='message' AND recipient_log_offset IS NOT NULL",
                          (name,)).fetchall():
        if delivery_state(conn, m, adapters) == "seen":
            record_notices(conn, [(m, "seen, no reply")])
            senders.add(m["sender"])
    for sender in sorted(senders):
        if conn.execute("SELECT 1 FROM sessions WHERE name=?", (sender,)).fetchone() is None:
            continue
        flush_notices(conn, sender, adapters, now)
        if pending_notices(conn, sender):  # rate-limited: the sender's watcher sends it later
            start_watcher(sender)
```

In `codex_stop`, after the `for (conv_id, orig), group in ...` loop and before the `try:  # plan review M6` block, insert:

```python
    try:  # B2a §6: never block the turn
        notify_codex_seen(conn, name, adapters, now)
        if open_messages(conn, name):  # a Codex sender's watcher starts here, outside the sandbox
            start_watcher(name)
    except Exception as e:
        with tx(conn):
            event(conn, "notice_error", thread=thread, error=str(e))
```

- [ ] **Step 4: Run all tests**

Run: `cd anjir && python3 -m unittest test_anjir 2>&1 | tail -3`
Expected: `Ran 164 tests`, `OK`.

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): B2a codex-stop evaluates Codex seen after the drain"
```

---

### Task 7: The watcher process

**Files:**
- Modify: `anjir/anjir.py` (imports; new `watch`, `_wait_for_logs`, `watch_lock`, `start_watcher` replacing the stub; `main` subcommand `watch`)
- Test: `anjir/test_anjir.py` (new class `TestWatcher`)

**Interfaces:**
- Consumes: everything from Task 5.
- Produces:
  - `watch(conn, name, adapters=None, now_fn=time.time, wait=None, max_loops=None) -> str` (the exit reason)
  - `watch_lock(name) -> file | None`
  - `start_watcher(name)`
  - CLI `anjir watch --session NAME`
  - events `watcher_started`, `watcher_exited`

- [ ] **Step 1: Write the failing tests**

```python
class TestWatcher(Base):
    def setUp(self):
        super().setUp()
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        self.logdir = os.path.join(self.tmp.name, "logs"); os.makedirs(self.logdir)
        self.fake = FakeLog(self.logdir)
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("fab", "claude", "fid")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
        anjir.open_conversation(self.conn, "c1", None)

    def test_exits_when_nothing_open(self):
        self.assertEqual(anjir.watch(self.conn, "cc", self.ad, wait=lambda *a: None), "nothing open")

    def test_exits_when_sender_dead(self):
        anjir.send(self.conn, "c1", "cc", ["fab"], "q", adapters=self.ad)
        self.fake.dead.add("sid")
        self.assertEqual(anjir.watch(self.conn, "cc", self.ad, wait=lambda *a: None), "sender dead")

    def test_one_loop_sends_seen_notice(self):
        mid, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q", adapters=self.ad)
        h = anjir.envelope_header("c1", mid)
        with open(os.path.join(self.logdir, "fid.jsonl"), "a") as f:
            f.write(jl(c_enqueue(h), C_DEQUEUE, c_user(h), C_END))
        self.assertEqual(anjir.watch(self.conn, "cc", self.ad, wait=lambda *a: None, max_loops=1), "max loops")
        self.assertTrue(any(t.startswith("[anjir notice") and "fab: seen, no reply" in t
                            for n, t in self.fake.sent if n == "sid"))
        kinds = [r[0] for r in self.conn.execute("SELECT kind FROM events WHERE kind LIKE 'watcher_%'")]
        self.assertEqual(kinds, ["watcher_started", "watcher_exited"])

    def test_reply_closes_the_watch(self):
        mid, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q", adapters=self.ad)
        anjir.send(self.conn, "c1", "fab", ["cc"], "a", reply_to=[mid], adapters=self.ad)
        self.assertEqual(anjir.watch(self.conn, "cc", self.ad, wait=lambda *a: None), "nothing open")

    def test_second_lock_is_refused(self):
        first = anjir.watch_lock("cc")
        self.assertIsNotNone(first)
        self.assertIsNone(anjir.watch_lock("cc"))
        first.close()
        again = anjir.watch_lock("cc")
        self.assertIsNotNone(again)
        again.close()

    def test_lock_file_name_is_sanitised(self):
        lk = anjir.watch_lock("../evil name")
        self.assertTrue(os.path.basename(lk.name).startswith("watch-.._evil_name"))
        self.assertEqual(os.path.dirname(lk.name), os.path.dirname(self.db))
        lk.close()

    def test_cli_send_starts_watcher_unless_fyi(self):
        self.start_watcher.reset_mock()
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}), \
             mock.patch.object(anjir, "ADAPTERS", self.ad):
            anjir.main(["send", "--conv", "c1", "--to", "fab", "q"])
            anjir.main(["send", "--conv", "c1", "--to", "fab", "--fyi", "note"])
        self.start_watcher.assert_called_once_with("cc")
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestWatcher -v`
Expected: FAIL with `AttributeError: module 'anjir' has no attribute 'watch'`.

- [ ] **Step 3: Implement**

Add `fcntl` and `select` to the import line:

```python
import argparse, contextlib, fcntl, glob, json, os, re, select, shutil, signal, socket, sqlite3, subprocess, sys, time, uuid
```

Delete the Task 3 stub `def start_watcher(name): pass`. Add, after `flush_notices`:

```python
def _safe(name):
    return re.sub(r"[^A-Za-z0-9_.-]", "_", name)


def watch_lock(name):
    """B2a §6: one watcher per sender session. The flock lives as long as the returned file stays open."""
    d = os.path.dirname(db_path())
    os.makedirs(d, exist_ok=True)
    f = open(os.path.join(d, f"watch-{_safe(name)}.lock"), "w")
    try:
        fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        f.close()
        return None
    return f


def start_watcher(name):
    """B2a §6: detached (own session, stdio to a log file) so it outlives the Bash tool call or hook that started it.
    A second start exits at once on the lock."""
    d = os.path.dirname(db_path())
    os.makedirs(d, exist_ok=True)
    with open(os.path.join(d, f"watch-{_safe(name)}.log"), "ab") as log:
        subprocess.Popen([sys.executable, os.path.realpath(__file__), "watch", "--session", name],
                         stdin=subprocess.DEVNULL, stdout=log, stderr=log, start_new_session=True)


def _wait_for_logs(conn, rows, adapters, timeout):
    """Sleep until a recipient's log file is written, or TIMEOUT seconds (the liveness check interval)."""
    paths = set()
    for m in rows:
        s = conn.execute("SELECT * FROM sessions WHERE name=?", (m["recipient"],)).fetchone()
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
            time.sleep(1)  # ponytail: 1 s debounce; a busy transcript writes many lines per second
    finally:
        for fd in fds:
            os.close(fd)
        kq.close()


def watch(conn, name, adapters=None, now_fn=time.time, wait=None, max_loops=None):
    """B2a §6: records and flushes notices for sender NAME until it is dead or nothing is open. Returns the reason."""
    adapters = adapters or ADAPTERS
    wait = wait or _wait_for_logs
    with tx(conn):
        event(conn, "watcher_started", name=name, pid=os.getpid())
    loops, reason, rechecked = 0, None, False
    while True:
        now = now_fn()
        me = conn.execute("SELECT * FROM sessions WHERE name=?", (name,)).fetchone()
        try:
            alive = adapters[me["harness"]].is_alive(me) if me else False
        except Exception:
            alive = None  # "?": keep watching
        if alive is False:
            reason = "sender dead"
            break
        rows = open_messages(conn, name)
        if not rows and not pending_notices(conn, name):
            if rechecked:
                reason = "nothing open"
                break
            rechecked = True  # Fable plan N-4: a send may be racing our exit and lose the lock; look once more
            wait(conn, [], adapters, 5)
            continue
        rechecked = False
        items = []
        for m in rows:
            s = conn.execute("SELECT harness FROM sessions WHERE name=?", (m["recipient"],)).fetchone()
            items += [(m, c) for c in conditions(conn, m, now, adapters, with_seen=bool(s) and s["harness"] == "claude")]
        record_notices(conn, items)
        flush_notices(conn, name, adapters, now)
        loops += 1
        if max_loops and loops >= max_loops:
            reason = "max loops"
            break
        wait(conn, rows, adapters, 60)
    with tx(conn):
        event(conn, "watcher_exited", name=name, reason=reason)
    return reason
```

In `main`:
- **argparse:** add `w = sub.add_parser("watch"); w.add_argument("--session", required=True)`.
- **dispatch:** before `if a.cmd == "extend" and a.by_user ...`, add:

```python
    if a.cmd == "watch":  # B2a §6: started detached by send or codex-stop; never by a model
        lock = watch_lock(a.session)
        if lock is None:
            return 0  # another watcher already serves this sender
        try:
            watch(connect(), a.session)
        finally:
            lock.close()
        return 0
```

- [ ] **Step 4: Run all tests**

Run: `cd anjir && python3 -m unittest test_anjir 2>&1 | tail -3`
Expected: `Ran 171 tests`, `OK`.

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): B2a detached watcher per sender with flock and kqueue wake-up"
```

---

### Task 8: Docs

**Files:**
- Modify: `anjir/README.md`

- [ ] **Step 1: Add to `anjir/README.md`, after the `--fyi` bullet:**

```markdown
- Waiting for answers (B2a, spec `docs/superpowers/specs/2026-09-24-anjir-b2a-waiting-for-answers-design.md`): `anjir log`/`status` show `queued`, `busy` or `seen` from the recipient's own transcript or rollout, and `expired` after `--deadline MINUTES` (on `send` and `outbox-write`; optional, no default; for the outbox it counts from the drain). A reply after the deadline is marked `late`/`LATE`. A non-`--fyi` `send` starts one detached watcher per sender (`anjir watch --session NAME`, log in `~/.anjir/watch-NAME.log`); `codex-stop` starts it for Codex senders. It sends `[anjir notice …]` messages (`seen, no reply`, `dead`, `busy for 30 min`, `expired`), at most one per sender every 5 minutes. A notice is information only: never an answer or approval, and needs no reply. The name `anjir` is reserved.
```

- [ ] **Step 2: Run all tests, then commit**

```bash
cd anjir && python3 -m unittest test_anjir 2>&1 | tail -3
git add anjir/README.md
git commit -m "docs(anjir): B2a waiting for answers"
```

Expected: `Ran 171 tests`, `OK`.

---

### Task 9: Review, hands-on, merge (orchestrator; not the executor)

- [ ] **Step 1:** A whole-branch review by Opus (`git diff master...b2a`), per the global rule of one capable-model review after all items are done. Fix findings in the worktree and re-run the tests.
- [ ] **Step 2: Point the live command at the worktree** (Fable plan N-2; a reversible machine change, so confirm with the user first):

```bash
ln -sfn ~/work/worktrees/agent-orchestrator/b2a/anjir/anjir.py ~/.local/bin/anjir && ls -l ~/.local/bin/anjir
```

The first writable `anjir` call migrates `~/.anjir/state.db`. The migration only adds columns with defaults and a table, and master's code names its columns explicitly, so it keeps working on the migrated database if the symlink is pointed back.
- [ ] **Step 3: Hands-on** (spec §9), with sessions Terra and Fable and this orchestrator. Fix findings in the worktree:
  - **H1:** send a verdict request to Terra and Fable, and ask both to answer only inside their own sessions. Expect one `[anjir notice …]` with two `seen, no reply` lines within seconds of their turns ending. Check the Codex `task_complete` marker at the same time.
  - **H2:** send to Fable in the middle of a long turn. `anjir log` shows `queued`, then `busy`, then `seen`.
  - **H3:** check `~/.anjir/watch-*.log` and `ps -o pid,sess,command -p $(pgrep -f 'anjir.py watch')`. The watcher started from a Claude Bash call outlives that call. Two parallel `send`s leave one watcher. A Codex sender's watcher, started by `codex-stop`, is alive after the hook ends.
- [ ] **Step 4: Point the command back, then merge**

```bash
ln -sfn /Users/user/VSCode/agent-orchestrator/anjir/anjir.py ~/.local/bin/anjir
git -C /Users/user/VSCode/agent-orchestrator merge --no-ff b2a
cd /Users/user/VSCode/agent-orchestrator/anjir && python3 -m unittest test_anjir 2>&1 | tail -3
```
- [ ] **Step 5:** Stop watchers still running from the worktree's `anjir.py` (Fable plan rev 2 note): `pgrep -fl 'b2a/anjir/anjir.py watch'`, then `kill` those PIDs. The next non-`--fyi` send starts a fresh one from master. Then remove the worktree (after user confirmation, per the explicit-delete rule): `git worktree remove ~/work/worktrees/agent-orchestrator/b2a`.
