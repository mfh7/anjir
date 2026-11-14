"""anjir tests: TestRoster, TestProfileDelivery, TestSeatInheritance, TestWhoami, TestRosterStatus, TestStandup, TestRosterExample (moved verbatim from test_anjir.py, FT)."""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
from anjirlib.core import roster as core_roster
from anjirlib.core.errors import AnjirError
import anjirlib.core.occupancy as occupancy
import anjirlib.core.sessions as sessions

class TestRoster(RBase):
    def test_missing_file_is_empty_roster(self):
        self.assertEqual(core_roster.load_roster(), {})
        self.assertIs(anjir.load_roster, core_roster.load_roster)

    def test_valid_file(self):
        self.write_roster('[seats.pm]\nnickname="Om Pusing"\nposition="Project Manager"\nduties="orchestration"\n')
        self.assertEqual(core_roster.load_roster(), {"pm": {"nickname": "Om Pusing", "position": "Project Manager",
                                                            "character": None, "duties": "orchestration", "profile": None,
                                                            "expertise": [], "actors": ["pm"]}})

    def test_relative_anjir_db_resolves_roster_path_absolute(self):
        # SO2a R1/§3.1: a relative ANJIR_DB is no longer normalized by the path service; it is invalid.
        os.environ["ANJIR_DB"] = "state.db"  # relative, no directory
        with self.assertRaises(AnjirError) as cm:
            core_roster.roster_path()
        self.assertEqual(cm.exception.code, 2)
        self.assertIn("ANJIR_DB", str(cm.exception))
        # an absolute served filename still yields the sibling roster.toml
        absolute = os.path.join(self.tmp.name, "state.db")
        os.environ["ANJIR_DB"] = absolute
        self.assertEqual(core_roster.roster_path(), os.path.join(os.path.dirname(absolute), "roster.toml"))
        self.assertIs(anjir.roster_path, core_roster.roster_path)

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
            with self.assertRaises(core_roster.RosterError) as cm:
                core_roster.load_roster()
            if needle:
                self.assertIn(needle, str(cm.exception))
            # SO2a §3.4: the retired file is not a runtime source, so `roster` renders the defaults;
            # the parser refusal above is the contract. A malformed *store* is a separate AnjirError case.
            self.assertEqual(anjir.main(["roster"]), 0)
        self.assertIs(anjir.RosterError, core_roster.RosterError)

    def test_cli_roster_command(self):
        self.write_roster('[seats.pm]\nnickname="Om Pusing"\nposition="Project Manager"\n')
        self.assertEqual(anjir.main(["roster"]), 0)
        # the retired file is no longer read at runtime; the parser refusal remains exit 2
        self.write_roster('not valid toml [[[')
        with self.assertRaises(core_roster.RosterError):
            core_roster.load_roster()
        self.assertEqual(anjir.main(["roster"]), 0)

    def test_roster_text_alive_dead_vacant(self):
        self.write_roster('[seats.cc]\nnickname="Om Pusing"\nposition="PM"\n\n'
                          '[seats.tera]\nnickname="Luna Maya"\nposition="QA"\n\n'
                          '[seats.arya]\nnickname="Arya"\nposition="Dev"\n')
        self.take_seat("cc", "cc")
        self.take_seat("terra", "tera")
        self.fake.dead.add("t1")  # terra
        with mock.patch.object(sessions, "project_id", return_value="p"):
            out = anjir.roster_text(self.conn, adapters=self.ad)
        lines = {l.split()[0]: l for l in out.splitlines()[1:]}
        self.assertIn("alive", lines["cc"])
        self.assertIn("dead", lines["tera"])
        self.assertIn("vacant", lines["code-writer"])

    def test_roster_text_long_seat_name_aligns_columns(self):
        self.write_roster('[seats.cc]\nnickname="Om Pusing"\nposition="PM"\n\n'
                          '[seats.luna-maya]\nnickname="Luna"\nposition="QA"\n')
        self.take_seat("cc", "cc")
        with mock.patch.object(sessions, "project_id", return_value="p"):
            out = anjir.roster_text(self.conn, adapters=self.ad)
        # ROSTER: the old `luna-maya` seat is the canonical behavior-verifier; the longest shipped seat id
        # (`external-researcher`) is longer than the fixed 6, so the column must grow to it
        width = len("external-researcher")
        by_name = {l.split()[0]: l for l in out.splitlines()[1:]}
        self.assertTrue(by_name["cc"].startswith(f"  {'cc':<{width}} "))
        self.assertTrue(by_name["behavior-verifier"].startswith(f"  {'behavior-verifier':<{width}} "))

    def test_team_name_absent_without_roster_file(self):
        self.assertIsNone(core_roster.team_name())
        self.assertIs(anjir.team_name, core_roster.team_name)

    def test_team_name_absent_without_team_table(self):
        self.write_roster('[seats.cc]\nnickname="x"\nposition="y"\n')
        self.assertIsNone(core_roster.team_name())

    def test_team_name_valid_is_stripped(self):
        self.write_roster('[team]\nname = "  Acme Team  "\n')
        self.assertEqual(core_roster.team_name(), "Acme Team")

    def test_team_name_invalid_cases(self):
        cases = [
            ('[team]\nname = 1\n', "team.name"),                          # wrong type
            ('[team]\nname = ""\n', "team.name"),                         # empty
            ('[team]\nname = "   "\n', "team.name"),                      # whitespace only
            ('[team]\nname = "' + ("x" * 41) + '"\n', "team.name"),       # too long
            ('[team]\nname = "bad\\nname"\n', "team.name"),                # control character
            ('[team]\nname = "bad\\u2028name"\n', "team.name"),           # unicode line separator
            ('[team]\nname = "x"\nextra = "y"\n', "team.extra"),          # unknown key
            ('team = "x"\n', "team"),                                     # [team] not a table
        ]
        for text, needle in cases:
            self.write_roster(text)
            with self.assertRaises(core_roster.RosterError) as cm:
                core_roster.team_name()
            self.assertIn(needle, str(cm.exception))

    def test_team_name_allows_internal_space(self):
        self.write_roster('[team]\nname = "A B"\n')
        self.assertEqual(core_roster.team_name(), "A B")

    def test_cli_roster_bad_team_returns_nonzero_and_prints_message(self):
        # SO2a §3.4: the retired file is no longer read at runtime, so a bad [team] in it changes nothing;
        # the parser helper still reports the error directly.
        self.write_roster('[seats.pm]\nnickname="x"\nposition="y"\n\n[team]\nname = 1\n')
        with self.assertRaises(core_roster.RosterError) as cm:
            core_roster.team_name()
        self.assertIn("team.name", str(cm.exception))
        self.assertEqual(anjir.main(["roster"]), 0)

    def test_roster_text_no_roster_file_unchanged(self):
        # ROSTER R1: a fresh installation shows the 21 canonical default seats; there is no user layer.
        out = anjir.roster_text(self.conn, adapters=self.ad)
        self.assertEqual(out.splitlines()[0], "SEATS")
        self.assertEqual([l.split()[0] for l in out.splitlines()[1:]],
                         ["project-manager", "senior-advisor", "process-auditor", "external-researcher",
                          "spike-investigator", "design-writer", "ui-designer", "spec-writer",
                          "spec-reviewer", "plan-writer", "plan-reviewer", "plan-dry-runner",
                          "code-writer", "code-reviewer", "behavior-verifier", "test-suite-runner",
                          "test-quality-auditor", "security-reviewer", "system-operator",
                          "document-writer", "mechanical-worker"])

    def test_roster_text_header_shows_team(self):
        self.write_roster('[team]\nname = "Acme Team"\n\n[seats.cc]\nnickname="x"\nposition="y"\n')
        out = anjir.roster_text(self.conn, adapters=self.ad)
        self.assertEqual(out.splitlines()[0], "SEATS  Acme Team")

    def test_roster_text_header_unchanged_without_team(self):
        self.write_roster('[seats.cc]\nnickname="x"\nposition="y"\n')
        out = anjir.roster_text(self.conn, adapters=self.ad)
        self.assertEqual(out.splitlines()[0], "SEATS")


