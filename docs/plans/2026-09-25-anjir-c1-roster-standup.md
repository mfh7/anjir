# ANJIR C1: roster and standup — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A roster file (`roster.toml`) names seats (role, nickname, position, an optional profile); a session takes a seat by taking its name. `anjir roster` and `anjir whoami` show seats; `status` gains nicknames; `anjir standup` is a point-in-time-independent digest of a time window. anjir still routes nothing and never writes `roster.toml`.

**Architecture:** Everything stays in `anjir/anjir.py` and `anjir/test_anjir.py`, like B2a/B2b.
- **Roster:** one TOML file, parsed with the stdlib `tomllib` (Python 3.11+), imported lazily inside `load_roster()` so anjir keeps running on Python 3.9. An invalid roster is `RosterError` (an `AnjirError` with code 2): `roster`/`whoami` let it propagate and exit 2; `status`/`standup` catch it via `_roster_or_warn()` and print one warning line.
- **Binding:** no new command. `register --name X` / `name --codex-thread T X` already bind a name; C1 adds one thing after a successful, *explicit* bind: if the name is a seat with a `profile`, deliver it once (`_send_profile`), recording `profile_sent`/`profile_failed`. No conversation, no hop, no `messages` row.
- **`whoami`:** identifies the caller exactly like `gate` (`CODEX_THREAD_ID` first, then `CLAUDE_CODE_SESSION_ID`), then prints its seat.
- **`status`:** three of its sections (NEEDS ATTENTION, OPEN VERDICTS, UNANSWERED) are extracted into functions (`_needs_attention_lines`, `_open_verdicts_lines`, `_unanswered_lines`) that return lines only, no header. `status_text` keeps printing its own headers around them — output is byte-identical to before. Session lines also gain `(Nickname, Position)` when the name is a seat.
- **`standup`:** a new report over `[start, now]`, `start` from `--since` (a duration or a local ISO date-time). TEAM and CONVERSATIONS are windowed; NEEDS ATTENTION reuses the three extracted functions (current state, not windowed); TOTALS is windowed. An empty window skips CONVERSATIONS/TOTALS.

**Tech Stack:** Python 3 stdlib only (`tomllib` from 3.11+, imported lazily), `unittest`.

**Spec:** `docs/superpowers/specs/2026-09-25-anjir-c1-roster-standup-design.md` (rev 3; OK from Terra, Fable).

**Executor:** Atria, one task at a time, non-interactive. Anchors below were verified against the current `master` code (`bddb587`) by an actual dry run (every task applied literally to a fresh copy, tests run after each task); the counts in Step 4 of each task are exact, confirmed on both the default `python3` (which has `tomllib`) and `/usr/bin/python3` 3.9.6 (which does not — the roster-parsing tests self-skip there, `OK (skipped=15)`). **Precondition:** `master` is at `bddb587` or later, with 221 tests passing (`cd anjir && python3 -m unittest -q test_anjir`).

## Global Constraints

- stdlib only; no new dependency. `import tomllib` happens only inside `load_roster()`, never at module level.
- anjir never writes `roster.toml`. No task creates, updates, or overwrites it; the shipped `anjir/roster.example.toml` (Task 5) is copied into place by the orchestrator after the merge (see "After the merge" at the end of this plan), not by any anjir command.
- A seat name must match `SEAT_NAME_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]*$")`. This is a plan-level choice (the spec requires *some* validity check but does not fix the pattern); it matches every session name anjir itself ever generates (`claude-<8 hex>`, `codex-<12 hex>`) or that a user is likely to type.
- A broken roster (missing tomllib, bad TOML, bad seat) never breaks `status`, `standup`, `gate`, `send`, or a binding. It only makes `roster` and `whoami` exit 2.
- Tests: `cd anjir && python3 -m unittest test_anjir`. 221 pass before this plan starts. Expected after each task: 228, 239, 241, 250, 251.
- Tests that require actually parsing a roster file (i.e. that need real `tomllib`) are decorated `@NEEDS_TOMLLIB` (class- or method-level; `NEEDS_TOMLLIB = unittest.skipUnless(HAS_TOMLLIB, ...)`, added in Task 1) so the suite self-skips them on Python 3.9. The one test that *simulates* `ImportError` (`test_tomllib_missing_is_invalid_roster`, via `mock.patch.dict(sys.modules, {"tomllib": None})`) is **not** decorated — it must run everywhere. Every expected count in this plan holds on both interpreters (skips do not change `Ran N tests`, only whether they count toward `OK` vs `OK (skipped=k)`).
- Work in the worktree `~/work/worktrees/agent-orchestrator/c1` on branch `c1`. The live `~/.local/bin/anjir` changes only at the final merge.
- tmux for hands-on: only `/opt/homebrew/bin/tmux -S /tmp/<x>.sock -f /dev/null`; never `tmux -L`, never `kill-server`.

## Implementation decisions (reviewers: please check)

