# ANJIR B1 Observability Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make message fate visible to the user and to the sending model, and give multi-party conversations a hop budget that scales with the number of participants.

**Architecture:** All changes stay in the single stdlib-only module `anjir/anjir.py` and its test file `anjir/test_anjir.py`, following v1's pattern. The schema gains two columns through a tolerant `ALTER TABLE` migration. `reserve()` grows the hop base inside its existing transaction. `codex-stop` collects the results of its drain and writes a per-thread report file. `status` and `log` gain reply states, and a new `doctor` subcommand checks the local setup.

**Tech Stack:** Python 3 stdlib (`sqlite3`, `subprocess`, `argparse`, `unittest`), SQLite WAL, macOS `lsof`.

**Spec:** `docs/superpowers/specs/2026-09-23-anjir-b1-observability-design.md` (revision 2, commit `d7928f9`).

**Plan revision 2:** applies an Opus dry-run review (every task applied to a scratch copy and tested): 1 critical (Task 3 log test), 4 important (resend keeps open reply ids; a dead session is never busy; `$CODEX_THREAD_ID` in the report sentence; a host killed by a signal fails), 7 minor.

## Global Constraints

- stdlib only; no new dependency, no new file in `anjir/` (spec §9: no new table either).
- Hop unit 6, base ceiling 30, `--max-hops` range 1–30 (spec §4).
- `STALE_AFTER = 600` seconds (spec §5).
- Delivery stays at-most-once: nothing in B1 resends automatically (spec §2, §7).
- Report path `<cwd>/.anjir/delivery/<thread-id>.json`, consumed by renaming to `<thread-id>.json.read`; report `version` is 1 (spec §6).
- `doctor` never delivers a message and never spends a model turn (spec §8).
- Every v1 test keeps passing; the suite runs with `cd anjir && python3 -m unittest -q test_anjir`.
- Match the file's style: dense code, short comments that cite the spec section, no type hints, no docstrings beyond one line.

## Review Focus

1. A read-only connection (Codex sandbox, `immutable=1`) to a database that has not been migrated yet must still render `status` and `log`. The reader sees rows without `resend_of`/`hops_auto` → Task 1 adds `_col()` and a test on a v1-shaped database.
2. A resend whose original message is not the caller's must fail cleanly (exit 2), not resend someone else's text → Task 2 test `test_resend_only_by_original_sender`.
3. `status` on a machine with dozens of old unanswered `sent` rows (this machine has ~10 test conversations from 2026-09-22/23) must stay readable → Task 3 limits UNANSWERED to the 20 newest and tests it.
4. A thread id that is not a UUID (a crafted payload, e.g. `../../x`) must never become a path → Task 4 test `test_report_rejects_bad_thread_id`.
5. `doctor` when `codex` is not on PATH, or the host binary is missing, must report `warn` and still exit 0 → Task 5 test `test_doctor_host_missing_is_warn`.

---

### Task 1: Schema migration and participant-scaled hop budget

**Files:**
- Modify: `anjir/anjir.py` (SCHEMA ~line 12-27, `connect` ~38-54, `open_conversation` ~95-102, `reserve` ~130-157, `main` parser + `send`/`outbox-write` branches ~614-712, `_drain_outbox` `new` branch ~460-466)
- Test: `anjir/test_anjir.py` (new class `TestHopBudget`, one test in `TestDb`, one in `TestCli`)

**Interfaces:**
- Produces: `HOP_UNIT = 6`, `HOP_CEILING = 30`; `open_conversation(conn, conv_id, project, cross_project=False, max_hops=None, peer_extensions=1)` where `max_hops=None` means auto; `_col(row, name)` returns `row[name]` or `None` when the column is absent; `_participants(conn, conv_id, extra)` returns a set of names.
- Consumes: nothing new.

- [ ] **Step 1: Write the failing tests**

Add to `anjir/test_anjir.py` after `class TestHops`:

```python
class TestHopBudget(Base):
    def setUp(self):
        super().setUp()
        for name in ("a", "b", "c", "d", "e", "f", "g"):
            self.conn.execute("INSERT INTO sessions(name, harness, native_id) VALUES(?,?,?)", (name, "claude", name))

    def cap(self, conv="c1"):
        c = anjir.get_conv(self.conn, conv)
        return c["max_hops"] * c["batches_granted"]

    def test_auto_base_grows_with_participants(self):  # spec §4 rule 1
        anjir.open_conversation(self.conn, "c1", None)
        self.assertEqual(anjir.reserve(self.conn, "c1", "m1", "a", "b", "x", None, None, None)[2], 6)
        self.assertEqual(anjir.reserve(self.conn, "c1", "m2", "a", "c", "x", None, None, None)[2], 12)
        for i, r in enumerate(("d", "e", "f", "g")):
            anjir.reserve(self.conn, "c1", f"n{i}", "a", r, "x", None, None, None)
        self.assertEqual(self.cap(), 30)  # 7 participants: min(30, 6*6)

    def test_auto_base_never_shrinks_and_explicit_is_fixed(self):
        anjir.open_conversation(self.conn, "c1", None)
        anjir.reserve(self.conn, "c1", "m1", "a", "b", "x", None, None, None)
        anjir.reserve(self.conn, "c1", "m2", "a", "c", "x", None, None, None)
        anjir.reserve(self.conn, "c1", "m3", "a", "b", "x", None, None, None)
        self.assertEqual(self.cap(), 12)
        anjir.open_conversation(self.conn, "c2", None, max_hops=4)
        anjir.reserve(self.conn, "c2", "k1", "a", "b", "x", None, None, None)
        anjir.reserve(self.conn, "c2", "k2", "a", "c", "x", None, None, None)
        self.assertEqual(self.cap("c2"), 4)

    def test_extension_adds_a_batch_of_current_base(self):  # spec §4 rule 3
        anjir.open_conversation(self.conn, "c1", None)
        anjir.reserve(self.conn, "c1", "m1", "a", "b", "x", None, None, None)
        anjir.reserve(self.conn, "c1", "m2", "a", "c", "x", None, None, None)
        self.assertEqual(anjir.extend(self.conn, "c1", "more"), 24)

    def test_unregistered_and_failed_outbox_names_do_not_count(self):  # spec §4 terms, Fable N-1
        anjir.open_conversation(self.conn, "c1", None)
        anjir._put_message(self.conn, "u1", "typo-name", "c1", "a", "x", None, None, None, "sent", 1, 1)
        anjir._put_message(self.conn, "u2", "c", "c1", "a", "x", None, None, None, "outbox_failed", 1)
        self.assertEqual(anjir.reserve(self.conn, "c1", "m1", "a", "b", "x", None, None, None)[2], 6)
        self.assertEqual(anjir.reserve(self.conn, "c1", "m2", "a", "c", "x", None, None, None)[2], 12)
```

Add to `class TestDb`:

```python
    def test_migrates_v1_database_and_readonly_reads_it(self):  # spec §9, review focus 1
        path = os.path.join(self.tmp.name, "v1.db")
        v1 = sqlite3.connect(path)
        v1.executescript(anjir.SCHEMA.replace(", hops_auto INTEGER NOT NULL DEFAULT 1", "")
                         .replace(", resend_of TEXT", ""))
        v1.execute("INSERT INTO conversations(id, max_hops) VALUES('old', 6)")
        v1.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at, updated_at)"
                   " VALUES('m','b','old','a','hi','sent',1,1)")
        v1.commit(); v1.close()
        ro = anjir.connect(path, readonly=True)  # not migrated yet: readers must cope
        self.assertIn("old", anjir.status_text(ro, all_projects=True))
        self.assertIn("msg_id=m", anjir.log_text(ro, "old"))
        ro.close()
        rw = anjir.connect(path)
        cols = {r[1] for r in rw.execute("PRAGMA table_info(conversations)")}
        self.assertIn("hops_auto", cols)
        self.assertEqual(rw.execute("SELECT hops_auto FROM conversations WHERE id='old'").fetchone()[0], 1)
        rw.close()
        anjir.connect(path).close()  # second migration: duplicate column is ignored (Fable N-5)
```