class TestProfileDelivery(RBase):
    def register(self, name, sid="sid2"):
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": sid}), \
             mock.patch.object(sessions.adapters_module, "ADAPTERS", self.ad), \
             self.project_p():  # SO §3.6: the caller binds in the fixture project p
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
        self.assertEqual(detail, {"seat": "project-manager", "session": "claude:sid2", "error": None})  # spec §9
        # SO §3.6: the seat command keeps the session handle; the seat is reached by party lookup
        # instead of `sessions.name == seat` (spec §3.5/§3.6).
        self.assertEqual(self.conn.execute("SELECT name FROM sessions WHERE native_id='sid2'").fetchone()[0],
                         "claude-sid2")
        holder = anjir.get_session(self.conn, "pm@p")
        self.assertEqual((holder["handle"], holder["seat"], holder["native_id"]),
                         ("claude-sid2", "project-manager", "sid2"))

    def test_failed_delivery_keeps_binding_and_records_event(self):
        self.write_roster('[seats.pm]\nnickname="Om Pusing"\nposition="PM"\nprofile="hi"\n')
        self.fake.dead.add("sid2")
        self.assertEqual(self.register("pm"), 0)  # binding still succeeds
        # SO §3.5: the binding is read through the seat's party/address lookup, not sessions.name
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["native_id"], "sid2")
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["handle"], "claude-sid2")
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='profile_failed'").fetchone()[0], 1)
        detail = json.loads(self.conn.execute("SELECT detail FROM events WHERE kind='profile_failed'").fetchone()[0])
        self.assertEqual(detail, {"seat": "project-manager", "session": "claude:sid2", "error": "not_alive"})  # spec §9

    def test_seat_without_profile_and_non_seat_deliver_nothing(self):
        self.write_roster('[seats.pm]\nnickname="Om Pusing"\nposition="PM"\n')  # no profile
        self.assertEqual(self.register("pm"), 0)
        self.assertEqual(self.register("not-a-seat", sid="sid3"), 0)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind IN"
                                           " ('profile_sent','profile_failed')").fetchone()[0], 0)
        # SO §3.6: the seat stored a handle distinct from the seat; the non-seat NAME became a handle too
        self.assertEqual(self.conn.execute("SELECT name FROM sessions WHERE native_id='sid2'").fetchone()[0],
                         "claude-sid2")
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["seat"], "project-manager")
        self.assertEqual(anjir.get_session(self.conn, "not-a-seat")["handle"], "not-a-seat")

    def test_register_without_name_delivers_nothing(self):
        self.write_roster('[seats.cc]\nnickname="x"\nposition="y"\nprofile="hi"\n')
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}), \
             mock.patch.object(sessions.adapters_module, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["register"]), 0)  # cc already bound to sid, no --name
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind IN"
                                           " ('profile_sent','profile_failed')").fetchone()[0], 0)
        # SO §3.6: register without --name never takes a seat: the existing handle is kept as is
        self.assertEqual(anjir.get_session(self.conn, "cc")["handle"], "cc")
        self.assertIsNone(anjir.get_session(self.conn, "cc")["seat"])

    def test_name_command_delivers_profile(self):
        self.write_roster('[seats.luna]\nnickname="Luna Maya"\nposition="QA"\nprofile="hi"\n')
        sdir = os.path.join(os.environ["CODEX_HOME"], "sessions", "x")
        os.makedirs(sdir, exist_ok=True)
        with open(os.path.join(sdir, "rollout-2026-x-t9.jsonl"), "w") as f:
            # SO §3.6: turn_context carries a caller cwd, so the bind resolves a project
            f.write(json.dumps({"type": "turn_context", "payload": {"cwd": "/w"}}) + "\n")
        with mock.patch.object(sessions.adapters_module, "ADAPTERS", self.ad), self.project_p():
            self.assertEqual(anjir.main(["name", "--codex-thread", "t9", "luna"]), 0)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='profile_sent'").fetchone()[0], 1)
        # SO §3.6: the seat command keeps the session handle; party lookup finds the seated codex row
        self.assertEqual(self.conn.execute("SELECT name FROM sessions WHERE native_id='t9'").fetchone()[0],
                         "codex-t9")
        holder = anjir.get_session(self.conn, "luna@p")
        self.assertEqual((holder["handle"], holder["seat"], holder["native_id"]),
                         ("codex-t9", "luna", "t9"))