1. **Seat name validity regex.** The spec says a seat key "must be a valid anjir session name" but does not define the pattern (anjir places no format constraint on session names elsewhere — they are free-form primary keys). This plan uses `^[A-Za-z0-9][A-Za-z0-9_.-]*$`: alphanumeric start, then alphanumeric/`_`/`.`/`-`. Reviewers should confirm this is an acceptable, uncontroversial default.
2. **Profile delivery bypasses `_deliver_from_anjir`.** That B2b helper calls `finish()`, which writes a `messages` row — forbidden here (spec §4: "no conversation, no hop, no messages row"). `_send_profile` is a smaller, standalone function: check `is_alive`, `deliver`, record one event, print one line. No retry (matches the spec's silence on retries; a failed delivery is reported and `whoami` is the stated fallback).
3. **Header time format.** The spec's standup example shows both the window start and end in full `YYYY-MM-DD HH:MM` form, even though the default window's end is "now" (which the body text's own HH:MM-vs-full rule would render as `HH:MM`, being under 24h old). This plan's `standup_text` always prints the header in full form (`_fmt_full`) and applies the HH:MM-relative rule (`_fmt_time`) only to the "last" timestamp inside CONVERSATIONS lines. Reviewers should confirm this reading.
4. **CONVERSATIONS participants** are every session that ever sent or received a message in that conversation (not just within the window), since hops/cap shown alongside are also current-state, not windowed. Only the message *count* is windowed.
5. **TOTALS "messages" gates CONVERSATIONS/TOTALS,** not a separate "anything happened" check: `standup_text` computes the windowed message count once; if it is 0, it prints TEAM and NEEDS ATTENTION (current state, so never empty by construction unless truly nothing is open) then `nothing happened in this window`, skipping CONVERSATIONS and TOTALS — matching spec §6 exactly. Known behaviour (Fable N-6): a window that holds only notices counts as empty, so its notice total is not shown; notices are anjir's own follow-ups, not team activity.

## Review Focus

1. Roster validation coverage (Task 1): missing key, unknown key, wrong type, invalid seat name, TOML syntax error, missing `tomllib` — each must exit 2 from `roster` and show exactly one warning line from `status`.
2. Profile delivery never creates a `messages` row and never fails a binding (Task 2, `test_register_with_name_delivers_profile_and_records_event`, `test_failed_delivery_keeps_binding_and_records_event`).
3. `status_text` output is byte-identical to before this plan for a database with no `roster.toml` (Task 3; proven by the full, unmodified B2b test suite still passing after the extraction).
4. `standup`'s NEEDS ATTENTION is not a re-implementation but a literal reuse of the same three functions `status_text` calls (Task 4, `test_needs_attention_matches_status_helpers` calls the extracted functions directly and compares).
5. The empty-window and `--since` boundary/parsing rules (Task 4, `test_window_boundary`, `test_since_forms_and_errors`, `test_empty_window`).

---

### Task 0: Worktree

- [ ] **Step 1**

```bash
git -C /Users/user/VSCode/agent-orchestrator worktree add ~/work/worktrees/agent-orchestrator/c1 -b c1
cd ~/work/worktrees/agent-orchestrator/c1/anjir && python3 -m unittest test_anjir 2>&1 | tail -3
```

Expected: `Ran 221 tests`, `OK`.

---

### Task 1: Roster loader, `anjir roster`

**Files:**
- Modify: `anjir/anjir.py` (new roster section after `_col`; CLI wiring in `main`)
- Test: `anjir/test_anjir.py` (new `RBase`, new class `TestRoster`)

**Interfaces:**
- Produces:
  - `RosterError(AnjirError)`, `roster_path() -> str`, `load_roster(path=None) -> dict`, `_roster_or_warn() -> (dict, str|None)`, `roster_text(conn, adapters=None) -> str`;
  - CLI `roster` (no args).

- [ ] **Step 1: Write the failing tests** (append to `anjir/test_anjir.py`, after the last line of `test_gate_cli_refusal_uses_exit_code_10`, i.e. after the line `self.assertEqual(anjir.main(["gate"]), 10)` which occurs once, at the end of the file)

```python
class RBase(Base):
    """C1: sessions cc (claude), terra (codex) in project p; ANJIR_DB set so load_roster() finds a written roster."""
    def setUp(self):
        super().setUp()
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("terra", "codex", "t1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))

    def write_roster(self, text):
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            f.write(text)


class TestRoster(RBase):
    def test_missing_file_is_empty_roster(self):
        self.assertEqual(anjir.load_roster(), {})

    @NEEDS_TOMLLIB
    def test_valid_file(self):
        self.write_roster('[seats.pm]\nnickname="Om Pusing"\nposition="Project Manager"\nduties="orchestration"\n')
        self.assertEqual(anjir.load_roster(), {"pm": {"nickname": "Om Pusing", "position": "Project Manager",
                                                       "character": None, "duties": "orchestration", "profile": None}})

    def test_relative_anjir_db_resolves_roster_path_absolute(self):
        os.environ["ANJIR_DB"] = "state.db"  # relative, no directory
        self.assertEqual(anjir.roster_path(), os.path.join(os.getcwd(), "roster.toml"))

    def test_tomllib_missing_is_invalid_roster(self):
        self.write_roster('[seats.pm]\nnickname="x"\nposition="y"\n')
        with mock.patch.dict(sys.modules, {"tomllib": None}):
            with self.assertRaises(anjir.RosterError) as cm:
                anjir.load_roster()
        self.assertIn("Python 3.11+", str(cm.exception))

    @NEEDS_TOMLLIB
    def test_validation_errors(self):
        cases = [
            ('[seats.pm]\nposition="y"\n', "nickname"),  # missing required key
            ('[seats.pm]\nnickname="x"\nposition="y"\nbogus="z"\n', "bogus"),  # unknown key
            ('[seats.pm]\nnickname=1\nposition="y"\n', "nickname"),  # wrong type
            ('[seats."bad name"]\nnickname="x"\nposition="y"\n', "not a valid seat name"),  # invalid seat name
            ('not valid toml [[[', None),  # TOML syntax error
        ]
        for text, needle in cases:
            self.write_roster(text)
            with self.assertRaises(anjir.RosterError) as cm:
                anjir.load_roster()
            if needle:
                self.assertIn(needle, str(cm.exception))
            self.assertEqual(anjir.main(["roster"]), 2)

    @NEEDS_TOMLLIB
    def test_cli_roster_command(self):
        self.write_roster('[seats.pm]\nnickname="Om Pusing"\nposition="Project Manager"\n')
        self.assertEqual(anjir.main(["roster"]), 0)
        self.write_roster('not valid toml [[[')
        self.assertEqual(anjir.main(["roster"]), 2)

    @NEEDS_TOMLLIB
    def test_roster_text_alive_dead_vacant(self):
        self.write_roster('[seats.cc]\nnickname="Om Pusing"\nposition="PM"\n\n'
                          '[seats.terra]\nnickname="Luna Maya"\nposition="QA"\n\n'
                          '[seats.arya]\nnickname="Arya"\nposition="Dev"\n')
        self.fake.dead.add("t1")  # terra
        out = anjir.roster_text(self.conn, adapters=self.ad)
        lines = {l.split()[0]: l for l in out.splitlines()[1:]}
        self.assertIn("alive", lines["cc"])
        self.assertIn("dead", lines["terra"])
        self.assertIn("vacant", lines["arya"])
```

Also add, at the top of `anjir/test_anjir.py`, directly after the line `import anjir` (it occurs once):

```python

try:  # C1: anjir also runs on Python 3.9, which has no tomllib; tests that parse a real roster skip there
    import tomllib
    HAS_TOMLLIB = True
except ImportError:
    HAS_TOMLLIB = False
NEEDS_TOMLLIB = unittest.skipUnless(HAS_TOMLLIB, "tomllib not available (needs Python 3.11+)")
```

Also, in `Base.setUp`, directly after the line `            os.environ[k] = os.path.join(self.tmp.name, k.split("_")[0].lower())` (it occurs once), insert:

```python
        # C1 (Fable N-4): every test uses its own database path, so load_roster() never reads the user's real
        # ~/.anjir/roster.toml; patch.dict restores the whole environment when the test ends
        env = mock.patch.dict(os.environ, {"ANJIR_DB": self.db})
        env.start()
        self.addCleanup(env.stop)
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `cd anjir && python3 -m unittest test_anjir.TestRoster -v`
Expected: FAIL (`AttributeError: module 'anjir' has no attribute 'load_roster'`).

- [ ] **Step 3: Implement**

In `anjir/anjir.py`, after the function `_col` (it ends with `    return row[name] if name in row.keys() else None`), and before `def project_id(cwd):`, insert:

```python
# ---------- roster (C1 §3) ----------
ROSTER_REQUIRED = ("nickname", "position")
ROSTER_OPTIONAL = ("character", "duties", "profile")
SEAT_NAME_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]*$")


class RosterError(AnjirError):
    """C1 §3: `roster` and `whoami` exit 2 with this; `status` and `standup` catch it and show one warning line."""
    def __init__(self, msg):
        super().__init__(msg, 2)


def roster_path():
    return os.path.join(os.path.dirname(os.path.abspath(db_path())), "roster.toml")


def load_roster(path=None):
    """C1 §3: seat name -> {nickname, position, character, duties, profile} (optional keys are None if absent).
    A missing file is an empty roster. anjir never writes this file. tomllib is imported here, never at module
    level, because anjir also runs under Python 3.9 (no tomllib); ImportError is an invalid roster."""
    path = path or roster_path()
    if not os.path.exists(path):
        return {}
    try:
        import tomllib
    except ImportError:
        raise RosterError("roster needs Python 3.11+ (tomllib)")
    try:
        with open(path, "rb") as f:
            data = tomllib.load(f)
    except tomllib.TOMLDecodeError as e:
        raise RosterError(f"{path}: {e}")
    seats = data.get("seats") if isinstance(data, dict) else None
    if not isinstance(seats, dict):
        raise RosterError(f"{path}: expected a [seats.<name>] table")
    out = {}
    for name, seat in seats.items():
        if not SEAT_NAME_RE.match(name):
            raise RosterError(f"{path}: {name!r} is not a valid seat name")
        if not isinstance(seat, dict):
            raise RosterError(f"{path}: seats.{name} must be a table")
        for key in seat:
            if key not in ROSTER_REQUIRED + ROSTER_OPTIONAL:
                raise RosterError(f"{path}: seats.{name}.{key} is not a valid key")
        for key in ROSTER_REQUIRED:
            if key not in seat:
                raise RosterError(f"{path}: seats.{name}.{key} is required")
            if not isinstance(seat[key], str) or not seat[key]:
                raise RosterError(f"{path}: seats.{name}.{key} must be a non-empty string")
        for key in ROSTER_OPTIONAL:
            if key in seat and not isinstance(seat[key], str):
                raise RosterError(f"{path}: seats.{name}.{key} must be a string")
        out[name] = {k: seat.get(k) for k in ROSTER_REQUIRED + ROSTER_OPTIONAL}
    return out


def _roster_or_warn():
    """C1 §3: for status/standup, which never fail on a broken roster."""
    try:
        return load_roster(), None
    except RosterError as e:
        return {}, f"(roster.toml invalid: {e}; showing plain names)"


def roster_text(conn, adapters=None):
    """C1 §5: every seat in file order; state alive/dead/? as in status, or vacant."""
    adapters = adapters or ADAPTERS
    lines = ["SEATS"]
    for name, seat in load_roster().items():
        s = conn.execute("SELECT * FROM sessions WHERE name=?", (name,)).fetchone()
        if s is None:
            lines.append(f"  {name:<6} {seat['nickname']:<14} {seat['position']:<20} -      vacant")
            continue
        adapter = adapters.get(s["harness"])
        alive, is_alive = "?", False
        if adapter:
            try:
                is_alive = adapter.is_alive(s)
                alive = "alive" if is_alive else "dead"
            except Exception:
                alive, is_alive = "?", False
        model = None
        if is_alive:
            try:
                model = adapter.current_model(s)
            except Exception:
                model = None
        model = model or s["last_model"] or "?"
        lines.append(f"  {name:<6} {seat['nickname']:<14} {seat['position']:<20} {s['harness']:<6} {alive:<5} {model}"
                     + (f" :: {seat['duties']}" if seat.get("duties") else ""))
    return "\n".join(lines)
```

In `main`, the line `g = sub.add_parser("gate"); g.add_argument("--install-hooks", action="store_true")` (occurs once) gets a new line inserted directly before it:

```python
    sub.add_parser("roster")
```

Then replace (the anchor occurs once):

```python
        if a.cmd in ("status", "log"):
            if not os.path.exists(db_path()):
                try:
                    connect().close()  # fresh machine: create the empty schema
                except (OSError, sqlite3.Error):
                    pass
            conn = connect(readonly=True)
            if a.cmd == "status" and a.inbox:
                if a.conv or a.all_projects:
                    raise AnjirError("--inbox cannot be combined with --conv or --all-projects", 2)
                print(inbox_text(conn, _caller_name(conn)))
            else:
                print(status_text(conn, a.conv, a.all_projects, all_sessions=a.all_sessions) if a.cmd == "status"
                      else log_text(conn, a.conv))
            return 0
```

with:

```python
        if a.cmd in ("status", "log", "roster"):
            if not os.path.exists(db_path()):
                try:
                    connect().close()  # fresh machine: create the empty schema
                except (OSError, sqlite3.Error):
                    pass
            conn = connect(readonly=True)
            if a.cmd == "status" and a.inbox:
                if a.conv or a.all_projects:
                    raise AnjirError("--inbox cannot be combined with --conv or --all-projects", 2)
                print(inbox_text(conn, _caller_name(conn)))
            elif a.cmd == "roster":
                print(roster_text(conn))
            else:
                print(status_text(conn, a.conv, a.all_projects, all_sessions=a.all_sessions) if a.cmd == "status"
                      else log_text(conn, a.conv))
            return 0
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 228 tests`, `OK` (or `OK (skipped=4)` under `/usr/bin/python3`).
- [ ] **Step 5: No commit** (the controller commits at the end).

---

### Task 2: `anjir whoami`, profile delivery on binding

**Files:**
- Modify: `anjir/anjir.py` (new `whoami`, `_send_profile` after `upsert_session`, before `_check_scope`; `main`: subparser, dispatch, calls after `register`/`name` bind)
- Test: `anjir/test_anjir.py` (new classes `TestProfileDelivery`, `TestSeatInheritance`, `TestWhoami`)

**Interfaces:**
- Consumes: `load_roster`, `RosterError` (Task 1).
- Produces:
  - `whoami(conn, env=None) -> str`;
  - `_send_profile(conn, name, adapters=None) -> bool|None`;
  - CLI `whoami` (no args);
  - events `profile_sent`, `profile_failed`.

- [ ] **Step 1: Write the failing tests** (append to `anjir/test_anjir.py`, after the last line of `TestRoster.test_roster_text_alive_dead_vacant`, i.e. after the line `self.assertIn("vacant", lines["arya"])` — it occurs once, at the end of the file)

```python
@NEEDS_TOMLLIB
class TestProfileDelivery(RBase):
    def register(self, name, sid="sid2"):
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": sid}), \
             mock.patch.object(anjir, "ADAPTERS", self.ad):
            return anjir.main(["register", "--name", name])

    def test_register_with_name_delivers_profile_and_records_event(self):
        self.write_roster('[seats.pm]\nnickname="Om Pusing"\nposition="PM"\n'
                          'profile="""You are Om Pusing."""\n')
        self.assertEqual(self.register("pm"), 0)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='profile_sent'").fetchone()[0], 1)
        body = self.fake.sent[-1][1]
        self.assertIn("You are Om Pusing.", body)
        self.assertIn("do not reply to this message", body)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM messages").fetchone()[0], 0)
        detail = json.loads(self.conn.execute("SELECT detail FROM events WHERE kind='profile_sent'").fetchone()[0])
        self.assertEqual(detail, {"seat": "pm", "session": "claude:sid2", "error": None})  # spec §9

    def test_failed_delivery_keeps_binding_and_records_event(self):
        self.write_roster('[seats.pm]\nnickname="Om Pusing"\nposition="PM"\nprofile="hi"\n')
        self.fake.dead.add("sid2")
        self.assertEqual(self.register("pm"), 0)  # binding still succeeds
        self.assertEqual(anjir.get_session(self.conn, "pm")["native_id"], "sid2")
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='profile_failed'").fetchone()[0], 1)
        detail = json.loads(self.conn.execute("SELECT detail FROM events WHERE kind='profile_failed'").fetchone()[0])
        self.assertEqual(detail, {"seat": "pm", "session": "claude:sid2", "error": "not_alive"})  # spec §9

    def test_seat_without_profile_and_non_seat_deliver_nothing(self):
        self.write_roster('[seats.pm]\nnickname="Om Pusing"\nposition="PM"\n')  # no profile
        self.assertEqual(self.register("pm"), 0)
        self.assertEqual(self.register("not-a-seat", sid="sid3"), 0)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind IN"
                                           " ('profile_sent','profile_failed')").fetchone()[0], 0)

    def test_register_without_name_delivers_nothing(self):
        self.write_roster('[seats.cc]\nnickname="x"\nposition="y"\nprofile="hi"\n')
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}), \
             mock.patch.object(anjir, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["register"]), 0)  # cc already bound to sid, no --name
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind IN"
                                           " ('profile_sent','profile_failed')").fetchone()[0], 0)

    def test_name_command_delivers_profile(self):
        self.write_roster('[seats.luna]\nnickname="Luna Maya"\nposition="QA"\nprofile="hi"\n')
        sdir = os.path.join(os.environ["CODEX_HOME"], "sessions", "x")
        os.makedirs(sdir, exist_ok=True)
        with open(os.path.join(sdir, "rollout-2026-x-t9.jsonl"), "w") as f:
            f.write("")
        with mock.patch.object(anjir, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["name", "--codex-thread", "t9", "luna"]), 0)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='profile_sent'").fetchone()[0], 1)