Add to `class TestCodexStop`:

```python
    def test_outbox_new_max_hops_reaches_the_conversation(self):  # spec §4 rule 2 through the drain
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        anjir.outbox_write(self.work, "cnew", ["cc"], "x", new=True, thread=self.thread, max_hops=2)
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        c = anjir.get_conv(self.conn, "cnew")
        self.assertEqual((c["max_hops"], c["hops_auto"]), (2, 0))

    def test_outbox_max_hops_out_of_range_is_refused(self):  # a hand-written record cannot bypass the ceiling
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        anjir.outbox_write(self.work, "cbad", ["cc"], "x", new=True, thread=self.thread, max_hops=99)
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        with self.assertRaises(anjir.AnjirError):
            anjir.get_conv(self.conn, "cbad")
```

Add to `class TestCli`:

```python
    def test_max_hops_flag_validation(self):  # spec §4 rule 2
        r = self.run_cli("outbox-write", "--new", "--max-hops", "31", "--conv", "x", "--to", "cc", "t",
                         cwd=self.tmp.name)
        self.assertEqual(r.returncode, 2)
        self.assertIn("--max-hops must be 1-30", r.stderr)
        r = self.run_cli("outbox-write", "--max-hops", "5", "--conv", "x", "--to", "cc", "t", cwd=self.tmp.name)
        self.assertEqual(r.returncode, 2)
        self.assertIn("--max-hops only works with --new", r.stderr)
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd anjir && python3 -m unittest -q test_anjir 2>&1 | tail -3`
Expected: FAILED, with errors in `TestHopBudget`, `test_migrates_v1_database_and_readonly_reads_it` and `test_max_hops_flag_validation`.

- [ ] **Step 3: Implement**

In `SCHEMA`, add the two columns (so a fresh database has them):
- in `CREATE TABLE IF NOT EXISTS conversations(...)`, change `peer_extensions_used INTEGER NOT NULL DEFAULT 0, state TEXT NOT NULL DEFAULT 'open', created_at REAL);` to `peer_extensions_used INTEGER NOT NULL DEFAULT 0, state TEXT NOT NULL DEFAULT 'open', created_at REAL, hops_auto INTEGER NOT NULL DEFAULT 1);`
- in `CREATE TABLE IF NOT EXISTS messages(...)`, change `hop INTEGER, created_at REAL, updated_at REAL,` to `hop INTEGER, created_at REAL, updated_at REAL, resend_of TEXT,`

The test in Step 1 strips `, hops_auto INTEGER NOT NULL DEFAULT 1` and `, resend_of TEXT` from `SCHEMA` to build a v1 database, so these two substrings must appear in `SCHEMA` exactly as written above.

After `SCHEMA`, add:

```python
MIGRATIONS = (("conversations", "hops_auto", "INTEGER NOT NULL DEFAULT 1"),  # spec §9
              ("messages", "resend_of", "TEXT"))
HOP_UNIT, HOP_CEILING = 6, 30  # spec §4
```

In `connect`, right after `conn.executescript(SCHEMA)`:

```python
        for table, col, decl in MIGRATIONS:  # CREATE TABLE IF NOT EXISTS never adds columns to an old table
            try:
                conn.execute(f"ALTER TABLE {table} ADD COLUMN {col} {decl}")
            except sqlite3.OperationalError as e:
                if "duplicate column" not in str(e):  # another process migrated first (Fable N-5)
                    raise
```

Add below `event()`:

```python
def _col(row, name):
    """A column added by a B1 migration; None on a database a read-only reader cannot migrate."""
    return row[name] if name in row.keys() else None
```

Replace `open_conversation`:

```python
def open_conversation(conn, conv_id, project, cross_project=False, max_hops=None, peer_extensions=1):
    """max_hops=None: the base grows with the participants (spec §4 rule 1); an int fixes it (rule 2)."""
    with tx(conn):
        if conn.execute("SELECT 1 FROM conversations WHERE id=?", (conv_id,)).fetchone():
            raise AnjirError(f"conversation {conv_id} already exists", 2)
        conn.execute("INSERT INTO conversations(id, project_id, cross_project, max_hops, peer_extensions,"
                     " created_at, hops_auto) VALUES(?,?,?,?,?,?,?)",
                     (conv_id, project, int(cross_project), max_hops or HOP_UNIT, peer_extensions, time.time(),
                      int(max_hops is None)))
        event(conn, "conv_open", conv_id, project=project, cross_project=bool(cross_project),
              max_hops=max_hops)
```

Add before `reserve`:

```python
COUNTED = ("reserved", "sent", "capped", "failed", "unknown")  # spec §4: real delivery rows only


def _participants(conn, conv_id, extra):
    known = {r["name"] for r in conn.execute("SELECT name FROM sessions")}
    names = set(extra)  # the hop being reserved: send() already resolved both names
    for r in conn.execute(f"SELECT sender, recipient FROM messages WHERE conv_id=? AND status IN"
                          f" ({','.join('?' * len(COUNTED))})", (conv_id,) + COUNTED):
        names.update(n for n in (r["sender"], r["recipient"]) if n in known)
    return names
```

In `reserve`, replace the first two lines inside `with tx(conn):`

```python
        conv = get_conv(conn, conv_id)
        cap = conv["max_hops"] * conv["batches_granted"]
```

with:

```python
        conv = get_conv(conn, conv_id)
        if _col(conv, "hops_auto"):  # spec §4 rule 1: grow the base, never shrink it
            base = min(HOP_CEILING, HOP_UNIT * max(1, len(_participants(conn, conv_id, (sender, recipient))) - 1))
            if base > conv["max_hops"]:
                conn.execute("UPDATE conversations SET max_hops=? WHERE id=?", (base, conv_id))
                event(conn, "hops_grown", conv_id, base=base)
                conv = get_conv(conn, conv_id)
        cap = conv["max_hops"] * conv["batches_granted"]
```

In `main`, parser: add to `send` (`s`) and `outbox-write` (`o`):

```python
    s.add_argument("--max-hops", type=int)
    o.add_argument("--max-hops", type=int)
```

Add a validator used by both branches, placed above `main`:

```python
def _max_hops_error(a):
    if a.max_hops is None:
        return None
    if not a.new:
        return "--max-hops only works with --new"
    if not 1 <= a.max_hops <= HOP_CEILING:
        return f"--max-hops must be 1-{HOP_CEILING}"
    return None
```

In the `outbox-write` branch, first thing:

```python
        err = _max_hops_error(a)
        if err:
            print(f"anjir: {err}", file=sys.stderr)
            return 2
```

and pass it into the record: change the `outbox_write(...)` call to `outbox_write(os.getcwd(), a.conv, a.to, a.text, _ids(a.reply_to), a.kind, new=a.new, max_hops=a.max_hops)`. In `outbox_write`, add the keyword `max_hops=None` and the field `"max_hops": max_hops` to the JSON record.

In the `send` branch, before `me = caller_session(conn)`:

```python
            err = _max_hops_error(a)
            if err:
                raise AnjirError(err, 2)
```

and change the open call to `open_conversation(conn, a.conv, me["project_id"], cross_project=a.cross_project, max_hops=a.max_hops)`.

In `_drain_outbox`, replace `open_conversation(conn, rec["conv"], sender["project_id"])` with:

