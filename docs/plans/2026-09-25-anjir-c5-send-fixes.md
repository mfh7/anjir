# ANJIR C5: send fixes (cross-project start, mid-turn Codex replies) — design and plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

Status: revision 2, 2026-09-25 (Fabian review m-23b106155a92: count 400, per-line parse, left edge, notes).  Author: Claude Code (`claude-opus-5-5`, seat `pm`, native `27b4605a`). A bounded fix to existing flows, so design and plan share one document. The user asked for it without review gates (2026-09-25 14:17, "ya kerjakan, tanpa hitl"); Fabian and Luna Maya review in their place.

## 1. Evidence

**Cross-project start (session `brain`, `~/VSCode/brain-poc`, transcript `79786b5e`, 2026-09-25 ~14:10).** Three failures in a row, all verified in the transcript and in `anjir status`:
1. `anjir send --new --conv brain-autoinject --to pm "..."` without `--cross-project`. The CLI calls `open_conversation` (its own committed transaction, `anjir.py:3402`) before `send()` checks scope, so the refused first send left conversation `brain-autoinject` open with `cross_project=0` and 0 hops. It cannot be changed afterwards.
2. The retry `anjir send --cross-project --conv brain-autoinject ...` (no `--new`) is refused with the same error. `--cross-project` is only read together with `--new`, and nothing says so.
3. The error text `the user must start the conversation with --cross-project` made the session hand the command to the user through `!`. Nothing enforces a user gate: `--new --cross-project` has no `by_user_allowed` check. A `!` command runs inside the session's environment anyway, so `by_user_allowed` would be false there. The v1 spec (§ scope, line 147) makes this a behaviour rule ("set only when the user asked for a cross-project conversation"), not a tool gate. That stays.

**Mid-turn Codex reply (Luna Maya, `c4-plan-review`, 2026-09-25 13:02-13:07).** `pm` sent `m-bb18bc1d2fa1` at 13:02:57 while Luna's turn was running. Her rollout (`rollout-2026-09-24T13-10-38-01a0d209-...jsonl`) shows the id inside two `custom_tool_call_output` records at 13:04:07 and 13:04:15 (her own `anjir` status/inbox calls, in the same turn); the 06:04:15 tool output shows the FULL body of `m-bb18` (the earlier one at 06:04:07 shows only the id). She answered with `[reply_to=m-bb18bc1d2fa1] OK ...` in that turn's final message (13:06:56). `_group_replies` rejects any message created after the turn started (v1 §6, U2), so `codex-stop` recorded `reply_failed: reply_to not pending` and the verdict was lost. The queued envelope reached her only as a new turn at 13:07:16, and she had to answer again. U2 exists because a queued envelope reaches the model only in a later turn. It does not cover the case where the model read the message itself through a tool.

## 2. Design