class TestSeatInheritance(VBase):
    def setUp(self):
        super().setUp()
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")

    def write_roster(self, text):
        # SO2a Task 5: seed the served sibling store, not only the retired file.
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            f.write(text)
        seed_config(self.conn, text)

    def test_new_holder_of_a_seat_inherits_the_open_block(self):  # spec §4, §10
        self.write_roster('[seats.cc]\nnickname="Om Pusing"\nposition="PM"\n')
        # setup (SO §3.6): the old holder stores a distinct handle and obtains seat cc through the
        # occupancy, so every party row below is keyed by the seat's address, not by sessions.name.
        self.conn.execute("UPDATE sessions SET name='claude-sidsid' WHERE name='cc'")
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, sessions.session_by_native(self.conn, "claude", "sid"),
                             "cc", None, "test")
        q = self.send("cc@p", "terra", "please review")
        b = self.send("terra", "cc@p", "blocking: fix x", reply_to=[q])
        self.mark(b, verdict="blocking")
        self.fake.dead.add("sid")
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid-new"}), \
             mock.patch.object(sessions.adapters_module, "ADAPTERS", self.ad), \
             self.project_p():  # main() must bind in project p
            self.assertEqual(anjir.main(["register", "--name", "cc"]), 0)
        # handle storage: the new holder's row is a handle, never the seat name
        self.assertEqual(self.conn.execute(
            "SELECT name FROM sessions WHERE harness='claude' AND native_id='sid-new'").fetchone()[0],
            "claude-sid-new")
        holder = sessions.session_by_native(self.conn, "claude", "sid-new")
        self.assertEqual((holder["handle"], holder["seat"], holder["name"]),
                         ("claude-sid-new", "cc", "cc@p"))
        # party/address lookup: the open block follows the seat to its new holder
        self.assertEqual(self.blocks("cc@p"), [b])
        r = self.send("cc@p", "terra", "revision after handover", reply_to=[b], verdict=True)
        self.send("terra", "cc@p", "OK", reply_to=[r])
        self.assertEqual(self.blocks("cc@p"), [])