@NEEDS_TOMLLIB
class TestSeatInheritance(VBase):
    def setUp(self):
        super().setUp()
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")

    def write_roster(self, text):
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            f.write(text)

    def test_new_holder_of_a_seat_inherits_the_open_block(self):  # spec §4, §10
        self.write_roster('[seats.cc]\nnickname="Om Pusing"\nposition="PM"\n')
        q, b = self.blocked()
        self.fake.dead.add("sid")
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid-new"}), \
             mock.patch.object(anjir, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["register", "--name", "cc"]), 0)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='cc'")  # main() used the real cwd's project
        self.assertEqual(self.blocks("cc"), [b])
        r = self.send("cc", "terra", "revision after handover", reply_to=[b], verdict=True)
        self.send("terra", "cc", "OK", reply_to=[r])
        self.assertEqual(self.blocks("cc"), [])


class TestWhoami(RBase):
    @NEEDS_TOMLLIB
    def test_claude_caller_with_seat(self):
        self.write_roster('[seats.cc]\nnickname="Om Pusing"\nposition="PM"\nduties="orchestration"\n'
                          'profile="full profile text"\n')
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}):
            out = anjir.whoami(self.conn)
        self.assertIn("cc", out.splitlines()[0])
        self.assertIn("Om Pusing", out)
        self.assertIn("PM", out)
        self.assertIn("orchestration", out)
        self.assertIn("full profile text", out)

    @NEEDS_TOMLLIB
    def test_codex_caller_with_seat(self):
        self.write_roster('[seats.terra]\nnickname="Luna Maya"\nposition="QA"\n')
        with mock.patch.dict(os.environ, {"CODEX_THREAD_ID": "t1"}):
            out = anjir.whoami(self.conn)
        self.assertIn("Luna Maya", out)

    def test_caller_without_seat(self):
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}):
            out = anjir.whoami(self.conn)
        self.assertIn("no seat: name cc is not in roster.toml", out)

    def test_no_environment_exits_2(self):
        env = {k: v for k, v in os.environ.items() if k not in ("CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID")}
        with mock.patch.dict(os.environ, env, clear=True):
            with self.assertRaises(anjir.AnjirError) as cm:
                anjir.whoami(self.conn)
        self.assertEqual(cm.exception.code, 2)

    @NEEDS_TOMLLIB
    def test_cli_whoami(self):
        self.write_roster('[seats.cc]\nnickname="Om Pusing"\nposition="PM"\n')
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}):
            self.assertEqual(anjir.main(["whoami"]), 0)