```python
                        mh = rec.get("max_hops")  # the record is a plain file: re-check the 1-30 range
                        if mh is not None and not (isinstance(mh, int) and 1 <= mh <= HOP_CEILING):
                            raise ValueError(f"max_hops must be 1-{HOP_CEILING}")
                        open_conversation(conn, rec["conv"], sender["project_id"], max_hops=mh)
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd anjir && python3 -m unittest -q test_anjir 2>&1 | tail -3`
Expected: `OK` outside the Codex sandbox (inside it, only `test_claude_deliver_over_socket` errors).

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): B1 hop budget scales with participants; tolerant schema migration"
```

---

### Task 2: Explicit resend (`--resend-of`)

**Files:**
- Modify: `anjir/anjir.py` (`_put_message`, `reserve`, `build_envelope`, `send`, `outbox_write`, `_drain_outbox`, `log_text`, `main`)
- Test: `anjir/test_anjir.py` (new class `TestResend`, one `TestCli` test)

**Interfaces:**
- Consumes: `_col` (Task 1).
- Produces: `resolve_resend(conn, sender_name, resend_of, to, text)` → `(conv_id, recipients_list, text, reply_ids)` (reply_ids: the original's `reply_to` ids that are still unanswered for this sender); `send(..., resend_of=None)`; `build_envelope(..., resend_of=None)`; outbox record field `"resend_of"`.

- [ ] **Step 1: Write the failing tests**

```python
class TestResend(Base):
    def setUp(self):
        super().setUp()
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("terra", "codex", "t1"), ("fable", "claude", "f1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "test", adapters=self.ad)
        anjir.open_conversation(self.conn, "c1", anjir.project_id("/w"))
        self.mid, _ = anjir.send(self.conn, "c1", "cc", ["terra", "fable"], "original", adapters=self.ad)

    def test_default_recipients_are_the_undelivered_ones(self):  # spec §7
        self.conn.execute("UPDATE messages SET status='capped' WHERE msg_id=? AND recipient='fable'", (self.mid,))
        conv, rcpts, text, rt = anjir.resolve_resend(self.conn, "cc", self.mid, [], None)
        self.assertEqual((conv, rcpts, text, rt), ("c1", ["fable"], "original", []))

    def test_to_overrides_default_so_stale_can_be_resent(self):  # Terra blocking 2, Fable N-3
        conv, rcpts, text, _ = anjir.resolve_resend(self.conn, "cc", self.mid, ["terra"], "again")
        self.assertEqual((rcpts, text), (["terra"], "again"))
        mid2, res = anjir.send(self.conn, conv, "cc", rcpts, text, adapters=self.ad, resend_of=self.mid)
        self.assertEqual(res, {"terra": "sent"})
        self.assertEqual(self.conn.execute("SELECT resend_of FROM messages WHERE msg_id=?", (mid2,)).fetchone()[0],
                         self.mid)
        self.assertIn(f"resend_of={self.mid}]", self.fake.sent[-1][1].split("\n")[0])
        self.assertIn(f"resend_of={self.mid}", anjir.log_text(self.conn, "c1"))

    def test_resent_capped_reply_answers_the_question(self):  # plan review I1: the terra-arch-1 case
        anjir.open_conversation(self.conn, "c2", anjir.project_id("/w"), max_hops=1)
        q, _ = anjir.send(self.conn, "c2", "terra", ["cc"], "question?", adapters=self.ad)
        r1, res = anjir.send(self.conn, "c2", "cc", ["terra"], "reply", reply_to=[q], adapters=self.ad)
        self.assertEqual(res, {"terra": "capped"})
        anjir.extend(self.conn, "c2", "more")
        conv, rcpts, text, rt = anjir.resolve_resend(self.conn, "cc", r1, [], None)
        self.assertEqual((rcpts, rt), (["terra"], [q]))
        r2, res = anjir.send(self.conn, conv, "cc", rcpts, text, reply_to=rt, adapters=self.ad, resend_of=r1)
        self.assertEqual(res, {"terra": "sent"})
        self.assertEqual(self.conn.execute("SELECT answered_by FROM messages WHERE msg_id=?", (q,)).fetchone()[0],
                         r2)

    def test_to_must_name_recipients_of_the_original(self):
        with self.assertRaises(anjir.AnjirError) as e:
            anjir.resolve_resend(self.conn, "cc", self.mid, ["nobody"], None)
        self.assertIn("not a recipient", str(e.exception))

    def test_resend_only_by_original_sender(self):  # review focus 2
        with self.assertRaises(anjir.AnjirError) as e:
            anjir.resolve_resend(self.conn, "terra", self.mid, [], None)
        self.assertEqual(e.exception.code, 2)

    def test_nothing_to_resend(self):
        with self.assertRaises(anjir.AnjirError) as e:
            anjir.resolve_resend(self.conn, "cc", self.mid, [], None)  # both recipients got it
        self.assertIn("nothing to resend", str(e.exception))

    def test_outbox_resend_is_resolved_at_drain(self):
        work = os.path.join(self.tmp.name, "w2"); os.makedirs(work)
        fake = FakeCodex(started=time.time() - 60)
        ad = {"claude": fake, "codex": fake}
        thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"
        anjir.codex_stop(self.conn, {"session_id": thread, "turn_id": "t", "cwd": work}, adapters=ad)
        name = f"codex-{thread[-12:]}"
        self.conn.execute("UPDATE sessions SET project_id=? WHERE name=?", (anjir.project_id("/w"), name))
        mid, _ = anjir.send(self.conn, "c1", name, ["cc"], "from codex", adapters=ad)
        anjir.outbox_write(work, None, ["cc"], None, thread=thread, resend_of=mid)  # cc got it, so name it
        anjir.codex_stop(self.conn, {"session_id": thread, "turn_id": "t2", "cwd": work}, adapters=ad)
        row = self.conn.execute("SELECT body, recipient FROM messages WHERE resend_of=?", (mid,)).fetchone()
        self.assertEqual((row["body"], row["recipient"]), ("from codex", "cc"))
```

Add to `class TestCli`:

```python
    def test_outbox_write_resend_needs_no_conv_or_to(self):
        r = self.run_cli("outbox-write", "--resend-of", "m-abc", cwd=self.tmp.name)
        self.assertEqual(r.returncode, 0, r.stderr)
        rec = json.load(open(r.stdout.strip()))
        self.assertEqual((rec["resend_of"], rec["conv"], rec["text"]), ("m-abc", None, None))

    def test_resend_of_rejects_new_and_extend(self):  # plan review M4
        for extra in (["--new"], ["--kind", "extend"]):
            r = self.run_cli("outbox-write", "--resend-of", "m-abc", *extra, cwd=self.tmp.name)
            self.assertEqual(r.returncode, 2, extra)
            self.assertIn("--resend-of cannot be combined", r.stderr)
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd anjir && python3 -m unittest -q test_anjir 2>&1 | tail -3`
Expected: FAILED (`resolve_resend` missing, `resend_of` keyword unknown, CLI requires `--conv`).

- [ ] **Step 3: Implement**

`_put_message`: add the keyword `resend_of=None` and write it:

```python
def _put_message(conn, msg_id, recipient, conv_id, sender, body, reply_to, model, tier, status, attempts, hop=None,
                 resend_of=None):
    now = time.time()
    conn.execute("INSERT OR REPLACE INTO messages(msg_id, recipient, conv_id, sender, sender_model, sender_tier,"
                 " reply_to, body, status, attempts, hop, created_at, updated_at, resend_of)"
                 " VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                 (msg_id, recipient, conv_id, sender, model, tier, reply_to, body, status, attempts, hop, now, now,
                  resend_of))
```

`reserve`: add the keyword `resend_of=None` to its signature, and pass `resend_of=resend_of` to both `_put_message` calls inside it (the `capped` one and the `reserved` one).

`build_envelope`: add the keyword `resend_of=None`; change the header's closing to include it only when set:

```python
    head = (f"[anjir conv={conv_id} msg_id={msg_id} from={sender} model={model or 'unknown'} "
            f"tier={tier or 'unknown'} hop={hop}/{cap} reply_to={','.join(reply_to) if reply_to else '-'}"
            + (f" resend_of={resend_of}" if resend_of else "") + "]")