1. **Atomic start.** Before `open_conversation`, `send --new` checks every recipient's scope against the conversation it is about to create (the same check the Codex outbox `--new` drain already runs, `anjir.py:1906`). A refused first send creates nothing.
2. **`--cross-project` without `--new`** exits 2 with: `--cross-project only applies with --new; conversation C keeps its scope: open a new one with --new --cross-project --conv NEW_ID`.
3. **Scope error text** (`_check_scope`): `S -> R crosses projects and conversation C is project-scoped; open a new conversation with --new --cross-project (only when the user asked for a cross-project conversation)`. No user gate is added.
4. **Mid-turn reply accepted when seen.** `_group_replies` still rejects a message created at or after the turn start, unless the Codex rollout shows the id and the full body seen in tool outputs of this turn (`function_call_output` or `custom_tool_call_output`, timestamp at or after the turn start). That is proof the model read the message itself in this turn, not just its id from a truncated `anjir status --inbox` line. New adapter method `Codex.saw_in_turn(thread, since, msg_id, body) -> bool`. It is best-effort: any read or parse error means `False` (the old behaviour).
5. Intended behaviour changes (Fabian C5 #5): `--cross-project` without `--new` is now refused even when every recipient is in the same project (it used to be ignored silently); `--new` on an existing conversation id with a cross-project recipient now fails with the scope error instead of `already exists`.
6. Known limit (Fabian C5 #4): a Codex session cannot start a cross-project conversation. `outbox-write --new` has no `--cross-project` and the drain always opens project-scoped. The new scope text still mentions `--new --cross-project`, which a Codex session cannot use. It asks the user or a Claude session instead. A flag for the outbox is left for a later slice, if it is ever needed.
7. Not in scope: repairing existing conversations (`brain-autoinject` stays as it is), a user gate for cross-project, and Claude replies (Claude replies go through `send --reply-to`, which U2 does not affect).

## 3. Global Constraints

- Stdlib only; Python 3.9 compatible. Tests never touch real `~/.anjir`, `~/.claude`, `~/.codex` (Base sets `ANJIR_DB`, `CLAUDE_HOME`, `CODEX_HOME`).
- Work in worktree `~/work/worktrees/agent-orchestrator/c5`, branch `c5` from `master`. Full suite with both interpreters before each commit, output redirected to a file (the shell filters output): `cd anjir && python3 -m unittest test_anjir > /tmp/c5a.log 2>&1; tail -3 /tmp/c5a.log; /usr/bin/python3 -m unittest test_anjir > /tmp/c5b.log 2>&1; tail -3 /tmp/c5b.log`.
- Expected counts: baseline 392 (3.9: skipped=28); after Task 1: 396; after Task 2: 400 (rev 1 said 401; Task 2 adds 4 tests). Review fixes then add 1 test (401), and removing a byte-identical duplicate test method (test_cli_waive_refused_inside_a_harness, never collected twice) keeps it at 401. Opus review (this revision) adds 1 rollback test (`TestSendScopeCli`) and 6 `saw_in_turn` body-proof tests (`TestMidTurnReply`): final count 408 (both interpreters, 3.9: skipped=28).

## 4. Review Focus

1. A `--new` send to several recipients where only the second crosses projects: nothing may be created (Task 1 `test_refused_new_send_creates_no_conversation` uses two recipients).
2. A tool output that merely contains a longer id with the same prefix: match the exact id string only (Task 2 `test_saw_in_turn_needs_the_exact_id`).
3. A rollout record before the turn start that mentions the id (an older turn): must not count (Task 2).

---

### Task 1: atomic cross-project start and clear errors

**Files:** Modify `anjir/anjir.py` (`_check_scope` near line 833; `main()` send branch near line 3402). Test `anjir/test_anjir.py` (new class `TestSendScopeCli` at the end).

- [ ] **Step 1: failing tests**

```python
class TestSendScopeCli(Base):
    """C5: cc (claude sid) and near (claude sid-near) in project p1; far (claude sid-far) in p2."""
    def setUp(self):
        super().setUp()
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, nid, pid in (("cc", "sid", "p1"), ("near", "sid-near", "p1"), ("far", "sid-far", "p2")):
            anjir.upsert_session(self.conn, name, "claude", nid, None, "/w", None, "t", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id=? WHERE name=?", (pid, name))

    def send(self, *argv):
        err = io.StringIO()
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}), \
             mock.patch.object(anjir, "ADAPTERS", self.ad), contextlib.redirect_stdout(io.StringIO()), \
             contextlib.redirect_stderr(err):
            rc = anjir.main(["send", *argv])
        return rc, err.getvalue()

    def convs(self, cid):
        return self.conn.execute("SELECT * FROM conversations WHERE id=?", (cid,)).fetchall()

    def test_refused_new_send_creates_no_conversation(self):
        rc, err = self.send("--new", "--conv", "x1", "--to", "near", "--to", "far", "hi")
        self.assertEqual(rc, 2)
        self.assertEqual(self.convs("x1"), [])
        self.assertIn("open a new conversation with --new --cross-project", err)
        self.assertNotIn("the user must", err)
        self.assertEqual(self.fake.sent, [])

    def test_new_cross_project_send_works(self):
        rc, _ = self.send("--new", "--cross-project", "--conv", "x2", "--to", "far", "hi")
        self.assertEqual(rc, 0)
        self.assertEqual(self.convs("x2")[0]["cross_project"], 1)
        self.assertEqual(len(self.fake.sent), 1)

    def test_cross_project_without_new_is_refused_with_advice(self):
        anjir.open_conversation(self.conn, "x3", "p1")
        rc, err = self.send("--cross-project", "--conv", "x3", "--to", "far", "hi")
        self.assertEqual(rc, 2)
        self.assertIn("--cross-project only applies with --new; conversation x3 keeps its scope", err)
        self.assertEqual(self.convs("x3")[0]["cross_project"], 0)

    def test_same_project_new_send_unchanged(self):
        rc, _ = self.send("--new", "--conv", "x4", "--to", "near", "hi")
        self.assertEqual(rc, 0)
        self.assertEqual(len(self.convs("x4")), 1)
```

- [ ] **Step 2: run, expect failures** (`python3 -m unittest test_anjir.TestSendScopeCli`): the first fails (conversation created, old text), the third fails (old text).

- [ ] **Step 3: implement**

`_check_scope`: replace the raise with

```python
        raise AnjirError(f"{sender['name']} -> {rcpt['name']} crosses projects and conversation {conv['id']} is "
                         "project-scoped; open a new conversation with --new --cross-project (only when the user "
                         "asked for a cross-project conversation)", 2)
```

Every caller must pass a conversation with an `id`: `send()` passes the row (has `id`); the outbox drain call near line 1906 passes a dict: add `"id": rec["conv"]` to it.

`main()` send branch: replace

```python
            if a.new:
                open_conversation(conn, a.conv, me["project_id"], cross_project=a.cross_project,
                                    max_hops=a.max_hops)
```
with
```python
            if a.cross_project and not a.new:  # C5: the flag only shapes a new conversation
                raise AnjirError(f"--cross-project only applies with --new; conversation {a.conv} keeps its scope: "
                                 "open a new one with --new --cross-project --conv NEW_ID", 2)
            if a.new:  # C5: check every recipient first, so a refused first send creates no conversation
                for rcpt in a.to:
                    _check_scope({"id": a.conv, "cross_project": int(a.cross_project), "project_id": me["project_id"]},
                                 me, get_session(conn, rcpt))
                open_conversation(conn, a.conv, me["project_id"], cross_project=a.cross_project,
                                  max_hops=a.max_hops)
```

If an existing test asserts the old text (`crosses projects` alone is fine), keep it passing; do not weaken it.

- [ ] **Step 4: class green, then both full suites (396).**
- [ ] **Step 5: commit** `fix(anjir): C5 atomic cross-project start and clear scope errors`.

---

### Task 2: accept a mid-turn Codex reply the model saw through a tool

**Files:** Modify `anjir/anjir.py` (`Codex` adapter near line 647; `_group_replies` and its call in `codex_stop`). Test `anjir/test_anjir.py` (`FakeCodex`; new class `TestMidTurnReply`).

- [ ] **Step 1: failing tests**

In `FakeCodex.__init__` add `self.saw = False` and a method:

```python
    def saw_in_turn(self, thread, since, msg_id):
        return self.saw
```

New class with the same setup as `TestCodexStop` (copied, not subclassed, so `TestCodexStop`'s tests do not run twice):

```python
class TestMidTurnReply(Base):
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

    def test_reply_seen_in_a_tool_output_during_the_turn_is_accepted(self):
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        q, _ = anjir.send(self.conn, "c1", "cc", ["codex-d6294e240f66"], "late?", adapters=self.ad)
        self.fake.saw = True  # the model read q through `anjir status --inbox` in this turn
        anjir.codex_stop(self.conn, self.payload(f"[reply_to={q}] seen answer"), adapters=self.ad)
        self.assertTrue(self.fake.sent[-1][1].endswith("\n\nseen answer"))
        self.assertIsNone(self.conn.execute("SELECT 1 FROM events WHERE kind='reply_failed'").fetchone())

    def rollout(self, records):
        d = os.path.join(os.environ["CODEX_HOME"], "sessions", "2026", "09", "25")
        os.makedirs(d, exist_ok=True)
        with open(os.path.join(d, f"rollout-2026-09-25T13-00-00-{self.thread}.jsonl"), "w") as f:
            for ts, typ, text in records:
                f.write(json.dumps({"timestamp": ts, "type": "response_item",
                                    "payload": {"type": typ, "output": [{"type": "input_text", "text": text}]}}) + "\n")

    def test_saw_in_turn_reads_tool_outputs_after_the_turn_start(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        self.rollout([("2026-09-25T05:59:00.000Z", "custom_tool_call_output", "old m-aaaaaaaaaaaa"),
                      ("2026-09-25T06:04:07.617Z", "custom_tool_call_output", "inbox m-bbbbbbbbbbbb from=pm"),
                      ("2026-09-25T06:05:00.000Z", "function_call_output", "log m-cccccccccccc")])
        self.assertTrue(anjir.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb"))
        self.assertTrue(anjir.Codex.saw_in_turn(self.thread, since, "m-cccccccccccc"))
        self.assertFalse(anjir.Codex.saw_in_turn(self.thread, since, "m-aaaaaaaaaaaa"))  # before the turn

    def test_saw_in_turn_needs_the_exact_id(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        self.rollout([("2026-09-25T06:04:07.617Z", "custom_tool_call_output", "m-bbbbbbbbbbbbX")])
        self.assertFalse(anjir.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb"))

    def test_saw_in_turn_ignores_assistant_text_and_missing_rollouts(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        self.rollout([("2026-09-25T06:04:07.617Z", "message", "m-bbbbbbbbbbbb")])
        self.assertFalse(anjir.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb"))
        self.assertFalse(anjir.Codex.saw_in_turn("no-such-thread", since, "m-bbbbbbbbbbbb"))
```

The existing `test_reply_to_message_delivered_during_turn_refused` (U2) must still pass unchanged (`saw` defaults to False).

- [ ] **Step 2: run, expect failures** (`python3 -m unittest test_anjir.TestMidTurnReply`).

- [ ] **Step 3: implement**

`Codex` adapter, after `turn_started_at`:

```python
    @staticmethod
    def saw_in_turn(thread, since, msg_id):
        """C5: True if a tool output at or after `since` in this thread's rollout contains msg_id exactly (the model
        read the message itself, e.g. through `anjir status --inbox`). Any error: False (U2 behaviour)."""
        try:
            pat = re.compile(re.escape(msg_id) + r"(?![0-9a-zA-Z])")
            with open(Codex.rollout(thread), encoding="utf-8") as f:
                for line in f:
                    if msg_id not in line:
                        continue
                    o = json.loads(line)
                    p = o.get("payload") or {}
                    if (o.get("type") == "response_item"
                            and p.get("type") in ("function_call_output", "custom_tool_call_output")
                            and datetime.fromisoformat(o["timestamp"].replace("Z", "+00:00")).timestamp() >= since
                            and pat.search(json.dumps(p.get("output")))):
                        return True
        except Exception:
            return False
        return False
```

`_group_replies`: new signature `_group_replies(conn, ids, name, started, adapters=None, thread=None)`; replace the U2 line with

```python
        if row and started is not None and row["created_at"] >= started and not (
                adapters and thread and adapters["codex"].saw_in_turn(thread, started, i)):
            row = None  # spec §6 (U2), C5: unless the model read it through a tool in this turn
```

`codex_stop`: pass them: `_group_replies(conn, ids, name, started, adapters, thread)`.

- [ ] **Step 4: class green, U2 test still green, both full suites (400).**
- [ ] **Step 5: commit** `fix(anjir): C5 accept a mid-turn Codex reply the model saw through a tool`.

---

### Task 3 (pm): review and merge

- [ ] Opus whole-branch review; apply accepted findings with tests.
- [ ] Merge `c5` into `master`; both full suites on master.
- [ ] Tell session `brain` (project `brain-poc`) through anjir that it can run the cross-project start itself with a new conversation id; update memory `project_anjir_wrapper_v1.md`.
