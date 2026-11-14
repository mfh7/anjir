# ANJIR B2b: verdict tracking — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A reviewer's `blocking:` reply opens a block that only the same reviewer's `OK` on a later `--verdict` request, or the user, can close. While a block is open, anjir refuses `--fyi` in that conversation, and git refuses the requester's commits and pushes.

**Architecture:** Everything stays in `anjir/anjir.py` and `anjir/test_anjir.py`.
- **Verdicts:** parsed from the start of every reply and stored on the reply row (`messages.verdict`).
- **Open blocks:** derived by a query (`open_blocks`), never stored.
- **Rules in `send()`:** no `--fyi` while blocked, room for the answers, and a reply to a verdict request must carry a verdict. They cover the CLI, the outbox drain and the Codex final-answer path.
- **Waive and adopt:** `waive` (user only) and `adopt` (a live session takes over a dead requester's block) close the lifecycle.
- **Commit gate:** `anjir gate`, run from git `pre-commit`, `pre-merge-commit` and `pre-push` hooks, identifies the session from inherited environment variables.

**Tech Stack:** Python 3 stdlib only, `unittest`, git hooks (`/bin/sh`).

**Spec:** `docs/superpowers/specs/2026-09-24-anjir-b2b-verdict-tracking-design.md` (rev 3, `176828f`; OK from Terra, Fable, Opus and the user).

**Executor:** Atria, one task at a time, with the same chain script as B2a. Anchors are verified by a dry run against the post-B2a code, and the result is diffed against the dry-run copy. There is no wall-clock cap, and nothing is committed until the end. **Precondition:** B2a is merged into `master`, and its code equals the B2a dry-run copy (checked in B2a's review step).

## Global Constraints

- stdlib only; no new dependency.
- Only `OK` and `blocking:` are verdicts. Synonyms (`Oke`, `setuju`, `LGTM`, `approved`) are not. `blocking` needs the colon.
- Verdicts are recorded from deployment onward. Rows from before B2b have `verdict IS NULL` and never form a block.
- `waive` needs `--by-user` and the `extend` tty rule, so an agent can never waive.
- `?` liveness never orphans a block, and `adopt` is refused unless the requester is definitely dead.
- The gate is not a security boundary. Out of scope, and known (spec §2, §6; Fable plan N-4):
  - `--no-verify` and `git -c core.hooksPath=/dev/null`;
  - `env -u CLAUDE_CODE_SESSION_ID` or another session's id, for the gate and for `send` (for example sending a reviewer's `OK` under the reviewer's session id, or `--fyi` from a second session of the requester) (Fable plan rev 2 N-2);
  - `ANJIR_DB=/nonexistent` (the gate exits 0);
  - commits in a repository without the hooks, or on an orphan branch (no project id);
  - fast-forward merges and server-side merges;
  - a hook that cannot find `anjir` or any `python3` (for example `PATH=/nonexistent /usr/bin/git commit` after the pinned interpreter is gone) warns and lets the commit through, on purpose, so a broken install never blocks the user's own commits (Fable plan rev 3 note);
  - a self-waive through a pseudo-tty without harness variables (`script -q /dev/null anjir waive … --by-user`), the same weakness as `extend --by-user`.
- A read-only, unmigrated database must never make `status`, `log`, `--inbox` or `gate` crash.
- Tests: `cd anjir && python3 -m unittest test_anjir`. 178 pass before this plan starts (after B2a and its review fixes); expected after each task: 181, 187, 196, 204, 211, 215.
- Inside the Codex seatbelt sandbox, `bind()` on a unix socket path is denied, which used to make `TestAdapters.test_claude_deliver_over_socket` error. From Task 1 Step 3 on, that test skips itself on exactly that `PermissionError`. The suite is then `OK (skipped=1)` in the sandbox and plain `OK` on the host; any other failure still fails. Every expected count below holds in both places (Terra plan review).
- Work in the worktree `~/work/worktrees/agent-orchestrator/b2b` on branch `b2b`. The live `~/.local/bin/anjir` changes only at the final merge.
- tmux for hands-on: only `/opt/homebrew/bin/tmux -S /tmp/<x>.sock -f /dev/null`; never `tmux -L`, never `kill-server`.

## Implementation decisions (reviewers: please check)

1. **Claude liveness for orphans.** `Claude.is_alive` only checks that the socket file exists, and a crashed session leaves that file behind. For orphan detection and `adopt`, a Claude session also has to accept a socket connection, as `doctor` checks. A refused connection or a missing file counts as dead; a sandbox `PermissionError` counts as `?`. Without this, a crashed requester's block would never be orphaned.
2. **Missing session row = dead.** If the requester's name no longer exists in `sessions`, it counts as definitely dead for orphan purposes. This is safe only because a rename of the same session now moves its messages and blocks to the new name (`upsert_session`, Fable plan B-1). A name can therefore only disappear when another session takes it over, which `upsert_session` allows only when the old one is dead. From inside a Codex sandbox, and for a Claude session registered without a socket, liveness is `?` (Fable plan N-1, N-2).
3. **Reviewer note on waive.** The note goes through a helper, `_deliver_from_anjir`, extracted from B2a's `flush_notices`. The note is a `kind='notice'` row from `anjir`, so it never counts as a hop and never expects a reply.
4. **Hop-room arithmetic.** It uses the cap the conversation *will* have once the new participants join (the same growth rule as `reserve`), so a new conversation with auto hops is not refused too early.
5. **Only delivered blocks count.** A block is a `blocking` reply with `status='sent'`. A capped or failed blocking reply was never received, so it does not block. The earlier block it answered stays open.

## Review Focus

1. The 11:29 incident: a revision sent `--fyi` after a block is refused on the direct path, the outbox path and the final-answer path (Task 3, `test_fyi_refused_while_blocked`, `test_outbox_and_final_answer_paths`).
2. An `OK` to a clarifying question, or to an earlier request, must not clear a block (Task 2).
3. A commit through `sh -c` from a gated session is still refused by the git hook, and a commit without the session environment passes (Task 5, `test_hook_refuses_real_commit`).
4. A requester that restarted: an orphaned block gates other sessions, `?` does not orphan it, and `adopt` then moves the gate (Task 5, `test_orphan_gates_everyone_until_adopt`).
5. A read-only, unmigrated database: no crash in `status`, `log` or `--inbox` (Task 6, `test_readonly_unmigrated`).

---

### Task 0: Worktree

- [ ] **Step 1**

```bash
git -C /Users/user/VSCode/agent-orchestrator worktree add ~/work/worktrees/agent-orchestrator/b2b -b b2b
cd ~/work/worktrees/agent-orchestrator/b2b/anjir && python3 -m unittest test_anjir 2>&1 | tail -3
```

Expected: `Ran 178 tests`, `OK`.

---

### Task 1: Columns, verdict parser, envelope flag

**Files:**
- Modify: `anjir/anjir.py` (`SCHEMA`, `MIGRATIONS`, new `VERDICT_RE`/`parse_verdict` after `parse_reply_header`, `build_envelope`)
- Test: `anjir/test_anjir.py` (new class `TestVerdictParse`)

**Interfaces:**
- Produces:
  - `messages` columns `asks_verdict`, `verdict`, `verdict_superseded_by`, `verdict_waived`, `verdict_adopted_by`;
  - `parse_verdict(text) -> "ok" | "blocking" | None`;
  - `build_envelope(..., verdict=False)`.

- [ ] **Step 1: Write the failing tests** (append to `anjir/test_anjir.py`)

```python
B2B_COLS = ("\n  asks_verdict INTEGER NOT NULL DEFAULT 0, verdict TEXT, verdict_superseded_by TEXT,"
            " verdict_waived INTEGER NOT NULL DEFAULT 0, verdict_adopted_by TEXT,")


class TestVerdictParse(Base):
    def test_parse(self):
        P = anjir.parse_verdict
        for t in ("OK", "ok.", "OK, looks good", "**OK**", "  OK", "[reply_to=m-1] OK. fine"):
            self.assertEqual(P(t), "ok", t)
        for t in ("blocking: x", "**blocking:** x", "Blocking : y", "[reply_to=m-1,m-2] blocking: z"):
            self.assertEqual(P(t), "blocking", t)
        for t in ("blocking I/O is slow", "LGTM", "setuju", "Oke", "okay", "Review utuh ... Satu blocking", "", None,
                  "OK?", "Ok-ish, but one thing", "OK -- blocking: x", "OK\u2014no"):
            self.assertIsNone(P(t), t)

    def test_envelope_verdict(self):
        env = anjir.build_envelope("c1", "m", "cc", None, None, 1, 6, [], verdict=True, harness="claude")
        self.assertIn(" verdict=required]", env.split("\n")[0])
        self.assertIn("must start with `OK` or `blocking: <reason>`", env)
        self.assertNotIn("verdict=required", anjir.build_envelope("c1", "m", "cc", None, None, 1, 6, []))

    def test_columns_and_migration(self):
        want = {"asks_verdict", "verdict", "verdict_superseded_by", "verdict_waived", "verdict_adopted_by"}
        self.assertTrue(want <= {r[1] for r in self.conn.execute("PRAGMA table_info(messages)")})
        path = os.path.join(self.tmp.name, "b2a.db")
        old = sqlite3.connect(path)
        old.executescript(anjir.SCHEMA.replace(B2B_COLS, ""))
        old.commit(); old.close()
        rw = anjir.connect(path)
        self.assertTrue(want <= {r[1] for r in rw.execute("PRAGMA table_info(messages)")})
        rw.close()
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestVerdictParse -v`
Expected: FAIL (`AttributeError: ... parse_verdict`).

- [ ] **Step 3: Implement**

In `SCHEMA`, the `messages` line
`  deadline_at REAL, late INTEGER NOT NULL DEFAULT 0, recipient_log_offset INTEGER, kind TEXT NOT NULL DEFAULT 'message',`
is followed by a new line (exactly the text of `B2B_COLS`, without the leading newline):

```
  asks_verdict INTEGER NOT NULL DEFAULT 0, verdict TEXT, verdict_superseded_by TEXT, verdict_waived INTEGER NOT NULL DEFAULT 0, verdict_adopted_by TEXT,
```

In `MIGRATIONS`, replace the last line
`              ("messages", "recipient_log_offset", "INTEGER"), ("messages", "kind", "TEXT NOT NULL DEFAULT 'message'"))`
with:

```python
              ("messages", "recipient_log_offset", "INTEGER"), ("messages", "kind", "TEXT NOT NULL DEFAULT 'message'"),
              ("messages", "asks_verdict", "INTEGER NOT NULL DEFAULT 0"), ("messages", "verdict", "TEXT"),  # B2b §8
              ("messages", "verdict_superseded_by", "TEXT"), ("messages", "verdict_waived", "INTEGER NOT NULL DEFAULT 0"),
              ("messages", "verdict_adopted_by", "TEXT"))
```

After the function `parse_reply_header` (it ends with `    return [i for i in m.group("ids").split(",") if i], text[m.end():]`), add:

```python
VERDICT_RE = re.compile(r"^(?:\*\*\s*)?(?:(?P<ok>ok)(?=$|[\s.,:*])|(?P<blocking>blocking)\s*(?:\*\*)?\s*:)", re.I)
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
    return "blocking"
```

In `anjir/test_anjir.py`, `TestAdapters.test_claude_deliver_over_socket`: replace the line `        srv.bind(path)` (it occurs once) with the following, so the suite is a usable checkpoint inside the Codex sandbox:

```python
        try:
            srv.bind(path)
        except PermissionError:  # Codex seatbelt denies AF_UNIX bind(); only this, nothing else, is skipped
            srv.close()
            self.skipTest("sandbox denies bind() on a unix socket path")
```

In `build_envelope`:
- add the parameter `verdict=False` after `fyi=False,`, so the signature line ends `resend_of=None, fyi=False, verdict=False,`;
- change `+ (" expects_reply=no" if fyi else "") + "]")` to `+ (" expects_reply=no" if fyi else "") + (" verdict=required" if verdict else "") + "]")`;
- after the `if fyi:` block, add:

```python
    if verdict:  # B2b §3
        how += " Your reply must start with `OK` or `blocking: <reason>`; anjir rejects any other reply to this message."
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 181 tests`, `OK`.
- [ ] **Step 5: No commit** (the controller commits at the end).

---

### Task 2: Open blocks

**Files:**
- Modify: `anjir/anjir.py` (new functions after `claim_replies`)
- Test: `anjir/test_anjir.py` (new `VBase`, new class `TestOpenBlocks`)

**Interfaces:**
- Consumes: the columns from Task 1.
- Produces: `open_blocks(conn, requester=None, conv_id=None) -> list[Row]`. Each row is the blocking reply with an extra column `requester`: the adopter if it was adopted, otherwise the original recipient.

- [ ] **Step 1: Write the failing tests**

```python
class VBase(Base):
    """Sessions cc (claude sid), fab (claude fid), terra (codex t1) in project p; conversation c1 (cap 12)."""
    def setUp(self):
        super().setUp()
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("fab", "claude", "fid"), ("terra", "codex", "t1")]:
            sock = f"/tmp/anjir-vbase-{name}.sock" if h == "claude" else None  # a socket-less Claude row is "?" (N-2)
            anjir.upsert_session(self.conn, name, h, nid, sock, "/w", None, "t", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        anjir.open_conversation(self.conn, "c1", "p", max_hops=12)

    def send(self, frm, to, text, conv="c1", **kw):
        return anjir.send(self.conn, conv, frm, to if isinstance(to, list) else [to], text, adapters=self.ad, **kw)[0]

    def row(self, mid, rcpt):
        return self.conn.execute("SELECT * FROM messages WHERE msg_id=? AND recipient=?", (mid, rcpt)).fetchone()

    def mark(self, mid, **cols):
        for k, v in cols.items():
            self.conn.execute(f"UPDATE messages SET {k}=? WHERE msg_id=?", (v, mid))

    def blocked(self):
        """cc asks terra; terra answers blocking. Returns (question, block)."""
        q = self.send("cc", "terra", "please review")
        b = self.send("terra", "cc", "blocking: fix x", reply_to=[q])
        self.mark(b, verdict="blocking")
        return q, b

    def blocks(self, requester="cc"):
        return [x["msg_id"] for x in anjir.open_blocks(self.conn, requester=requester)]


class TestOpenBlocks(VBase):
    def test_block_clears_only_on_ok_to_later_verdict_request(self):
        q, b = self.blocked()
        self.assertEqual(self.blocks(), [b])
        r = self.send("cc", "terra", "revision", reply_to=[b])
        self.mark(r, asks_verdict=1)
        ok = self.send("terra", "cc", "OK", reply_to=[r])
        self.mark(ok, verdict="ok")
        self.assertEqual(self.blocks(), [])

    def test_ok_to_later_plain_message_does_not_clear(self):  # spec §4, Terra rev 2 blocking
        q, b = self.blocked()
        d = self.send("cc", "terra", "is format X clear?", reply_to=[b])
        ok = self.send("terra", "cc", "OK", reply_to=[d])
        self.mark(ok, verdict="ok")
        self.assertEqual(self.blocks(), [b])

    def test_ok_to_earlier_request_does_not_clear(self):
        q1 = self.send("cc", "terra", "req 1")
        q2 = self.send("cc", "terra", "req 2")
        self.mark(q1, asks_verdict=1)
        self.mark(q2, asks_verdict=1)
        b = self.send("terra", "cc", "blocking: x", reply_to=[q1])
        self.mark(b, verdict="blocking")
        ok = self.send("terra", "cc", "OK", reply_to=[q2])
        self.mark(ok, verdict="ok")
        self.assertEqual(self.blocks(), [b])

    def test_waived_and_adopted(self):
        q, b = self.blocked()
        self.mark(b, verdict_waived=1)
        self.assertEqual(self.blocks(), [])
        self.mark(b, verdict_waived=0, verdict_adopted_by="fab")
        self.assertEqual(self.blocks("fab"), [b])
        self.assertEqual(self.blocks("cc"), [])

    def test_two_blocks_are_tracked_and_both_clear(self):
        q1, b1 = self.blocked()
        q2 = self.send("cc", "terra", "second")
        b2 = self.send("terra", "cc", "blocking: y", reply_to=[q2])
        self.mark(b2, verdict="blocking")
        self.assertEqual(self.blocks(), [b1, b2])
        r = self.send("cc", "terra", "revision for both")
        self.mark(r, asks_verdict=1)
        ok = self.send("terra", "cc", "OK", reply_to=[r])
        self.mark(ok, verdict="ok")
        self.assertEqual(self.blocks(), [])

    def test_cc_recipient_is_not_blocked(self):  # Fable plan N-8
        q = self.send("cc", "terra", "please review")
        b = self.send("terra", ["cc", "fab"], "blocking: fix x", reply_to=[q])
        self.mark(b, verdict="blocking")
        self.assertEqual((self.blocks("cc"), self.blocks("fab")), ([b], []))
```

- [ ] **Step 2: Run the tests and confirm they fail** (`AttributeError: ... open_blocks`).
- [ ] **Step 3: Implement.** After `claim_replies`, add:

```python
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
        if (requester is None or b["requester"] == requester) and not _block_cleared(conn, b):
            out.append(b)
    return out
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 187 tests`, `OK`.
- [ ] **Step 5: No commit.**

---

### Task 3: Rules in send, CLI and outbox flags

**Files:**
- Modify: `anjir/anjir.py` (`send`, `outbox_write`, `_drain_outbox`, `main`)
- Test: `anjir/test_anjir.py` (new class `TestVerdictSend`)

**Interfaces:**
- Consumes: `parse_verdict`, `open_blocks` (Tasks 1-2).
- Produces:
  - `send(..., verdict=False)`;
  - `outbox_write(..., verdict=False)`, with the record key `"verdict"`;
  - CLI `send --verdict` and `outbox-write --verdict`;
  - events `verdict_refused`, `verdict_recorded`, `verdict_superseded`.

- [ ] **Step 1: Write the failing tests**

```python
class TestVerdictSend(VBase):
    def test_fyi_refused_while_blocked(self):  # the 11:29 incident, spec §4 rule 1
        q = self.send("cc", "terra", "please review")
        b = self.send("terra", "cc", "blocking: fix x", reply_to=[q])
        self.assertEqual(self.row(b, "cc")["verdict"], "blocking")  # recorded on a plain reply (Fable B-1)
        with self.assertRaises(anjir.AnjirError) as cm:
            self.send("cc", "terra", "revision applied", reply_to=[b], fyi=True)
        self.assertIn("answered blocking", str(cm.exception))
        with self.assertRaises(anjir.AnjirError):
            self.send("cc", "fab", "unrelated note", fyi=True)
        anjir.open_conversation(self.conn, "c2", "p", max_hops=12)
        self.send("cc", "fab", "fyi elsewhere", conv="c2", fyi=True)  # another conversation is not blocked

    def test_discussion_allowed_and_does_not_clear(self):  # spec §4 rule 3
        q = self.send("cc", "terra", "please review")
        b = self.send("terra", "cc", "blocking: fix x", reply_to=[q])
        d = self.send("cc", "terra", "clarify: which x?", reply_to=[b])
        self.send("terra", "cc", "OK", reply_to=[d])
        self.assertEqual([x["msg_id"] for x in anjir.open_blocks(self.conn, requester="cc")], [b])

    def test_revision_with_verdict_clears(self):
        q = self.send("cc", "terra", "please review")
        b = self.send("terra", "cc", "blocking: fix x", reply_to=[q])
        r = self.send("cc", "terra", "revision", reply_to=[b], verdict=True)
        self.assertEqual(self.row(r, "terra")["asks_verdict"], 1)
        self.send("terra", "cc", "OK, fixed", reply_to=[r])
        self.assertEqual(anjir.open_blocks(self.conn, requester="cc"), [])

    def test_reply_to_verdict_request_needs_verdict(self):  # spec §3
        r = self.send("cc", "terra", "please decide", verdict=True)
        for text in ("Review done, looks fine", "LGTM"):
            with self.assertRaises(anjir.AnjirError) as cm:
                self.send("terra", "cc", text, reply_to=[r])
            self.assertIn("must start with OK or blocking", str(cm.exception))
        self.assertIsNone(self.row(r, "terra")["answered_by"])  # nothing claimed
        self.send("terra", "cc", "OK", reply_to=[r])
        n = self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='verdict_refused'").fetchone()[0]
        self.assertEqual(n, 2)

    def test_verdict_and_fyi_exclude_each_other(self):
        with self.assertRaises(anjir.AnjirError):
            self.send("cc", "terra", "x", verdict=True, fyi=True)

    def test_room_for_the_answers(self):  # spec §4 rule 2
        anjir.open_conversation(self.conn, "c3", "p", max_hops=4)
        self.send("cc", ["terra", "fab"], "first", conv="c3", verdict=True)  # 0 + 4 <= 4
        with self.assertRaises(anjir.AnjirError) as cm:
            self.send("cc", ["terra", "fab"], "second", conv="c3", verdict=True)  # 2 + 4 > 4
        self.assertIn("anjir extend", str(cm.exception))
        anjir.extend(self.conn, "c3", "more room")
        self.send("cc", ["terra", "fab"], "second", conv="c3", verdict=True)

    def test_new_request_supersedes_older_one(self):
        r1 = self.send("cc", "terra", "rev 1", verdict=True)
        r2 = self.send("cc", "terra", "rev 2", verdict=True)
        self.assertEqual(self.row(r1, "terra")["verdict_superseded_by"], r2)
        self.assertIsNone(self.row(r2, "terra")["verdict_superseded_by"])

    def test_outbox_and_final_answer_paths(self):  # review focus 1
        work = os.path.join(self.tmp.name, "w"); os.makedirs(work)
        thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"
        name = "codex-d6294e240f66"
        fc = FakeCodex(started=time.time() - 60)
        ad = {"claude": fc, "codex": fc}

        def stop(msg=""):
            anjir.codex_stop(self.conn, {"session_id": thread, "turn_id": "u", "cwd": work, "model": "m",
                                         "last_assistant_message": msg}, adapters=ad)
        stop()
        anjir.open_conversation(self.conn, "cx", "p", cross_project=True, max_hops=12)
        anjir.outbox_write(work, "cx", ["cc"], "please review", thread=thread)
        stop()
        qid = self.conn.execute("SELECT msg_id FROM messages WHERE body='please review'").fetchone()[0]
        anjir.send(self.conn, "cx", "cc", [name], "blocking: fix", reply_to=[qid], adapters=ad)
        anjir.outbox_write(work, "cx", ["cc"], "revised", fyi=True, thread=thread)
        stop()
        ev = [json.loads(r[0]) for r in self.conn.execute("SELECT detail FROM events WHERE kind='outbox_failed'")]
        self.assertTrue(any("answered blocking" in e.get("error", "") for e in ev))
        r = anjir.send(self.conn, "cx", "cc", [name], "decide", verdict=True, adapters=ad)[0]
        fc.started = time.time() + 1
        stop(f"[reply_to={r}] looks good to me")
        ev = [json.loads(r_[0]) for r_ in self.conn.execute("SELECT detail FROM events WHERE kind='reply_failed'")]
        self.assertTrue(any("must start with OK or blocking" in e.get("error", "") for e in ev))

    def test_cli_verdict_flags(self):
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        self.assertEqual(anjir.main(["outbox-write", "--conv", "c1", "--to", "cc", "--verdict", "--fyi", "x"]), 2)
        self.assertEqual(anjir.main(["outbox-write", "--conv", "c1", "--kind", "extend", "--verdict", "x"]), 2)
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}), \
             mock.patch.object(anjir, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["send", "--conv", "c1", "--to", "terra", "--verdict", "decide"]), 0)
        self.assertEqual(self.conn.execute("SELECT asks_verdict FROM messages WHERE body='decide'").fetchone()[0], 1)
```

- [ ] **Step 2: Run the tests and confirm they fail** (`TypeError: send() got an unexpected keyword argument 'verdict'`).
- [ ] **Step 3: Implement**

`send`: change the signature's end from `resend_of=None, fyi=False, deadline=None):` to `resend_of=None, fyi=False, deadline=None, verdict=False):`.

Directly after the line `    deadline_at = time.time() + deadline * 60 if deadline is not None else None`, insert:

```python
    if verdict and fyi:  # B2b §3
        raise AnjirError("--verdict and --fyi exclude each other", 2)
```

Directly after the block

```python
    if resend_of and not fyi:  # review M2: a resend keeps the original's FYI flag
        o = conn.execute("SELECT * FROM messages WHERE msg_id=? LIMIT 1", (resend_of,)).fetchone()
        fyi = bool(o) and _col(o, "expects_reply") == 0
```

insert:

```python
    if fyi:  # B2b §4 rule 1: never --fyi while a reviewer's block on this sender is open here
        blocks = open_blocks(conn, requester=sender_name, conv_id=conv_id)
        if blocks:
            b = blocks[0]
            with tx(conn):
                event(conn, "verdict_refused", conv_id, msg_id, rule="fyi_while_blocked", block=b["msg_id"])
            raise AnjirError(f"{b['sender']} answered blocking ({b['msg_id']}); send the revision with --verdict and "
                             f"wait for {b['sender']}'s OK, or ask the user to waive it", 2)
    if verdict:  # B2b §4 rule 2: room for every answer, with the cap the conversation will have
        base = conv["max_hops"]
        if _col(conv, "hops_auto"):
            names = (sender_name,) + tuple(r["name"] for r in rcpts)
            base = max(base, min(HOP_CEILING, HOP_UNIT * max(1, len(_participants(conn, conv_id, names)) - 1)))
        cap = base * conv["batches_granted"]
        if conv["hops_used"] + 2 * len(rcpts) > cap:
            with tx(conn):
                event(conn, "verdict_refused", conv_id, msg_id, rule="hop_room", used=conv["hops_used"], cap=cap)
            raise AnjirError(f"not enough hops for the answers (used {conv['hops_used']} of {cap}); run anjir extend "
                             f"--conv {conv_id} --reason R first", 2)
    reply_verdict = parse_verdict(text) if reply_to else None
    if reply_to and reply_verdict is None:  # B2b §3: a reply to a verdict request must carry a verdict
        ids = list(reply_to)
        asked = conn.execute(f"SELECT msg_id FROM messages WHERE msg_id IN ({','.join('?' * len(ids))})"
                             " AND recipient=? AND asks_verdict=1", (*ids, sender_name)).fetchone()
        if asked:
            with tx(conn):
                event(conn, "verdict_refused", conv_id, msg_id, rule="format", request=asked[0])
            raise AnjirError(f"a reply to verdict request {asked[0]} must start with OK or blocking: <reason>", 2)
```

In the `build_envelope(...)` call inside the recipients loop, change `resend_of=resend_of, fyi=fyi, harness=r["harness"])` to `resend_of=resend_of, fyi=fyi, verdict=verdict, harness=r["harness"])`.

In the recipients loop, directly after the line `        adapter = adapters[r["harness"]]`, insert (Fable plan N-3: marked before delivery, so a reply that arrives while `send` is still running already meets the format rule):

```python
        if verdict:
            conn.execute("UPDATE messages SET asks_verdict=1 WHERE msg_id=? AND recipient=?", (msg_id, r["name"]))
```

Directly after the block

```python
    if reply_to and "sent" not in results.values():  # capped/failed reply: the question stays answerable
        with tx(conn):
            conn.execute("UPDATE messages SET answered_by=NULL WHERE answered_by=?", (msg_id,))
```

insert:

```python
    if "sent" in results.values() and (verdict or reply_verdict):  # B2b §3
        with tx(conn):
            if verdict:
                for r in rcpts:
                    if results.get(r["name"]) != "sent":
                        continue
                    cur = conn.execute("UPDATE messages SET verdict_superseded_by=? WHERE conv_id=? AND sender=?"
                                       " AND recipient=? AND asks_verdict=1 AND answered_by IS NULL"
                                       " AND verdict_superseded_by IS NULL AND msg_id!=?",
                                       (msg_id, conv_id, sender_name, r["name"], msg_id))
                    if cur.rowcount:
                        event(conn, "verdict_superseded", conv_id, msg_id, recipient=r["name"], count=cur.rowcount)
            if reply_verdict:
                conn.execute("UPDATE messages SET verdict=? WHERE msg_id=?", (reply_verdict, msg_id))
                event(conn, "verdict_recorded", conv_id, msg_id, verdict=reply_verdict, answers=list(reply_to))
```

`outbox_write` (Fable plan N-5: the anchor text also occurs in `send`, so use the function's own lines): in `def outbox_write(`, change its second signature line `                 max_hops=None, resend_of=None, fyi=False, deadline=None):` to `                 max_hops=None, resend_of=None, fyi=False, deadline=None, verdict=False):`; and in its `json.dump` record, change `"deadline": deadline,` to `"deadline": deadline, "verdict": bool(verdict),`.

`_drain_outbox`: in the `send(...)` call, change `fyi=bool(rec.get("fyi")), deadline=rec.get("deadline"))` to `fyi=bool(rec.get("fyi")), deadline=rec.get("deadline"), verdict=bool(rec.get("verdict")))`.

`main`:
- **argparse:** after `s.add_argument("--deadline", type=float)`, add `s.add_argument("--verdict", action="store_true")`. After `o.add_argument("--deadline", type=float)`, add `o.add_argument("--verdict", action="store_true")`.
- **`outbox-write` validation:** before the line `        print(outbox_write(os.getcwd(), a.conv, a.to, a.text, _ids(a.reply_to), a.kind, new=a.new,`, insert:

```python
        if a.verdict and (a.fyi or a.kind != "send"):
            print("anjir: --verdict needs --kind send and no --fyi", file=sys.stderr)
            return 2
```

  and in that `outbox_write(...)` call change `fyi=a.fyi, deadline=a.deadline))` to `fyi=a.fyi, deadline=a.deadline, verdict=a.verdict))`.
- **`send` branch:** change `resend_of=a.resend_of, fyi=a.fyi, deadline=a.deadline)` to `resend_of=a.resend_of, fyi=a.fyi, deadline=a.deadline, verdict=a.verdict)`.

- [ ] **Step 4: Run all tests.** Expected: `Ran 196 tests`, `OK`.
- [ ] **Step 5: No commit.**

---

### Task 4: Waive and adopt

**Files:**
- Modify: `anjir/anjir.py` (refactor the tail of `flush_notices`; new `_deliver_from_anjir`, `_socket_accepts`, `_session_dead`, `waive`, `adopt`; `main`)
- Test: `anjir/test_anjir.py` (new class `TestWaiveAdopt`)

**Interfaces:**
- Consumes: `open_blocks` (Task 2).
- Produces:
  - `_deliver_from_anjir(conn, nid, conv, target, text, adapters) -> (ok, err)`
  - `_session_dead(conn, name, adapters, cache) -> True | False | None`, where None means `?`
  - `waive(conn, msg_id, reason, adapters=None, by_user=False, isatty=None, env=None) -> list[str]`, the reviewers it notified
  - `adopt(conn, block_id, caller, adapters=None)`
  - CLI `waive --msg M --reason R --by-user` and `adopt --block B`
  - events `verdict_waived`, `waive_refused_not_tty`, `verdict_adopted`

- [ ] **Step 1: Write the failing tests**

```python
class TestWaiveAdopt(VBase):
    def test_waive_needs_by_user_from_a_tty(self):
        q, b = self.blocked()
        for kw in ({"by_user": True, "isatty": False, "env": {}}, {"by_user": False, "isatty": True, "env": {}},
                   {"by_user": True, "isatty": True, "env": {"CLAUDE_CODE_SESSION_ID": "sid"}}):
            with self.assertRaises(anjir.AnjirError) as cm:
                anjir.waive(self.conn, b, "reason", adapters=self.ad, **kw)
            self.assertEqual(cm.exception.code, 4)
        self.assertEqual(self.blocks(), [b])

    def test_waive_clears_block_and_notes_reviewer(self):
        q, b = self.blocked()
        self.assertEqual(anjir.waive(self.conn, b, "reviewer gone", adapters=self.ad, by_user=True, isatty=True,
                                     env={}), ["terra"])
        self.assertEqual(self.blocks(), [])
        notes = [t for n, t in self.fake.sent if n == "t1" and t.startswith("[anjir notice")]
        self.assertTrue(any(f"waived your verdict on {b}: reviewer gone" in t for t in notes))
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='verdict_waived'").fetchone()[0], 1)

    def test_waive_pending_request(self):
        r = self.send("cc", "terra", "decide", verdict=True)
        anjir.waive(self.conn, r, "obsolete", adapters=self.ad, by_user=True, isatty=True, env={})
        self.assertEqual(self.row(r, "terra")["verdict_waived"], 1)

    def test_adopt_refused_while_requester_alive_or_unknown(self):
        q, b = self.blocked()
        with self.assertRaises(anjir.AnjirError):
            anjir.adopt(self.conn, b, "fab", adapters=self.ad, env={})

        class Unknown(Fake):
            def is_alive(self, s):
                raise PermissionError("lsof denied")
        u = Unknown()
        with self.assertRaises(anjir.AnjirError):
            anjir.adopt(self.conn, b, "fab", adapters={"claude": u, "codex": u}, env={})

    def test_adopt_dead_requester_then_revision_clears(self):  # spec §4 rule 4, Fable rev 2 B-1
        q, b = self.blocked()
        self.fake.dead.add("sid")
        anjir.adopt(self.conn, b, "fab", adapters=self.ad, env={})
        self.assertEqual((self.blocks("fab"), self.blocks("cc")), ([b], []))
        r = self.send("fab", "terra", "revision after restart", verdict=True)
        self.send("terra", "fab", "OK", reply_to=[r])
        self.assertEqual(self.blocks("fab"), [])

    def test_rename_keeps_the_block(self):  # Fable plan B-1
        q, b = self.blocked()
        anjir.upsert_session(self.conn, "cc-new", "claude", "sid", "/tmp/anjir-vbase-cc.sock", "/w", None, "t", adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='cc-new'")
        self.assertEqual(self.blocks("cc-new"), [b])
        with self.assertRaises(anjir.AnjirError):
            self.send("cc-new", "terra", "revised", fyi=True)
        with self.assertRaises(anjir.AnjirError):  # the requester is alive under its new name
            anjir.adopt(self.conn, b, "fab", adapters=self.ad, env={})
        # Claude /clear: new session id, same socket, new name (Fable plan rev 2 B-1)
        anjir.upsert_session(self.conn, "cc-clear", "claude", "sid2", "/tmp/anjir-vbase-cc.sock", "/w", None, "t",
                             adapters=self.ad)
        self.assertEqual((self.blocks("cc-clear"), self.blocks("cc-new")), ([b], []))
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='session_renamed'").fetchone()[0], 2)

    def test_liveness_for_orphans(self):  # plan decision 1, Fable plan N-1, N-2
        path = os.path.join("/tmp", f"anjir-b2b-{os.getpid()}.sock")
        srv = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        try:
            srv.bind(path)
        except PermissionError:
            srv.close()
            self.skipTest("sandbox denies bind() on a unix socket path")
        srv.close()  # the file stays, nobody listens: a crashed session
        self.addCleanup(lambda: os.path.exists(path) and os.remove(path))
        self.conn.execute("UPDATE sessions SET socket=? WHERE name='cc'", (path,))
        ads = {"claude": anjir.Claude, "codex": self.fake}
        self.assertIs(anjir._session_dead(self.conn, "cc", ads, {}, env={}), True)
        self.assertIsNone(anjir._session_dead(self.conn, "cc", ads, {}, env={"CODEX_SANDBOX": "seatbelt"}))
        self.conn.execute("UPDATE sessions SET socket=NULL WHERE name='cc'")
        self.assertIsNone(anjir._session_dead(self.conn, "cc", ads, {}, env={}))
        self.assertIs(anjir._session_dead(self.conn, "gone", ads, {}, env={}), True)

    def test_cli_waive_refused_inside_a_harness(self):
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}):
            self.assertEqual(anjir.main(["waive", "--msg", "m-x", "--reason", "r", "--by-user"]), 4)
```

- [ ] **Step 2: Run the tests and confirm they fail** (`AttributeError: ... waive`).
- [ ] **Step 3: Implement**

In `flush_notices`, replace the block

```python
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
```

with:

```python
    ok, err = _deliver_from_anjir(conn, nid, conv, target, head + "\n\n" + body, adapters)
```

Add, directly above `def flush_notices(`:

```python
def _deliver_from_anjir(conn, nid, conv, target, text, adapters):
    """Deliver an anjir-originated row that is already reserved (a notice or a waive note); no hop, no retry loop."""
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
            adapters[s["harness"]].deliver(s, text)
            ok = True
        except (AnjirError, OSError) as e:
            err = str(e)
    finish(conn, conv, nid, target, ok, err)
    return ok, err
```

After `open_blocks` (Task 2), add:

```python
def _socket_accepts(path):
    """True if a Claude session's socket accepts a connection; False if refused or missing; None if not checkable."""
    try:
        with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sk:
            sk.settimeout(2)
            sk.connect(path)
        return True
    except (ConnectionRefusedError, FileNotFoundError):
        return False
    except OSError:  # PermissionError inside a sandbox, a timeout: "?"
        return None


def _session_dead(conn, name, adapters, cache, env=None):
    """B2b §4 rule 4: True only when NAME is definitely dead (or its row is gone), None for "?", else False."""
    env = os.environ if env is None else env
    if name not in cache:
        s = conn.execute("SELECT * FROM sessions WHERE name=?", (name,)).fetchone()
        if s is None:
            cache[name] = True  # plan decision 2: gone without a rename (renames move messages, see upsert_session)
        elif env.get("CODEX_SANDBOX"):
            cache[name] = None  # Fable plan N-1: lsof and connect are not trustworthy from inside a Codex sandbox
        elif s["harness"] == "claude" and not s["socket"]:
            cache[name] = None  # Fable plan N-2: registered without a socket, liveness cannot be told
        else:
            try:
                adapter = adapters[s["harness"]]
                alive = adapter.is_alive(s)
                if alive and adapter is Claude:  # plan decision 1: a crash leaves the socket file behind
                    alive = _socket_accepts(s["socket"])
                cache[name] = None if alive is None else (alive is False)
            except Exception:
                cache[name] = None
    return cache[name]


def waive(conn, msg_id, reason, adapters=None, by_user=False, isatty=None, env=None):
    """B2b §5: only the user, from their own terminal, may proceed without an OK."""
    adapters = adapters or ADAPTERS
    if not reason.strip():
        raise AnjirError("--reason is required", 2)
    if not (by_user and by_user_allowed(isatty, env)):
        with tx(conn):
            event(conn, "waive_refused_not_tty", None, msg_id)
        raise AnjirError("waive needs --by-user from the user's own terminal", 4)
    rows = conn.execute("SELECT * FROM messages WHERE msg_id=? AND (verdict='blocking' OR asks_verdict=1)",
                        (msg_id,)).fetchall()
    if not rows:
        raise AnjirError(f"{msg_id} is neither a blocking verdict nor a verdict request", 2)
    conv = rows[0]["conv_id"]
    tty = os.ttyname(0) if sys.stdin.isatty() else None
    with tx(conn):
        conn.execute("UPDATE messages SET verdict_waived=1 WHERE msg_id=?", (msg_id,))
        event(conn, "verdict_waived", conv, msg_id, reason=reason, tty=tty)
    reviewers = sorted({r["sender"] for r in rows if r["verdict"] == "blocking"}
                       | {r["recipient"] for r in rows if r["asks_verdict"]})
    for rv in reviewers:
        if conn.execute("SELECT 1 FROM sessions WHERE name=?", (rv,)).fetchone() is None:
            continue
        nid, body = new_msg_id(), f"the user waived your verdict on {msg_id}: {reason}"
        with tx(conn):
            _put_message(conn, nid, rv, conv, NOTICE_SENDER, body, None, None, None, "reserved", 1,
                         expects_reply=0, kind="notice")
        _deliver_from_anjir(conn, nid, conv, rv, f"[anjir notice msg_id={nid} to={rv}]\nanjir: information only; "
                            f"do not reply.\n\n{body}", adapters)
    return reviewers


def adopt(conn, block_id, caller, adapters=None, env=None):
    """B2b §4 rule 4: a live session takes over the open block of a requester that is definitely dead."""
    adapters = adapters or ADAPTERS
    b = next((x for x in open_blocks(conn) if x["msg_id"] == block_id), None)
    if b is None:
        raise AnjirError(f"{block_id} is not an open block", 2)
    if _session_dead(conn, b["requester"], adapters, {}, env) is not True:
        raise AnjirError(f"requester {b['requester']} is alive or its liveness is unknown; only a dead requester's "
                         "block can be adopted", 2)
    me, conv = get_session(conn, caller), get_conv(conn, b["conv_id"])
    if not conv["cross_project"] and me["project_id"] != conv["project_id"]:
        raise AnjirError("adopt only works from the conversation's project", 2)
    with tx(conn):
        conn.execute("UPDATE messages SET verdict_adopted_by=? WHERE msg_id=? AND recipient=?",
                     (caller, block_id, b["recipient"]))
        event(conn, "verdict_adopted", b["conv_id"], block_id, old=b["requester"], new=caller)
```

`Claude` is defined later in the module than `_session_dead`. That is fine, because the name is looked up at call time.

`upsert_session` (Fable plan B-1: `register --name NEW` from the same session used to delete the old row, so the old name looked dead and its blocks became adoptable, while the live session under its new name was no longer blocked). Directly before the line `        conn.execute("DELETE FROM sessions WHERE name=? OR (harness=? AND native_id=?)"` in `upsert_session` (Fable plan rev 2 N-1: unique anchor), insert the block below. It matches the same rows the `DELETE` removes, including a Claude `/clear` that keeps the socket but gets a new session id (Fable plan rev 2 B-1):

```python
        prev = conn.execute("SELECT name FROM sessions WHERE name!=? AND ((harness=? AND native_id=?)"
                            " OR (? IS NOT NULL AND harness='claude' AND socket=?))",
                            (name, harness, native_id, socket_path, socket_path)).fetchone()
        if prev:  # same session, new name: its messages, blocks and notices follow it
            for col in ("sender", "recipient", "verdict_adopted_by"):
                conn.execute(f"UPDATE messages SET {col}=? WHERE {col}=?", (name, prev["name"]))
            conn.execute("UPDATE notices SET recipient=? WHERE recipient=?", (name, prev["name"]))
            event(conn, "session_renamed", old=prev["name"], new=name, harness=harness, native_id=native_id)
```

`main`:
- **argparse:** after `w = sub.add_parser("watch"); ...`, add:

```python
    wv = sub.add_parser("waive"); wv.add_argument("--msg", required=True); wv.add_argument("--reason", required=True)
    wv.add_argument("--by-user", action="store_true")
    ad_ = sub.add_parser("adopt"); ad_.add_argument("--block", required=True)
```

- **dispatch:** directly after the `if a.cmd == "extend" and a.by_user and not by_user_allowed():` block (its `return 4`), add:

```python
    if a.cmd == "waive" and not (a.by_user and by_user_allowed()):  # checked before any DB access, like extend
        print("anjir: waive needs --by-user from the user's own terminal", file=sys.stderr)
        return 4
```

- In the `elif` chain, before `        elif a.cmd == "extend":`, add:

```python
        elif a.cmd == "waive":
            print(", ".join(waive(conn, a.msg, a.reason, by_user=a.by_user)) or "waived")
        elif a.cmd == "adopt":
            adopt(conn, a.block, _caller_name(conn))
            print(f"adopted {a.block}")
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 204 tests`, `OK`.
- [ ] **Step 5: No commit.**

---

### Task 5: Gate and git hooks

**Files:**
- Modify: `anjir/anjir.py` (new `_try_event`, `gate`, `install_hooks`, and constants after `adopt`; `main`)
- Test: `anjir/test_anjir.py` (new class `TestGate`)

**Interfaces:**
- Consumes: `open_blocks`, `_session_dead` (Tasks 2 and 4).
- Produces:
  - `gate(conn, cwd, env=None, adapters=None) -> (int, list[str])`
  - `install_hooks(cwd) -> list[str]`
  - CLI `gate [--install-hooks]`
  - events `gate_blocked`, `gate_unregistered`

- [ ] **Step 1: Write the failing tests**

```python
class TestGate(VBase):
    def gate(self, env, adapters=None, proj="p"):
        with mock.patch.object(anjir, "project_id", return_value=proj):
            return anjir.gate(self.conn, "/r", env=env, adapters=adapters or self.ad)

    def test_no_env_and_unregistered(self):
        self.assertEqual(self.gate({}), (0, []))
        rc, lines = self.gate({"CLAUDE_CODE_SESSION_ID": "nope"})
        self.assertEqual(rc, 0)
        self.assertIn("not registered", lines[0])
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='gate_unregistered'").fetchone()[0], 1)

    def test_open_block_gates_until_ok(self):
        q, b = self.blocked()
        rc, lines = self.gate({"CLAUDE_CODE_SESSION_ID": "sid"})
        self.assertEqual(rc, 1)
        self.assertTrue(any(f"open block c1 {b}" in l for l in lines))
        r = self.send("cc", "terra", "revision", reply_to=[b], verdict=True)
        self.send("terra", "cc", "OK", reply_to=[r])
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "sid"})[0], 0)

    def test_other_project_and_pending_do_not_gate(self):
        q, b = self.blocked()
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "sid"}, proj="other")[0], 0)
        r = self.send("fab", "terra", "decide", verdict=True)
        rc, lines = self.gate({"CLAUDE_CODE_SESSION_ID": "fid"})
        self.assertEqual(rc, 0)
        self.assertTrue(any(f"pending verdict request c1 {r}" in l for l in lines))

    def test_orphan_gates_everyone_until_adopt(self):  # review focus 4
        q, b = self.blocked()
        self.fake.dead.add("sid")
        rc, lines = self.gate({"CLAUDE_CODE_SESSION_ID": "fid"})
        self.assertEqual(rc, 1)
        self.assertTrue(any(f"orphaned block c1 {b}" in l and "anjir adopt" in l for l in lines))
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "unregistered"})[0], 1)  # spec §6: orphans gate all

        class Unknown(Fake):
            def is_alive(self, s):
                raise PermissionError("lsof denied")
        u = Unknown()
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "fid"}, adapters={"claude": u, "codex": u})[0], 0)
        anjir.adopt(self.conn, b, "fab", adapters=self.ad, env={})
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "fid"})[0], 1)  # the adopter is gated
        self.assertEqual(self.gate({"CODEX_THREAD_ID": "t1"})[0], 0)  # others are not, once adopted

    def test_codex_requester_is_gated(self):  # spec §10 test 6, Fable plan N-8
        q = self.send("terra", "cc", "please review")
        b = self.send("cc", "terra", "blocking: no", reply_to=[q])
        self.assertEqual(self.gate({"CODEX_THREAD_ID": "t1", "CLAUDE_CODE_SESSION_ID": "sid"})[0], 1)  # Codex wins
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "sid"})[0], 0)

    def git_repo(self, name="repo"):
        repo = os.path.join(self.tmp.name, name)
        os.makedirs(repo)
        run = lambda *a: subprocess.run(["git", "-C", repo, *a], check=True, capture_output=True)
        run("init", "-q")
        run("-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "root")
        return repo

    def test_install_hooks(self):
        repo = self.git_repo()
        hooks = os.path.join(repo, ".git", "hooks")
        with open(os.path.join(hooks, "pre-commit"), "w") as f:
            f.write("#!/bin/sh\nexit 0\n")
        out = anjir.install_hooks(repo)
        self.assertEqual(out, ["pre-commit: installed", "pre-merge-commit: installed", "pre-push: installed"])
        self.assertTrue(os.path.exists(os.path.join(hooks, "pre-commit.local")))
        self.assertIn("already installed", anjir.install_hooks(repo)[0])
        other = self.git_repo("r2")
        subprocess.run(["git", "-C", other, "config", "core.hooksPath", ".husky"], check=True)
        with self.assertRaises(anjir.AnjirError):
            anjir.install_hooks(other)

    def test_hook_refuses_real_commit(self):  # review focus 3
        repo = self.git_repo()
        q, b = self.blocked()  # while c1 and the sessions share project p (send checks scope)
        self.conn.execute("UPDATE conversations SET project_id=?", (anjir.project_id(repo),))  # gate compares this
        anjir.install_hooks(repo, anjir_bin=os.path.abspath(anjir.__file__))
        env = {**os.environ, "ANJIR_DB": self.db, "PATH": "/usr/bin:/bin"}  # minimal PATH, no anjir on it (Fable B-3)
        env.pop("CODEX_THREAD_ID", None)
        commit = ["git", "-C", repo, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "--allow-empty", "-m", "x"]
        gated = {**env, "CLAUDE_CODE_SESSION_ID": "sid"}
        r = subprocess.run(commit, env=gated, capture_output=True, text=True)
        self.assertNotEqual(r.returncode, 0)
        self.assertIn("open block", r.stderr)
        r = subprocess.run(["sh", "-c", " ".join(commit)], env=gated, capture_output=True, text=True)
        self.assertNotEqual(r.returncode, 0)
        env.pop("CLAUDE_CODE_SESSION_ID", None)
        self.assertEqual(subprocess.run(commit, env=env, capture_output=True).returncode, 0)
```

- [ ] **Step 2: Run the tests and confirm they fail** (`AttributeError: ... gate`).
- [ ] **Step 3: Implement.** After `adopt`, add:

```python
def _try_event(conn, kind, **detail):
    """An event from a reader that may hold a read-only connection (gate inside a sandbox): best effort."""
    try:
        with tx(conn):
            event(conn, kind, **detail)
    except sqlite3.Error:
        pass


def gate(conn, cwd, env=None, adapters=None):
    """B2b §6: exit 1 while the calling session has an open block, or any requester's block in this project is
    orphaned. Pending requests are listed but never gate. Not a security boundary (spec §2)."""
    env = os.environ if env is None else env
    adapters = adapters or ADAPTERS
    tid, sid = env.get("CODEX_THREAD_ID"), env.get("CLAUDE_CODE_SESSION_ID")
    if not (tid or sid):
        return 0, []  # the user's own terminal
    try:
        me = ((session_by_native(conn, "codex", tid) if tid else None)
              or (session_by_native(conn, "claude", sid) if sid else None))
        proj = project_id(cwd)
        blocks = [b for b in open_blocks(conn) if get_conv(conn, b["conv_id"])["project_id"] == proj]
    except sqlite3.OperationalError:
        return 0, ["anjir gate: the database is not migrated for B2b; not gating"]
    lines, cache = [], {}
    if me is None:
        lines.append("anjir gate: this session is not registered, so its blocks cannot be found; not gating")
        _try_event(conn, "gate_unregistered", cwd=cwd)
    mine = [b for b in blocks if me is not None and b["requester"] == me["name"]]
    keys = {(b["msg_id"], b["recipient"]) for b in mine}
    orphans = [b for b in blocks if (b["msg_id"], b["recipient"]) not in keys
               and _session_dead(conn, b["requester"], adapters, cache, env) is True]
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
        _try_event(conn, "gate_blocked", blocks=[b["msg_id"] for b in mine + orphans])
        return 1, lines
    if me is not None:
        for p in conn.execute("SELECT msg_id, conv_id, recipient FROM messages WHERE sender=? AND asks_verdict=1"
                              " AND status='sent' AND answered_by IS NULL AND verdict_superseded_by IS NULL"
                              " AND verdict_waived=0", (me["name"],)).fetchall():
            lines.append(f"pending verdict request {p['conv_id']} {p['msg_id']} -> {p['recipient']} (not gating)")
    return 0, lines


HOOK_NAMES = ("pre-commit", "pre-merge-commit", "pre-push")
HOOK_MARK = "# anjir-gate (B2b)"


def install_hooks(cwd, anjir_bin=None, python=None):
    """B2b §6: gate hooks in the common git dir (so every worktree is covered); an existing hook runs first.
    Absolute paths (Fable plan B-3): a subprocess with a minimal PATH must not slip through."""
    anjir_bin = anjir_bin or shutil.which("anjir") or os.path.abspath(__file__)
    python = python or sys.executable
    def git(*a):
        return subprocess.run(["git", "-C", cwd, *a], capture_output=True, text=True, timeout=10)
    hp = git("config", "core.hooksPath")
    if hp.returncode == 0 and hp.stdout.strip():
        raise AnjirError(f"core.hooksPath is set ({hp.stdout.strip()}); add `anjir gate || exit 1` to its "
                         "pre-commit, pre-merge-commit and pre-push hooks instead", 2)
    r = git("rev-parse", "--path-format=absolute", "--git-common-dir")
    if r.returncode != 0:
        raise AnjirError(f"not a git repository: {cwd}", 2)
    d = os.path.join(r.stdout.strip(), "hooks")
    os.makedirs(d, exist_ok=True)
    done = []
    for name in HOOK_NAMES:
        path = os.path.join(d, name)
        if os.path.exists(path):
            with open(path, encoding="utf-8", errors="replace") as f:
                if HOOK_MARK in f.read():
                    done.append(f"{name}: already installed")
                    continue
            if os.path.exists(path + ".local"):
                raise AnjirError(f"{path} and {path}.local both exist; merge them by hand first", 2)
            os.rename(path, path + ".local")
        with open(path, "w", encoding="utf-8") as f:
            f.write(f"#!/bin/sh\n{HOOK_MARK}: refuse commits and pushes while this session has an open blocking "
                    "verdict\n"
                    'if [ -x "$0.local" ]; then "$0.local" "$@" || exit $?; fi\n'
                    f"A={shlex.quote(anjir_bin)}; PY={shlex.quote(python)}\n"
                    '[ -x "$PY" ] || PY=$(command -v python3)\n'  # Fable plan rev 2 B-2: a removed keg must not
                    'if [ ! -e "$A" ] || [ -z "$PY" ]; then\n'      # block every commit, the user's included
                    '  printf \'anjir gate: %s or python3 not found; not gating\\n\' "$A" >&2; exit 0\n'
                    'fi\n'
                    'exec "$PY" "$A" gate\n')
        os.chmod(path, 0o755)
        done.append(f"{name}: installed")
    return done
```

`main`:
- **argparse:** after the `adopt` parser, add `g = sub.add_parser("gate"); g.add_argument("--install-hooks", action="store_true")`.
- **import:** `install_hooks` uses `shlex`; change the module's import line `import argparse, contextlib, fcntl, glob, json, os, re, select, shutil, signal, socket, sqlite3, subprocess, sys, time, uuid` to `import argparse, contextlib, fcntl, glob, json, os, re, select, shlex, shutil, signal, socket, sqlite3, subprocess, sys, time, uuid`.
- **dispatch:** inside the `try:`, directly before `        if a.cmd in ("status", "log"):`, add:

```python
        if a.cmd == "gate":  # B2b §6: run by git hooks; lines go to stderr so git shows them
            if a.install_hooks:
                print("\n".join(install_hooks(os.getcwd())))
                return 0
            if not os.path.exists(db_path()):
                return 0
            try:
                conn = connect()
            except (OSError, sqlite3.Error):
                conn = connect(readonly=True)  # inside the Codex sandbox
            rc, lines = gate(conn, os.getcwd())
            if lines:
                print("\n".join(l if l.startswith("anjir gate") else f"anjir gate: {l}" for l in lines), file=sys.stderr)
            return rc
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 211 tests`, `OK`. `test_hook_refuses_real_commit` runs real `git` subprocesses. Inside the Codex sandbox it may fail on the temporary directory; the controller re-runs the suite outside the sandbox.
- [ ] **Step 5: No commit.**

---

### Task 6: Visibility in status, inbox and log

**Files:**
- Modify: `anjir/anjir.py` (`status_text`, `inbox_text`, `log_text`)
- Test: `anjir/test_anjir.py` (new class `TestVerdictVisibility`)

**Interfaces:**
- Consumes: `open_blocks` (Task 2).
- Produces: the `OPEN VERDICTS` section in `status`, the `BLOCKED` and `VERDICT REQUESTED` markers in `--inbox`, and the verdict tags in `log`.

- [ ] **Step 1: Write the failing tests**

```python
class TestVerdictVisibility(VBase):
    def test_status_open_verdicts(self):
        q, b = self.blocked()
        r = self.send("cc", "fab", "pending one", verdict=True)
        with mock.patch.object(anjir, "project_id", return_value="p"):
            out = anjir.status_text(self.conn, cwd="/r", adapters=self.ad)
        sec = out.split("OPEN VERDICTS")[1].split("UNANSWERED")[0]
        self.assertIn(f"c1 {b} terra blocks cc", sec)
        self.assertIn(f"c1 {r} cc->fab verdict pending", sec)

    def test_inbox_markers(self):
        q, b = self.blocked()
        self.send("cc", "fab", "decide", verdict=True)
        self.assertIn(f"BLOCKED c1 {b} by terra", anjir.inbox_text(self.conn, "cc"))
        self.assertIn("VERDICT REQUESTED", anjir.inbox_text(self.conn, "fab"))

    def test_log_tags(self):
        q = self.send("cc", "terra", "please review", verdict=True)
        b = self.send("terra", "cc", "blocking: fix x", reply_to=[q])
        out = anjir.log_text(self.conn, "c1", adapters=self.ad)
        self.assertIn(" asks_verdict", [l for l in out.splitlines() if f"msg_id={q}" in l][0])
        self.assertIn(" verdict=blocking", [l for l in out.splitlines() if f"msg_id={b}" in l][0])

    def test_readonly_unmigrated(self):  # review focus 5
        path = os.path.join(self.tmp.name, "b2a.db")
        old = sqlite3.connect(path)
        old.executescript(anjir.SCHEMA.replace(B2B_COLS, ""))
        old.execute("INSERT INTO conversations(id, max_hops) VALUES('old', 6)")
        old.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at, updated_at)"
                    " VALUES('m','b','old','a','hi','sent',1,1)")
        old.commit(); old.close()
        ro = anjir.connect(path, readonly=True)
        self.assertIn("(database not migrated for B2b)", anjir.status_text(ro, all_projects=True))
        self.assertIn("msg_id=m", anjir.log_text(ro, "old"))
        self.assertIn("INBOX b", anjir.inbox_text(ro, "b"))
        ro.close()
```

- [ ] **Step 2: Run the tests and confirm they fail** (no `OPEN VERDICTS` section yet).
- [ ] **Step 3: Implement**

`status_text`: directly before the line `    lines.append("UNANSWERED")  # spec §5: stale is diagnostic, so it stays out of NEEDS ATTENTION`, insert:

```python
    lines.append("OPEN VERDICTS")  # B2b §7
    try:
        for b in open_blocks(conn, conv_id=conv):
            if not (all_projects or conv or get_conv(conn, b["conv_id"])["project_id"] == proj):
                continue
            lines.append(f"  {b['conv_id']} {b['msg_id']} {b['sender']} blocks {b['requester']} "
                         f"{int((now - b['created_at']) // 60)}m :: {b['body'][:80]!r}")
        for p in conn.execute("SELECT m.* FROM messages m JOIN conversations c ON c.id=m.conv_id WHERE m.asks_verdict=1"
                              " AND m.status='sent' AND m.answered_by IS NULL AND m.verdict_superseded_by IS NULL"
                              f" AND m.verdict_waived=0 AND {scope}" + (" AND m.conv_id=?" if conv else "")
                              + " ORDER BY m.created_at", args):
            lines.append(f"  {p['conv_id']} {p['msg_id']} {p['sender']}->{p['recipient']} verdict pending "
                         f"({reply_state(conn, p, now, adapters, {})}) {int((now - p['updated_at']) // 60)}m")
    except sqlite3.OperationalError:  # a read-only reader of an unmigrated database
        lines.append("  (database not migrated for B2b)")
```

`inbox_text`:
- directly after the first line of the function body (`    now, out, more = time.time(), [f"INBOX {name}"], 0`), insert:

```python
    try:  # B2b §7: the caller's own open blocks come first
        for b in open_blocks(conn, requester=name):
            out.append(f"  BLOCKED {b['conv_id']} {b['msg_id']} by {b['sender']}: send the revision with --verdict "
                       f"and wait for OK :: {b['body'][:100]!r}")
    except sqlite3.OperationalError:
        pass
```

- in its `out.append(...)` for messages, change `+ (" LATE" if _col(m, "late") else "")` to `+ (" LATE" if _col(m, "late") else "") + (" VERDICT REQUESTED" if _col(m, "asks_verdict") else "")`.

`log_text`: change the line

```python
                   + (f" resend_of={_col(m, 'resend_of')}" if _col(m, 'resend_of') else ""))
```

to

```python
                   + (f" resend_of={_col(m, 'resend_of')}" if _col(m, 'resend_of') else "")
                   + (" asks_verdict" if _col(m, "asks_verdict") else "")
                   + (f" verdict={_col(m, 'verdict')}" if _col(m, "verdict") else "")
                   + (f" superseded_by={_col(m, 'verdict_superseded_by')}" if _col(m, "verdict_superseded_by") else "")
                   + (" waived" if _col(m, "verdict_waived") else "")
                   + (f" adopted_by={_col(m, 'verdict_adopted_by')}" if _col(m, "verdict_adopted_by") else ""))
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 215 tests`, `OK`.
- [ ] **Step 5: No commit.**

---

### Task 7: Docs

- [ ] **Step 1:** In `anjir/README.md`, after the B2a bullet, add:

```markdown
- Verdicts (B2b, spec `docs/superpowers/specs/2026-09-24-anjir-b2b-verdict-tracking-design.md`): a reply that starts with `OK` or `blocking: <reason>` is a verdict; synonyms are not. A `blocking:` reply opens a block on its recipient. The block is cleared only by the same reviewer's `OK` to a later message sent with `send --verdict` (the revision), or by the user: `anjir waive --msg M --reason R --by-user` from their own terminal. While a block is open, `--fyi` in that conversation is refused, and `anjir gate` (run by the git hooks from `anjir gate --install-hooks`) refuses the session's commits and pushes. A reply to a `--verdict` message must start with a verdict. `--verdict` needs room for every answer (`anjir extend` first). A restarted session takes over a dead requester's block with `anjir adopt --block B`. `status` shows OPEN VERDICTS; `--inbox` shows `BLOCKED` and `VERDICT REQUESTED`. Not a security boundary: `--no-verify` bypasses the hooks.
```

- [ ] **Step 2:** Run all tests (`Ran 215 tests`, `OK`). No commit.

---

### Task 8: Review, install, hands-on, merge (orchestrator; not the executor)

- [ ] **Step 1:** Diff the worktree against the B2b dry-run copy. An Opus review then covers the whole branch (`git diff master...b2b`). Fix findings and re-run the tests.
- [ ] **Step 2: Point the live command at the worktree** (as in B2a; Fable plan N-7): `ln -sfn ~/work/worktrees/agent-orchestrator/b2b/anjir/anjir.py ~/.local/bin/anjir`.
- [ ] **Step 3: Install the hooks in `agent-orchestrator`** (repository-local `.git/hooks`; confirm with the user first): `cd /Users/user/VSCode/agent-orchestrator && anjir gate --install-hooks`. The hooks call `~/.local/bin/anjir` by absolute path, so they follow the symlink.
- [ ] **Step 4: Rule text** (spec §11; global config, so ask the user first):
  - `~/.claude/CLAUDE.md` through the chezmoi source, then `chezmoi apply`, then commit and push;
  - `~/.codex/AGENTS.md` directly.
- [ ] **Step 5: Hands-on** (spec §10) with Terra and Fable:
  - **H1:** the memory-research case. Try `--fyi` (refused), `git commit` (refused), and `sh -c 'git commit …'` (refused). Send the revision with `--verdict`; after `OK`, the commit passes.
  - **H2:** a free-text answer to a `--verdict` message is refused.
  - **H3:** a subagent's `git commit` and a Codex session's `git commit` are both refused while blocked. From inside the Codex sandbox, `gate` must not treat a Claude requester as dead (Fable plan N-1).
- [ ] **Step 6: Point the command back, commit, merge:** `ln -sfn /Users/user/VSCode/agent-orchestrator/anjir/anjir.py ~/.local/bin/anjir`, commit in the worktree, `git -C /Users/user/VSCode/agent-orchestrator merge --no-ff b2b` (the git guard asks; expected), then run the tests on `master`.
- [ ] **Step 7:** Remove the worktree after user confirmation (explicit-delete rule).