```

`send`: add the keyword `resend_of=None`; pass `resend_of=resend_of` to `reserve(...)` and to `build_envelope(...)`.

Add after `send`:

```python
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
        rcpts = sorted(r["recipient"] for r in rows if r["status"] != "sent")
        if not rcpts:
            raise AnjirError(f"nothing to resend: every recipient of {resend_of} got it; name one with --to", 2)
    # plan review I1: a resent reply must still answer the question(s) the original named, if still open
    rt = [i for i in (rows[0]["reply_to"] or "").split(",") if i and conn.execute(
        "SELECT 1 FROM messages WHERE msg_id=? AND recipient=? AND status='sent' AND answered_by IS NULL",
        (i, sender_name)).fetchone()]
    return rows[0]["conv_id"], rcpts, text if text is not None else rows[0]["body"], rt
```

`log_text`: after `f"hop={m['hop'] or '-'} reply_to={m['reply_to'] or '-'}"` append `+ (f" resend_of={_col(m, 'resend_of')}" if _col(m, 'resend_of') else "")` (inside the same `out.append(...)` expression).

`outbox_write`: add the keyword `resend_of=None` and the record field `"resend_of": resend_of`.

`_drain_outbox`, in the `else:` (send) branch, replace

```python
                    if not rec.get("to"):
                        raise ValueError("outbox record has no --to")
```

with

```python
                    if rec.get("resend_of"):  # spec §7: resolved here, where the database is writable
                        rec["conv"], rec["to"], rec["text"], rt = resolve_resend(
                            conn, name, rec["resend_of"], rec.get("to") or [], rec.get("text"))
                        rec["reply_to"] = rec.get("reply_to") or rt
                    if not rec.get("to"):
                        raise ValueError("outbox record has no --to")
```

and add `resend_of=rec.get("resend_of")` to the `send(...)` call there.

`main` parser:
- `send`: change `--conv` to not required, `--to` to `action="append", default=[]`, `text` to `nargs="?"`, add `s.add_argument("--resend-of")`.
- `outbox-write`: change `--conv` to not required, `text` to `nargs="?"`, add `o.add_argument("--resend-of")`.

`outbox-write` branch, after the `--max-hops` check, replace the existing `--to` check with:

```python
        if a.resend_of and (a.new or a.kind != "send"):  # plan review M4
            print("anjir: --resend-of cannot be combined with --new or --kind extend", file=sys.stderr)
            return 2
        if not a.resend_of and not (a.conv and a.text is not None):
            print("anjir: outbox-write needs --conv and TEXT (or --resend-of)", file=sys.stderr)
            return 2
        if a.kind == "send" and not a.to and not a.resend_of:
            print("anjir: outbox-write send requires --to", file=sys.stderr)
            return 2
```

and pass `resend_of=a.resend_of` to `outbox_write(...)`.

`send` branch: after `me = caller_session(conn)`:

```python
            rt = []
            if a.resend_of:
                if a.new:
                    raise AnjirError("--resend-of cannot be combined with --new", 2)
                a.conv, a.to, a.text, rt = resolve_resend(conn, me["name"], a.resend_of, a.to, a.text)
            elif not (a.conv and a.to and a.text is not None):
                raise AnjirError("send needs --conv, --to and TEXT (or --resend-of)", 2)
```

and change the `send(...)` call to `send(conn, a.conv, me["name"], a.to, a.text, _ids(a.reply_to) or rt, resend_of=a.resend_of)`.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd anjir && python3 -m unittest -q test_anjir 2>&1 | tail -3`
Expected: `OK` outside the sandbox.

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): B1 explicit resend with --resend-of"
```

---

### Task 3: Reply states (answered / unacked / stale) in `status` and `log`

**Files:**
- Modify: `anjir/anjir.py` (`Claude`, `Codex` adapters; new `reply_state`; `status_text`; `log_text`)
- Test: `anjir/test_anjir.py` (new class `TestReplyState`, adapter tests in `TestAdapters`)

**Interfaces:**
- Consumes: `_col` (Task 1).
- Note: age is measured from `updated_at` (the time the row reached `sent`), not creation time; `finish` sets it on delivery.
- Produces: `STALE_AFTER = 600`; adapter method `is_mid_turn(s)` → `True`, `False` or `None` (unknown) on `Claude`, `Codex` and the test doubles; `reply_state(conn, row, now, adapters, cache)` → `"answered"`, `"unacked"` or `"stale"`.

- [ ] **Step 1: Write the failing tests**

Add to `class Fake` (test double) a configurable mid-turn set, so existing tests keep working:

```python
    busy = frozenset()

    def is_mid_turn(self, s):
        return s["native_id"] in self.busy
```

Add to `class TestAdapters`:

```python
    def test_claude_mid_turn_from_transcript(self):  # spec §5, Fable N-2; format checked 2026-09-23
        p = os.path.join(os.environ["CLAUDE_HOME"], "projects", "-x", "sid2.jsonl")
        self.write(p, [{"type": "assistant", "message": {"model": "m", "stop_reason": "tool_use", "content": []}},
                       {"type": "user", "message": {"content": [{"type": "tool_result"}]}}])
        self.assertTrue(anjir.Claude.is_mid_turn({"native_id": "sid2"}))
        self.write(p, [{"type": "user", "message": {"content": "hi"}},
                       {"type": "assistant", "message": {"model": "m", "stop_reason": "end_turn", "content": []}},
                       {"type": "system", "subtype": "x"}])
        self.assertFalse(anjir.Claude.is_mid_turn({"native_id": "sid2"}))
        self.assertIsNone(anjir.Claude.is_mid_turn({"native_id": "missing"}))

    def test_codex_mid_turn_from_rollout(self):
        tid = "01a0c6d4-0000-7000-8000-000000000001"
        p = os.path.join(os.environ["CODEX_HOME"], "sessions", "2026", "09", "23", f"rollout-x-{tid}.jsonl")
        ev = lambda t: {"type": "event_msg", "payload": {"type": t}}
        self.write(p, [ev("task_started"), ev("task_complete"), ev("task_started")])
        self.assertTrue(anjir.Codex.is_mid_turn({"native_id": tid}))
        self.write(p, [ev("task_started"), ev("turn_aborted")])
        self.assertFalse(anjir.Codex.is_mid_turn({"native_id": tid}))