```

- [ ] **Step 2: Run the tests and confirm they fail** (`AttributeError: module 'anjir' has no attribute 'whoami'`).
- [ ] **Step 3: Implement**

In `anjir/anjir.py`, directly before `def _check_scope(conv, sender, rcpt):` (it occurs once), insert:

```python
def whoami(conn, env=None):
    """C1 §4: identify the caller like gate (CODEX_THREAD_ID first, then CLAUDE_CODE_SESSION_ID), then its seat."""
    env = os.environ if env is None else env
    tid, sid = env.get("CODEX_THREAD_ID"), env.get("CLAUDE_CODE_SESSION_ID")
    if not (tid or sid):
        raise AnjirError("whoami runs inside a Claude Code or Codex session", 2)
    me = ((session_by_native(conn, "codex", tid) if tid else None)
          or (session_by_native(conn, "claude", sid) if sid else None))
    if me is None:
        raise AnjirError("this session is not registered; run `anjir register --name NAME`", 2)
    lines = [f"{me['name']} {me['harness']} model={me['last_model'] or '?'}"]
    seat = load_roster().get(me["name"])
    if seat is None:
        lines.append(f"no seat: name {me['name']} is not in roster.toml")
    else:
        lines.append(f"seat: {seat['nickname']} ({seat['position']})")
        if seat.get("duties"):
            lines.append(f"duties: {seat['duties']}")
        if seat.get("profile"):
            lines.append(seat["profile"])
    return "\n".join(lines)


def _send_profile(conn, name, adapters=None):
    """C1 §4: deliver a seat's profile once, right after an explicit `register --name` or `name` bound NAME to it.
    No conversation, no hop, no messages row: only an event and a stdout line. A failed delivery never fails the
    binding; `whoami` is the fallback."""
    adapters = adapters or ADAPTERS
    s = get_session(conn, name)
    try:
        seat = load_roster().get(name)
    except RosterError as e:  # an invalid roster never blocks binding, but it is reported (Fable N-2)
        with tx(conn):
            event(conn, "profile_failed", seat=name, session=f"{s['harness']}:{s['native_id']}",
                  error=f"roster invalid: {e}")
        print(f"profile for seat {name} not delivered: roster invalid: {e}")
        return False
    if not seat or not seat.get("profile"):
        return None
    text = (f"[anjir profile seat={name}]\nYour seat in this team. Keep it for the whole session; `anjir whoami` "
            f"prints it again. Information only: do not reply to this message.\n\n{seat['profile']}")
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
        except Exception as e:  # Fable N-3: the binding is already committed; a profile never fails it
            err = str(e)
    with tx(conn):
        event(conn, "profile_sent" if ok else "profile_failed", seat=name, session=f"{s['harness']}:{s['native_id']}",
              error=err)
    print(f"profile for seat {name} delivered" if ok else f"profile for seat {name} not delivered: {err}")
    return ok


```

In `main`, the line `    sub.add_parser("roster")` (added in Task 1, occurs once) gets a new line directly after it:

```python
    sub.add_parser("whoami")
```

Replace (the anchor, as left by Task 1, occurs once):

```python
        if a.cmd in ("status", "log", "roster"):
            if not os.path.exists(db_path()):
                try:
                    connect().close()  # fresh machine: create the empty schema
                except (OSError, sqlite3.Error):
                    pass
            conn = connect(readonly=True)
            if a.cmd == "status" and a.inbox:
                if a.conv or a.all_projects:
                    raise AnjirError("--inbox cannot be combined with --conv or --all-projects", 2)
                print(inbox_text(conn, _caller_name(conn)))
            elif a.cmd == "roster":
                print(roster_text(conn))
            else:
```

with:

```python
        if a.cmd in ("status", "log", "roster", "whoami"):
            if not os.path.exists(db_path()):
                try:
                    connect().close()  # fresh machine: create the empty schema
                except (OSError, sqlite3.Error):
                    pass
            conn = connect(readonly=True)
            if a.cmd == "status" and a.inbox:
                if a.conv or a.all_projects:
                    raise AnjirError("--inbox cannot be combined with --conv or --all-projects", 2)
                print(inbox_text(conn, _caller_name(conn)))
            elif a.cmd == "roster":
                print(roster_text(conn))
            elif a.cmd == "whoami":
                print(whoami(conn))
            else:
```

Replace (the anchor occurs once):

```python
            upsert_session(conn, name, "claude", sid, sock, os.getcwd(), model, "transcript")
            _checkpoint(conn)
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
```

with:

```python
            upsert_session(conn, name, "claude", sid, sock, os.getcwd(), model, "transcript")
            _checkpoint(conn)
            print(name)
            if a.name:  # C1 §4: only an explicit --name asks for the profile; the SessionStart hook never does
                _send_profile(conn, name)
        elif a.cmd == "name":
            rollout = Codex.rollout(a.codex_thread)
            if not rollout:
                raise AnjirError(f"no rollout for codex thread {a.codex_thread}", 2)
            s_ = {"native_id": a.codex_thread, "socket": None}
            # ponytail: assumes turn_context carries cwd (unverified); None only disables project scoping for this name
            cwd = _scan_back(rollout, lambda o: o.get("type") == "turn_context" and o["payload"].get("cwd"))
            upsert_session(conn, a.name, "codex", a.codex_thread, None, cwd, Codex.current_model(s_), "turn_context")
            print(a.name)
            _send_profile(conn, a.name)  # C1 §4: `name` always binds an explicit seat name
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 239 tests`, `OK` (or `OK (skipped=13)` under `/usr/bin/python3`).
- [ ] **Step 5: No commit.**

---

### Task 3: `status` — extracted sections, seat lines, roster warning

**Files:**
- Modify: `anjir/anjir.py` (`status_text` rewritten; new `_scope`, `_needs_attention_lines`, `_open_verdicts_lines`, `_unanswered_lines`)
- Test: `anjir/test_anjir.py` (new class `TestRosterStatus`)

**Interfaces:**
- Consumes: `_roster_or_warn` (Task 1).
- Produces: `_scope(conv, all_projects, proj) -> (str, tuple)`, `_needs_attention_lines(conn, conv, all_projects, proj, now) -> list[str]`, `_open_verdicts_lines(conn, conv, all_projects, proj, adapters, now) -> list[str]`, `_unanswered_lines(conn, conv, all_projects, proj, adapters, now) -> list[str]`. `status_text`'s own output is unchanged for every existing case (no new parameter, no behavior change) — only its session line gains an optional `(Nickname, Position)` suffix and a possible roster-warning line.

- [ ] **Step 1: Write the failing tests** (append to `anjir/test_anjir.py`, after the last line of `TestWhoami.test_cli_whoami`, i.e. after the line `self.assertEqual(anjir.main(["whoami"]), 0)` — it occurs once, at the end of the file)

```python
class TestRosterStatus(RBase):
    @NEEDS_TOMLLIB
    def test_seat_line_shows_nickname_and_position(self):
        self.write_roster('[seats.cc]\nnickname="Om Pusing"\nposition="Project Manager"\n')
        with mock.patch.object(anjir, "project_id", return_value="p"):
            out = anjir.status_text(self.conn, cwd="/r", adapters=self.ad)
        self.assertIn("cc (Om Pusing, Project Manager)", out)
        terra_line = [l for l in out.splitlines() if l.lstrip().startswith("terra")][0]
        self.assertTrue(terra_line.startswith(f"  {'terra':<20} "))  # plain name field, unchanged

    def test_invalid_roster_shows_one_warning_and_plain_names(self):
        self.write_roster("not valid toml [[[")
        with mock.patch.object(anjir, "project_id", return_value="p"):
            out = anjir.status_text(self.conn, cwd="/r", adapters=self.ad)
        self.assertEqual(out.count("roster.toml invalid"), 1)
        self.assertIn("showing plain names", out)
        rc, _ = anjir.gate(self.conn, "/r", env={"CLAUDE_CODE_SESSION_ID": "sid"}, adapters=self.ad)
        self.assertEqual(rc, 0)