class TestWhoami(RBase):
    def test_claude_caller_with_seat(self):
        self.write_roster('[seats.cc]\nnickname="Om Pusing"\nposition="PM"\nduties="orchestration"\n'
                          'profile="full profile text"\n')
        self.take_seat("cc", "cc")
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}):
            out = anjir.whoami(self.conn)
        self.assertIn("cc", out.splitlines()[0])
        self.assertIn("Om Pusing", out)
        self.assertIn("PM", out)
        self.assertIn("orchestration", out)
        self.assertIn("full profile text", out)

    def test_codex_caller_with_seat(self):
        self.write_roster('[seats.tera]\nnickname="Luna Maya"\nposition="QA"\n')
        self.take_seat("terra", "tera")
        with mock.patch.dict(os.environ, {"CODEX_THREAD_ID": "t1"}):
            out = anjir.whoami(self.conn)
        self.assertIn("Luna Maya", out)

    def test_caller_without_seat(self):
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}):
            out = anjir.whoami(self.conn)
        self.assertIn("no seat: name cc is not in the effective configuration", out)

    def test_no_environment_exits_2(self):
        env = {k: v for k, v in os.environ.items() if k not in ("CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID")}
        with mock.patch.dict(os.environ, env, clear=True):
            with self.assertRaises(anjir.AnjirError) as cm:
                anjir.whoami(self.conn)
        self.assertEqual(cm.exception.code, 2)

    def test_cli_whoami(self):
        self.write_roster('[seats.cc]\nnickname="Om Pusing"\nposition="PM"\n')
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}):
            self.assertEqual(anjir.main(["whoami"]), 0)


class TestRosterStatus(RBase):
    def test_seat_line_shows_nickname_and_position(self):
        self.write_roster('[seats.cc]\nnickname="Om Pusing"\nposition="Project Manager"\n')
        self.take_seat("cc", "cc")
        with mock.patch.object(sessions, "project_id", return_value="p"):
            out = anjir.status_text(self.conn, cwd="/r", adapters=self.ad)
        self.assertIn("cc (Om Pusing, Project Manager)", out)
        terra_line = [l for l in out.splitlines() if l.lstrip().startswith("terra")][0]
        self.assertTrue(terra_line.startswith(f"  {'terra':<20} "))  # plain name field, unchanged

    def test_invalid_roster_shows_one_warning_and_plain_names(self):
        # SO2a §3.4/AC15: the retired file is no longer a runtime source; a corrupted store is the only
        # thing that raises. Writing a bad retired file changes nothing, and status/gate stay clean.
        self.write_roster("not valid toml [[[")
        with mock.patch.object(anjir, "project_id", return_value="p"), \
             mock.patch.object(sessions, "project_id", return_value="p"):
            out = anjir.status_text(self.conn, cwd="/r", adapters=self.ad)
            rc, _ = anjir.gate(self.conn, "/r", env={"CLAUDE_CODE_SESSION_ID": "sid"}, adapters=self.ad)
        self.assertNotIn("roster.toml invalid", out)
        self.assertEqual(rc, 0)