```

(`self.write(path, objs)` already exists in `TestAdapters`; it writes one JSON object per line and creates parent directories. Check its body first and use it as is.)

New class:

```python
class TestReplyState(Base):
    def setUp(self):
        super().setUp()
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("terra", "codex", "t1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "test", adapters=self.ad)
        anjir.open_conversation(self.conn, "c1", anjir.project_id("/w"))
        self.mid, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "question", adapters=self.ad)

    def row(self):
        return self.conn.execute("SELECT * FROM messages WHERE msg_id=?", (self.mid,)).fetchone()

    def age(self, seconds):
        self.conn.execute("UPDATE messages SET updated_at=? WHERE msg_id=?", (time.time() - seconds, self.mid))

    def test_states(self):
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "unacked")
        self.age(601)
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "stale")
        anjir.send(self.conn, "c1", "terra", ["cc"], "answer", reply_to=[self.mid], adapters=self.ad)
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "answered")

    def test_mid_turn_recipient_is_not_stale(self):
        self.age(601)
        self.fake.busy = {"t1"}
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "unacked")

    def test_dead_recipient_left_mid_turn_is_stale(self):  # plan review I2
        self.age(601)
        self.fake.busy = {"t1"}
        self.fake.dead.add("t1")
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "stale")

    def test_status_unanswered_section_not_needs_attention(self):  # Terra: keep NEEDS ATTENTION for failures
        self.age(601)
        out = anjir.status_text(self.conn, cwd="/w", adapters=self.ad)
        unanswered = out.split("UNANSWERED")[1].split("UNDELIVERED EVENTS")[0]
        attention = out.split("NEEDS ATTENTION")[1].split("UNANSWERED")[0]
        self.assertIn(self.mid, unanswered)
        self.assertNotIn(self.mid, attention)

    def test_unanswered_is_limited_to_20_newest(self):  # review focus 3
        self.conn.execute("UPDATE conversations SET max_hops=30, hops_auto=0, batches_granted=2 WHERE id='c1'")
        for i in range(25):
            anjir.send(self.conn, "c1", "cc", ["terra"], f"q{i}", adapters=self.ad)
        self.conn.execute("UPDATE messages SET updated_at=? WHERE status='sent'", (time.time() - 601,))
        out = anjir.status_text(self.conn, cwd="/w", adapters=self.ad)
        unanswered = out.split("UNANSWERED")[1].split("UNDELIVERED EVENTS")[0]
        self.assertEqual(len([l for l in unanswered.splitlines() if l.strip()]), 21)  # 20 rows + "(more …)" line

    def test_log_shows_state(self):
        self.assertIn("status=sent unacked", anjir.log_text(self.conn, "c1", adapters=self.ad))
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd anjir && python3 -m unittest -q test_anjir 2>&1 | tail -3`
Expected: FAILED (`is_mid_turn`, `reply_state`, `UNANSWERED` missing; `log_text` has no `adapters`).

- [ ] **Step 3: Implement**

After `STALE_RESERVED = 300 …` add:

```python
STALE_AFTER = 600  # seconds; a sent message with no reply after this is "stale" (spec §5), diagnostic only
```

Add to `class Claude`:

```python
    @staticmethod
    def is_mid_turn(s):
        """Spec §5: mid-turn unless the last user/assistant record is an assistant end_turn. None = unknown."""
        def pick(o):
            if o.get("type") not in ("user", "assistant"):
                return None
            return "idle" if o["type"] == "assistant" and o["message"].get("stop_reason") == "end_turn" else "busy"
        v = _scan_back(Claude.transcript(s["native_id"]), pick)
        return None if v is None else v == "busy"
```

Add to `class Codex`:

```python
    @staticmethod
    def is_mid_turn(s):
        def pick(o):
            t = (o.get("payload") or {}).get("type") if o.get("type") == "event_msg" else None
            return {"task_started": "busy", "task_complete": "idle", "turn_aborted": "idle"}.get(t)
        v = _scan_back(Codex.rollout(s["native_id"]), pick)
        return None if v is None else v == "busy"
```

Add after `log_text`'s neighbours (before `status_text`):

```python
def reply_state(conn, m, now, adapters, cache):
    """Spec §5, for a row with status='sent'. cache: recipient name -> is_mid_turn, per report."""
    if m["answered_by"]:
        return "answered"
    if now - m["updated_at"] < STALE_AFTER:
        return "unacked"
    if m["recipient"] not in cache:
        busy = None
        s = conn.execute("SELECT * FROM sessions WHERE name=?", (m["recipient"],)).fetchone()
        if s is not None and s["harness"] in adapters:
            ad = adapters[s["harness"]]
            try:  # plan review I2: an abandoned session can end mid-turn forever; only a live one is busy
                busy = ad.is_alive(s) and ad.is_mid_turn(s)
            except Exception:
                busy = None
        cache[m["recipient"]] = busy
    return "unacked" if cache[m["recipient"]] else "stale"
```

In `status_text`, insert a new section between the NEEDS ATTENTION loop and `lines.append("UNDELIVERED EVENTS")`:

```python
    lines.append("UNANSWERED")  # spec §5: stale is diagnostic, so it stays out of NEEDS ATTENTION
    cache, shown, more = {}, 0, 0
    for m in conn.execute("SELECT m.* FROM messages m JOIN conversations c ON c.id=m.conv_id WHERE m.status='sent'"
                          f" AND m.answered_by IS NULL AND m.updated_at<? AND {scope}"
                          + (" AND m.conv_id=?" if conv else "") + " ORDER BY m.updated_at DESC",
                          (now - STALE_AFTER,) + args):
        if reply_state(conn, m, now, adapters, cache) != "stale":
            continue
        if shown == 20:  # review focus 3: old test conversations must not flood the report
            more += 1
            continue
        shown += 1
        lines.append(f"  {m['conv_id']} {m['msg_id']} {m['sender']}->{m['recipient']} stale "
                     f"{int((now - m['updated_at']) // 60)}m :: {m['body'][:80]!r}")
    if more:
        lines.append(f"  (more: {more} older stale messages; use anjir log --conv C)")
```

Change `log_text` to accept adapters and print the state:

```python
def log_text(conn, conv, adapters=None):
    adapters = adapters or ADAPTERS
    get_conv(conn, conv)
    out, now, cache = [], time.time(), {}
    for m in conn.execute("SELECT * FROM messages WHERE conv_id=? ORDER BY created_at, msg_id", (conv,)):
        st = m["status"]
        if st == "sent":
            state = reply_state(conn, m, now, adapters, cache)
            st += f" answered_by={m['answered_by']}" if state == "answered" else f" {state}"
        out.append(f"--- {datetime.fromtimestamp(m['created_at']).isoformat(timespec='seconds')} msg_id={m['msg_id']} "
                   f"from={m['sender']} to={m['recipient']} model={m['sender_model'] or '?'} status={st} "
                   f"hop={m['hop'] or '-'} reply_to={m['reply_to'] or '-'}"
                   + (f" resend_of={_col(m, 'resend_of')}" if _col(m, 'resend_of') else ""))
        out.append(m["body"])
    return "\n".join(out)
```

(Task 2 already added the `resend_of` suffix; keep a single copy of it.)

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd anjir && python3 -m unittest -q test_anjir 2>&1 | tail -3`
Expected: `OK` outside the sandbox, after one update to an old test. In `TestCli.test_log_is_verbatim_and_ordered`, replace the last four lines of the body (from `anjir.send(self.conn, "c1", "terra", ...)` to the end) with:

```python
        a, _ = anjir.send(self.conn, "c1", "terra", ["cc"], "answer", reply_to=[q], adapters=self.ad)
        out = anjir.log_text(self.conn, "c1")
        self.assertLess(out.index("line one\nline two"), out.index("\nanswer"))
        self.assertIn(f"from=cc to=terra model=fake-model status=sent answered_by={a} hop=1 reply_to=-", out)
```