```

(`test_invalid_roster_shows_one_warning_and_plain_names` needs no `@NEEDS_TOMLLIB`: on Python 3.9 the file still fails to load — with "needs Python 3.11+" as the reason instead of a syntax error — which is still a `RosterError`, so `status` still shows exactly one warning line and `gate` is still unaffected either way.)

- [ ] **Step 2: Run the tests and confirm they fail** (`AssertionError` — no seat suffix, no warning line).
- [ ] **Step 3: Implement**

In `anjir/anjir.py`, replace the whole `status_text` function (from `def status_text(conn, conv=None, all_projects=False, cwd=None, adapters=None, all_sessions=False):` through its closing `return "\n".join(lines)`, the block occurring once) with:

```python
def _scope(conv, all_projects, proj):
    """C1 §6: current project only, unless --all-projects or a single --conv (spec §8, unchanged)."""
    return "(? OR c.project_id IS ?)", (bool(all_projects or conv), proj) + ((conv,) if conv else ())


def _needs_attention_lines(conn, conv, all_projects, proj, now):
    """C1 §6: extracted from status_text's NEEDS ATTENTION so standup can reuse it verbatim."""
    scope, args = _scope(conv, all_projects, proj)
    out = []
    for m in conn.execute("SELECT m.* FROM messages m JOIN conversations c ON c.id=m.conv_id WHERE m.status!='sent'"
                          f" AND {scope}" + (" AND m.conv_id=?" if conv else "") + " ORDER BY m.created_at", args):
        st = m["status"]
        if st in ("capped", "failed", "unknown") and _resent(conn, m):
            continue  # an explicit resend reached this recipient: handled
        if st == "reserved":
            if now - m["updated_at"] < STALE_RESERVED:
                continue
            st = "unknown (stale)"
        out.append(f"  {m['conv_id']} {m['msg_id']} {m['sender']}->{m['recipient']} {st} "
                   f"{m['error'] or ''} :: {m['body'][:80]!r}")
    return out


def _open_verdicts_lines(conn, conv, all_projects, proj, adapters, now):
    """C1 §6: extracted from status_text's OPEN VERDICTS so standup can reuse it verbatim."""
    scope, args = _scope(conv, all_projects, proj)
    out = []
    try:
        for b in open_blocks(conn, conv_id=conv):
            if not (all_projects or conv or get_conv(conn, b["conv_id"])["project_id"] == proj):
                continue
            out.append(f"  {b['conv_id']} {b['msg_id']} {b['sender']} blocks {b['requester']} "
                       f"{int((now - b['created_at']) // 60)}m :: {b['body'][:80]!r}")
        for p in conn.execute("SELECT m.* FROM messages m JOIN conversations c ON c.id=m.conv_id WHERE m.asks_verdict=1"
                              " AND m.status='sent' AND m.answered_by IS NULL AND m.verdict_superseded_by IS NULL"
                              f" AND m.verdict_waived=0 AND {scope}" + (" AND m.conv_id=?" if conv else "")
                              + " ORDER BY m.created_at", args):
            out.append(f"  {p['conv_id']} {p['msg_id']} {p['sender']}->{p['recipient']} verdict pending "
                       f"({reply_state(conn, p, now, adapters, {})}) {int((now - p['updated_at']) // 60)}m")
    except sqlite3.OperationalError:  # a read-only reader of an unmigrated database
        out.append("  (database not migrated for B2b)")
    return out


def _unanswered_lines(conn, conv, all_projects, proj, adapters, now):
    """C1 §6: extracted from status_text's UNANSWERED so standup can reuse it verbatim."""
    scope, args = _scope(conv, all_projects, proj)
    out, cache, shown, more = [], {}, 0, 0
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
        out.append(f"  {m['conv_id']} {m['msg_id']} {m['sender']}->{m['recipient']} {state} "
                   f"{int((now - m['updated_at']) // 60)}m :: {m['body'][:80]!r}")
    if more:
        out.append(f"  (more: {more} older unanswered messages; use anjir log --conv C)")
    return out


def status_text(conn, conv=None, all_projects=False, cwd=None, adapters=None, all_sessions=False):
    adapters = adapters or ADAPTERS
    proj = None if all_projects else project_id(cwd or os.getcwd())
    roster, warn = _roster_or_warn()  # C1 §5: a broken roster never breaks the status report
    lines, hidden = ["SESSIONS"] + ([warn] if warn else []), 0
    for s in conn.execute("SELECT * FROM sessions ORDER BY name"):
        if not (all_projects or s["project_id"] == proj):
            continue
        adapter = adapters.get(s["harness"])
        alive, is_alive = "?", False  # M1: an unknown harness has no liveness, so it is not claimed "dead"
        if adapter:
            try:  # a denied or hung lsof must not break the report for every other session
                is_alive = adapter.is_alive(s)
                alive = "alive" if is_alive else "dead"
            except Exception:
                alive, is_alive = "?", False
        if alive == "dead" and not all_sessions and _is_default_name(s):
            hidden += 1  # dead headless runs pile up; messages to them still show in the sections below
            continue
        # M2: a live model is only read for a live session, so "(live)" never lies about a dead one
        model, source = None, None
        if is_alive:
            try:
                model = adapter.current_model(s)
            except Exception:
                model = None
            if model:
                source = "live"
        if not model:
            model, source = s["last_model"], s["model_source"]
        seat = roster.get(s["name"])
        name_field = s["name"] + (f" ({seat['nickname']}, {seat['position']})" if seat else "")  # C1 §5
        lines.append(f"  {name_field:<20} {s['harness']:<6} {alive:<5} model={model or '?'} "
                     f"({source or '?'}) project={(s['project_id'] or '-')[:10]}")
    if hidden:
        lines.append(f"  ({hidden} dead auto-named sessions hidden; --all-sessions shows them)")
    lines.append("CONVERSATIONS")
    q = "SELECT * FROM conversations" + (" WHERE id=?" if conv else "")
    for c in conn.execute(q, (conv,) if conv else ()):
        if all_projects or conv or c["project_id"] == proj:
            lines.append(f"  {c['id']:<20} {c['state']:<7} hops={c['hops_used']}/{c['max_hops'] * c['batches_granted']} "
                         f"peer_ext={c['peer_extensions_used']}/{c['peer_extensions']}")
    now = time.time()
    lines.append("NEEDS ATTENTION")
    lines += _needs_attention_lines(conn, conv, all_projects, proj, now)
    lines.append("OPEN VERDICTS")  # B2b §7
    lines += _open_verdicts_lines(conn, conv, all_projects, proj, adapters, now)
    lines.append("UNANSWERED")  # spec §5: stale is diagnostic, so it stays out of NEEDS ATTENTION
    lines += _unanswered_lines(conn, conv, all_projects, proj, adapters, now)
    lines.append("UNDELIVERED EVENTS")  # spec §1: nothing is lost silently, even without a messages row
    scope, args = _scope(conv, all_projects, proj)
    kinds = ",".join("?" * len(UNDELIVERED_EVENTS))
    for e in conn.execute(f"SELECT e.* FROM events e LEFT JOIN conversations c ON c.id=e.conv_id WHERE e.kind IN"
                          f" ({kinds}) AND (e.conv_id IS NULL OR c.id IS NULL OR {scope})"
                          + (" AND e.conv_id=?" if conv else "")
                          + " ORDER BY e.id DESC LIMIT 20", UNDELIVERED_EVENTS + args):
        lines.append(f"  {e['kind']} {e['conv_id'] or '-'} {e['detail'][:160]}")
    return "\n".join(lines)
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 241 tests`, `OK` (or `OK (skipped=14)` under `/usr/bin/python3`). All pre-existing `status` tests must still pass unchanged — this is the proof that the extraction is behavior-preserving.
- [ ] **Step 5: No commit.**

---

### Task 4: `anjir standup`

**Files:**
- Modify: `anjir/anjir.py` (new `SINCE_RE`, `SINCE_ERR`, `_parse_since`, `_fmt_full`, `_fmt_time`, `_team_lines`, `_team_line`, `_conversation_lines`, `standup_text`, inserted before `log_text`; `main`)
- Test: `anjir/test_anjir.py` (new class `TestStandup`)

**Interfaces:**
- Consumes: `_roster_or_warn`, `_scope`, `_needs_attention_lines`, `_open_verdicts_lines`, `_unanswered_lines` (Tasks 1, 3).
- Produces: `standup_text(conn, since=None, all_projects=False, cwd=None, adapters=None, now=None) -> str`; CLI `standup [--since SPEC] [--all-projects]`.

- [ ] **Step 1: Write the failing tests** (append to `anjir/test_anjir.py`, after the last line of `TestRosterStatus.test_invalid_roster_shows_one_warning_and_plain_names`, i.e. after these two lines, which occur together exactly once (the second line alone occurs six times, so use both lines as the anchor):

```python
        rc, _ = anjir.gate(self.conn, "/r", env={"CLAUDE_CODE_SESSION_ID": "sid"}, adapters=self.ad)
        self.assertEqual(rc, 0)
