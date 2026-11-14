# ANJIR C3: seat handover with ownership — Implementation Plan

Revision 3, 2026-09-25 (review log at the end).

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A seat (C1) moves from one session to another only when the receiver is proven ready. `anjir handover` creates an offer and prints a one-turn launch command; `anjir handover accept` runs six readiness checks and moves the seat in one transaction; `anjir handover cancel` closes the offer. Until a receiver accepts, the sender keeps the seat, and anjir tells it (or its backup) when the handover has not happened. `status` shows open offers and an unowned seat. anjir still starts no session and routes nothing.

**Architecture:** Everything stays in `anjir/anjir.py` and `anjir/test_anjir.py`, like C1.
- **Data:** two new tables in `SCHEMA` (`CREATE TABLE IF NOT EXISTS`, so an existing database gets them on its next writable `connect()`): `handovers` with a partial unique index (one open offer per seat), and `handover_notices` (the dedup/claim table for notices). No column migration.
- **Binding:** `upsert_session`'s transaction body moves into `_bind_session(conn, ...)`, which runs inside the caller's transaction. `upsert_session` keeps its liveness refusal and calls `_bind_session` inside its own `tx()`. `handover_accept` first checks, in a small transaction, that SEAT is still bound to the sender (otherwise it cancels the offer with `seat rebound`, tells the sender or backup, and refuses with `no open offer for seat SEAT`), then runs the six checks (check 2 now refuses a caller that holds a roster seat: one seat per session). Its one moving transaction re-checks the rebound, closes the offer, renames the sender's `sessions` row (only that row) to its automatic name, then calls `_bind_session` for the receiver, so SEAT is free and the receiver's own history joins SEAT. Messages and notices under SEAT stay under SEAT (C1 §4).
- **Ordering:** before sending `accepted`, `accept` waits (poll 0.2 s, at most `HANDOVER_ACCEPTED_WAIT = 10` s; `sleep`/`clock` injectable) until no other claim of the offer is in flight, so a `timeout` or `sender_dead` claimed before the commit reaches the sender before `accepted`.
- **Notices:** `_handover_notice` delivers straight through the adapter (like `_send_profile`: no conversation, no hop, no `messages` row). Dedup is a claim row in `handover_notices`: `INSERT OR IGNORE` claims, a `claimed` row older than 60 s is reclaimed, delivery happens after the commit, success marks `sent`, failure deletes the claim. The claim transaction re-reads the offer: `timeout`, `sender_dead` and `unowned` are claimed only while it is still open, so a concurrent accept or cancel is never followed by a stale notice. A read comes first, so a notice that is done or in flight costs no liveness check and no write lock.
- **Checks:** `handover_checks(conn, adapters, now)` reads open offers and returns at once when there are none; otherwise it auto-cancels an offer whose seat is now bound to a session other than the sender (`seat rebound`) or whose `--to` session is dead (each automatic cancel sends `cancelled:<reason>` to the sender or backup), sends `sender_dead` (to the backup) or records `unowned`, and sends `timeout`, with liveness cached per `(harness, native_id)` for the call. It runs in every `watch()` loop (also once more before a dead sender's watcher exits), `register`, `send`, `codex-stop` and `accept`, always through `_handover_checks_safely`, which records a failure as event `handover_checks_failed` and never breaks the command (so `accept` still prints the new seat and exits 0).
- **Status:** read-only as today. A HANDOVER section after SESSIONS while an offer is open, and a NEEDS ATTENTION line for an offer whose sender is dead and whose backup is missing or dead.

**Tech Stack:** Python 3 stdlib only, `unittest`. Must run on Python 3.9 (`/usr/bin/python3`).

**Spec:** `docs/superpowers/specs/2026-09-25-anjir-c3-seat-handover-design.md` (rev 9: rev 6 with OK from Fabian and Luna Maya; rev 7 adds the `seat rebound` cancel; rev 8 applies Fabian's review of plan rev 1; rev 9 applies the reviews of plan rev 2: `accept` waits for in-flight claims before `accepted`, `--to` cannot name a seat holder).

**Executor:** one task at a time, non-interactive. Anchors below were verified against `master` at `f4e1062` by a literal dry run: every task was applied as written, in order, to a fresh copy of `anjir/anjir.py`, `anjir/test_anjir.py` and `anjir/roster.example.toml`, and the suite was run after each task under both `python3` (3.14) and `/usr/bin/python3` (3.9.6). The counts in Step 4 of each task are exact on both, and each task's Step 2 failure summary was checked by applying only that task's tests on top of the previous tasks. **Precondition:** `master` at `f4e1062` (or a later commit that does not touch `anjir/`), with 268 tests passing: `cd anjir && python3 -m unittest test_anjir` gives `Ran 268 tests`, `OK`; `/usr/bin/python3 -m unittest test_anjir` gives `Ran 268 tests`, `OK (skipped=28)`.

## Spec questions (the plan takes the simplest reading; reviewers please confirm)

1. **Which user record gives the permission mode.** §4.2 check 6 says "the `permissionMode` of the last `type == "user"` record"; §8 defines `Claude.permission_mode` as the last user record **that has** a `permissionMode` key. They differ when the newest user record is a tool result without the key. The plan follows §8 (`_scan_back` skips records without the field); a transcript with no such record at all is `None`, which check 6 refuses (`permission mode unknown`).
2. **Retry of `refused:*` and `accepted` notices.** `handover_checks` evaluates only the conditions it can rebuild from the offer row (`timeout`, `sender_dead`, `unowned`); the text of a refusal or acceptance notice is not stored, and an accepted offer is no longer open. So a failed `refused:<reason>` delivery is retried by the next `accept` refused for the same reason, and a failed or stranded `accepted` notice is not retried (it is recorded as event `handover_notice` with `ok: false`). Reclaim of stale claims applies to `timeout` and `sender_dead`, which is what the rev 4/5 fixes were about.
3. **Notice text.** Delivered exactly as the spec writes it, with no `[anjir ...]` header line (the spec gives none; each text ends with "Information only: do not reply to this message.").
4. **Liveness "?".** An adapter error is "unknown": it never auto-cancels a `--to` offer, never makes a sender "dead", and an unknown sender or backup is still tried as the recipient (a failed delivery deletes the claim, so the next check retries). For the caller of `accept`, unknown liveness fails check 4 (fail closed). A `--to` name that is not registered yet is not "dead", so it does not auto-cancel.
5. **`unowned`** is recorded only when no recipient exists, i.e. the sender is definitely dead and the backup is missing or dead (the same condition `status` displays).
6. **Seat re-taken between offer and accept.** Resolved by spec rev 7 (§5, "seat rebound"). A missing SEAT row counts as rebound. `handover_checks` checks it first for every open offer (Task 3). `accept` checks it first, before the six checks, in its own small transaction: it cancels the offer, sends `cancelled:seat rebound`, and refuses through check 1 (`no open offer for seat SEAT`, recorded as `handover_refused`). The moving transaction re-checks it and refuses (rollback) if SEAT was rebound in between; the next `handover_checks` then cancels the offer.
7. **Profile failure line.** Both `_send_profile` failure lines (delivery and roster-invalid) end with `; run anjir whoami` for every caller (C1 `register --name`/`name` too), so `accept` prints the spec's text without a second code path.
8. **Unspecified output.** `handover cancel` prints `offer h-<id> for seat S cancelled`. The HANDOVER line prints `model~any` when the offer has no `--model`, `to=any` without `--to`, `backup=-` without `--backup`, and lists every open offer regardless of the project scope (a seat is not per project).
9. **Writable-database check.** `main` probes `BEGIN IMMEDIATE`/`ROLLBACK` (as `doctor` does) before any handover command; any `OSError`/`sqlite3.Error` there is exit 2 with the spec's sandbox message.
10. **(rev 2) `seat rebound to <name>`.** The session bound to SEAT is named SEAT, so `<name>` is printed as `<harness> <first 8 of native id>` (as in the HANDOVER line), e.g. `seat rebound to claude dddd4444.`, or `no session.` when no row is bound. For `seat rebound` the text has no "You still hold SEAT." (the sender does not). A cancel notice is sent only by the process whose `UPDATE` closed the offer; a failed cancel notice is not retried (the offer is closed), like `accepted`.
11. **(rev 2) Check 2 and check 3.** The sender always holds SEAT, which is a roster seat, so check 2 (`you hold seat SEAT; a session holds one seat`) refuses the sender before check 3 can; check 3 is reached only if SEAT left the roster after the offer. The roster is read with `load_roster()`; an invalid roster makes `accept` exit 2 with the roster error, as `handover` does.

## Global Constraints

- stdlib only; no new dependency. Python 3.9 compatible (no `X | None` annotations, no `match`).
- NEVER touch the real `~/.anjir`. Every test uses the temporary `ANJIR_DB` from `Base`. C3 tests patch `anjir.load_roster` (class `HBase`), so none of them needs `tomllib` and none is skipped on 3.9; the skip count stays 28.
- anjir starts, closes and restarts no session and no pane; the launch line is printed, never run.
- No outbox path for `handover`, `accept`, `cancel` (spec §3).
- `status` stays read-only: it sends nothing and writes nothing.
- Tests: `cd anjir && python3 -m unittest test_anjir` and `cd anjir && /usr/bin/python3 -m unittest test_anjir`. 268 pass before this plan. Expected after each task: 272, 279, 291, 306, 313, 317 (`OK` under `python3`, `OK (skipped=28)` under `/usr/bin/python3`).
- Test output: some existing and new tests print lines (`{"msg_id": ...}`, `profile for seat ...`); that is expected. Only the `Ran N tests` and `OK` lines matter.
- Work in the worktree `~/work/worktrees/agent-orchestrator/c3` on branch `c3`. The live `~/.local/bin/anjir` changes only at the final merge.
- tmux for hands-on: only `/opt/homebrew/bin/tmux -S /tmp/<x>.sock -f /dev/null`; never `tmux -L`, never `kill-server`.

## Review Focus

1. Accept is one transaction and fails safe: a failure inside it leaves the sender holding the seat and the offer open, and a rebound seat is never taken from its new holder (Task 4, `test_a_failure_inside_the_transaction_leaves_the_sender_holding_the_seat`, `test_accept_after_a_rebound_refuses_closes_the_offer_and_the_new_holder_keeps_the_seat`; Task 3, `test_a_rebound_seat_cancels_the_offer`).
2. Only the sender's `sessions` row is renamed; an open block, a reply addressed to the seat and the receiver's own history end up under the seat, and a session holding another seat cannot accept (Task 4, `test_a_session_holding_another_seat_is_refused`, `test_accept_moves_the_seat_and_the_history_stays_with_it`).
3. Notice dedup, recovery and ordering: a claim in flight sends nothing until it is stale, a stale claim is reclaimed, a failed delivery is retried, no `timeout` is claimed after a concurrent accept, and `accepted` waits (bounded) for a claim already in flight (Task 4, `test_accepted_waits_for_a_claim_in_flight`, `test_accepted_is_sent_anyway_after_the_wait_bound`; Task 3, `test_a_claim_in_flight_elsewhere_sends_nothing`, `test_a_stale_claim_is_reclaimed`, `test_a_failed_delivery_is_retried_on_the_next_check`, `test_a_notice_for_an_offer_closed_meanwhile_is_not_sent`; Task 4, `test_no_timeout_notice_after_a_concurrent_accept`).
4. Nobody is left uninformed: `sender_dead` reaches the backup after the sender's watcher is gone, through another session's watcher, `register` and `codex-stop`, an automatic cancel tells the sender once, and a failing check never breaks those commands or `accept` (Task 3, `test_a_dead_to_session_cancels_the_offer`; Task 4, `test_a_failing_check_after_the_commit_still_reports_the_new_seat`; Task 5, `test_a_failing_check_never_breaks_the_command_and_is_recorded`, `test_stranded_claim_reclaimed_by_another_sessions_watcher`, `test_stranded_claim_reclaimed_by_register`, `test_stranded_claim_reclaimed_by_codex_stop`).
5. The fast path and the read-only status: with no open offer the checks are one read and no liveness call; `status` shows an unowned seat without any write (Task 3, `test_no_open_offer_is_one_read_and_no_liveness_check`; Task 6, `test_unowned_seat_in_needs_attention_and_status_writes_nothing`).

## File map

| File | Change |
|---|---|
| `anjir/anjir.py` | `SCHEMA`: tables `handovers`, `handover_notices`, index `handovers_open_seat` (Task 1). `upsert_session` split, new `_bind_session` (Task 1). `Claude.permission_mode` (Task 1). New section `# ---------- handover (C3) ----------` before `ADAPTERS = ...`: `_caller_row`, `_open_offer`, `handover_offer`, `handover_cancel` (Task 2); `HANDOVER_NOTICE_AFTER`, `HANDOVER_CLAIM_STALE`, `HANDOVER_TAIL`, `HANDOVER_OPEN_ONLY`, `_seat_rebound`, `_offer_is_open`, `_cancel_offer`, `_cancel_notice`, `_alive_cached`, `_handover_recipient`, `_handover_notice`, `handover_checks`, `_handover_checks_safely` (Task 3); `_auto_name`, `_accept_refusal`, `HANDOVER_ACCEPTED_WAIT`, `HANDOVER_ACCEPTED_POLL`, `_wait_for_claims`, `handover_accept` (Task 4). `_send_profile` failure lines (Task 4). `watch`, `codex_stop` (Task 5). `_handover_status` before `status_text`; `status_text` (Task 6). `main`: `handover` subparser and dispatch (Tasks 2, 4), `register` and `send` call `_handover_checks_safely` (Task 5). |
| `anjir/test_anjir.py` | New classes appended at the end, in order: `TestC3Schema`, `TestPermissionMode` (Task 1); `HFake`, `HBase`, `TestHandoverOffer` (Task 2); `TestHandoverChecks` (Task 3); `TestHandoverAccept` (Task 4); `TestHandoverWiring` (Task 5); `TestHandoverStatus` (Task 6). |

How to read the edit steps: "insert after LINE" means the new block starts on the line right after LINE; "insert directly before LINE" means the block ends on the line right before LINE; "replace" means the quoted lines are replaced as a whole. Every quoted anchor occurs exactly once in the file at that point of the plan (checked by the dry run). A code block that starts or ends with empty lines must be inserted with those empty lines.

---

### Task 0: Worktree

- [ ] **Step 1**

```bash
git -C /Users/user/VSCode/agent-orchestrator worktree add ~/work/worktrees/agent-orchestrator/c3 -b c3
cd ~/work/worktrees/agent-orchestrator/c3/anjir && python3 -m unittest test_anjir 2>&1 | tail -3
cd ~/work/worktrees/agent-orchestrator/c3/anjir && /usr/bin/python3 -m unittest test_anjir 2>&1 | tail -3
```

Expected: `Ran 268 tests`, `OK`; then `Ran 268 tests`, `OK (skipped=28)`.

---

### Task 1: Schema, `_bind_session`, `Claude.permission_mode`

**Files:**
- Modify: `anjir/anjir.py` (`SCHEMA`; `upsert_session`; class `Claude`)
- Test: `anjir/test_anjir.py` (new classes `TestC3Schema`, `TestPermissionMode`)

**Interfaces:**
- Consumes: `upsert_session`, `tx`, `event`, `_scan_back`, `Claude.transcript` (existing).
- Produces:
  - tables `handovers`, `handover_notices`; unique partial index `handovers_open_seat ON handovers(seat) WHERE state='open'`;
  - `_bind_session(conn, name, harness, native_id, socket_path, cwd, model, model_source) -> None` (runs inside the caller's `tx()`; opens none);
  - `upsert_session(conn, name, harness, native_id, socket_path, cwd, model, model_source, adapters=None)`: signature and behavior unchanged;
  - `Claude.permission_mode(s) -> str | None` (staticmethod; `s` needs `native_id`).

- [ ] **Step 1: Write the failing tests.** In `anjir/test_anjir.py`, insert after the line `        self.assertEqual(anjir.team_name(path=path), "Example Team")` (it occurs once, at the end of the file). The block starts with two empty lines:

```python


class TestC3Schema(Base):
    def test_handover_tables_and_one_open_offer_per_seat(self):
        tables = {r[0] for r in self.conn.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        self.assertTrue({"handovers", "handover_notices"} <= tables)
        ins = ("INSERT INTO handovers(id, seat, from_name, from_harness, from_native, file, state, created_at,"
               " updated_at) VALUES(?, 'pm', 'pm', 'claude', 's', '/f', ?, 1, 1)")
        self.conn.execute(ins, ("h-1", "cancelled"))
        self.conn.execute(ins, ("h-2", "open"))
        with self.assertRaises(sqlite3.IntegrityError):
            self.conn.execute(ins, ("h-3", "open"))
        self.assertEqual(self.conn.execute("SELECT permission_mode FROM handovers WHERE id='h-2'").fetchone()[0], "auto")

    def test_bind_session_runs_inside_the_callers_transaction(self):
        ad = {"claude": Fake(), "codex": Fake()}
        anjir.upsert_session(self.conn, "claude-s1", "claude", "s1", None, "/w", None, "t", adapters=ad)
        with self.assertRaises(RuntimeError):
            with anjir.tx(self.conn):
                anjir._bind_session(self.conn, "pm", "claude", "s1", None, "/w", None, "t")
                raise RuntimeError("boom")
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "s1")["name"], "claude-s1")  # rolled back
        with anjir.tx(self.conn):
            anjir._bind_session(self.conn, "pm", "claude", "s1", None, "/w", None, "t")
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "s1")["name"], "pm")
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='session_renamed'").fetchone()[0], 1)


class TestPermissionMode(Base):
    def transcript(self, sid, *objs):
        d = os.path.join(os.environ["CLAUDE_HOME"], "projects", "p")
        os.makedirs(d, exist_ok=True)
        with open(os.path.join(d, f"{sid}.jsonl"), "w") as f:
            f.write("".join(json.dumps(o) + "\n" for o in objs))

    def test_last_user_record_with_the_field_wins(self):
        self.transcript("s1", {"type": "user", "permissionMode": "plan"}, {"type": "assistant", "message": {}},
                        {"type": "user", "permissionMode": "auto"}, {"type": "user", "message": {"content": []}})
        self.assertEqual(anjir.Claude.permission_mode({"native_id": "s1"}), "auto")

    def test_no_field_or_no_transcript_is_none(self):
        self.transcript("s2", {"type": "user", "message": {"content": "hi"}}, {"type": "assistant", "message": {}})
        self.assertIsNone(anjir.Claude.permission_mode({"native_id": "s2"}))
        self.assertIsNone(anjir.Claude.permission_mode({"native_id": "missing"}))
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestC3Schema test_anjir.TestPermissionMode`
Expected: `FAILED (failures=1, errors=3)`: `test_handover_tables_and_one_open_offer_per_seat` fails (`AssertionError`, no such tables), the other three error with `AttributeError` (`_bind_session`, `permission_mode`).

- [ ] **Step 3: Implement**

(a) In `anjir/anjir.py`, in `SCHEMA`, insert after the line (it occurs once):

```python
  PRIMARY KEY(msg_id, recipient, condition));
```

this block:

```python
CREATE TABLE IF NOT EXISTS handovers(
  id TEXT PRIMARY KEY, seat TEXT NOT NULL, from_name TEXT NOT NULL, from_harness TEXT NOT NULL,
  from_native TEXT NOT NULL, file TEXT NOT NULL, model TEXT, permission_mode TEXT NOT NULL DEFAULT 'auto',
  to_name TEXT, backup TEXT, state TEXT NOT NULL DEFAULT 'open', reason TEXT, accepted_by TEXT,
  created_at REAL NOT NULL, updated_at REAL NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS handovers_open_seat ON handovers(seat) WHERE state='open';
CREATE TABLE IF NOT EXISTS handover_notices(
  offer_id TEXT NOT NULL, condition TEXT NOT NULL, recipient TEXT, state TEXT NOT NULL, claimed_at REAL NOT NULL,
  PRIMARY KEY(offer_id, condition));
```

(b) In `upsert_session`, replace this block (it occurs once):

```python
    with tx(conn):
        # B2b review #7: carry history only for the same native session id. A socket path is keyed by PID and can
        # be reused by an unrelated session; a Claude /clear (new id, same socket) leaves the old name's blocks
        # orphaned instead, which gates the project until the new session runs anjir adopt.
        prev = conn.execute("SELECT name FROM sessions WHERE name!=? AND harness=? AND native_id=?",
                            (name, harness, native_id)).fetchone()
        if prev:  # same session, new name: its messages, blocks and notices follow it
            for col in ("sender", "recipient", "verdict_adopted_by"):  # OR IGNORE: review #6, (msg_id, new) may exist
                conn.execute(f"UPDATE OR IGNORE messages SET {col}=? WHERE {col}=?", (name, prev["name"]))
            conn.execute("UPDATE notices SET recipient=? WHERE recipient=?", (name, prev["name"]))
            event(conn, "session_renamed", old=prev["name"], new=name, harness=harness, native_id=native_id)
        conn.execute("DELETE FROM sessions WHERE name=? OR (harness=? AND native_id=?)"
                     + (" OR (harness='claude' AND socket=?)" if socket_path else ""),
                     (name, harness, native_id) + ((socket_path,) if socket_path else ()))
        conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id, last_model,"
                     " model_source, last_seen) VALUES(?,?,?,?,?,?,?,?,?)",
                     (name, harness, native_id, socket_path, cwd, project_id(cwd) if cwd else None,
                      model, model_source, time.time()))
        event(conn, "session_bound", name=name, harness=harness, native_id=native_id)
```

with:

```python
    with tx(conn):
        _bind_session(conn, name, harness, native_id, socket_path, cwd, model, model_source)


def _bind_session(conn, name, harness, native_id, socket_path, cwd, model, model_source):
    """C3 §4.2: the body of upsert_session, run inside the caller's transaction (tx() does not nest). upsert_session
    keeps its liveness refusal and wraps this in its own tx(); handover accept calls it inside its single tx()."""
    # B2b review #7: carry history only for the same native session id. A socket path is keyed by PID and can
    # be reused by an unrelated session; a Claude /clear (new id, same socket) leaves the old name's blocks
    # orphaned instead, which gates the project until the new session runs anjir adopt.
    prev = conn.execute("SELECT name FROM sessions WHERE name!=? AND harness=? AND native_id=?",
                        (name, harness, native_id)).fetchone()
    if prev:  # same session, new name: its messages, blocks and notices follow it
        for col in ("sender", "recipient", "verdict_adopted_by"):  # OR IGNORE: review #6, (msg_id, new) may exist
            conn.execute(f"UPDATE OR IGNORE messages SET {col}=? WHERE {col}=?", (name, prev["name"]))
        conn.execute("UPDATE notices SET recipient=? WHERE recipient=?", (name, prev["name"]))
        event(conn, "session_renamed", old=prev["name"], new=name, harness=harness, native_id=native_id)
    conn.execute("DELETE FROM sessions WHERE name=? OR (harness=? AND native_id=?)"
                 + (" OR (harness='claude' AND socket=?)" if socket_path else ""),
                 (name, harness, native_id) + ((socket_path,) if socket_path else ()))
    conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id, last_model,"
                 " model_source, last_seen) VALUES(?,?,?,?,?,?,?,?,?)",
                 (name, harness, native_id, socket_path, cwd, project_id(cwd) if cwd else None,
                  model, model_source, time.time()))
    event(conn, "session_bound", name=name, harness=harness, native_id=native_id)
```

(c) In class `Claude`, insert after the line (it occurs once; it is the last line of `Claude.current_model`):

```python
        return _scan_back(Claude.transcript(s["native_id"]), pick)
```

this block (it starts with one empty line):

```python

    @staticmethod
    def permission_mode(s):
        """C3 §8: the permissionMode of the last user record that carries one (plan, auto, default), else None."""
        return _scan_back(Claude.transcript(s["native_id"]),
                          lambda o: o.get("permissionMode") if o.get("type") == "user" else None)
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 272 tests`, `OK` under `python3`; `Ran 272 tests`, `OK (skipped=28)` under `/usr/bin/python3`.
- [ ] **Step 5: No commit** (the controller commits at the end).

---

### Task 2: `anjir handover` (offer) and `anjir handover cancel`

**Files:**
- Modify: `anjir/anjir.py` (new handover section before `ADAPTERS = ...`; `main`: subparser and dispatch)
- Test: `anjir/test_anjir.py` (new `HFake`, `HBase`, class `TestHandoverOffer`)

**Interfaces:**
- Consumes: `load_roster`, `RosterError` (C1), `session_by_native`, `by_user_allowed`, `start_watcher`, `tx`, `event`.
- Produces:
  - `_caller_row(conn, env=None) -> sqlite3.Row | None` (C1 §4 identification: `CODEX_THREAD_ID` first, then `CLAUDE_CODE_SESSION_ID`);
  - `_open_offer(conn, seat) -> sqlite3.Row | None`;
  - `handover_offer(conn, seat, file, model=None, permission_mode="auto", to=None, backup=None, env=None) -> str` (two lines: the offer line and the one-turn `launch:` line: `Run anjir whoami, then run anjir handover accept --seat S, then read FILE and continue as S.`); raises `AnjirError(code 2)` or `RosterError`; refuses `--to NAME` when NAME is a roster seat (`handover: --to NAME holds seat NAME; a session holds one seat`);
  - `handover_cancel(conn, seat, by_user=False, env=None, isatty=None) -> str`; raises `AnjirError(code 2)`;
  - CLI `handover --seat SEAT --file PATH [--model M] [--permission-mode P] [--to NAME] [--backup NAME]` (starts the seat's watcher), `handover cancel --seat SEAT [--by-user]`; exit 2 with `handover needs a writable anjir database; run it outside the Codex sandbox` when the database is not writable;
  - events `handover_offered`, `handover_cancelled` (detail `offer`, `seat`, `reason` = `by sender` | `by user` | `seat rebound` | `receiver dead`).
  - Test helpers for Tasks 3-6: `HFake(FakeCodex)` with `modes` (native id -> permission mode, default `auto`); `HBase` with sessions `pm` (claude `aaaa1111-pm`, holds seat `pm`), `claude-bbbb2222` (claude `bbbb2222-rx`), `fab` (claude `cccc3333-fab`), `terra` (codex `t1`), `load_roster` patched to one seat `pm` with a profile, `self.file` (an existing file), and helpers `env(nid)`, `offer(**kw)`, `open_offer()`, `sent_to(nid)`, `events(kind)`.

- [ ] **Step 1: Write the failing tests.** In `anjir/test_anjir.py`, insert after the line `        self.assertIsNone(anjir.Claude.permission_mode({"native_id": "missing"}))` (added in Task 1; it occurs once, at the end of the file). The block starts with two empty lines:

```python


class HFake(FakeCodex):
    """C3: FakeCodex (so codex_stop works) plus a Claude permission mode per native id, default auto."""
    def __init__(self, **kw):
        super().__init__(**kw)
        self.modes = {}

    def permission_mode(self, s):
        return self.modes.get(s["native_id"], "auto")


class HBase(Base):
    """C3: pm (claude aaaa1111-pm) holds seat pm; claude-bbbb2222 (claude bbbb2222-rx) is a ready receiver;
    fab (claude cccc3333-fab) is a backup; terra (codex t1). load_roster is patched, so no C3 test needs tomllib."""
    SEATS = {"pm": {"nickname": "Om Pusing", "position": "PM", "character": None, "duties": None,
                    "profile": "You are the PM."}}

    def setUp(self):
        super().setUp()
        self.fake = HFake(started=time.time() - 60)
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("pm", "claude", "aaaa1111-pm"), ("claude-bbbb2222", "claude", "bbbb2222-rx"),
                             ("fab", "claude", "cccc3333-fab"), ("terra", "codex", "t1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
        p = mock.patch.object(anjir, "load_roster", return_value=self.SEATS)
        p.start()
        self.addCleanup(p.stop)
        self.file = os.path.join(self.tmp.name, "remember.md")
        with open(self.file, "w") as f:
            f.write("notes\n")

    def env(self, nid):
        return {"CODEX_THREAD_ID": nid} if nid == "t1" else {"CLAUDE_CODE_SESSION_ID": nid}

    def offer(self, **kw):
        return anjir.handover_offer(self.conn, "pm", self.file, env=self.env("aaaa1111-pm"), **kw)

    def open_offer(self):
        return self.conn.execute("SELECT * FROM handovers WHERE seat='pm' AND state='open'").fetchone()

    def sent_to(self, nid):
        return [t for n, t in self.fake.sent if n == nid]

    def events(self, kind):
        return [json.loads(r[0]) for r in self.conn.execute("SELECT detail FROM events WHERE kind=? ORDER BY id",
                                                             (kind,))]


class TestHandoverOffer(HBase):
    def test_offer_records_the_offer_and_prints_the_launch_line(self):
        out = self.offer(model="opus", backup="fab").splitlines()
        o = self.open_offer()
        self.assertRegex(o["id"], r"^h-[0-9a-f]{12}$")
        self.assertEqual(out[0], f"offer {o['id']} for seat pm: open until accepted or cancelled; you still hold pm.")
        prompt = f"Run anjir whoami, then run anjir handover accept --seat pm, then read {self.file} and continue as pm."
        self.assertEqual(out[1], "launch: claude --model opus --permission-mode auto " + anjir.shlex.quote(prompt))
        self.assertEqual((o["from_name"], o["from_harness"], o["from_native"], o["file"], o["model"],
                          o["permission_mode"], o["to_name"], o["backup"]),
                         ("pm", "claude", "aaaa1111-pm", self.file, "opus", "auto", None, "fab"))
        self.assertEqual(len(self.events("handover_offered")), 1)
        self.assertEqual(self.fake.sent, [])  # an offer delivers nothing

    def test_launch_line_without_model_and_a_relative_file(self):
        rel = os.path.relpath(self.file)
        out = anjir.handover_offer(self.conn, "pm", rel, permission_mode="default", env=self.env("aaaa1111-pm"))
        self.assertTrue(out.splitlines()[1].startswith("launch: claude --permission-mode default '"))
        self.assertEqual(self.open_offer()["file"], self.file)  # stored absolute

    def test_offer_refusals_exit_2(self):
        anjir.upsert_session(self.conn, "qa", "claude", "eeee5555-qa", None, "/w", None, "t", adapters=self.ad)
        cases = [
            (lambda: anjir.handover_offer(self.conn, "pm", self.file, env=self.env("bbbb2222-rx")),
             "you do not hold seat pm"),
            (lambda: anjir.handover_offer(self.conn, "pm", self.file, env={}), "you do not hold seat pm"),
            (lambda: anjir.handover_offer(self.conn, "qa", self.file, env=self.env("eeee5555-qa")),
             "qa is not a seat in roster.toml"),
            (lambda: anjir.handover_offer(self.conn, "pm", self.file + ".missing", env=self.env("aaaa1111-pm")),
             "does not exist"),
            (lambda: self.offer(backup="nobody"), "--backup nobody is not a registered session"),
            (lambda: self.offer(to="pm"), "handover: --to pm holds seat pm; a session holds one seat"),
        ]
        for fn, needle in cases:
            with self.assertRaises(anjir.AnjirError) as cm:
                fn()
            self.assertEqual(cm.exception.code, 2)
            self.assertIn(needle, str(cm.exception))
        self.assertIsNone(self.open_offer())
        self.offer()
        with self.assertRaises(anjir.AnjirError) as cm:
            self.offer()
        self.assertEqual(cm.exception.code, 2)
        self.assertIn("seat pm already has an open offer (anjir handover cancel --seat pm)", str(cm.exception))

    def test_invalid_roster_exits_2(self):
        with mock.patch.object(anjir, "load_roster", side_effect=anjir.RosterError("roster.toml: bad")):
            with self.assertRaises(anjir.RosterError) as cm:
                self.offer()
        self.assertEqual(cm.exception.code, 2)

    def test_cancel_by_the_sender_or_the_user_only(self):
        self.offer()
        with self.assertRaises(anjir.AnjirError) as cm:
            anjir.handover_cancel(self.conn, "pm", env=self.env("bbbb2222-rx"))
        self.assertEqual(cm.exception.code, 2)
        with self.assertRaises(anjir.AnjirError):
            anjir.handover_cancel(self.conn, "pm", by_user=True, isatty=False, env={})  # not the user's terminal
        anjir.handover_cancel(self.conn, "pm", env=self.env("aaaa1111-pm"))
        self.assertEqual(tuple(self.conn.execute("SELECT state, reason FROM handovers").fetchone()),
                         ("cancelled", "cancelled by sender"))
        with self.assertRaises(anjir.AnjirError) as cm:
            anjir.handover_cancel(self.conn, "pm", env=self.env("aaaa1111-pm"))
        self.assertIn("no open offer for seat pm", str(cm.exception))
        self.offer()  # a closed offer does not count against the one open offer per seat
        anjir.handover_cancel(self.conn, "pm", by_user=True, isatty=True, env={})
        self.assertEqual([e["reason"] for e in self.events("handover_cancelled")], ["by sender", "by user"])
        self.assertIsNone(self.open_offer())

    def test_cli_offer_starts_the_senders_watcher_and_cancel(self):
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "aaaa1111-pm"}), \
             mock.patch.object(anjir, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["handover", "--seat", "pm"]), 2)  # no --file
            self.assertEqual(anjir.main(["handover", "--seat", "pm", "--file", self.file, "--model", "opus"]), 0)
            self.start_watcher.assert_called_once_with("pm")
            self.assertEqual(anjir.main(["handover", "cancel", "--seat", "pm"]), 0)
        self.assertIsNone(self.open_offer())

    def test_read_only_database_exits_2(self):
        err = io.StringIO()
        with mock.patch.object(anjir, "connect", side_effect=sqlite3.OperationalError("attempt to write a readonly database")), \
             contextlib.redirect_stderr(err):
            for argv in (["handover", "--seat", "pm", "--file", self.file], ["handover", "accept", "--seat", "pm"],
                         ["handover", "cancel", "--seat", "pm"]):
                self.assertEqual(anjir.main(argv), 2)
        self.assertEqual(err.getvalue().count("handover needs a writable anjir database; run it outside the Codex "
                                              "sandbox"), 3)
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestHandoverOffer`
Expected: `FAILED (errors=7)`: five with `AttributeError: module 'anjir' has no attribute 'handover_offer'`; `test_cli_offer_starts_the_senders_watcher_and_cancel` and `test_read_only_database_exits_2` with `SystemExit: 2` (argparse does not know the `handover` subcommand yet).

- [ ] **Step 3: Implement**

(a) In `anjir/anjir.py`, insert directly before the line `ADAPTERS = {"claude": Claude, "codex": Codex}` (it occurs once). The block ends with two empty lines:

```python
# ---------- handover (C3) ----------
def _caller_row(conn, env=None):
    """C3 §4: the caller, identified like whoami (C1 §4): CODEX_THREAD_ID first, then CLAUDE_CODE_SESSION_ID.
    None when the environment names no registered session."""
    env = os.environ if env is None else env
    tid, sid = env.get("CODEX_THREAD_ID"), env.get("CLAUDE_CODE_SESSION_ID")
    return ((session_by_native(conn, "codex", tid) if tid else None)
            or (session_by_native(conn, "claude", sid) if sid else None))


def _open_offer(conn, seat):
    return conn.execute("SELECT * FROM handovers WHERE seat=? AND state='open'", (seat,)).fetchone()


def handover_offer(conn, seat, file, model=None, permission_mode="auto", to=None, backup=None, env=None):
    """C3 §4.1: the holder of SEAT offers it. Nothing moves until a ready receiver accepts; the sender keeps SEAT."""
    me = _caller_row(conn, env)
    if me is None or me["name"] != seat:
        raise AnjirError(f"handover: you do not hold seat {seat}", 2)
    roster = load_roster()  # an invalid roster raises RosterError: exit 2 with the roster error
    if seat not in roster:
        raise AnjirError(f"handover: {seat} is not a seat in roster.toml", 2)
    if to in roster:  # C3 §4.1: a seat holder could never accept (§4.2 check 2)
        raise AnjirError(f"handover: --to {to} holds seat {to}; a session holds one seat", 2)
    path = os.path.abspath(file)
    if not os.path.exists(path):
        raise AnjirError(f"handover: {path} does not exist", 2)
    if backup and conn.execute("SELECT 1 FROM sessions WHERE name=?", (backup,)).fetchone() is None:
        raise AnjirError(f"handover: --backup {backup} is not a registered session", 2)
    oid, now = "h-" + uuid.uuid4().hex[:12], time.time()
    with tx(conn):
        if _open_offer(conn, seat):
            raise AnjirError(f"handover: seat {seat} already has an open offer (anjir handover cancel --seat {seat})", 2)
        conn.execute("INSERT INTO handovers(id, seat, from_name, from_harness, from_native, file, model,"
                     " permission_mode, to_name, backup, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)",
                     (oid, seat, me["name"], me["harness"], me["native_id"], path, model, permission_mode, to,
                      backup, now, now))
        event(conn, "handover_offered", offer=oid, seat=seat, file=path, model=model,
              permission_mode=permission_mode, to=to, backup=backup)
    # C3 §4.1: one turn; whoami is the first tool call, so the assistant record naming the model is in the
    # transcript while accept (the second tool call) runs
    prompt = (f"Run anjir whoami, then run anjir handover accept --seat {seat}, then read {path} and continue "
              f"as {seat}.")
    launch = ("claude " + (f"--model {shlex.quote(model)} " if model else "")
              + f"--permission-mode {shlex.quote(permission_mode)} {shlex.quote(prompt)}")
    return (f"offer {oid} for seat {seat}: open until accepted or cancelled; you still hold {seat}.\n"
            f"launch: {launch}")


def handover_cancel(conn, seat, by_user=False, env=None, isatty=None):
    """C3 §4.3: the sender, or the user from their own terminal with --by-user (like waive), closes the offer."""
    offer = _open_offer(conn, seat)
    if offer is None:
        raise AnjirError(f"handover cancel: no open offer for seat {seat}", 2)
    user = by_user and by_user_allowed(isatty, env)
    me = _caller_row(conn, env)
    if not user and (me is None or (me["harness"], me["native_id"]) != (offer["from_harness"], offer["from_native"])):
        raise AnjirError(f"handover cancel: only the sender of the {seat} offer, or the user with --by-user, may "
                         "cancel it", 2)
    with tx(conn):
        conn.execute("UPDATE handovers SET state='cancelled', reason=?, updated_at=? WHERE id=? AND state='open'",
                     ("cancelled by user" if user else "cancelled by sender", time.time(), offer["id"]))
        event(conn, "handover_cancelled", offer=offer["id"], seat=seat, reason="by user" if user else "by sender")
    return f"offer {offer['id']} for seat {seat} cancelled"


```

(b) In `main`, insert directly before the line (it occurs once):

```python
    g = sub.add_parser("gate"); g.add_argument("--install-hooks", action="store_true")
```

these lines:

```python
    ho = sub.add_parser("handover"); ho.add_argument("action", nargs="?", choices=["accept", "cancel"])
    ho.add_argument("--seat", required=True); ho.add_argument("--file"); ho.add_argument("--model")
    ho.add_argument("--permission-mode", default="auto"); ho.add_argument("--to"); ho.add_argument("--backup")
    ho.add_argument("--by-user", action="store_true")
```

(c) In `main`, insert directly before these two lines (they occur together once):

```python
        conn = connect()
        if a.cmd == "register":
```

this block:

```python
        if a.cmd == "handover":  # C3 §3: no outbox path, so the database must be writable (not the Codex sandbox)
            try:
                conn = connect()
                conn.execute("BEGIN IMMEDIATE")
                conn.execute("ROLLBACK")
            except (OSError, sqlite3.Error):
                raise AnjirError("handover needs a writable anjir database; run it outside the Codex sandbox", 2)
            if a.action == "cancel":
                print(handover_cancel(conn, a.seat, by_user=a.by_user))
                return 0
            if not a.file:
                raise AnjirError("handover needs --file PATH", 2)
            print(handover_offer(conn, a.seat, a.file, model=a.model, permission_mode=a.permission_mode, to=a.to,
                                 backup=a.backup))
            try:  # C3 §6: the sender's watcher starts the same way send starts it
                start_watcher(a.seat)
            except Exception as ex:
                with tx(conn):
                    event(conn, "watcher_start_failed", error=str(ex))
            return 0
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 279 tests`, `OK` under `python3`; `Ran 279 tests`, `OK (skipped=28)` under `/usr/bin/python3`.
- [ ] **Step 5: No commit.**

---

### Task 3: Handover notices and `handover_checks`

**Files:**
- Modify: `anjir/anjir.py` (handover section, before `ADAPTERS = ...`)
- Test: `anjir/test_anjir.py` (new class `TestHandoverChecks`)

**Interfaces:**
- Consumes: `_open_offer`, `handover_offer` (Task 2), `session_by_native`, `tx`, `event`, adapters' `is_alive`/`deliver`.
- Produces:
  - `HANDOVER_NOTICE_AFTER = 180`, `HANDOVER_CLAIM_STALE = 60`, `HANDOVER_TAIL = " Information only: do not reply to this message."`, `HANDOVER_OPEN_ONLY = ("timeout", "sender_dead", "unowned")`;
  - `_seat_rebound(conn, offer) -> bool` (SEAT's session is no longer `(from_harness, from_native)`; a missing row counts);
  - `_offer_is_open(conn, offer) -> bool` (re-read of the offer's state);
  - `_cancel_offer(conn, offer, reason, now) -> bool` (inside the caller's `tx()`; closes the offer if still open, event `handover_cancelled`; `True` if this call closed it);
  - `_cancel_notice(conn, offer, reason, adapters, cache=None, now=None)` (condition `cancelled:<reason>`, spec §5 texts);
  - `_alive_cached(s, adapters, cache) -> True | False | None` (`None` = unknown; a missing row is `False`; one adapter call per `(harness, native_id)` per cache);
  - `_handover_recipient(conn, offer, adapters, cache) -> sqlite3.Row | None`;
  - `_handover_notice(conn, offer, condition, text, adapters, cache=None, now=None) -> None | bool` (`None`: no recipient; `True`: delivered; `False`: already sent, in flight elsewhere, the offer closed meanwhile (for `HANDOVER_OPEN_ONLY` conditions, checked in the claim transaction), or failed);
  - `handover_checks(conn, adapters=None, now=None) -> None`;
  - `_handover_checks_safely(conn, adapters=None, now=None) -> None` (runs `handover_checks`; any exception becomes event `handover_checks_failed` with `error`; used by `accept` in Task 4 and wired into `watch`/`register`/`send`/`codex_stop` in Task 5);
  - events `handover_notice` (detail `offer`, `condition`, `recipient`, `ok`, `error`), `handover_unowned`, `handover_cancelled` with reason `seat rebound` or `receiver dead`;
  - `handover_notices` conditions: `timeout`, `sender_dead`, `unowned`, `cancelled:<reason>`, `refused:<reason>` and `accepted` (the last two from Task 4).

- [ ] **Step 1: Write the failing tests.** In `anjir/test_anjir.py`, insert after the line `                                              "sandbox"), 3)` (added in Task 2; it occurs once, at the end of the file). The block starts with two empty lines:

```python


class TestHandoverChecks(HBase):
    def claim(self, o, condition, at):
        with anjir.tx(self.conn):
            self.conn.execute("INSERT INTO handover_notices(offer_id, condition, recipient, state, claimed_at)"
                              " VALUES(?, ?, 'pm', 'claimed', ?)", (o["id"], condition, at))

    def timeout_text(self):
        return (f"handover of pm not accepted after 3 min: you still hold pm. Continue the work in {self.file}, or "
                "run anjir handover cancel --seat pm. Information only: do not reply to this message.")

    def test_no_open_offer_is_one_read_and_no_liveness_check(self):
        stmts = []
        self.conn.set_trace_callback(stmts.append)
        with mock.patch.object(self.fake, "is_alive", side_effect=AssertionError("no liveness without an offer")):
            anjir.handover_checks(self.conn, self.ad)
        self.conn.set_trace_callback(None)
        self.assertEqual(len(stmts), 1)  # exactly the read of open offers: no write, no BEGIN
        self.assertIn("FROM handovers WHERE state='open'", stmts[0])

    def test_timeout_notice_once_to_the_sender(self):
        self.offer()
        o = self.open_offer()
        anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 179)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [])
        for _ in range(2):
            anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 180)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [self.timeout_text()])
        row = self.conn.execute("SELECT * FROM handover_notices").fetchone()
        self.assertEqual((row["condition"], row["recipient"], row["state"]), ("timeout", "pm", "sent"))
        self.assertEqual([e["ok"] for e in self.events("handover_notice")], [True])

    def test_a_claim_in_flight_elsewhere_sends_nothing(self):
        self.offer()
        o = self.open_offer()
        self.claim(o, "timeout", o["created_at"] + 150)  # another process claimed it 30 s ago
        anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 180)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [])
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM handover_notices").fetchone()[0], 1)
        anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 211)  # 61 s later the claim is stale
        self.assertEqual(self.sent_to("aaaa1111-pm"), [self.timeout_text()])

    def test_a_stale_claim_is_reclaimed(self):
        self.offer()
        o = self.open_offer()
        self.claim(o, "timeout", o["created_at"] + 110)  # its owner died 70 s ago, between claim and delivery
        anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 180)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [self.timeout_text()])
        self.assertEqual(self.conn.execute("SELECT state FROM handover_notices").fetchone()[0], "sent")

    def test_a_failed_delivery_is_retried_on_the_next_check(self):
        self.offer()
        o = self.open_offer()
        self.fake.fail.add("aaaa1111-pm")
        anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 180)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM handover_notices").fetchone()[0], 0)
        self.fake.fail.discard("aaaa1111-pm")
        anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 181)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [self.timeout_text()])
        self.assertEqual([e["ok"] for e in self.events("handover_notice")], [False, True])

    def test_dead_sender_notice_goes_to_the_live_backup(self):
        self.offer(backup="fab")
        o = self.open_offer()
        self.fake.dead.add("aaaa1111-pm")
        anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 1)
        self.assertEqual(self.sent_to("cccc3333-fab"), [
            f"sender of the pm offer is dead; pm has no owner until a session accepts. Continue the work in "
            f"{self.file} or launch a receiver. Information only: do not reply to this message."])
        self.assertEqual(self.events("handover_unowned"), [])

    def test_dead_sender_without_a_live_backup_is_unowned_once(self):
        self.offer(backup="fab")
        o = self.open_offer()
        self.fake.dead.update({"aaaa1111-pm", "cccc3333-fab"})
        for dt in (1, 200):
            anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + dt)
        self.assertEqual(self.fake.sent, [])
        self.assertEqual(len(self.events("handover_unowned")), 1)
        self.assertIsNotNone(self.open_offer())  # any ready session can still accept

    def test_a_dead_to_session_cancels_the_offer(self):
        self.offer(to="claude-bbbb2222")
        o = self.open_offer()
        self.fake.dead.add("bbbb2222-rx")
        anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 1)
        self.assertEqual(tuple(self.conn.execute("SELECT state, reason FROM handovers").fetchone()),
                         ("cancelled", "receiver dead"))
        self.assertEqual([e["reason"] for e in self.events("handover_cancelled")], ["receiver dead"])
        for dt in (200, 400):
            anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + dt)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [  # told once; no timeout for the closed offer
            "handover of pm cancelled: receiver dead. You still hold pm. Information only: do not reply to this "
            "message."])

    def test_a_rebound_seat_cancels_the_offer(self):
        self.offer(backup="fab")
        o = self.open_offer()
        self.fake.dead.add("aaaa1111-pm")
        anjir.upsert_session(self.conn, "pm", "claude", "dddd4444-new", None, "/w", None, "t",
                             adapters=self.ad)  # like register --name pm: the holder is dead
        anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 200)
        self.assertEqual(tuple(self.conn.execute("SELECT state, reason FROM handovers").fetchone()),
                         ("cancelled", "seat rebound"))
        self.assertEqual([e["reason"] for e in self.events("handover_cancelled")], ["seat rebound"])
        self.assertEqual(self.fake.sent, [  # the sender is dead: its backup is told; no sender_dead, no timeout
            ("cccc3333-fab", "handover of pm cancelled: seat rebound to claude dddd4444. Information only: do not "
                             "reply to this message.")])

    def test_an_offer_without_to_never_auto_cancels(self):
        self.offer()
        o = self.open_offer()
        self.fake.dead.add("bbbb2222-rx")
        anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 3600)
        self.assertIsNotNone(self.open_offer())
        self.assertEqual(self.sent_to("aaaa1111-pm"), [self.timeout_text()])  # the checks did run

    def test_a_notice_for_an_offer_closed_meanwhile_is_not_sent(self):
        self.offer()
        o = self.open_offer()
        c2 = anjir.connect(self.db)
        self.addCleanup(c2.close)
        orig = self.fake.is_alive
        def alive(s):  # another process closes the offer between the checks' read and their claim
            c2.execute("UPDATE handovers SET state='cancelled', reason='x' WHERE id=?", (o["id"],))
            return orig(s)
        with mock.patch.object(self.fake, "is_alive", side_effect=alive):
            anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 200)
        self.assertEqual(self.fake.sent, [])
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM handover_notices").fetchone()[0], 0)

    def test_liveness_is_checked_once_per_session_per_call(self):
        self.offer(backup="fab")
        o = self.open_offer()
        self.fake.dead.add("aaaa1111-pm")
        with mock.patch.object(self.fake, "is_alive", wraps=self.fake.is_alive) as m:
            anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 180)  # sender_dead and timeout both due
        self.assertEqual(sorted(c[0][0]["native_id"] for c in m.call_args_list), ["aaaa1111-pm", "cccc3333-fab"])
        self.assertEqual(len(self.sent_to("cccc3333-fab")), 2)
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestHandoverChecks`
Expected: `FAILED (errors=12)`, each with `AttributeError: module 'anjir' has no attribute 'handover_checks'`.

- [ ] **Step 3: Implement**

In `anjir/anjir.py`, insert directly before the line `ADAPTERS = {"claude": Claude, "codex": Codex}` (it occurs once; after Task 2 it directly follows `handover_cancel`). The block ends with two empty lines:

```python
HANDOVER_NOTICE_AFTER = 180  # seconds (C3 §6): a bound on real session-switch time, not a background wait
HANDOVER_CLAIM_STALE = 60  # seconds (C3 §6): a delivery takes a few seconds, so an older claim's owner died
HANDOVER_TAIL = " Information only: do not reply to this message."
HANDOVER_OPEN_ONLY = ("timeout", "sender_dead", "unowned")  # C3 §6: only due while the offer is still open


def _alive_cached(s, adapters, cache):
    """C3 §6: True/False, or None when liveness cannot be told; a missing row is dead. One adapter call per
    (harness, native_id) per cache, so one handover_checks call asks each session once."""
    if s is None:
        return False
    key = (s["harness"], s["native_id"])
    if key not in cache:
        try:
            cache[key] = bool(adapters[s["harness"]].is_alive(s))
        except Exception:
            cache[key] = None
    return cache[key]


def _handover_recipient(conn, offer, adapters, cache):
    """C3 §6: the sender, found by (from_harness, from_native) because the seat name moves; else the backup; else
    None (sender dead, backup missing or dead: the seat is unowned). Unknown liveness counts as reachable."""
    s = session_by_native(conn, offer["from_harness"], offer["from_native"])
    if _alive_cached(s, adapters, cache) is not False:
        return s
    b = conn.execute("SELECT * FROM sessions WHERE name=?", (offer["backup"],)).fetchone() if offer["backup"] else None
    return b if _alive_cached(b, adapters, cache) is not False else None


def _seat_rebound(conn, offer):
    """C3 §5 (rev 7): True when the session bound to SEAT is no longer the sender (from_harness, from_native), for
    example after the sender died and another session took SEAT with register --name."""
    s = conn.execute("SELECT harness, native_id FROM sessions WHERE name=?", (offer["seat"],)).fetchone()
    return s is None or (s["harness"], s["native_id"]) != (offer["from_harness"], offer["from_native"])


def _offer_is_open(conn, offer):
    return conn.execute("SELECT state FROM handovers WHERE id=?", (offer["id"],)).fetchone()["state"] == "open"


def _cancel_offer(conn, offer, reason, now):
    """C3 §5: close an open offer automatically (receiver dead, seat rebound); runs inside the caller's tx().
    True if this call closed it (False: another process closed it first)."""
    if not conn.execute("UPDATE handovers SET state='cancelled', reason=?, updated_at=? WHERE id=? AND state='open'",
                        (reason, now, offer["id"])).rowcount:
        return False
    event(conn, "handover_cancelled", offer=offer["id"], seat=offer["seat"], reason=reason)
    return True


def _cancel_notice(conn, offer, reason, adapters, cache=None, now=None):
    """C3 §5: every automatic cancel tells the sender if alive, else the backup (condition cancelled:<reason>)."""
    seat = offer["seat"]
    if reason == "seat rebound":
        s = conn.execute("SELECT harness, native_id FROM sessions WHERE name=?", (seat,)).fetchone()
        text = f"handover of {seat} cancelled: seat rebound to " + (f"{s['harness']} {s['native_id'][:8]}." if s
                                                                    else "no session.")
    else:
        text = f"handover of {seat} cancelled: {reason}. You still hold {seat}."
    return _handover_notice(conn, offer, f"cancelled:{reason}", text + HANDOVER_TAIL, adapters, cache, now)


def _handover_notice(conn, offer, condition, text, adapters, cache=None, now=None):
    """C3 §6: at most one notice per (offer, condition), without a messages row (flush_notices only sends notices
    joined to one). Claim, deliver after the commit, then mark it sent, or delete the claim so the next check
    retries; a claim older than HANDOVER_CLAIM_STALE is reclaimed. Returns None when there is no recipient, True
    when delivered, False otherwise (already sent, in flight in another process, or failed)."""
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
    with tx(conn):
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
    try:  # like _send_profile: no conversation, no hop, no messages row
        adapters[rcpt["harness"]].deliver(rcpt, text)
        ok = True
    except Exception as e:
        err = str(e)
    with tx(conn):
        if ok:
            conn.execute("UPDATE handover_notices SET state='sent' WHERE offer_id=? AND condition=?", key)
        else:
            conn.execute("DELETE FROM handover_notices WHERE offer_id=? AND condition=?", key)
        event(conn, "handover_notice", offer=offer["id"], condition=condition, recipient=rcpt["name"], ok=ok,
              error=err)
    return ok


def handover_checks(conn, adapters=None, now=None):
    """C3 §5, §6: for every open offer (not only the caller's): auto-cancel on a rebound seat or a dead --to session, sender_dead
    (to the backup) or unowned, timeout, and reclaim of stale claims (inside _handover_notice). Runs in every
    watcher loop, register, send, codex-stop and accept. One read when no offer is open, so those stay as fast."""
    offers = conn.execute("SELECT * FROM handovers WHERE state='open' ORDER BY created_at").fetchall()
    if not offers:
        return
    adapters = adapters or ADAPTERS
    now = time.time() if now is None else now
    cache = {}
    for o in offers:
        seat, path = o["seat"], o["file"]
        reason = None
        if _seat_rebound(conn, o):  # C3 §5: SEAT is held by a session that never offered it
            reason = "seat rebound"
        elif o["to_name"]:
            to = conn.execute("SELECT * FROM sessions WHERE name=?", (o["to_name"],)).fetchone()
            if to is not None and _alive_cached(to, adapters, cache) is False:
                reason = "receiver dead"
        if reason:
            with tx(conn):
                cancelled = _cancel_offer(conn, o, reason, now)
            if cancelled:
                _cancel_notice(conn, o, reason, adapters, cache, now)
            continue
        sender = session_by_native(conn, o["from_harness"], o["from_native"])
        if _alive_cached(sender, adapters, cache) is False:
            text = (f"sender of the {seat} offer is dead; {seat} has no owner until a session accepts. Continue the "
                    f"work in {path} or launch a receiver." + HANDOVER_TAIL)
            if _handover_notice(conn, o, "sender_dead", text, adapters, cache, now) is None:
                with tx(conn):  # no live backup either: recorded once per offer, while it is open; status shows it
                    if _offer_is_open(conn, o) and conn.execute(
                            "INSERT OR IGNORE INTO handover_notices(offer_id, condition, recipient, state, claimed_at)"
                            " VALUES(?, 'unowned', NULL, 'sent', ?)", (o["id"], now)).rowcount:
                        event(conn, "handover_unowned", offer=o["id"], seat=seat)
        if now - o["created_at"] >= HANDOVER_NOTICE_AFTER:
            text = (f"handover of {seat} not accepted after {HANDOVER_NOTICE_AFTER // 60} min: you still hold {seat}. "
                    f"Continue the work in {path}, or run anjir handover cancel --seat {seat}." + HANDOVER_TAIL)
            _handover_notice(conn, o, "timeout", text, adapters, cache, now)


def _handover_checks_safely(conn, adapters=None, now=None):
    """C3 §6: a failing handover check never breaks the command that runs it (a watcher, a SessionStart hook, a
    send, a Codex turn, accept); it is recorded as event handover_checks_failed."""
    try:
        handover_checks(conn, adapters, now)
    except Exception as e:
        _try_event(conn, "handover_checks_failed", error=str(e))


```

- [ ] **Step 4: Run all tests.** Expected: `Ran 291 tests`, `OK` under `python3`; `Ran 291 tests`, `OK (skipped=28)` under `/usr/bin/python3`.
- [ ] **Step 5: No commit.**

---

### Task 4: `anjir handover accept`

**Files:**
- Modify: `anjir/anjir.py` (handover section, before `ADAPTERS = ...`; both failure `print`s of `_send_profile`; `main` dispatch)
- Test: `anjir/test_anjir.py` (new class `TestHandoverAccept`)

**Interfaces:**
- Consumes: `_bind_session`, `Claude.permission_mode` (Task 1); `_caller_row`, `_open_offer` (Task 2); `_seat_rebound`, `_cancel_offer`, `_cancel_notice`, `_alive_cached`, `_handover_notice`, `_handover_checks_safely`, `HANDOVER_TAIL`, `HANDOVER_CLAIM_STALE` (Task 3); `_send_profile`, `load_roster` (C1).
- Produces:
  - `_auto_name(harness, native_id) -> str` (`claude-<first 8>` or `codex-<last 12>`, as `register` and `codex-stop` name a session);
  - `_accept_refusal(offer, me, seat, adapters) -> str | None` (spec §4.2 checks 1-6 in order; check 2 includes `you hold seat X; a session holds one seat`);
  - `HANDOVER_ACCEPTED_WAIT = 10`, `HANDOVER_ACCEPTED_POLL = 0.2`; `_wait_for_claims(conn, offer, sleep=time.sleep, clock=time.monotonic) -> bool` (waits while another non-stale `claimed` row of the offer exists; `False` when the bound was reached);
  - `handover_accept(conn, seat, adapters=None, env=None, sleep=time.sleep, clock=time.monotonic) -> str` (`you now hold seat S (from <auto name>)`); on refusal: event `handover_refused` (detail `offer`, `seat`, `caller`, `reason`), notice `refused:<reason>`, `_handover_checks_safely`, then `AnjirError("handover accept: <reason>", 2)`. Before the six checks, a rebound offer is cancelled in its own `tx()` and `cancelled:seat rebound` is sent; the refusal is then check 1's. The moving transaction re-checks the rebound and a concurrent close, and raises `AnjirError("handover accept: no open offer for seat S", 2)` (rollback) on either;
  - after the commit: profile, `_wait_for_claims`, notice `accepted`, `_handover_checks_safely`;
  - CLI `handover accept --seat SEAT`;
  - events `handover_accepted` (detail `offer`, `seat`, `sender`, `receiver`), `profile_sent`/`profile_failed` (C1);
  - both `_send_profile` failure lines now end with `; run anjir whoami`.

- [ ] **Step 1: Write the failing tests.** In `anjir/test_anjir.py`, insert after the line `        self.assertEqual(len(self.sent_to("cccc3333-fab")), 2)` (added in Task 3; it occurs once, at the end of the file). The block starts with two empty lines:

```python


class TestHandoverAccept(HBase):
    def accept(self, nid="bbbb2222-rx"):
        return anjir.handover_accept(self.conn, "pm", adapters=self.ad, env=self.env(nid))

    def refused(self, nid="bbbb2222-rx"):
        with self.assertRaises(anjir.AnjirError) as cm:
            self.accept(nid)
        self.assertEqual(cm.exception.code, 2)
        return str(cm.exception)

    def test_each_check_refuses_in_order_and_leaves_the_offer_open(self):
        self.assertEqual(self.refused(), "handover accept: no open offer for seat pm")  # check 1
        self.offer(model="opus")
        self.assertIn("this session is not registered", self.refused("ffff6666-new"))  # check 2
        self.assertIn("you hold seat pm; a session holds one seat", self.refused("aaaa1111-pm"))  # check 2
        with mock.patch.object(anjir, "load_roster", return_value={}):  # only reachable if the roster changed
            self.assertIn("you are the sender of this offer", self.refused("aaaa1111-pm"))  # check 3
        self.fake.dead.add("bbbb2222-rx")
        self.assertIn("not alive", self.refused())  # check 4
        self.fake.dead.discard("bbbb2222-rx")
        self.assertIn("model is fake-model, need ~opus", self.refused())  # check 5
        self.fake.model = None
        self.assertIn("model unknown, need ~opus", self.refused())  # check 5: unknown is a failure
        self.fake.model = "claude-opus-5-5"
        self.fake.modes["bbbb2222-rx"] = "plan"
        self.assertIn("permission mode is plan, need auto", self.refused())  # check 6
        self.fake.modes["bbbb2222-rx"] = None
        self.assertIn("permission mode unknown, need auto", self.refused())  # check 6: fail closed
        self.assertIsNotNone(self.open_offer())
        self.assertEqual(anjir.get_session(self.conn, "pm")["native_id"], "aaaa1111-pm")
        self.assertEqual(len(self.events("handover_refused")), 9)

    def test_to_restricts_who_may_accept(self):
        self.offer(to="claude-bbbb2222")
        self.assertIn("the pm offer is for claude-bbbb2222, not fab", self.refused("cccc3333-fab"))  # check 2
        self.assertEqual(self.accept(), "you now hold seat pm (from claude-aaaa1111)")

    def test_a_session_holding_another_seat_is_refused(self):
        self.offer()
        seats = dict(self.SEATS, fab={"nickname": "Fabian", "position": "BA", "character": None, "duties": None,
                                      "profile": None})
        with mock.patch.object(anjir, "load_roster", return_value=seats):
            self.assertEqual(self.refused("cccc3333-fab"),
                             "handover accept: you hold seat fab; a session holds one seat")  # check 2
        self.assertEqual(anjir.get_session(self.conn, "fab")["native_id"], "cccc3333-fab")
        self.assertIsNotNone(self.open_offer())

    def test_no_timeout_notice_after_a_concurrent_accept(self):
        self.offer()
        o = self.open_offer()
        c2 = anjir.connect(self.db)
        self.addCleanup(c2.close)
        orig, done = self.fake.is_alive, []
        def alive(s):  # another process accepts while these checks are between their read and their claim
            if not done:
                done.append(1)
                anjir.handover_accept(c2, "pm", adapters=self.ad, env=self.env("bbbb2222-rx"))
            return orig(s)
        with mock.patch.object(self.fake, "is_alive", side_effect=alive):
            anjir.handover_checks(self.conn, self.ad, now=o["created_at"] + 200)
        self.assertEqual(self.conn.execute("SELECT state FROM handovers").fetchone()[0], "accepted")
        self.assertEqual(self.sent_to("aaaa1111-pm"), [
            "handover of pm accepted by bbbb2222-rx; you no longer hold pm. Information only: do not reply to this "
            "message."])

    def test_accept_moves_the_seat_and_the_history_stays_with_it(self):
        anjir.open_conversation(self.conn, "c1", None, max_hops=30)
        send = lambda frm, to, text, **kw: anjir.send(self.conn, "c1", frm, [to], text, adapters=self.ad, **kw)[0]
        q = send("pm", "terra", "please review")
        b = send("terra", "pm", "blocking: fix x", reply_to=[q])
        self.conn.execute("UPDATE messages SET verdict='blocking' WHERE msg_id=?", (b,))
        ask = send("terra", "pm", "a question for pm")
        mine = send("claude-bbbb2222", "fab", "hello from the receiver")
        self.offer()
        self.assertEqual(self.accept(), "you now hold seat pm (from claude-aaaa1111)")
        self.assertEqual(anjir.get_session(self.conn, "pm")["native_id"], "bbbb2222-rx")
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "aaaa1111-pm")["name"], "claude-aaaa1111")
        self.assertEqual([x["msg_id"] for x in anjir.open_blocks(self.conn, requester="pm")], [b])
        self.assertIn(ask, anjir.inbox_text(self.conn, "pm"))
        who = lambda mid: self.conn.execute("SELECT sender FROM messages WHERE msg_id=?", (mid,)).fetchone()[0]
        self.assertEqual((who(q), who(mine)), ("pm", "pm"))  # the receiver's own history joined the seat
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM messages WHERE 'claude-aaaa1111' IN (sender, recipient)"
                                           " OR 'claude-bbbb2222' IN (sender, recipient)").fetchone()[0], 0)
        o = self.conn.execute("SELECT * FROM handovers").fetchone()
        self.assertEqual((o["state"], o["accepted_by"]), ("accepted", "bbbb2222-rx"))
        self.assertEqual(len(self.events("handover_accepted")), 1)
        self.assertTrue(any("You are the PM." in t for t in self.sent_to("bbbb2222-rx")))  # the seat profile
        self.assertEqual(len(self.events("profile_sent")), 1)
        self.assertIn("handover of pm accepted by bbbb2222-rx; you no longer hold pm. Information only: do not reply "
                      "to this message.", self.sent_to("aaaa1111-pm"))

    def test_a_second_accept_finds_no_open_offer(self):
        self.offer()
        self.accept()
        self.assertEqual(self.refused("cccc3333-fab"), "handover accept: no open offer for seat pm")

    def test_accept_after_a_rebound_refuses_closes_the_offer_and_the_new_holder_keeps_the_seat(self):
        self.offer(backup="fab")
        self.fake.dead.add("aaaa1111-pm")
        anjir.upsert_session(self.conn, "pm", "claude", "dddd4444-new", None, "/w", None, "t",
                             adapters=self.ad)  # like register --name pm: the holder is dead
        self.fake.modes["bbbb2222-rx"] = "plan"  # the rebound check comes before the six checks
        self.assertEqual(self.refused(), "handover accept: no open offer for seat pm")
        self.assertEqual(self.sent_to("cccc3333-fab"), [
            "handover of pm cancelled: seat rebound to claude dddd4444. Information only: do not reply to this "
            "message."])
        self.assertIsNone(self.open_offer())
        self.assertEqual(tuple(self.conn.execute("SELECT state, reason FROM handovers").fetchone()),
                         ("cancelled", "seat rebound"))
        self.assertEqual(anjir.get_session(self.conn, "pm")["native_id"], "dddd4444-new")
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "bbbb2222-rx")["name"], "claude-bbbb2222")
        self.assertEqual(self.events("handover_accepted"), [])

    def test_a_failure_inside_the_transaction_leaves_the_sender_holding_the_seat(self):
        self.offer()
        with mock.patch.object(anjir, "_bind_session", side_effect=sqlite3.IntegrityError("boom")):
            with self.assertRaises(sqlite3.IntegrityError):
                self.accept()
        self.assertEqual(anjir.get_session(self.conn, "pm")["native_id"], "aaaa1111-pm")
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "bbbb2222-rx")["name"], "claude-bbbb2222")
        self.assertIsNotNone(self.open_offer())
        self.assertEqual(self.fake.sent, [])

    def test_refusal_notice_goes_out_at_once_and_once_per_reason(self):
        self.offer()
        self.fake.modes["bbbb2222-rx"] = "plan"
        self.refused()
        self.refused()
        self.assertEqual(self.sent_to("aaaa1111-pm"), [
            "handover of pm refused for claude-bbbb2222: permission mode is plan, need auto. You still hold pm. "
            "Information only: do not reply to this message."])
        self.fake.modes["bbbb2222-rx"] = "default"
        self.refused()
        self.assertEqual(len(self.sent_to("aaaa1111-pm")), 2)
        self.assertEqual([e["reason"] for e in self.events("handover_refused")],
                         ["permission mode is plan, need auto"] * 2 + ["permission mode is default, need auto"])

    def test_a_failed_profile_never_undoes_the_move(self):
        self.offer()
        self.fake.fail.add("bbbb2222-rx")
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.accept()
        self.assertEqual(anjir.get_session(self.conn, "pm")["native_id"], "bbbb2222-rx")
        self.assertIn("profile for seat pm not delivered: codex queue failed: x; run anjir whoami", out.getvalue())
        self.assertEqual(len(self.events("profile_failed")), 1)

    def test_sender_gone_before_accept_the_notice_goes_to_the_backup(self):
        self.offer(backup="fab")
        self.fake.dead.add("aaaa1111-pm")
        self.assertEqual(self.accept(), "you now hold seat pm (from claude-aaaa1111)")
        self.assertTrue(any(t.startswith("handover of pm accepted by bbbb2222-rx; you no longer hold pm.")
                            for t in self.sent_to("cccc3333-fab")))

    def claimed_timeout(self):
        """Another process claimed the timeout notice just before this accept committed; its delivery runs."""
        o = self.open_offer()
        with anjir.tx(self.conn):
            self.conn.execute("INSERT INTO handover_notices(offer_id, condition, recipient, state, claimed_at)"
                              " VALUES(?, 'timeout', 'pm', 'claimed', ?)", (o["id"], time.time()))
        return o

    def fake_clock(self, on_poll=None):
        t, polls = [0.0], []
        def sleep(s):
            t[0] += s
            polls.append(s)
            if on_poll:
                on_poll(len(polls))
        return sleep, (lambda: t[0]), polls

    def test_accepted_waits_for_a_claim_in_flight(self):
        self.offer()
        o = self.claimed_timeout()
        timeout = "handover of pm not accepted after 3 min: (delivered by the other process)"
        def other_process_delivers(n):
            if n == 3:
                self.fake.sent.append(("aaaa1111-pm", timeout))
                self.conn.execute("UPDATE handover_notices SET state='sent' WHERE offer_id=?", (o["id"],))
        sleep, clock, polls = self.fake_clock(other_process_delivers)
        anjir.handover_accept(self.conn, "pm", adapters=self.ad, env=self.env("bbbb2222-rx"), sleep=sleep, clock=clock)
        self.assertEqual(len(polls), 3)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [timeout, "handover of pm accepted by bbbb2222-rx; you no longer "
                                                                "hold pm. Information only: do not reply to this message."])

    def test_accepted_is_sent_anyway_after_the_wait_bound(self):
        self.offer()
        self.claimed_timeout()  # its delivery hangs and never finishes
        sleep, clock, polls = self.fake_clock()
        anjir.handover_accept(self.conn, "pm", adapters=self.ad, env=self.env("bbbb2222-rx"), sleep=sleep, clock=clock)
        self.assertGreaterEqual(sum(polls), anjir.HANDOVER_ACCEPTED_WAIT)
        self.assertLess(sum(polls), anjir.HANDOVER_ACCEPTED_WAIT + 2 * anjir.HANDOVER_ACCEPTED_POLL)
        self.assertEqual(len(self.sent_to("aaaa1111-pm")), 1)  # the accepted notice
        self.assertIn("accepted by bbbb2222-rx", self.sent_to("aaaa1111-pm")[0])

    def test_a_failing_check_after_the_commit_still_reports_the_new_seat(self):
        self.offer()
        out = io.StringIO()
        with mock.patch.object(anjir, "handover_checks", side_effect=RuntimeError("boom")), \
             mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "bbbb2222-rx"}), \
             mock.patch.object(anjir, "ADAPTERS", self.ad), contextlib.redirect_stdout(out):
            self.assertEqual(anjir.main(["handover", "accept", "--seat", "pm"]), 0)
        self.assertIn("you now hold seat pm (from claude-aaaa1111)", out.getvalue())
        self.assertEqual([e["error"] for e in self.events("handover_checks_failed")], ["boom"])

    def test_cli_accept(self):
        self.offer()
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "bbbb2222-rx"}), \
             mock.patch.object(anjir, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["handover", "accept", "--seat", "pm"]), 0)
            self.assertEqual(anjir.main(["handover", "accept", "--seat", "pm"]), 2)
        self.assertEqual(anjir.get_session(self.conn, "pm")["native_id"], "bbbb2222-rx")
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestHandoverAccept`
Expected: `FAILED (failures=3, errors=12)`: twelve tests error with `AttributeError: module 'anjir' has no attribute 'handover_accept'`; `test_cli_accept` and `test_a_failing_check_after_the_commit_still_reports_the_new_seat` fail (`AssertionError: 2 != 0`: without the dispatch, `accept` falls through to the offer path, which needs `--file`); `test_no_timeout_notice_after_a_concurrent_accept` fails (`AssertionError: 'open' != 'accepted'`: its fake `is_alive` raises the `AttributeError`, which `_alive_cached` swallows).

- [ ] **Step 3: Implement**

(a) In `anjir/anjir.py`, insert directly before the line `ADAPTERS = {"claude": Claude, "codex": Codex}` (it occurs once; after Task 3 it directly follows `handover_checks`). The block ends with two empty lines:

```python
def _auto_name(harness, native_id):
    """The name register and codex-stop give a session that chose none."""
    return f"claude-{native_id[:8]}" if harness == "claude" else f"codex-{native_id[-12:]}"


def _accept_refusal(offer, me, seat, adapters):
    """C3 §4.2 checks 1-6, in order: the first failure's reason, or None when the caller is ready."""
    if offer is None:
        return f"no open offer for seat {seat}"
    if me is None:
        return "this session is not registered; run anjir register"
    if offer["to_name"] and me["name"] != offer["to_name"]:
        return f"the {seat} offer is for {offer['to_name']}, not {me['name']}"
    if me["name"] in load_roster():  # one seat per session, so the rename never merges two seats' histories
        return f"you hold seat {me['name']}; a session holds one seat"
    if (me["harness"], me["native_id"]) == (offer["from_harness"], offer["from_native"]):
        return "you are the sender of this offer"
    if _alive_cached(me, adapters, {}) is not True:  # unknown liveness fails closed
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
        if offer["model"] not in model:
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


def handover_accept(conn, seat, adapters=None, env=None, sleep=time.sleep, clock=time.monotonic):
    """C3 §4.2: a ready receiver takes SEAT in one transaction; the profile and the notice follow the commit."""
    adapters = adapters or ADAPTERS
    env = os.environ if env is None else env
    offer, me = _open_offer(conn, seat), _caller_row(conn, env)
    if offer is not None:  # C3 §4.2 check 1, first and inside a transaction: a rebound offer is cancelled
        with tx(conn):
            rebound = _seat_rebound(conn, offer) and _cancel_offer(conn, offer, "seat rebound", time.time())
        if rebound:
            _cancel_notice(conn, offer, "seat rebound", adapters)
            offer = None  # refused below with "no open offer for seat SEAT"
    caller = me["name"] if me else (env.get("CODEX_THREAD_ID") or env.get("CLAUDE_CODE_SESSION_ID") or "?")
    reason = _accept_refusal(offer, me, seat, adapters)
    if reason:
        with tx(conn):
            event(conn, "handover_refused", offer=offer["id"] if offer else None, seat=seat, caller=caller,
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
    old = _auto_name(offer["from_harness"], offer["from_native"])
    with tx(conn):  # C3 §4.2: the only transaction; if any step raises, the sender still holds SEAT
        # a rebind or a concurrent accept since the checks: refuse; the next handover_checks cancels a rebound offer
        if _seat_rebound(conn, offer) or not conn.execute(
                "UPDATE handovers SET state='accepted', accepted_by=?, updated_at=? WHERE id=? AND state='open'",
                (me["native_id"], time.time(), offer["id"])).rowcount:
            raise AnjirError(f"handover accept: no open offer for seat {seat}", 2)
        # only the sender's sessions row moves; messages and notices stay under SEAT (C1 §4: a seat is where the
        # work lives), so open blocks, verdict requests and replies pass to the new holder with the name
        conn.execute("UPDATE sessions SET name=? WHERE harness=? AND native_id=?",
                     (old, offer["from_harness"], offer["from_native"]))
        _bind_session(conn, seat, me["harness"], me["native_id"], me["socket"], me["cwd"], model, me["model_source"])
        event(conn, "handover_accepted", offer=offer["id"], seat=seat, sender=old, receiver=me["native_id"])
    _send_profile(conn, seat, adapters)  # after the commit: a failed delivery never undoes the handover
    _wait_for_claims(conn, offer, sleep, clock)  # so the last notice the sender reads is the true state
    _handover_notice(conn, offer, "accepted", f"handover of {seat} accepted by {me['native_id']}; you no longer "
                     f"hold {seat}." + HANDOVER_TAIL, adapters)
    _handover_checks_safely(conn, adapters)  # after the commit: a failing check never hides the new seat
    return f"you now hold seat {seat} (from {old})"


```

(b) In `main`'s handover dispatch (added in Task 2), replace these lines (they occur together once):

```python
            if a.action == "cancel":
                print(handover_cancel(conn, a.seat, by_user=a.by_user))
                return 0
```

with:

```python
            if a.action == "accept":
                print(handover_accept(conn, a.seat))
                return 0
            if a.action == "cancel":
                print(handover_cancel(conn, a.seat, by_user=a.by_user))
                return 0
```

(c) In `_send_profile`, replace the line (it occurs once):

```python
    print(f"profile for seat {name} delivered" if ok else f"profile for seat {name} not delivered: {err}")
```

with:

```python
    print(f"profile for seat {name} delivered" if ok
          else f"profile for seat {name} not delivered: {err}; run anjir whoami")  # C3 §4.2
```

(d) In `_send_profile`, replace the line (it occurs once):

```python
        print(f"profile for seat {name} not delivered: roster invalid: {e}")
```

with:

```python
        print(f"profile for seat {name} not delivered: roster invalid: {e}; run anjir whoami")  # C3 §4.2
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 306 tests`, `OK` under `python3`; `Ran 306 tests`, `OK (skipped=28)` under `/usr/bin/python3`.
- [ ] **Step 5: No commit.**

---

### Task 5: Where the checks run: `watch`, `register`, `send`, `codex-stop`

**Files:**
- Modify: `anjir/anjir.py` (`watch`; `codex_stop`; `main` `register` and `send` branches)
- Test: `anjir/test_anjir.py` (new class `TestHandoverWiring`)

**Interfaces:**
- Consumes: `handover_checks`, `_handover_checks_safely` (Task 3); `handover_offer`, `handover_cancel` (Task 2).
- Produces:
  - `watch(conn, name, adapters=None, now_fn=time.time, wait=None, max_loops=None)`: signature unchanged; every loop runs `_handover_checks_safely(conn, adapters, now)` before the liveness branch (so a dead sender's watcher runs it once more before it exits with `sender dead`); an open offer whose `(from_harness, from_native)` is the watched session's counts as open work, like `open_messages` and pending notices, including after the idle recheck;
  - `codex_stop`: runs `_handover_checks_safely(conn, adapters, now)` as its last statement, after (not inside) the `try` around `notify_codex_seen`/`start_watcher`;
  - `main`: `register` (every SessionStart) and `send` run `_handover_checks_safely(conn)`.

- [ ] **Step 1: Write the failing tests.** In `anjir/test_anjir.py`, insert after these two lines (added in Task 4; they occur together once, at the end of the file; the second line alone occurs three times, so use both lines as the anchor):

```python
            self.assertEqual(anjir.main(["handover", "accept", "--seat", "pm"]), 2)
        self.assertEqual(anjir.get_session(self.conn, "pm")["native_id"], "bbbb2222-rx")
```

this block (it starts with two empty lines):

```python


class TestHandoverWiring(HBase):
    def stranded(self):
        """The sender died; its watcher claimed sender_dead and died too, before delivering (70+ s ago)."""
        self.offer(backup="fab")
        o = self.open_offer()
        self.fake.dead.add("aaaa1111-pm")
        with anjir.tx(self.conn):
            self.conn.execute("INSERT INTO handover_notices(offer_id, condition, recipient, state, claimed_at)"
                              " VALUES(?, 'sender_dead', 'fab', 'claimed', ?)", (o["id"], time.time() - 120))

    def assert_backup_told(self):
        notes = [t for t in self.sent_to("cccc3333-fab") if t.startswith("sender of the pm offer is dead")]
        self.assertEqual(len(notes), 1)
        self.assertEqual(self.conn.execute("SELECT state FROM handover_notices WHERE condition='sender_dead'")
                         .fetchone()[0], "sent")

    def test_stranded_claim_reclaimed_by_another_sessions_watcher(self):
        self.stranded()
        self.assertEqual(anjir.watch(self.conn, "terra", self.ad, wait=lambda *a: None), "nothing open")
        self.assert_backup_told()

    def test_stranded_claim_reclaimed_by_register(self):
        self.stranded()
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "dddd4444-new"}), \
             mock.patch.object(anjir, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["register"]), 0)
        self.assert_backup_told()

    def test_stranded_claim_reclaimed_by_codex_stop(self):
        self.stranded()
        anjir.codex_stop(self.conn, {"session_id": "01a0c6d4-dd40-7472-85b5-d6294e240f66", "turn_id": "x",
                                     "cwd": self.tmp.name, "model": "m", "last_assistant_message": ""},
                         adapters=self.ad)
        self.assert_backup_told()

    def test_dead_senders_watcher_tells_the_backup_before_it_exits(self):
        self.offer(backup="fab")
        self.fake.dead.add("aaaa1111-pm")
        self.assertEqual(anjir.watch(self.conn, "pm", self.ad, wait=lambda *a: None), "sender dead")
        self.assert_backup_told()

    def test_a_watcher_counts_its_own_open_offer_as_open_work(self):
        self.offer()
        self.assertEqual(anjir.watch(self.conn, "pm", self.ad, wait=lambda *a: None, max_loops=2), "max loops")
        anjir.handover_cancel(self.conn, "pm", env=self.env("aaaa1111-pm"))
        self.assertEqual(anjir.watch(self.conn, "pm", self.ad, wait=lambda *a: None), "nothing open")

    def test_a_failing_check_never_breaks_the_command_and_is_recorded(self):
        anjir.open_conversation(self.conn, "c1", None)
        with mock.patch.object(anjir, "handover_checks", side_effect=RuntimeError("boom")), \
             mock.patch.object(anjir, "ADAPTERS", self.ad):
            with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "dddd4444-new"}):
                self.assertEqual(anjir.main(["register"]), 0)
            with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "cccc3333-fab"}):
                self.assertEqual(anjir.main(["send", "--conv", "c1", "--to", "terra", "hi"]), 0)
            self.assertEqual(anjir.watch(self.conn, "terra", self.ad, wait=lambda *a: None), "nothing open")
            anjir.codex_stop(self.conn, {"session_id": "01a0c6d4-dd40-7472-85b5-d6294e240f66", "turn_id": "x",
                                         "cwd": self.tmp.name, "model": "m", "last_assistant_message": ""},
                             adapters=self.ad)
        errors = [e["error"] for e in self.events("handover_checks_failed")]
        self.assertGreaterEqual(len(errors), 4)  # register, send, at least one watcher loop, codex-stop
        self.assertEqual(set(errors), {"boom"})
        self.assertEqual(self.events("notice_error"), [])  # codex-stop's own guard, not notify_codex_seen's

    def test_send_runs_the_checks(self):
        self.offer()
        self.conn.execute("UPDATE handovers SET created_at=created_at-200")
        anjir.open_conversation(self.conn, "c1", None)
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "cccc3333-fab"}), \
             mock.patch.object(anjir, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["send", "--conv", "c1", "--to", "terra", "hi"]), 0)
        self.assertEqual(len([t for t in self.sent_to("aaaa1111-pm") if "not accepted after 3 min" in t]), 1)
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestHandoverWiring`
Expected: `FAILED (failures=7)`: five with `AssertionError: 0 != 1` (the backup is never told; `send` sends no timeout notice), `test_a_watcher_counts_its_own_open_offer_as_open_work` with `AssertionError: 'nothing open' != 'max loops'`, and `test_a_failing_check_never_breaks_the_command_and_is_recorded` with `AssertionError: 0 not greater than or equal to 4`.

- [ ] **Step 3: Implement**

(a) In `watch`, replace these lines (they occur together once):

```python
        if alive is False:
            reason = "sender dead"
            break
        rows = open_messages(conn, name)
        if not rows and not pending_notices(conn, name):
```

with:

```python
        _handover_checks_safely(conn, adapters, now)  # C3 §6: every loop, and once more before a dead sender exits
        if alive is False:
            reason = "sender dead"
            break
        rows = open_messages(conn, name)
        own_offer = me is not None and conn.execute(  # C3 §6: an open offer from this session is open work
            "SELECT 1 FROM handovers WHERE state='open' AND from_harness=? AND from_native=?",
            (me["harness"], me["native_id"])).fetchone() is not None
        if not rows and not pending_notices(conn, name) and not own_offer:
```

(b) In `main`'s `register` branch, insert after these two lines (they occur together once):

```python
            if a.name:  # C1 §4: only an explicit --name asks for the profile; the SessionStart hook never does
                _send_profile(conn, name)
```

this line (12 spaces of indent: it runs for every `register`, with or without `--name`):

```python
            _handover_checks_safely(conn)  # C3 §6: every new session (the SessionStart hook) checks every open offer
```

(c) In `main`'s `send` branch, insert after the line (it occurs once):

```python
            print(json.dumps({"msg_id": mid, "results": res}))
```

this line:

```python
            _handover_checks_safely(conn)  # C3 §6: any send checks every open offer
```

(d) In `codex_stop`, insert after the line (it occurs once; it is the last line of `codex_stop`, inside the `except` of the `try` around `notify_codex_seen`):

```python
            event(conn, "notice_error", thread=thread, error=str(e))
```

this line (4 spaces of indent: a statement of its own after that `try`, with its own guard):

```python
    _handover_checks_safely(conn, adapters, now)  # C3 §6: every Codex turn (host side); its own guard
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 313 tests`, `OK` under `python3`; `Ran 313 tests`, `OK (skipped=28)` under `/usr/bin/python3`. All pre-existing watcher, register, send and codex-stop tests must pass unchanged: with no open offer, `handover_checks` is one read.
- [ ] **Step 5: No commit.**

---

### Task 6: `status`: HANDOVER section and the unowned seat

**Files:**
- Modify: `anjir/anjir.py` (new `_handover_status` before `status_text`; `status_text`)
- Test: `anjir/test_anjir.py` (new class `TestHandoverStatus`)

**Interfaces:**
- Consumes: `_handover_recipient` (Task 3).
- Produces: `_handover_status(conn, adapters, now) -> (list[str], list[str])` (the HANDOVER section with its header, or `[]`; the NEEDS ATTENTION lines). `status_text`'s signature is unchanged; its output is unchanged while no offer is open.

- [ ] **Step 1: Write the tests.** In `anjir/test_anjir.py`, insert after the line `        self.assertEqual(len([t for t in self.sent_to("aaaa1111-pm") if "not accepted after 3 min" in t]), 1)` (added in Task 5; it occurs once, at the end of the file). The block starts with two empty lines. Two of the four are red-phase tests; `test_a_live_backup_means_not_unowned` and `test_a_database_without_the_c3_tables` pass before the implementation (they guard against regressions: no false unowned line, no crash on an unmigrated database):

```python


class TestHandoverStatus(HBase):
    def status(self, conn=None):
        return anjir.status_text(conn or self.conn, all_projects=True, adapters=self.ad)

    def test_handover_section_only_while_an_offer_is_open(self):
        self.assertNotIn("HANDOVER", self.status())
        self.offer(model="opus", backup="fab")
        out = self.status()
        self.assertIn("\nHANDOVER\n  pm  from pm (claude aaaa1111)  open 0 min  model~opus mode=auto  to=any  "
                      "backup=fab\nCONVERSATIONS\n", out)
        anjir.handover_cancel(self.conn, "pm", env=self.env("aaaa1111-pm"))
        self.assertNotIn("HANDOVER", self.status())

    def test_unowned_seat_in_needs_attention_and_status_writes_nothing(self):
        self.offer()
        self.fake.dead.add("aaaa1111-pm")
        count = "SELECT (SELECT COUNT(*) FROM events) + (SELECT COUNT(*) FROM handover_notices)"
        before = self.conn.execute(count).fetchone()[0]
        ro = anjir.connect(self.db, readonly=True)
        try:
            out = self.status(ro)
        finally:
            ro.close()
        na = out.split("NEEDS ATTENTION\n")[1].split("OPEN VERDICTS")[0]
        self.assertIn("  handover of pm: sender dead, no live backup, seat unowned\n", na)
        self.assertEqual(self.fake.sent, [])
        self.assertEqual(self.conn.execute(count).fetchone()[0], before)
        self.assertIsNotNone(self.open_offer())

    def test_a_live_backup_means_not_unowned(self):
        self.offer(backup="fab")
        self.fake.dead.add("aaaa1111-pm")
        self.assertNotIn("seat unowned", self.status())

    def test_a_database_without_the_c3_tables(self):
        self.conn.execute("DROP TABLE handovers")
        self.assertNotIn("HANDOVER", self.status())
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestHandoverStatus`
Expected: `FAILED (failures=2)`: `test_handover_section_only_while_an_offer_is_open` and `test_unowned_seat_in_needs_attention_and_status_writes_nothing` (`AssertionError`, no HANDOVER section, no unowned line). `test_a_live_backup_means_not_unowned` and `test_a_database_without_the_c3_tables` pass here by design (see Step 1).

- [ ] **Step 3: Implement**

(a) In `anjir/anjir.py`, insert directly before the line (it occurs once):

```python
def status_text(conn, conv=None, all_projects=False, cwd=None, adapters=None, all_sessions=False):
```

this block (it ends with two empty lines):

```python
def _handover_status(conn, adapters, now):
    """C3 §4.4, §6: (the HANDOVER section, NEEDS ATTENTION lines) for open offers. Display only: status opens the
    database read-only, sends nothing and changes no state."""
    try:
        offers = conn.execute("SELECT * FROM handovers WHERE state='open' ORDER BY seat").fetchall()
    except sqlite3.OperationalError:  # a read-only reader of a database not yet migrated for C3
        return [], []
    section, attention, cache = [], [], {}
    for o in offers:
        section.append(f"  {o['seat']}  from {o['from_name']} ({o['from_harness']} {o['from_native'][:8]})  "
                       f"open {int((now - o['created_at']) // 60)} min  model~{o['model'] or 'any'} "
                       f"mode={o['permission_mode']}  to={o['to_name'] or 'any'}  backup={o['backup'] or '-'}")
        if _handover_recipient(conn, o, adapters, cache) is None:
            attention.append(f"  handover of {o['seat']}: sender dead, no live backup, seat unowned")
    return (["HANDOVER"] + section if section else []), attention


```

(b) In `status_text`, replace these lines (they occur together once):

```python
    if hidden:
        lines.append(f"  ({hidden} dead auto-named sessions hidden; --all-sessions shows them)")
    lines.append("CONVERSATIONS")
```

with:

```python
    if hidden:
        lines.append(f"  ({hidden} dead auto-named sessions hidden; --all-sessions shows them)")
    handover, handover_attention = _handover_status(conn, adapters, time.time())  # C3 §4.4: only while one is open
    lines += handover
    lines.append("CONVERSATIONS")
```

(c) In `status_text`, replace the line (it occurs once; `standup_text` calls the same helper with different arguments):

```python
    lines += _needs_attention_lines(conn, conv, all_projects, proj, now)
```

with:

```python
    lines += _needs_attention_lines(conn, conv, all_projects, proj, now)
    lines += handover_attention  # C3 §6: status only displays the unowned seat
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 317 tests`, `OK` under `python3`; `Ran 317 tests`, `OK (skipped=28)` under `/usr/bin/python3`.
- [ ] **Step 5: No commit.**

---

### Commit

- [ ] **Step 1: Commit message only** (the controller runs the actual `git add`/`git commit`)

```
feat(anjir): C3 seat handover with ownership

Add `anjir handover` (offer a seat, print a one-turn launch command),
`anjir handover accept` (six readiness checks: open offer, registered
caller and --to holding no other seat, not the sender, alive, model,
Claude permission mode;
then one transaction renames only the sender's sessions row and binds the
receiver to the seat, so blocks, verdict requests and replies stay with
the seat) and `anjir handover cancel`. The sender keeps the seat until a
receiver accepts; an offer whose seat was rebound to another session is
cancelled (`seat rebound`), never taken from the new holder. Handover
notices (timeout, refused, accepted, cancelled, sender_dead, unowned) go
through their own claim table with reclaim after 60 s, retry on failure
and a re-check that the offer is still open; `accepted` waits up to 10 s
for a notice already in flight, and every watcher loop, register, send,
codex-stop and accept checks every open offer, so a dead sender's backup
is told even after its watcher is gone. `status` shows open offers and an
unowned seat, read-only. Stdlib only; runs on Python 3.9.

317 tests pass (`cd anjir && python3 -m unittest test_anjir`), on both the
default python3 and /usr/bin/python3 3.9.6 (28 roster tests self-skip
there).
```

---

## After the merge (orchestrator, not the executor)

Hands-on with the user present (spec §10): a real handover of `pm` from the orchestrator to a new pane started with the printed launch command; then a second attempt launched without `--permission-mode auto`, which must be refused with a notice back to the sender.

---

## Review log

- Rev 1 (2026-09-25): first plan against spec rev 6, then rev 7 (`seat rebound`). Literal dry run 272/279/290/300/306/310.
- Rev 2 (2026-09-25), against spec rev 8, applying Fabian's review of rev 1 (his literal dry run passed all rev 1 counts):
  1. Blocking: the two-turn launch prompt stalls after "ready". Now one turn: `Run anjir whoami, then run anjir handover accept --seat S, then read FILE and continue as S.` (Task 2 code and test).
  2. Blocking: a `timeout` notice could follow a concurrent `accept`. The claim transaction now re-reads the offer and claims `timeout`, `sender_dead` and `unowned` only while it is open (Task 3, `HANDOVER_OPEN_ONLY`, `_offer_is_open`); Fabian's race test is `test_no_timeout_notice_after_a_concurrent_accept` (Task 4), plus `test_a_notice_for_an_offer_closed_meanwhile_is_not_sent` (Task 3). Both fail with the re-read removed (checked by mutation).
  3. Blocking: automatic cancels told nobody. `receiver dead` and `seat rebound` now send `cancelled:<reason>` through the claim path (Task 3 `_cancel_notice`; tests `test_a_dead_to_session_cancels_the_offer`, `test_a_rebound_seat_cancels_the_offer`, and the accept rebound test).
  4. Blocking: a seat holder could accept another seat and merge histories. Check 2 now refuses it (Task 4, `test_a_session_holding_another_seat_is_refused`); `test_to_restricts_who_may_accept` no longer has a would-be seat holder accept.
  5. `handover_checks` calls in `register`, `watch`, `send`, `codex_stop` go through `_handover_checks_safely` (event `handover_checks_failed`); in `codex_stop` it is its own statement after the notice `try` (Task 5).
  6. The rebound check runs first in `accept`, before the six checks (Task 4).
  7. `_send_profile`'s roster-invalid line also ends with `; run anjir whoami` (Task 4 step (d)).
  8. `test_a_claim_in_flight_elsewhere_sends_nothing`, `test_an_offer_without_to_never_auto_cancels` and `test_no_open_offer_is_one_read_and_no_liveness_check` now also assert something a no-op `handover_checks` cannot satisfy.
  9. Task 6 states that `test_a_live_backup_means_not_unowned` and `test_a_database_without_the_c3_tables` pass before implementing.
  Counts now 272/279/291/303/310/314 on both Pythons (skipped=28 on 3.9).
- Rev 3 (2026-09-25), against spec rev 9, applying the reviews of rev 2 (Fabian OK with notes; Luna Maya blocking, both with literal dry runs 272/279/291/303/310/314):
  1. Luna Maya, blocking: a `timeout` claimed before an accept committed was still delivered after `accepted`. `accept` now waits for in-flight claims of the offer before sending `accepted` (`_wait_for_claims`, poll 0.2 s, bound `HANDOVER_ACCEPTED_WAIT = 10` s, `sleep`/`clock` injectable). Tests `test_accepted_waits_for_a_claim_in_flight` (a claim flips to `sent` on the third poll; `accepted` arrives after the timeout) and `test_accepted_is_sent_anyway_after_the_wait_bound` (a stuck claim; `accepted` after 10 s). Both fail with the wait removed (checked by mutation).
  2. Fabian note 1: `accept` runs both of its checks through `_handover_checks_safely`, which moves from Task 5 to Task 3. Test `test_a_failing_check_after_the_commit_still_reports_the_new_seat` (prints the new seat, exit 0, event `handover_checks_failed`).
  3. Fabian note 2: spec §6 wording only; the notice code comments make no at-least-once claim for `accepted` or `cancelled:*` (spec question 2 already says they are not retried).
  4. Fabian note 3: `handover --to NAME` is refused when NAME is a roster seat (Task 2 code; a new case in `test_offer_refusals_exit_2`).
  Counts now 272/279/291/306/313/317 on both Pythons (skipped=28 on 3.9).