(The question is answered, so its status line now carries `answered_by=`; the header also contains the word "answer", hence `\nanswer`.) That is the only intended change to old output.

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): B1 reply states answered/unacked/stale in status and log"
```

---

### Task 4: Delivery report for Codex senders

**Files:**
- Modify: `anjir/anjir.py` (`_drain_outbox` returns results, `codex_stop` collects and writes, new `write_delivery_report`, `build_envelope` sentence)
- Test: `anjir/test_anjir.py` (new tests in `TestCodexStop`, envelope assertion in `TestEnvelope`)

**Interfaces:**
- Consumes: `resolve_resend` path in `_drain_outbox` (Task 2).
- Produces: `_drain_outbox(...)` returns a list of result dicts; `write_delivery_report(conn, cwd, thread, results, now)`; `REPORT_VERSION = 1`.

Result dict shape (spec §6): `{"msg_id": str|None, "conv": str|None, "to": str|None, "status": str, "reason": str|None, "outbox_id": str|None, "text_head": str}`. `status` values: `sent`, `capped`, `failed`, `unmatched`, `duplicate`, `unknown`, `outbox_failed`, and `extended` for a `kind=extend` outbox record. Two deliberate deviations from spec §6: `extended` is not listed there (it is the natural result for an extend record and is documented in the README in Task 6); and the report sentence goes into every envelope, not only envelopes to Codex recipients, because `build_envelope` does not know the recipient's harness. The sentence starts with "Codex:" and names `$CODEX_THREAD_ID` (set in every Codex tool environment, v1 hands-on check 2), so a Claude reader ignores it and two Codex sessions sharing a cwd never pick each other's file.

- [ ] **Step 1: Write the failing tests**

Add to `class TestCodexStop`:

```python
    def report(self):
        p = os.path.join(self.work, ".anjir", "delivery", f"{self.thread}.json")
        return json.load(open(p)) if os.path.exists(p) else None

    def test_report_lists_sent_capped_and_failed(self):  # spec §6
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)  # register
        self.conn.execute("UPDATE conversations SET max_hops=1, hops_auto=0 WHERE id='c1'")
        ok = anjir.outbox_write(self.work, "c1", ["cc"], "first", thread=self.thread)
        capped = anjir.outbox_write(self.work, "c1", ["cc"], "second", thread=self.thread)
        bad = anjir.outbox_write(self.work, "c1", ["ghost"], "third", thread=self.thread)
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        rep = self.report()
        self.assertEqual(rep["version"], 1)
        by_id = {r["outbox_id"]: r for r in rep["results"]}
        oid = lambda p: os.path.basename(p)[:-5]
        self.assertEqual(by_id[oid(ok)]["status"], "sent")
        self.assertEqual(by_id[oid(capped)]["status"], "capped")
        self.assertEqual((by_id[oid(bad)]["status"], by_id[oid(bad)]["msg_id"]), ("outbox_failed", None))
        self.assertIn("ghost", by_id[oid(bad)]["reason"])

    def test_empty_drain_leaves_report_and_unread_report_is_appended(self):  # spec §6, Fable B-1
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        anjir.outbox_write(self.work, "c1", ["cc"], "one", thread=self.thread)
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)  # nothing to drain
        self.assertEqual(len(self.report()["results"]), 1)
        anjir.outbox_write(self.work, "c1", ["cc"], "two", thread=self.thread)
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertEqual(len(self.report()["results"]), 2)  # unread: appended, not replaced

    def test_consumed_report_is_not_shown_again(self):
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        anjir.outbox_write(self.work, "c1", ["cc"], "one", thread=self.thread)
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        p = os.path.join(self.work, ".anjir", "delivery", f"{self.thread}.json")
        os.replace(p, p + ".read")  # what the model does after handling it
        anjir.outbox_write(self.work, "c1", ["cc"], "two", thread=self.thread)
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertEqual([r["text_head"] for r in self.report()["results"]], ["two"])

    def test_two_threads_get_separate_reports(self):
        other = "01a0c6d4-dd40-7472-85b5-000000000002"
        for t in (self.thread, other):
            anjir.codex_stop(self.conn, dict(self.payload(), session_id=t), adapters=self.ad)
            anjir.outbox_write(self.work, "c1", ["cc"], t, thread=t)
            anjir.codex_stop(self.conn, dict(self.payload(), session_id=t), adapters=self.ad)
        d = os.path.join(self.work, ".anjir", "delivery")
        self.assertEqual(sorted(os.listdir(d)), sorted([f"{self.thread}.json", f"{other}.json"]))

    def test_report_rejects_bad_thread_id(self):  # review focus 4
        anjir.write_delivery_report(self.conn, self.work, "../../x", [{"status": "sent"}], time.time())
        self.assertFalse(os.path.exists(os.path.join(self.work, ".anjir", "delivery")))
        n = self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='delivery_report_skipped'").fetchone()[0]
        self.assertEqual(n, 1)

    def test_final_answer_reply_is_reported(self):
        anjir.codex_stop(self.conn, self.payload(), adapters=self.ad)
        name = f"codex-{self.thread[-12:]}"
        mid, _ = anjir.send(self.conn, "c1", "cc", [name], "q", adapters=self.ad)
        self.conn.execute("UPDATE messages SET created_at=? WHERE msg_id=?", (time.time() - 3600, mid))
        anjir.codex_stop(self.conn, self.payload(f"[reply_to={mid}] answer"), adapters=self.ad)
        self.assertEqual([(r["status"], r["to"]) for r in self.report()["results"]], [("sent", "cc")])
```

In `TestEnvelope.test_envelope_fields_and_last_hop_warning`, add:

```python
        self.assertIn(".anjir/delivery/$CODEX_THREAD_ID.json", second)
        self.assertIn("rename it to $CODEX_THREAD_ID.json.read", second)
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd anjir && python3 -m unittest -q test_anjir 2>&1 | tail -3`
Expected: FAILED (no report file, `write_delivery_report` missing, envelope sentence missing).

- [ ] **Step 3: Implement**

`build_envelope`: in the `how` string, after `"Never retry. Never open a new conversation to continue one that hit its hop cap."` append (inside the same string concatenation):

```python
           " Codex: delivery results of your outbox appear in .anjir/delivery/$CODEX_THREAD_ID.json after your "
           "turn ends; after handling them, rename it to $CODEX_THREAD_ID.json.read."
```

Add before `_drain_outbox`:

```python
REPORT_VERSION = 1
UUID_RE = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")


def _result(conn, msg_id, conv, to, status, outbox_id, text):
    reason = None
    try:  # plan review M5: a failed lookup must not turn a delivered message into outbox_failed
        if status == "failed":
            row = conn.execute("SELECT error FROM messages WHERE msg_id=? AND recipient=?", (msg_id, to)).fetchone()
            reason = row["error"] if row else None
        elif status == "capped":
            c = get_conv(conn, conv)
            reason = (f"hop cap {c['max_hops'] * c['batches_granted']} reached; ask for an extension, then "
                      f"resend with --resend-of {msg_id}")
    except Exception as e:
        reason = f"reason unavailable: {e}"
    return {"msg_id": msg_id, "conv": conv, "to": to, "status": status, "reason": reason,
            "outbox_id": outbox_id, "text_head": (text or "")[:80]}


def write_delivery_report(conn, cwd, thread, results, now):
    """Spec §6: per-thread file the sandboxed model can read. Unread results are kept; the model renames to .read."""
    if not results:
        return
    if not UUID_RE.match(thread or ""):  # review focus 4: never let a payload value become a path
        with tx(conn):
            event(conn, "delivery_report_skipped", thread=thread, count=len(results))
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
```

`_drain_outbox`: start with `results = []`, and end with `return results`. Inside the own-file branch:
- compute `oid = os.path.basename(path)[:-5]` right after reading `rec`;
- in the `extend` branch, replace the bare call with
  ```python
                      cap = extend(conn, rec["conv"], rec["text"], by_user=False, isatty=False, env={})
                      results.append({"msg_id": None, "conv": rec["conv"], "to": None, "status": "extended",
                                      "reason": f"cap now {cap}", "outbox_id": oid, "text_head": rec["text"][:80]})
  ```
- replace the `send(...)` call line with
  ```python
                      mid, res = send(conn, rec["conv"], name, rec["to"], rec["text"], rec.get("reply_to") or (),
                                      adapters=adapters, sender_model=model, resend_of=rec.get("resend_of"))
                      results += [_result(conn, mid, rec["conv"], to, st, oid, rec["text"]) for to, st in res.items()]
  ```
- in the `except Exception as e:` branch, after the event, add
  ```python
                  results.append({"msg_id": None, "conv": rec.get("conv"), "to": ",".join(rec.get("to") or []) or None,
                                  "status": "outbox_failed", "reason": str(e), "outbox_id": oid,
                                  "text_head": (rec.get("text") or "")[:80]})
  ```

`codex_stop`: replace `_drain_outbox(conn, name, thread, cwd, model, started, now, adapters)` with `results = _drain_outbox(conn, name, thread, cwd, model, started, now, adapters)`. Replace the tail from `if not ids:` to the end of the function with:

```python
    for (conv_id, orig), group in (_group_replies(conn, ids, name, started) if ids else {}).items():
        try:
            if conv_id is None:
                raise AnjirError(f"reply_to not pending for {name}: {','.join(group)}", 2)
            mid, res = send(conn, conv_id, name, [orig], answer, reply_to=group, adapters=adapters,
                            sender_model=model)
            results += [_result(conn, mid, conv_id, to, st, None, answer) for to, st in res.items()]
        except Exception as e:  # keep the reply text out of the text-less top-level codex_stop_error path
            with tx(conn):
                event(conn, "reply_failed", conv_id, error=str(e), ids=group, text=answer)
            results.append({"msg_id": None, "conv": conv_id, "to": orig, "status":
                            "unmatched" if "reply_to not pending" in str(e) else "failed", "reason": str(e),
                            "outbox_id": None, "text_head": (answer or "")[:80]})
    try:  # plan review M6: a report failure is recorded, and never blocks the turn
        write_delivery_report(conn, cwd, thread, results, now)
    except Exception as e:
        with tx(conn):
            event(conn, "delivery_report_failed", thread=thread, error=str(e), count=len(results))