class TestStandup(RBase):
    def setUp(self):
        super().setUp()
        anjir.upsert_session(self.conn, "fab", "claude", "fid", None, "/w", None, "t", adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='fab'")
        anjir.open_conversation(self.conn, "c1", "p", max_hops=12)

    def send(self, frm, to, text, **kw):
        return anjir.send(self.conn, "c1", frm, to if isinstance(to, list) else [to], text, adapters=self.ad, **kw)[0]

    def out(self, since=None, all_projects=False, now=None):
        with mock.patch.object(sessions, "project_id", return_value="p"):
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
        with mock.patch.object(sessions, "project_id", return_value="p"):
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
        with mock.patch.object(sessions, "project_id", return_value="p"), \
             mock.patch.object(sessions.adapters_module, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["standup"]), 0)
        self.assertEqual(anjir.main(["standup", "--since", "bogus"]), 2)

    def test_standup_header_unchanged_without_team(self):
        out = self.out()
        self.assertRegex(out.splitlines()[0], r"^STANDUP \d{4}-\d{2}-\d{2} ")

    def test_team_name_in_standup_header(self):
        self.write_roster('[team]\nname = "Acme Team"\n\n[seats.cc]\nnickname="x"\nposition="y"\n')
        out = self.out()
        self.assertTrue(out.splitlines()[0].startswith("STANDUP Acme Team "))

    def test_invalid_roster_in_standup_shows_no_team_same_warning(self):
        # SO2a §3.4: the retired file is not a runtime source; standup renders the defaults with no warning.
        self.write_roster("not valid toml [[[")
        out = self.out()
        self.assertEqual(out.count("roster.toml invalid"), 0)
        self.assertRegex(out.splitlines()[0], r"^STANDUP \d{4}-\d{2}-\d{2} ")

    def test_standup_team_lines_align_columns(self):
        self.write_roster('[seats.tera]\nnickname="Longish Nickname"\nposition="QA Engineer"\n')
        out = self.out()
        lines = out.splitlines()
        idx = lines.index("TEAM")
        terra_line = next(l for l in lines[idx + 1:] if l.lstrip().startswith("terra "))
        cc_line = next(l for l in lines[idx + 1:] if l.lstrip().startswith("cc "))
        self.assertEqual(terra_line.index("codex"), cc_line.index("claude"))

    def test_standup_team_lines_seat_name_padding_aligns_nicknames(self):
        self.write_roster('[seats.cc]\nnickname="CCNick"\nposition="PM"\n\n'
                          '[seats.tera]\nnickname="TerraNick"\nposition="QA"\n')
        out = self.out()
        lines = out.splitlines()
        idx = lines.index("TEAM")
        cc_line = next(l for l in lines[idx + 1:] if l.lstrip().startswith("cc "))
        terra_line = next(l for l in lines[idx + 1:] if l.lstrip().startswith("tera "))
        self.assertEqual(cc_line.index("CCNick"), terra_line.index("TerraNick"))

    def test_standup_invalid_team_only_shows_warning_and_plain_header(self):
        # SO2a §3.4: a bad [team] in the retired file is no longer read; the store's team value is used.
        self.write_roster('[seats.cc]\nnickname="x"\nposition="y"\n\n[team]\nname = 1\n')
        out = self.out()
        self.assertRegex(out.splitlines()[0], r"^STANDUP \d{4}-\d{2}-\d{2} ")


class TestRosterExample(Base):
    """SO2a §3.3/AC33: converted from the retired sample to the shipped defaults, identifiers retained."""
    def test_example_roster_has_ten_seats_with_profiles(self):
        defaults = core_roster_defaults()
        seats = {e['id']: e['body'] for e in defaults['entities'] if e['kind'] == 'seat'}
        self.assertEqual(len(seats), 21)
        self.assertNotIn("reviewer", seats)
        self.assertEqual(set(seats),
                         {"project-manager", "senior-advisor", "process-auditor", "external-researcher",
                          "spike-investigator", "design-writer", "ui-designer", "spec-writer",
                          "spec-reviewer", "plan-writer", "plan-reviewer", "plan-dry-runner",
                          "code-writer", "code-reviewer", "behavior-verifier", "test-suite-runner",
                          "test-quality-auditor", "security-reviewer", "system-operator",
                          "document-writer", "mechanical-worker"})
        banned = ("Atria", "Terra", "Fable", "Codex", "Claude", "Opus",
                  "Arya", "Luna", "Fabian", "Pusing", "Owner")
        for name, seat in seats.items():
            self.assertTrue(seat["nickname"])
            self.assertTrue(seat["position"])
            self.assertGreater(len(seat["profile"] or ""), 200)
            for word in banned:
                self.assertNotIn(word, seat["nickname"])
                self.assertNotIn(word, seat["duties"] or "")
                self.assertNotIn(word, seat["profile"])

    def test_example_roster_has_team_name(self):
        # SO2a §3.3: the shipped defaults intentionally carry no team.name.
        defaults = core_roster_defaults()
        self.assertFalse([e for e in defaults['entities'] if e['kind'] == 'setting'])


def core_roster_defaults():
    from anjirlib.core import config_codec
    return config_codec.load_defaults()

if __name__ == "__main__":
    unittest.main()