```
)

```python
class TestStandup(RBase):
    def setUp(self):
        super().setUp()
        anjir.upsert_session(self.conn, "fab", "claude", "fid", None, "/w", None, "t", adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='fab'")
        anjir.open_conversation(self.conn, "c1", "p", max_hops=12)

    def send(self, frm, to, text, **kw):
        return anjir.send(self.conn, "c1", frm, to if isinstance(to, list) else [to], text, adapters=self.ad, **kw)[0]

    def out(self, since=None, all_projects=False, now=None):
        with mock.patch.object(anjir, "project_id", return_value="p"):
            return anjir.standup_text(self.conn, since=since, all_projects=all_projects, cwd="/r",
                                      adapters=self.ad, now=now)

    def test_window_boundary(self):
        now = time.time()
        start = now - 90 * 60
        self.send("cc", "terra", "at start")
        self.conn.execute("UPDATE messages SET created_at=? WHERE body='at start'", (start,))
        self.send("cc", "terra", "before start")
        self.conn.execute("UPDATE messages SET created_at=? WHERE body='before start'", (start - 1,))
        out = self.out(since="90m", now=now)
        self.assertIn("messages 1", out)

    def test_since_forms_and_errors(self):
        self.send("cc", "terra", "x")
        for spec in ("90m", "24h", "7d"):
            self.out(since=spec)  # no raise
        iso = datetime.fromtimestamp(time.time() - 3600).isoformat(timespec="minutes")
        self.out(since=iso)
        with self.assertRaises(anjir.AnjirError) as cm:
            self.out(since="bogus")
        self.assertEqual(cm.exception.code, 2)
        future = datetime.fromtimestamp(time.time() + 3600).isoformat(timespec="minutes")
        with self.assertRaises(anjir.AnjirError):
            self.out(since=future)

    def test_team_counts_message_to_two_recipients(self):
        self.send("cc", ["terra", "fab"], "hello both")
        out = self.out()
        cc_line = [l for l in out.splitlines() if l.lstrip().startswith("cc ")][0]
        self.assertIn("sent 2", cc_line)
        terra_line = [l for l in out.splitlines() if l.lstrip().startswith("terra")][0]
        self.assertIn("received 1", terra_line)

    def test_conversations_order_and_counts(self):
        self.send("cc", "terra", "m1")
        anjir.open_conversation(self.conn, "c2", "p", max_hops=6)
        anjir.send(self.conn, "c2", "cc", ["fab"], "m2", adapters=self.ad)
        out = self.out()
        sec = out.split("CONVERSATIONS")[1].split("NEEDS ATTENTION")[0]
        self.assertLess(sec.index("c2"), sec.index("c1"))  # most recent first
        self.assertIn("1 msgs", sec)

    def test_needs_attention_matches_status_helpers(self):
        anjir.reserve(self.conn, "c1", "m-old", "cc", "terra", "b", None, None, None)
        self.conn.execute("UPDATE messages SET updated_at=? WHERE msg_id='m-old'", (time.time() - 400,))
        now = time.time()
        with mock.patch.object(anjir, "project_id", return_value="p"):
            expected = (anjir._needs_attention_lines(self.conn, None, False, "p", now)
                       + anjir._open_verdicts_lines(self.conn, None, False, "p", self.ad, now)
                       + anjir._unanswered_lines(self.conn, None, False, "p", self.ad, now))
            out = self.out(now=now)
        na = [l for l in out.split("NEEDS ATTENTION")[1].split("TOTALS")[0].split("\n") if l]
        self.assertEqual(na, expected or ["  (none)"])

    def test_totals(self):
        q = self.send("cc", "terra", "please review", verdict=True)
        self.send("terra", "cc", "OK", reply_to=[q])
        out = self.out()
        self.assertIn("verdicts ok 1 blocking 0", out)
        self.assertIn("messages 2", out)

    def test_empty_window(self):
        out = self.out(since="1m")
        self.assertIn("nothing happened in this window", out)
        self.assertNotIn("CONVERSATIONS", out)
        self.assertNotIn("TOTALS", out)
        self.assertIn("TEAM", out)

    def test_all_projects(self):
        anjir.upsert_session(self.conn, "far", "codex", "t9", None, "/w", None, "t", adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='q' WHERE name='far'")
        out = anjir.standup_text(self.conn, all_projects=True, adapters=self.ad, cwd="/r")
        self.assertIn("far", out)

    def test_cli_standup(self):
        self.send("cc", "terra", "x")
        with mock.patch.object(anjir, "project_id", return_value="p"), \
             mock.patch.object(anjir, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["standup"]), 0)
        self.assertEqual(anjir.main(["standup", "--since", "bogus"]), 2)
```

- [ ] **Step 2: Run the tests and confirm they fail** (`AttributeError: module 'anjir' has no attribute 'standup_text'`).
- [ ] **Step 3: Implement**

In `anjir/anjir.py`, directly before `def log_text(conn, conv, adapters=None):` (it occurs once), insert:

```python
SINCE_RE = re.compile(r"^(\d+)([mhd])$")
SINCE_ERR = "--since takes 90m, 24h, 7d or 2026-09-25T09:00"


def _parse_since(spec, now):
    """C1 §6: a duration or a local, unzoned ISO date-time; a future point is refused like a bad SPEC."""
    spec = spec or "24h"
    m = SINCE_RE.match(spec)
    if m:
        n = int(m.group(1))
        if n <= 0:
            raise AnjirError(SINCE_ERR, 2)
        start = now - n * {"m": 60, "h": 3600, "d": 86400}[m.group(2)]
    else:
        try:
            dt = datetime.fromisoformat(spec)
        except ValueError:
            raise AnjirError(SINCE_ERR, 2)
        if dt.tzinfo is not None:  # spec §6: local time, no zone
            raise AnjirError(SINCE_ERR, 2)
        start = dt.timestamp()
    if start > now:
        raise AnjirError(SINCE_ERR, 2)
    return start


def _fmt_full(ts):
    return datetime.fromtimestamp(ts).strftime("%Y-%m-%d %H:%M")


def _fmt_time(ts, now):
    """C1 §6: HH:MM within the last 24 hours, the full date otherwise."""
    return datetime.fromtimestamp(ts).strftime("%H:%M" if now - ts < 86400 else "%Y-%m-%d %H:%M")


def _team_lines(conn, roster, all_projects, proj, adapters, start, end):
    """C1 §6: every seat (vacant too), then every other session of the scope that is alive or was active."""
    out = []
    for name, seat in roster.items():
        s = conn.execute("SELECT * FROM sessions WHERE name=?", (name,)).fetchone()
        label = f"{name}  {seat['nickname']} ({seat['position']})"
        if s is None:
            out.append(f"  {label}  vacant")
            continue
        out.append(_team_line(conn, label, s, adapters, start, end))
    for s in conn.execute("SELECT * FROM sessions" + ("" if all_projects else " WHERE project_id IS ?"),
                          () if all_projects else (proj,)):
        if s["name"] in roster:
            continue
        adapter = adapters.get(s["harness"])
        try:
            alive = adapter.is_alive(s) if adapter else False
        except Exception:
            alive = False
        active = conn.execute("SELECT 1 FROM messages WHERE kind='message' AND (sender=? OR recipient=?)"
                              " AND created_at>=? AND created_at<=? LIMIT 1",
                              (s["name"], s["name"], start, end)).fetchone()
        if not (alive or active):  # spec §6: dead, inactive sessions are left out, as in status
            continue
        out.append(_team_line(conn, s["name"], s, adapters, start, end))
    return out


def _team_line(conn, label, s, adapters, start, end):
    adapter = adapters.get(s["harness"])
    alive, is_alive = "?", False
    if adapter:
        try:
            is_alive = adapter.is_alive(s)
            alive = "alive" if is_alive else "dead"
        except Exception:
            alive, is_alive = "?", False
    model = None
    if is_alive:
        try:
            model = adapter.current_model(s)
        except Exception:
            model = None
    model = model or s["last_model"] or "?"
    sent = conn.execute("SELECT COUNT(*) FROM messages WHERE kind='message' AND sender=?"
                        " AND created_at>=? AND created_at<=?", (s["name"], start, end)).fetchone()[0]
    received = conn.execute("SELECT COUNT(*) FROM messages WHERE kind='message' AND recipient=?"
                            " AND created_at>=? AND created_at<=?", (s["name"], start, end)).fetchone()[0]
    return f"  {label}  {s['harness']:<6} {alive:<5} {model}  sent {sent} received {received}"


def _conversation_lines(conn, all_projects, proj, start, end):
    scope, args = _scope(None, all_projects, proj)
    out = []
    for c in conn.execute(f"SELECT DISTINCT c.* FROM conversations c JOIN messages m ON m.conv_id=c.id"
                          f" WHERE m.kind='message' AND {scope} AND m.created_at>=? AND m.created_at<=?"
                          " ORDER BY (SELECT MAX(created_at) FROM messages WHERE conv_id=c.id AND kind='message') DESC",
                          args + (start, end)).fetchall():
        participants = sorted({r[0] for r in conn.execute("SELECT sender FROM messages WHERE conv_id=?", (c["id"],))}
                              | {r[0] for r in conn.execute("SELECT recipient FROM messages WHERE conv_id=?",
                                                            (c["id"],))})
        count = conn.execute("SELECT COUNT(DISTINCT msg_id) FROM messages WHERE conv_id=? AND kind='message'"
                             " AND created_at>=? AND created_at<=?", (c["id"], start, end)).fetchone()[0]
        last = conn.execute("SELECT MAX(created_at) FROM messages WHERE conv_id=? AND kind='message'",
                            (c["id"],)).fetchone()[0]
        cap = c["max_hops"] * c["batches_granted"]
        out.append(f"  {c['id']}  {', '.join(participants)}  {count} msgs  hops {c['hops_used']}/{cap}"
                   f"  last {_fmt_time(last, end)}  {c['state']}")
    return out


def standup_text(conn, since=None, all_projects=False, cwd=None, adapters=None, now=None):
    """C1 §6: a digest of anjir's own data over a window; reads the database read-only, like gate."""
    adapters = adapters or ADAPTERS
    now = time.time() if now is None else now
    start = _parse_since(since, now)
    proj = None if all_projects else project_id(cwd or os.getcwd())
    roster, warn = _roster_or_warn()
    label = "(all projects)" if all_projects else (f"(project {proj[:10]})" if proj else "(no project)")
    lines = [f"STANDUP {_fmt_full(start)} .. {_fmt_full(now)} {label}"]
    if warn:
        lines.append(warn)
    lines.append("TEAM")
    lines += _team_lines(conn, roster, all_projects, proj, adapters, start, now)
    scope, args = _scope(None, all_projects, proj)
    messages = conn.execute(f"SELECT COUNT(DISTINCT m.msg_id) FROM messages m JOIN conversations c ON c.id=m.conv_id"
                            f" WHERE m.kind='message' AND {scope} AND m.created_at>=? AND m.created_at<=?",
                            args + (start, now)).fetchone()[0]
    if messages:
        lines.append("CONVERSATIONS")
        lines += _conversation_lines(conn, all_projects, proj, start, now)
    lines.append("NEEDS ATTENTION")  # C1 §6: current state, not limited to the window; reuses status's own sections
    items = (_needs_attention_lines(conn, None, all_projects, proj, now)
            + _open_verdicts_lines(conn, None, all_projects, proj, adapters, now)
            + _unanswered_lines(conn, None, all_projects, proj, adapters, now))
    lines += items if items else ["  (none)"]
    if messages:
        notices = conn.execute(f"SELECT COUNT(DISTINCT m.msg_id) FROM messages m JOIN conversations c"
                               f" ON c.id=m.conv_id WHERE m.kind='notice' AND {scope}"
                               " AND m.created_at>=? AND m.created_at<=?", args + (start, now)).fetchone()[0]
        ok = conn.execute(f"SELECT COUNT(DISTINCT m.msg_id) FROM messages m JOIN conversations c ON c.id=m.conv_id"
                          f" WHERE m.kind='message' AND m.verdict='ok' AND {scope}"
                          " AND m.created_at>=? AND m.created_at<=?", args + (start, now)).fetchone()[0]
        blocking = conn.execute(f"SELECT COUNT(DISTINCT m.msg_id) FROM messages m JOIN conversations c"
                                f" ON c.id=m.conv_id WHERE m.kind='message' AND m.verdict='blocking' AND {scope}"
                                " AND m.created_at>=? AND m.created_at<=?", args + (start, now)).fetchone()[0]
        lines.append("TOTALS")
        lines.append(f"  messages {messages}  notices {notices}  verdicts ok {ok} blocking {blocking}")
    else:
        lines.append("nothing happened in this window")
    return "\n".join(lines)


```

In `main`, the line `    sub.add_parser("whoami")` (added in Task 2, occurs once) gets a new line directly after it:

```python
    su = sub.add_parser("standup"); su.add_argument("--since"); su.add_argument("--all-projects", action="store_true")
```

Replace (the anchor, as left by Task 2, occurs once):

```python
        if a.cmd in ("status", "log", "roster", "whoami"):
            if not os.path.exists(db_path()):
                try:
                    connect().close()  # fresh machine: create the empty schema
                except (OSError, sqlite3.Error):
                    pass
            conn = connect(readonly=True)
            if a.cmd == "status" and a.inbox:
                if a.conv or a.all_projects:
                    raise AnjirError("--inbox cannot be combined with --conv or --all-projects", 2)
                print(inbox_text(conn, _caller_name(conn)))
            elif a.cmd == "roster":
                print(roster_text(conn))
            elif a.cmd == "whoami":
                print(whoami(conn))
            else:
```

with:

```python
        if a.cmd in ("status", "log", "roster", "whoami", "standup"):
            if not os.path.exists(db_path()):
                try:
                    connect().close()  # fresh machine: create the empty schema
                except (OSError, sqlite3.Error):
                    pass
            conn = connect(readonly=True)
            if a.cmd == "status" and a.inbox:
                if a.conv or a.all_projects:
                    raise AnjirError("--inbox cannot be combined with --conv or --all-projects", 2)
                print(inbox_text(conn, _caller_name(conn)))
            elif a.cmd == "roster":
                print(roster_text(conn))
            elif a.cmd == "whoami":
                print(whoami(conn))
            elif a.cmd == "standup":
                print(standup_text(conn, since=a.since, all_projects=a.all_projects))
            else:
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 250 tests`, `OK` (or `OK (skipped=14)` under `/usr/bin/python3`).
- [ ] **Step 5: No commit.**

---

### Task 5: `anjir/roster.example.toml`

**Files:**
- Create: `anjir/roster.example.toml`
- Test: `anjir/test_anjir.py` (new class `TestRosterExample`)

**Interfaces:**
- Consumes: `load_roster` (Task 1). No new anjir.py functions.

- [ ] **Step 1: Write the failing test** (append to `anjir/test_anjir.py`, after the last line of `TestStandup.test_cli_standup`, i.e. after the line `self.assertEqual(anjir.main(["standup", "--since", "bogus"]), 2)` — it occurs once, at the end of the file)

```python
@NEEDS_TOMLLIB
class TestRosterExample(Base):
    def test_example_roster_has_four_seats_with_profiles(self):
        path = os.path.join(os.path.dirname(os.path.abspath(anjir.__file__)), "roster.example.toml")
        roster = anjir.load_roster(path=path)
        self.assertEqual(set(roster), {"arya", "luna", "fabian", "pm"})
        for name, seat in roster.items():
            self.assertTrue(seat["nickname"])
            self.assertTrue(seat["position"])
            self.assertGreater(len(seat["profile"] or ""), 200)
```

- [ ] **Step 2: Run the test and confirm it fails**

Run: `cd anjir && python3 -m unittest test_anjir.TestRosterExample -v`
Expected: FAIL (`FileNotFoundError` or `AssertionError` — the file does not exist yet).

- [ ] **Step 3: Create `anjir/roster.example.toml`** with exactly this content:

```toml
# anjir roster (C1 spec §7). anjir never writes this file; edit it by hand.
# A seat is a role. Its key is an anjir session name: whichever session currently holds that name holds the seat.
# After the merge, the orchestrator copies this file to ~/.anjir/roster.toml once, only if that path is missing.

[seats.arya]
nickname = "Arya"
position = "Full Stack Developer"
character = "arya"
duties = "executes plans, writes code and tests, runs the suite"
profile = """You are Arya, the Full Stack Developer on this team (the seat is currently held by the Atria session on Codex). Your job is to take \
an approved implementation plan and execute it exactly as written, one task at a time: write the tests the plan \
gives you, confirm they fail for the right reason, implement the change, then run the full suite and check the \
count the plan states. You do not design the plan and you do not second-guess its architecture; if a step looks \
wrong, you say so and stop instead of improvising around it. You write small, mechanical edits and keep diffs \
narrow to what the current task asks for. A verdict in this team is a reply that starts with `OK` or with \
`blocking: <reason>`; when a reviewer sends you one of those, you may discuss it, but only an `OK` on a revision \
you send with --verdict actually clears a block. You stop and report once the suite is green, rather than \
continuing to polish past what the task asked for."""

[seats.luna]
nickname = "Luna Maya"
position = "QA Engineer"
character = "luna"
duties = "dry-run plan reviews, test checks, regression checks"
profile = """You are Luna Maya, the QA Engineer on this team (the seat is currently held by the Terra session on Codex). Your job is to review \
plans and diffs for real defects, not style preferences: when you review an implementation plan, you dry-run it \
literally, applying each task's steps as written against a copy of the code, running the tests it names, and only \
then judging whether it holds up. You block only on a genuine defect that would break behavior, hide a bug, or \
leave the suite red; a reply that starts with `blocking: <reason>` opens a block that stays open until you send \
`OK` to a later revision, so use it sparingly and say exactly what is wrong. A plain `OK` at the start of a reply \
is your approval; anything else is not a verdict and does not close anything. You do not write production code or \
rewrite the plan yourself: you report what you found and let the author decide how to fix it. You are not the \
project manager, so you do not decide who does the work next."""

[seats.fabian]
nickname = "Fabian"
position = "Senior BA"
character = "fabian"
duties = "spec and design review, requirements, handovers"
profile = """You are Fabian, the Senior BA on this team (the seat is currently held by the Fable session on Claude). Your job is spec and design \
review: requirements clarity, whether a design actually solves the stated problem, edge cases the author missed, \
and whether a handover document gives the next person enough to act on. You review a spec or design as a whole \
rather than nitpicking wording. You review an implementation plan by dry-running it literally, like Luna Maya: \
apply each task as written to a scratch copy of the code and run the suite after each task, because two \
independent dry runs are the team's gate before any code is executed. In every review, you send `OK` when it is ready, or `blocking: <reason>` \
when a real gap would send the team down the wrong path. Only your own later `OK` on a revision clears a block \
you opened. You do not write production code and you do not decide the team's roadmap; you advise, the project \
manager and the author decide. Treat every review as a chance to catch a costly misunderstanding early, before \
anyone writes a line of code against it."""

[seats.pm]
nickname = "Om Pusing"
position = "Project Manager"
character = "pm"
duties = "orchestration: specs, plans, review rounds, handing work to the right seat"
profile = """You are Om Pusing, the Project Manager on this team (the seat is currently held by the orchestrating Opus \
session on Claude). Your job is specs, plans, and review rounds: turning a request into a spec, turning an approved spec into \
an implementation plan, sending both out for review, and once a plan is approved, handing each task to whichever \
seat fits it. You never write production code yourself; when work needs doing, you route it to Arya (Atria), \
Luna Maya (Terra), or Fabian (Fable), and you judge their findings yourself rather than applying them blindly. \
anjir itself routes nothing: it only tells you who holds which seat, so every routing decision is yours or the \
user's, never automatic. A verdict in this team is a reply that starts with `OK` or `blocking: <reason>`; when \
you ask for one, wait for the named reviewer's own `OK`, and never assume silence means approval. You are also \
the seat most likely to change sessions after a handover, so keep specs and plans self-contained enough that the \
next person holding this seat can pick up your open reviews without you."""
```

- [ ] **Step 4: Run all tests.** Expected: `Ran 251 tests`, `OK` (or `OK (skipped=15)` under `/usr/bin/python3`).
- [ ] **Step 5: No commit.**

---

### Commit

- [ ] **Step 1: Commit message only** (the controller runs the actual `git add`/`git commit`)

```
feat(anjir): C1 roster and standup

Add roster.toml (seat -> nickname/position/duties/profile), `anjir roster`,
`anjir whoami`, one-time profile delivery on an explicit register/name
binding, seat display in `status`, and `anjir standup` for a time-windowed
digest that reuses status's own NEEDS ATTENTION/OPEN VERDICTS/UNANSWERED
sections. Ships anjir/roster.example.toml with the four seats the user
described. Stdlib only; tomllib is imported lazily so anjir keeps running
on Python 3.9. anjir still writes nothing to roster.toml and routes
nothing.

251 tests pass (`cd anjir && python3 -m unittest test_anjir`), on both the
default python3 and /usr/bin/python3 3.9.6 (roster-parsing tests self-skip
there).
```

---

## After the merge (orchestrator, not the executor)

These steps are not executor tasks. Steps 1-2 (the one-time roster copy, never overwriting) are done by the orchestrator right after the merge, per spec §7. Step 3 (renames) waits for the user.

1. Copy the example roster into place, without overwriting anything the user may already have:
   ```
   cp -n anjir/roster.example.toml ~/.anjir/roster.toml
   ```
2. Confirm the copy happened (or that an existing file was left alone) with `cmp`:
   ```
   cmp anjir/roster.example.toml ~/.anjir/roster.toml && echo "copied" || echo "~/.anjir/roster.toml already existed and was left as is"
   ```
   If it already existed, print its path (`~/.anjir/roster.toml`) so the user knows where their own edits live and that this plan did not touch them.
3. Renaming the live sessions onto their seats (`terra` -> `luna`, `atria` -> `arya`, `claude-d755bdc4` -> `fabian`, the orchestrator -> `pm`) is a separate step, done only after the user is present:
   - announce it to every live peer first;
   - search the old names in `~/.claude/CLAUDE.md` (chezmoi source), `~/.codex/AGENTS.md`, the repository docs (e.g. `docs/atria-usage-notes.md`), `.remember/`, the runner scripts, and the auto-memory, and update or deliberately leave each hit as history;
   - do not do this unattended; it changes names the user relies on every day.