```

Add `"delivery_report_failed"` and `"delivery_report_skipped"` to the `UNDELIVERED_EVENTS` tuple.

and move the grouping loop that was there into a helper placed above `codex_stop`:

```python
def _group_replies(conn, ids, name, started):
    groups = {}
    for i in ids:
        row = conn.execute("SELECT conv_id, sender, created_at FROM messages WHERE msg_id=? AND recipient=?",
                           (i, name)).fetchone()
        if row and started is not None and row["created_at"] >= started:
            row = None  # spec §6 (U2): answer only messages delivered before this turn started
        groups.setdefault((row["conv_id"], row["sender"]) if row else (None, None), []).append(i)
    return groups
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd anjir && python3 -m unittest -q test_anjir 2>&1 | tail -3`
Expected: `OK` outside the sandbox.

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): B1 per-thread delivery report for Codex senders"
```

---

### Task 5: `anjir doctor`

**Files:**
- Modify: `anjir/anjir.py` (new `doctor` function and helpers; `main` subcommand)
- Test: `anjir/test_anjir.py` (new class `TestDoctor`)

**Interfaces:**
- Consumes: adapters `is_alive` (v1/A2).
- Produces: `doctor(conn, cwd, adapters=None, session=None, which=shutil.which)` → `(lines, rc)`; `_hook_commands(path, event_name)` → list of command strings; `_probe_host(path, timeout=5)` → `"ok"`, `"timeout"` or `"missing"`.

- [ ] **Step 1: Write the failing tests**

```python
class TestDoctor(Base):
    def setUp(self):
        super().setUp()
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        for home, rel, ev, cmd in [("CODEX_HOME", "hooks.json", "Stop", "/x/anjir codex-stop"),
                                   ("CLAUDE_HOME", "settings.json", "SessionStart", "anjir register || true")]:
            os.makedirs(os.environ[home], exist_ok=True)
            with open(os.path.join(os.environ[home], rel), "w") as f:
                json.dump({"hooks": {ev: [{"hooks": [{"type": "command", "command": cmd}]}]}}, f)
        self.bin = os.path.join(self.tmp.name, "bin"); os.makedirs(self.bin)

    def host(self, body):
        codex = os.path.join(self.bin, "codex")
        open(codex, "w").write("#!/bin/sh\n"); os.chmod(codex, 0o755)
        h = os.path.join(self.bin, "codex-code-mode-host")
        open(h, "w").write(f"#!/bin/sh\n{body}\n"); os.chmod(h, 0o755)
        return lambda name: codex if name == "codex" else None

    def test_all_ok(self):
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertEqual(rc, 0, "\n".join(lines))
        self.assertTrue(any(l.startswith("ok") and "code-mode host" in l for l in lines))

    def test_hung_host_fails_and_is_killed(self):  # spec §8, Terra: kill the process group
        t0 = time.time()
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("sleep 60"))
        self.assertLess(time.time() - t0, 15)
        self.assertEqual(rc, 1)
        self.assertTrue(any(l.startswith("fail") and "run `anjir doctor` again" in l for l in lines))
        out = subprocess.run(["pgrep", "-f", os.path.join(self.bin, "codex-code-mode-host")],
                             capture_output=True, text=True)
        self.assertEqual(out.stdout.strip(), "")

    def test_doctor_host_missing_is_warn(self):  # review focus 5
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=lambda n: None)
        self.assertEqual(rc, 0)
        self.assertTrue(any(l.startswith("warn") and "code-mode host" in l for l in lines))

    def test_missing_hook_is_fail(self):
        os.remove(os.path.join(os.environ["CODEX_HOME"], "hooks.json"))
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertEqual(rc, 1)
        self.assertTrue(any(l.startswith("fail") and "codex Stop hook" in l for l in lines))

    def test_dead_and_unknown_sessions_are_warn(self):  # spec §10.6: the session checks
        anjir.upsert_session(self.conn, "gone", "codex", "t9", None, self.tmp.name, None, "t", adapters=self.ad)
        self.fake.dead.add("t9")
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertEqual(rc, 0)
        self.assertTrue(any(l.startswith("warn") and "session gone: dead" in l for l in lines))
        lines, _ = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, session="nope",
                                which=self.host("exit 0"))
        self.assertTrue(any("session nope: no such session" in l for l in lines))

    def test_host_killed_by_signal_fails(self):  # plan review I4
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("kill -9 $$"))
        self.assertEqual(rc, 1)

    def test_old_outbox_file_is_warn(self):
        d = os.path.join(self.tmp.name, ".anjir", "outbox"); os.makedirs(d)
        p = os.path.join(d, "1-abc.json"); open(p, "w").write("{}")
        os.utime(p, (time.time() - 4000, time.time() - 4000))
        lines, _ = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertTrue(any(l.startswith("warn") and "outbox" in l for l in lines))
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd anjir && python3 -m unittest -q test_anjir 2>&1 | tail -3`
Expected: FAILED (`doctor` missing).

- [ ] **Step 3: Implement**

Add `shutil` and `signal` to the module's import line (stdlib).

Add after `log_text` (or near the CLI section):

```python
def _hook_commands(path, event_name):
    try:
        with open(path, encoding="utf-8") as f:
            groups = (json.load(f).get("hooks") or {}).get(event_name) or []
    except (OSError, ValueError, AttributeError):
        return []
    return [h.get("command", "") for g in groups for h in (g.get("hooks") or [])]


def _probe_host(path, timeout=5):
    """Spec §8: launch the Codex code-mode host with stdin at EOF; kill its whole process group on timeout."""
    if not path or not os.path.exists(path):
        return "missing"
    p = subprocess.Popen([path], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                         start_new_session=True)
    try:
        rc = p.wait(timeout=timeout)
        return "ok" if rc >= 0 else "timeout"  # plan review I4: killed by a signal (e.g. a signing rejection)
    except subprocess.TimeoutExpired:
        try:
            os.killpg(p.pid, signal.SIGKILL)
        except OSError:
            pass
        p.wait()
        return "timeout"


def doctor(conn, cwd, adapters=None, session=None, which=shutil.which, readonly=False):
    """Spec §8: local checks only; no message is delivered and no model turn is spent."""
    adapters = adapters or ADAPTERS
    lines = []
    add = lambda level, check, reason="": lines.append(f"{level:<5} {check}" + (f": {reason}" if reason else ""))
    try:
        conn.execute("SELECT 1 FROM sessions LIMIT 1")
        if readonly:
            add("warn", "database", "read-only (inside a sandbox?); sends and extends need a writable database")
        else:
            conn.execute("BEGIN IMMEDIATE")
            conn.execute("ROLLBACK")
            add("ok", "database", db_path())
    except sqlite3.Error as e:
        add("fail", "database", str(e))
    codex_hooks = os.path.join(_home("CODEX_HOME", "~/.codex"), "hooks.json")
    add(*(("ok", "codex Stop hook") if any("anjir codex-stop" in c for c in _hook_commands(codex_hooks, "Stop"))
          else ("fail", "codex Stop hook", f"`anjir codex-stop` not found under Stop in {codex_hooks}")))
    claude_settings = os.path.join(_home("CLAUDE_HOME", "~/.claude"), "settings.json")
    add(*(("ok", "claude SessionStart hook")
          if any("anjir register" in c for c in _hook_commands(claude_settings, "SessionStart"))
          else ("fail", "claude SessionStart hook", f"`anjir register` not found under SessionStart in {claude_settings}")))
    codex_bin = which("codex")
    host = os.path.join(os.path.dirname(os.path.realpath(codex_bin)), "codex-code-mode-host") if codex_bin else None
    probe = _probe_host(host)
    if probe == "ok":
        add("ok", "codex code-mode host", host)
    elif probe == "missing":
        add("warn", "codex code-mode host", "host binary not found next to codex")
    else:
        add("fail", "codex code-mode host", "did not start within 5 s. macOS may still be assessing a freshly "
            "upgraded binary; run `anjir doctor` again in a minute. A first fail right after an upgrade often "
            "turns into ok on the next run")
    proj, seen = project_id(cwd), 0
    for s in conn.execute("SELECT * FROM sessions ORDER BY name"):
        if (session and s["name"] != session) or (not session and s["project_id"] != proj):
            continue
        seen += 1
        try:
            alive = adapters[s["harness"]].is_alive(s)
        except Exception as e:
            add("warn", f"session {s['name']}", f"liveness unknown: {e}")
            continue
        if not alive:
            add("warn", f"session {s['name']}", "dead")
            continue
        if s["harness"] == "claude":
            try:  # connect and close; nothing is written to the socket
                with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sk:
                    sk.settimeout(2)
                    sk.connect(s["socket"])
            except OSError as e:
                add("fail", f"session {s['name']}", f"socket refuses connections: {e}")
                continue
        add("ok", f"session {s['name']}", "alive")
    if session and not seen:
        add("warn", f"session {session}", "no such session")
    old = [p for p in glob.glob(os.path.join(cwd, ".anjir", "outbox", "*.json"))
           if time.time() - os.path.getmtime(p) >= OUTBOX_TTL]
    if old:
        add("warn", "outbox", f"{len(old)} file(s) older than {OUTBOX_TTL} s in {cwd}/.anjir/outbox")
    try:
        r = subprocess.run(["git", "-C", cwd, "check-ignore", "-q", ".anjir/x"], capture_output=True, timeout=5)
        if r.returncode == 1:
            add("warn", "gitignore", f".anjir/ is not ignored by git in {cwd}")
    except (OSError, subprocess.TimeoutExpired):
        pass
    return lines, 1 if any(l.startswith("fail") for l in lines) else 0
```

In `main`: add `dr = sub.add_parser("doctor"); dr.add_argument("--session")`. In the dispatch, next to the `status`/`log` branch (read-only path), add:

```python
        if a.cmd == "doctor":
            ro = False
            try:
                conn = connect()
            except (OSError, sqlite3.Error):
                conn, ro = connect(readonly=True), True  # inside the Codex sandbox
            lines, rc = doctor(conn, os.getcwd(), session=a.session, readonly=ro)
            print("\n".join(lines))
            return rc
```

(`git check-ignore -q` exits 0 when ignored, 1 when not ignored, 128 outside a repository; only 1 warns.)

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd anjir && python3 -m unittest -q test_anjir 2>&1 | tail -3`
Expected: `OK` outside the sandbox.

- [ ] **Step 5: Commit**

```bash
git add anjir/anjir.py anjir/test_anjir.py
git commit -m "feat(anjir): B1 doctor command"
```

---

### Task 6: Documentation and instruction blocks

**Files:**
- Modify: `anjir/README.md`
- Modify (controller only, outside the repo): `~/.codex/AGENTS.md`, `~/.claude/CLAUDE.md` (chezmoi-managed; `chezmoi re-add` + push afterwards)

- [ ] **Step 1: README**

Replace the bullet that starts with "- Limits:" with:

```markdown
- Hop budget: by default the base is 6 per counterpart (participants − 1), grows as participants join, and stops at 30. `send --new --max-hops N` or `outbox-write --new --max-hops N` fixes it at N (1–30). Extensions add one batch of the base: 1 peer extension (`anjir extend --conv C --reason R`); after that, only the user can extend, from a normal terminal (not through Claude Code's `!` prefix): `anjir extend --conv C --reason R --by-user`.
- Resend on purpose: `anjir send --resend-of M [--to NAME] [TEXT]` or `anjir outbox-write --resend-of M [--to NAME] [TEXT]`. Recipients default to those of M that did not get it; `--to` resends a `sent` but unanswered message. Nothing is resent automatically.
- Codex senders: delivery results appear in `.anjir/delivery/$CODEX_THREAD_ID.json` after the turn ends (`sent`, `capped`, `failed`, `unmatched`, `duplicate`, `unknown`, `outbox_failed`, `extended`). Rename the file to `$CODEX_THREAD_ID.json.read` after handling it.
- `anjir status` adds UNANSWERED: messages sent more than 10 minutes ago with no reply, whose recipient is not mid-turn. This is diagnostic only. `anjir log` shows `answered_by=…`, `unacked` or `stale` after each `sent`.
- `anjir doctor [--session NAME]` checks the database, the hooks, the Codex code-mode host and the sessions without sending anything.
```

- [ ] **Step 2: Commit**

```bash
git add anjir/README.md
git commit -m "docs(anjir): B1 README"
```

- [ ] **Step 3 (controller, not the implementer): instruction blocks**

Append to the `## anjir` block in `~/.codex/AGENTS.md`:

```markdown
- At the start of each turn, read `.anjir/delivery/$CODEX_THREAD_ID.json` if it exists; report any `capped`/`failed`/`outbox_failed` result to the user, and rename the file to `$CODEX_THREAD_ID.json.read` once handled. Never touch another thread's file. Resend only on purpose with `anjir outbox-write --resend-of <msg_id>`.
- `anjir doctor` checks the setup when messages do not arrive.
```

Append to the `## anjir` block in `~/.claude/CLAUDE.md`:

```markdown
- Resend only on purpose: `anjir send --resend-of <msg_id> [--to NAME]`. `anjir doctor` checks the setup when messages do not arrive.
```

Then `chezmoi re-add ~/.claude/CLAUDE.md`, commit `dot_claude/CLAUDE.md` in the chezmoi source, push, and confirm with `git ls-remote origin main`.

---

## Hands-on verification (controller, after all tasks and the review)

- H1: Terra opens a conversation to Fable and Opus without `--max-hops`; `anjir status` shows the cap as 12 once both have been addressed.
- H2: force a `capped` outbox message from Terra (open a conversation with `--max-hops 1` to two recipients). In its next turn Terra reads `.anjir/delivery/<thread>.json`, reports the cap, resends with `outbox-write --resend-of`, and renames the report. In the turn after that it does not resend again.
- H3: `anjir doctor` passes on this machine. Confirm that the socket connect-and-close check leaves no visible trace in the target Claude session; if it does, drop that check and keep liveness only.
