"""anjir tests: TestWrap, TestTailLineage, TestSessionStart, TestSessionStartMain (moved verbatim from test_anjir.py, FT)."""
import ast
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
from support import _PoisonAccess, _seat_tag  # noqa: F401  PX8 Task 11 seat-hook poison doubles
import anjirlib.core.adapters as adapters_module
import anjirlib.core.handoffs as handoffs
import anjirlib.core.outbox as core_outbox

class TestWrap(WBase):
    def test_wrap_saves_unkeyed_without_seat_or_lineage(self):
        rc, out, _ = self.run_main(["wrap", "--title", "t1"], body="## State\nx\n")
        self.assertEqual(rc, 0)
        r = self.rows()[-1]
        self.assertEqual((r["key"], r["state"], r["author_name"], r["body"]), (None, "open", "cc", "## State\nx"))
        self.assertIn(f"handoff {r['id']} saved unkeyed: listed for the project", out)

    def test_handoff_key_uses_the_seat_of_helper(self):  # C4 review #8
        with mock.patch.object(handoffs, "_seat_of", return_value="pm") as m:
            key = handoffs._handoff_key(self.conn, "claude", "sid", "somebody")
        m.assert_called_once_with("somebody")
        self.assertEqual(key, "seat:pm")

    def test_wrap_key_is_seat_when_caller_holds_a_seat(self):
        self.roster = {"cc": {"nickname": "C", "position": "P"}}
        self.take_seat("cc", "cc")  # §3.9: the caller holds the address cc@p
        rc, out, _ = self.run_main(["wrap", "--title", "t"], body="b")
        self.assertEqual(self.rows()[-1]["key"], "seat:cc@p")
        self.assertIn("saved for seat cc@p", out)

    def test_wrap_key_is_pane_from_lineage_row(self):
        self.conn.execute("INSERT INTO lineages(key, harness, native_id, transcript, updated_at)"
                          " VALUES('k1','claude','sid',NULL,1)")
        rc, out, _ = self.run_main(["wrap", "--title", "t"], body="b")
        self.assertEqual(self.rows()[-1]["key"], "pane:k1")
        self.assertIn("saved for this pane", out)

    def test_unkeyed_flag_forces_no_key_and_works_outside_a_session(self):
        self.roster = {"cc": {"nickname": "C", "position": "P"}}
        rc, _, _ = self.run_main(["wrap", "--title", "t", "--unkeyed"], body="b")
        self.assertEqual(self.rows()[-1]["key"], None)
        rc, _, _ = self.run_main(["wrap", "--title", "import", "--unkeyed"], body="old", env={})
        self.assertEqual(rc, 0)
        self.assertEqual(self.rows()[-1]["author_harness"], None)

    def test_wrap_outside_a_session_needs_unkeyed(self):
        rc, _, err = self.run_main(["wrap", "--title", "t"], body="b", env={})
        self.assertEqual(rc, 2)
        self.assertIn("wrap runs inside a Claude Code or Codex session", err)

    def test_limits(self):
        for argv, body in ((["wrap"], "b"), (["wrap", "--title", "x" * 81], "b"), (["wrap", "--title", ""], "b"),
                           (["wrap", "--title", "t"], "   "), (["wrap", "--title", "t"], "x" * 8001)):
            self.assertEqual(self.run_main(argv, body=body)[0], 2, argv)
        self.assertEqual(self.rows(), [])
        rc, out, _ = self.run_main(["wrap", "--title", "t"], body="x" * 4500)
        self.assertEqual(rc, 0)
        self.assertIn("warning: 4500 characters; a handoff is injected whole", out)
        self.assertEqual(len(self.rows()[-1]["body"]), 4500)

    def test_title_with_newline_is_refused(self):
        with self.assertRaises(anjir.AnjirError):
            anjir._check_handoff("a\nb", "body")

    def test_supersede_same_key_and_same_author(self):
        self.roster = {"cc": {"nickname": "C", "position": "P"}}
        h1, _, _ = anjir.write_handoff(self.conn, "claude", "sid", "cc", self.cwd, "one", "b1")
        h2, _, _ = anjir.write_handoff(self.conn, "claude", "sid", "cc", self.cwd, "two", "b2")
        self.roster = {}
        h3, k3, _ = anjir.write_handoff(self.conn, "claude", "sid", "cc", self.cwd, "three", "b3")  # unkeyed now
        st = {r["id"]: r["state"] for r in self.rows()}
        self.assertEqual((st[h1], st[h2], st[h3], k3), ("superseded", "superseded", "open", None))

    def test_one_open_handoff_per_key_is_a_database_rule(self):
        now = time.time()
        ins = ("INSERT INTO handoffs(id, key, title, body, created_at, updated_at) VALUES(?, 'seat:x', 't', 'b', ?, ?)")
        self.conn.execute(ins, ("w-1", now, now))
        with self.assertRaises(sqlite3.IntegrityError):
            self.conn.execute(ins, ("w-2", now, now))

    def test_list_window_and_all(self):
        h1, _, _ = anjir.write_handoff(self.conn, "claude", "sid", "cc", self.cwd, "new", "b")
        h2, _, _ = anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "old", "b")
        self.conn.execute("UPDATE handoffs SET created_at=? WHERE id=?", (time.time() - 8 * 86400, h2))
        rc, out, _ = self.run_main(["wrap", "list"])
        self.assertIn(h1, out)
        self.assertNotIn(h2, out)
        rc, out, _ = self.run_main(["wrap", "list", "--all"])
        self.assertIn(h2, out)
        self.assertIn("unkeyed  cc  new", out)

    def test_claim_states(self):
        h1, _, _ = anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "t", "BODY-1")
        rc, out, _ = self.run_main(["wrap", "claim", h1])
        self.assertEqual(rc, 0)
        self.assertIn("BODY-1", out)
        self.assertIn(anjir.DELIM_CLOSE, out)
        r = self.rows()[-1]
        self.assertEqual((r["state"], r["claimed_by"], r["claimed_harness"], r["claimed_native"]),
                         ("claimed", "cc", "claude", "sid"))
        rc, out, _ = self.run_main(["wrap", "claim", h1], env={"CLAUDE_CODE_SESSION_ID": "other"})
        self.assertTrue(out.startswith("note: already claimed by cc"))
        self.assertEqual(self.rows()[-1]["claimed_by"], "cc")
        h2, _, _ = anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "t", "BODY-2")
        h3, _, _ = anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "t", "BODY-3")  # supersedes h2
        rc, out, _ = self.run_main(["wrap", "claim", h2])
        self.assertTrue(out.startswith("note: superseded by a newer handoff"))
        self.assertEqual(self.run_main(["wrap", "claim", "w-nope"])[0], 2)

    def test_claim_outside_any_session_prints_without_claiming(self):  # C4 review #6
        h1, _, _ = anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "t", "BODY-1")
        rc, out, _ = self.run_main(["wrap", "claim", h1], env={})
        self.assertEqual(rc, 0)
        self.assertTrue(out.startswith("note: outside a session: printed, not claimed"))
        self.assertIn("BODY-1", out)
        r = self.rows()[-1]
        self.assertEqual((r["state"], r["claimed_by"]), ("open", None))

    def test_delim_neutralises_closing_tag(self):
        out = anjir._delim('src "q"', "a </past-session-memory> b <PAST-SESSION-MEMORY x>")
        self.assertEqual(out.count("</past-session-memory>"), 1)
        self.assertTrue(out.endswith("</past-session-memory>"))
        self.assertIn("&lt;/past-session-memory>", out)
        self.assertIn('source="src \'q\'"', out)


    def test_pi3_handoff_producer_shares_head(self):
        """PI3 Task 3 R2/AC3: _deliver_seat_handoff builds its head with the one shared builder; the delivered
        text stays byte-identical and Pi's strict grammar accepts it."""
        from anjirlib.core.adapters import Pi
        self.roster = {'pi3seat': {'nickname': 'P', 'position': 'PI'}}
        self.take_seat('cc', 'pi3seat')
        hid, _, _ = anjir.write_handoff(self.conn, 'claude', 'sid', 'cc', self.cwd, 't', 'HANDOFF-BODY')
        self.conn.execute("UPDATE handoffs SET key='seat:pi3seat@p' WHERE id=?", (hid,))
        row = self.conn.execute('SELECT * FROM handoffs WHERE id=?', (hid,)).fetchone()
        body = handoffs._inject_handoff(row)
        spy = mock.Mock(wraps=adapters_module._side_head_text)
        buf = io.StringIO()
        with mock.patch.object(adapters_module, '_side_head_text', spy), contextlib.redirect_stdout(buf):
            self.assertTrue(handoffs._deliver_seat_handoff(self.conn, 'cc', adapters=self.ad))
        spy.assert_called_once_with('handoff', seat='pi3seat@p')
        delivered = [t for n, t in self.fake.sent if n == 'sid']
        self.assertEqual(len(delivered), 1)
        self.assertEqual(delivered[0], '[anjir handoff seat=pi3seat@p]\n' + body)
        header, head_id = Pi._side_head(delivered[0])
        self.assertEqual(header, '[anjir handoff seat=pi3seat@p] ')
        self.assertRegex(head_id, r'^head:pi3seat@p#m-[0-9a-f]{12}$')
        self.assertEqual(self.conn.execute('SELECT state FROM handoffs WHERE id=?', (hid,)).fetchone()[0],
                         'claimed')
        self.assertIn(f'handoff {hid} for seat pi3seat@p delivered', buf.getvalue())

    def test_n08_seat_handoff_to_pi_delivers(self):
        self.roster = {'pi2seat': {'nickname': 'P', 'position': 'PI'}}
        from test_pi_adapter import _PiInjector
        from anjirlib.core.adapters import Pi
        os.makedirs('.devrun/pi2/s', exist_ok=True)
        root = os.path.relpath(tempfile.mkdtemp(dir='.devrun/pi2/s', prefix='p-'))
        self.addCleanup(shutil.rmtree, root, ignore_errors=True)
        patcher = mock.patch.dict(os.environ, {'ANJIR_PI_HOME': root})
        patcher.start()
        self.addCleanup(patcher.stop)
        nid = 'pi2-native'
        pdir = os.path.join(root, 'pi', nid)
        os.makedirs(pdir)
        try:
            inj = _PiInjector(os.path.join(pdir, 'anjir.sock'))
        except PermissionError:
            self.skipTest('sandbox denies bind')
        self.addCleanup(inj.close)
        with open(os.path.join(pdir, 'facts.json'), 'w') as f:
            json.dump({'schema': 1, 'session_id': nid, 'pid': os.getpid(),
                       'idle': True, 'endpoint': inj.path, 'model': 'prov/mid'}, f)
        self.ad['pi'] = Pi
        anjir.upsert_session(self.conn, 'pip', 'pi', nid, None, '/w', None, 't', adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='pip'")
        self.take_seat('pip', 'pi2seat')
        hid, _, _ = anjir.write_handoff(self.conn, 'claude', 'sid', 'cc', self.cwd, 't', 'HANDOFF-BODY')
        self.conn.execute("UPDATE handoffs SET key='seat:pi2seat@p' WHERE id=?", (hid,))
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
            self.assertTrue(handoffs._deliver_seat_handoff(self.conn, 'pip'))
        got = inj.wait_for(1)
        self.assertEqual(len(got), 1)
        self.assertTrue(got[0]['id'].startswith('head:pi2seat@p#m-'))
        self.assertEqual(got[0]['header'], '[anjir handoff seat=pi2seat@p] ')
        self.assertTrue(got[0]['text'].startswith('[anjir handoff seat=pi2seat@p]'))
        self.assertIn('HANDOFF-BODY', got[0]['text'])
        self.assertEqual(self.conn.execute('SELECT state FROM handoffs WHERE id=?',
                                          (hid,)).fetchone()[0], 'claimed')
        self.assertEqual(self.conn.execute(
            "SELECT COUNT(*) FROM events WHERE kind='handoff_delivery_failed'").fetchone()[0], 0)
        self.assertIn(f'handoff {hid} for seat pi2seat@p delivered', buf.getvalue())


class TestTailLineage(WBase):
    def test_pane_key_shape_and_absence(self):
        env = {"TMUX": "/tmp/s,1,0", "TMUX_PANE": "%1"}
        with mock.patch.object(handoffs, "_tmux_pane", return_value="w:1.0"):
            self.assertEqual(handoffs.pane_key("claude", self.cwd, env),
                             "|".join(["claude", os.path.realpath(self.cwd), "/tmp/s", "w:1.0"]))
            self.assertIsNone(handoffs.pane_key("claude", self.cwd, {}))
        with mock.patch.object(handoffs, "_tmux_pane", side_effect=subprocess.TimeoutExpired("tmux", 2)):
            self.assertIsNone(handoffs.pane_key("claude", self.cwd, env))

    def test_lineage_swap(self):
        self.assertIsNone(anjir.lineage_swap(self.conn, "k", "claude", "s1", "/t1"))
        self.assertIsNone(anjir.lineage_swap(self.conn, "k", "claude", "s1", "/t1"))  # re-fired hook
        pred = anjir.lineage_swap(self.conn, "k", "claude", "s2", "/t2")
        self.assertEqual((pred["native_id"], pred["transcript"]), ("s1", "/t1"))
        self.assertEqual(self.conn.execute("SELECT native_id FROM lineages WHERE key='k'").fetchone()[0], "s2")

    def test_tail_of_claude_predecessor(self):
        path = self.transcript("s1")
        out = anjir.pred_tail({"harness": "claude", "native_id": "s1", "transcript": path})
        self.assertIn("assistant: DONE-MARKER", out)
        self.assertIn("user: please do X", out)
        self.assertTrue(out.startswith('<past-session-memory source="s1.jsonl"'))
        self.assertLessEqual(anjir.tokens(out), anjir.START_TOKENS)

    def test_tail_falls_back_to_transcript_lookup(self):
        self.transcript("s1")
        out = anjir.pred_tail({"harness": "claude", "native_id": "s1", "transcript": None})
        self.assertIn("DONE-MARKER", out)

    def test_tail_refuses_path_outside_root(self):
        outside = os.path.join(self.tmp.name, "s9.jsonl")
        with open(self.transcript("s9")) as src, open(outside, "w") as dst:
            dst.write(src.read())
        self.assertIsNone(anjir.pred_tail({"harness": "claude", "native_id": "zz", "transcript": outside}))

    def test_tail_is_bounded(self):
        path = self.transcript("s1", final="y" * 20000)
        self.assertLessEqual(anjir.tokens(anjir.pred_tail({"harness": "claude", "native_id": "s1",
                                                           "transcript": path})), anjir.START_TOKENS)


class TestSessionStart(WBase):
    ENV = {"TMUX": "/tmp/s,1,0", "TMUX_PANE": "%1"}

    def setUp(self):
        super().setUp()
        p = mock.patch.object(handoffs, "_tmux_pane", return_value="w:1.0")
        p.start()
        self.addCleanup(p.stop)

    def start(self, sid, source="startup", harness="claude", transcript=None, env=None):
        claimed = []
        payload = {"session_id": sid, "cwd": self.cwd, "source": source, "transcript_path": transcript}
        with mock.patch.object(handoffs.adapters_module, "ADAPTERS", self.ad):
            return handoffs.session_start(self.conn, harness, payload, self.ENV if env is None else env, claimed)

    def test_resume_and_compact_inject_nothing_but_claude_still_registers(self):
        self.assertIsNone(self.start("s1", source="resume"))
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM lineages").fetchone()[0], 1)  # C4 review #2
        self.assertIsNone(self.start("s2", source="compact"))
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "s2")["name"], "claude-s2")
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM lineages").fetchone()[0], 1)  # compact: unchanged

    def test_resume_records_the_caller_in_the_lineage(self):  # C4 review #2
        self.assertIsNone(self.start("s1"))
        self.assertIsNone(self.start("s2", source="resume"))
        row = self.conn.execute("SELECT native_id FROM lineages").fetchone()
        self.assertEqual(row["native_id"], "s2")

    def test_rule_a_seat_key_on_clear(self):
        self.roster = {"cc": {"nickname": "C", "position": "P"}}
        self.take_seat("cc", "cc")  # §3.9: cc holds the address cc@p
        hid, _, _ = anjir.write_handoff(self.conn, "claude", "sid", "cc@p", self.cwd, "t", "SEAT-BODY")
        # /clear of cc: new sid, same name (register keeps it by socket; here by explicit name)
        with mock.patch.object(handoffs.sessions, "register_claude", return_value="cc") as register:
            out = self.start("sid-new", source="clear")
        self.assertIn("SEAT-BODY", out)
        self.assertEqual(self.conn.execute("SELECT state FROM handoffs WHERE id=?", (hid,)).fetchone()[0], "claimed")
        # F6: the facade pass-through reaches register_claude with the facade adapter map
        register.assert_called_once_with(self.conn, "sid-new", None, self.cwd, adapters=self.ad)

    def test_rule_a_pane_key(self):
        self.start("s1")
        anjir.write_handoff(self.conn, "claude", "s1", "claude-s1", self.cwd, "t", "PANE-BODY")
        out = self.start("s2")
        self.assertIn("PANE-BODY", out)

    def test_rule_b_predecessors_seat_handoff_reaches_a_plain_session(self):
        self.start("sid")  # cc runs in this pane
        self.roster = {"cc": {"nickname": "C", "position": "P"}}
        self.take_seat("cc", "cc")  # §3.9: cc holds the address cc@p
        anjir.write_handoff(self.conn, "claude", "sid", "cc@p", self.cwd, "t", "CC-SEAT")
        out = self.start("s2")  # a plain session in the same pane
        self.assertIn("CC-SEAT", out)
        self.assertIn("(seat cc@p, by cc@p,", out)

    def test_rule_c_tail_when_predecessor_wrote_nothing(self):
        path = self.transcript("s1")
        self.start("s1", transcript=path)
        out = self.start("s2")
        self.assertIn("assistant: DONE-MARKER", out)

    def test_rule_c_skipped_on_clear(self):
        path = self.transcript("s1")
        self.start("s1", transcript=path)
        self.assertIsNone(self.start("s2", source="clear"))

    def test_rule_c_not_when_predecessor_wrote_a_claimed_handoff(self):
        path = self.transcript("s1")
        self.start("s1", transcript=path)
        hid, _, _ = anjir.write_handoff(self.conn, "claude", "s1", "claude-s1", self.cwd, "t", "B")
        anjir._claim(self.conn, hid, "x", "claude", "x")
        out = self.start("s2")
        self.assertNotIn("DONE-MARKER", out or "")

    def test_rule_c_reinjects_handoff_claimed_by_dead_predecessor_then_tail(self):
        hid, _, _ = anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "t", "HANDED-ON")
        path = self.transcript("s1")
        self.start("s1", transcript=path)
        anjir._claim(self.conn, hid, "claude-s1", "claude", "s1")  # s1 received it, then died without wrap
        out = self.start("s2")
        self.assertLess(out.index("HANDED-ON"), out.index("DONE-MARKER"))  # handoff first, then tail
        r = self.conn.execute("SELECT claimed_native FROM handoffs WHERE id=?", (hid,)).fetchone()
        self.assertEqual(r[0], "s2")
        tail_block = out[out.index("DONE-MARKER"):]
        self.assertLessEqual(anjir.tokens(out[out.rindex("<past-session-memory"):]), anjir.START_TOKENS)
        self.assertIn(anjir.DELIM_CLOSE, tail_block)

    def test_rule_d_lists_open_handoffs(self):
        for i in range(7):
            anjir.write_handoff(self.conn, "codex", f"t{i}", f"x{i}", self.cwd, f"title-{i}", "b")
        out = self.start("s1", env={})
        self.assertIn('source="open handoffs"', out)
        self.assertEqual(sum(f"title-{i}" in out for i in range(7)), 5)
        self.assertIn("Pick one with: anjir wrap claim ID", out)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM handoffs WHERE state='open'").fetchone()[0], 7)

    def test_nothing_at_all(self):
        self.assertIsNone(self.start("s1"))

    def test_refired_hook_has_no_predecessor(self):
        path = self.transcript("s1")
        self.start("s1", transcript=path)
        self.assertIsNone(self.start("s1", transcript=path))

    def test_lost_claim_race_falls_through(self):
        self.start("s1")
        anjir.write_handoff(self.conn, "claude", "s1", "claude-s1", self.cwd, "t", "RACE")
        with mock.patch.object(handoffs, "_claim", return_value=False):
            out = self.start("s2")
        self.assertIn('source="open handoffs"', out)  # rule d shows it, still open

    def test_codex_uses_its_sessions_row_name(self):
        self.roster = {"tera": {"nickname": "T", "position": "QA"}}
        self.take_seat("terra", "tera")  # §3.9: terra holds the address terra@p
        anjir.write_handoff(self.conn, "codex", "t1", "tera@p", self.cwd, "t", "TERRA-SEAT")
        out = self.start("t1", harness="codex")  # a named thread started again (the row exists)
        self.assertIn("TERRA-SEAT", out)

    def test_headless_unattended_never_takes_the_panes_lineage_or_handoff(self):  # C4 hands-on
        self.start("s1")  # s1 is the pane's lineage owner
        anjir.write_handoff(self.conn, "claude", "s1", "claude-s1", self.cwd, "t", "PANE-BODY")
        env = dict(self.ENV, CLAUDE_CODE_SESSION_ATTENDED="0")
        out = self.start("s2", env=env)
        self.assertIsNone(out)
        self.assertEqual(self.conn.execute("SELECT state FROM handoffs WHERE body='PANE-BODY'").fetchone()[0],
                          "open")
        self.assertEqual(self.conn.execute("SELECT native_id FROM lineages").fetchone()[0], "s1")
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "s2")["name"], "claude-s2")

    def test_attended_one_still_injects_the_handoff(self):
        self.start("s1")
        anjir.write_handoff(self.conn, "claude", "s1", "claude-s1", self.cwd, "t", "PANE-BODY")
        env = dict(self.ENV, CLAUDE_CODE_SESSION_ATTENDED="1")
        out = self.start("s2", env=env)
        self.assertIn("PANE-BODY", out)


class TestSessionStartMain(WBase):
    @staticmethod
    def controlled_env(attended="1"):
        """PX2 point 12: one controlled environment for this class, never the ambient attended signal."""
        env = {k: v for k, v in os.environ.items() if k != "CLAUDE_CODE_MESSAGING_SOCKET"}  # never this real socket
        env["CLAUDE_CODE_SESSION_ATTENDED"] = attended
        return env

    def main_(self, payload, attended="1", **patches):
        out = io.StringIO()
        env = self.controlled_env(attended)
        with mock.patch.dict(os.environ, env, clear=True), \
             mock.patch.object(sys, "stdin", io.StringIO(json.dumps(payload))), contextlib.redirect_stdout(out), \
             mock.patch.object(handoffs, "_tmux_pane", return_value=None), \
             mock.patch.object(handoffs, "_handover_checks_callback") as checks:
            for k, v in patches.items():
                stack = mock.patch.object(handoffs, k, v)
                stack.start()
                self.addCleanup(stack.stop)
            rc = anjir.main(["session-start", "claude"])
        return rc, out.getvalue(), checks

    def test_json_shape_and_checks_after_output(self):
        anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "LISTED", "b")  # the list shows titles
        payload = {"session_id": "s1", "cwd": self.cwd, "source": "startup"}
        out = io.StringIO()
        env = self.controlled_env()
        seen = []  # session_start_main swallows a side_effect's own exception, so capture instead of asserting here
        def checked(*a, **k):
            seen.append(out.getvalue())
        with mock.patch.dict(os.environ, env, clear=True), \
             mock.patch.object(sys, "stdin", io.StringIO(json.dumps(payload))), contextlib.redirect_stdout(out), \
             mock.patch.object(handoffs, "_tmux_pane", return_value=None), \
             mock.patch.object(handoffs, "_handover_checks_callback", side_effect=checked) as checks:
            rc = anjir.main(["session-start", "claude"])
        self.assertEqual(rc, 0)
        obj = json.loads(out.getvalue())
        self.assertEqual(obj["hookSpecificOutput"]["hookEventName"], "SessionStart")
        self.assertIn("LISTED", obj["hookSpecificOutput"]["additionalContext"])
        self.assertEqual(checks.call_count, 1)
        self.assertIn("hookSpecificOutput", seen[0])  # C4 review #7: checks ran after the JSON was printed

    def test_exception_prints_nothing_and_exits_0(self):
        rc, out, _ = self.main_({"session_id": "s1", "cwd": self.cwd, "source": "startup"},
                                start_text=mock.Mock(side_effect=RuntimeError("boom")))
        self.assertEqual((rc, out), (0, ""))
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='session_start_failed'")
                         .fetchone()[0], 1)

    def test_bad_payload_prints_nothing(self):
        out = io.StringIO()
        with mock.patch.object(sys, "stdin", io.StringIO("not json")), contextlib.redirect_stdout(out):
            self.assertEqual(anjir.main(["session-start", "codex"]), 0)
        self.assertEqual(out.getvalue(), "")

    def test_timeout_prints_nothing(self):
        def slow(*a, **k):
            time.sleep(3)
            return "LATE"
        rc, out, _ = self.main_({"session_id": "s1", "cwd": self.cwd, "source": "startup"},
                                start_text=slow, SESSION_START_BUDGET=1)
        self.assertEqual((rc, out), (0, ""))

    def test_timeout_is_not_swallowed_by_except_exception(self):
        def swallowing(*a, **k):
            try:
                time.sleep(3)
            except Exception:
                pass
            return "LATE"
        rc, out, _ = self.main_({"session_id": "s1", "cwd": self.cwd, "source": "startup"},
                                start_text=swallowing, SESSION_START_BUDGET=1)
        self.assertEqual((rc, out), (0, ""))

    def test_closed_pipe_on_print_is_swallowed(self):  # C4 review #9
        anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "LISTED", "b")
        with mock.patch("builtins.print", side_effect=OSError("Broken pipe")):
            rc, out, _ = self.main_({"session_id": "s1", "cwd": self.cwd, "source": "startup"})
        self.assertEqual(rc, 0)

    def test_locked_database_returns_fast_and_quietly(self):
        lock = anjir.connect(self.db)
        lock.execute("BEGIN IMMEDIATE")
        self.addCleanup(lock.close)
        t0 = time.time()
        rc, out, _ = self.main_({"session_id": "s1", "cwd": self.cwd, "source": "startup"})
        lock.execute("ROLLBACK")
        self.assertEqual((rc, out), (0, ""))
        self.assertLess(time.time() - t0, 4)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='session_start_failed'")
                         .fetchone()[0], 0)

    def test_failure_after_reclaim_restores_the_predecessor(self):
        hid, _, _ = anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "t", "B")
        anjir.lineage_swap(self.conn, "k", "claude", "s1", None)
        anjir._claim(self.conn, hid, "claude-s1", "claude", "s1")
        with mock.patch.object(handoffs, "pane_key", return_value="k"):
            rc, out, _ = self.main_({"session_id": "s2", "cwd": self.cwd, "source": "startup"},
                                    pred_tail=mock.Mock(side_effect=RuntimeError("after reclaim")))
        self.assertEqual((rc, out), (0, ""))
        r = self.conn.execute("SELECT state, claimed_native FROM handoffs WHERE id=?", (hid,)).fetchone()
        self.assertEqual((r[0], r[1]), ("claimed", "s1"))

    def test_failure_after_claim_reverts_the_claim(self):
        hid, _, _ = anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "t", "B")
        def claim_then_fail(conn, harness, sid, name, cwd, transcript, source, env, claimed):
            anjir._claim(conn, hid, "x", "claude", "s1")
            claimed.append((hid, None, "s1"))  # C4 review #4: (id, prev, self_native)
            raise RuntimeError("after claim")
        rc, out, _ = self.main_({"session_id": "s1", "cwd": self.cwd, "source": "startup"},
                                start_text=claim_then_fail)
        self.assertEqual((rc, out), (0, ""))
        r = self.conn.execute("SELECT state, claimed_by FROM handoffs WHERE id=?", (hid,)).fetchone()
        self.assertEqual((r[0], r[1]), ("open", None))

    def test_a_claim_lost_to_another_claimer_is_not_reverted(self):  # C4 review #4
        hid, _, _ = anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "t", "B")
        def lost_race_then_fail(conn, harness, sid, name, cwd, transcript, source, env, claimed):
            anjir._claim(conn, hid, "someone-else", "claude", "other-native")  # another claimer won first
            claimed.append((hid, None, sid))  # our own attempt is recorded, but it never took effect
            raise RuntimeError("after lost race")
        rc, out, _ = self.main_({"session_id": "s1", "cwd": self.cwd, "source": "startup"},
                                start_text=lost_race_then_fail)
        self.assertEqual((rc, out), (0, ""))
        r = self.conn.execute("SELECT state, claimed_by FROM handoffs WHERE id=?", (hid,)).fetchone()
        self.assertEqual((r[0], r[1]), ("claimed", "someone-else"))

    def test_session_start_controlled_attended_zero(self):
        anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "LISTED", "b")
        rc, out, _ = self.main_({"session_id": "s1", "cwd": self.cwd, "source": "startup"}, attended="0")
        self.assertEqual(rc, 0)
        self.assertEqual(out, "")  # controlled 0 injects nothing, whatever the ambient value was
        self.assertEqual(self.conn.execute("SELECT state FROM handoffs WHERE body='b'").fetchone()[0], "open")
        # PX8 Task 11 (R15/AC12), manual class-(b) M22 carrier: the direct hook's own seat guard. With a
        # nonempty ANJIR_SEAT_RUN the direct caller is a silent, state-free no-op -- poisoned stdin, poisoned
        # connect/bootstrap, poisoned clock/checks, and a handoff left untouched -- while an empty or unset tag
        # still takes the normal path (the attended-0 assertion above).
        for tag, must_suppress in (("r-000000000000", True), ("x", True), ("", False), (None, False)):
            with self.subTest(seat_tag=tag):
                log = []
                # Inside a seat stdin is poison (any read is an access); without the tag a real payload proves
                # the normal path still runs. Either way the deadline, the body and the db seam are recorded.
                stdin = _PoisonAccess(log, "stdin") if must_suppress else io.StringIO(json.dumps(
                    {"session_id": "s1", "cwd": self.cwd, "source": "startup"}))

                @contextlib.contextmanager
                def recording_deadline(seconds):
                    log.append(f"_deadline({seconds})")
                    yield

                with _seat_tag(tag), \
                     mock.patch.object(handoffs, "session_start",
                                       side_effect=lambda *a, **k: log.append("session_start")) as body, \
                     mock.patch.object(handoffs, "_deadline", recording_deadline), \
                     mock.patch.object(handoffs, "_handover_checks_callback",
                                       side_effect=lambda *a, **k: log.append("handover_checks")), \
                     mock.patch.object(handoffs, "db") as fake_db, \
                     contextlib.redirect_stdout(io.StringIO()) as out:
                    rc = handoffs.session_start_main("claude", stdin=stdin, env=dict(os.environ))
                self.assertEqual(rc, 0)
                self.assertEqual(out.getvalue(), "")
                if must_suppress:
                    self.assertEqual(log, [], f"a seat-tagged direct hook touched {log}")
                    fake_db.connect.assert_not_called()
                    body.assert_not_called()
                else:
                    self.assertIn("session_start", log, "without the seat tag the normal path must run")
                    self.assertNotIn("stdin.read", log, "the un-tagged path reads the real payload, not poison")

    def test_session_start_controlled_attended_one(self):
        anjir.write_handoff(self.conn, "codex", "t1", "terra", self.cwd, "LISTED", "b")
        rc, out, _ = self.main_({"session_id": "s1", "cwd": self.cwd, "source": "startup"}, attended="1")
        self.assertEqual(rc, 0)
        self.assertIn("LISTED", json.loads(out)["hookSpecificOutput"]["additionalContext"])

if __name__ == "__main__":
    unittest.main()


F10_NAMES = ("HANDOFF_TITLE_MAX", "HANDOFF_BODY_MAX", "HANDOFF_BODY_WARN", "LIST_DAYS", "LIST_MAX", "DELIM_OPEN",
             "DELIM_CLOSE", "AUTO_KEY", "CODEX_INJECTED_PREFIXES", "START_TOKENS", "START_CHARS", "TMUX_BIN",
             "SESSION_START_BUDGET", "HANDOVER_CHECK_BUDGET", "_delim", "_check_handoff", "_handoff_key",
             "write_handoff", "_key_label", "_saved_text", "open_handoffs", "_age", "_list_lines", "_handoff_source",
             "_inject_handoff", "_claim", "claim_text", "_seat_of", "_auto_name", "tokens", "_rows", "_cc_chain",
             "cc_messages", "codex_messages", "_inside", "_tail", "_fit", "_tmux_pane", "pane_key", "lineage_swap",
             "pred_tail", "_Timeout", "_raise_timeout", "_deadline", "start_text", "session_start",
             "session_start_main", "_seat_handoff", "_deliver_seat_handoff", "_claim_seat_handoff_text")
# The exact A.4 facade-read allowlist: names a facade function may read as plain aliases until its own slice.
FACADE_READ_ALLOWLIST = {"_auto_name", "_seat_of", "AUTO_KEY", "write_handoff", "_seat_handoff",
                         "_claim_seat_handoff_text"}


def _f10_bound_names(targets):
    found = set()
    for t in targets:
        if isinstance(t, ast.Name):
            found.add(t.id)
        elif isinstance(t, (ast.Tuple, ast.List)):
            found |= _f10_bound_names(t.elts)
    return found


def _f10_attr_targets(targets):
    found = []
    for t in targets:
        if isinstance(t, ast.Attribute) and isinstance(t.value, ast.Name):
            found.append((t.value.id, t.attr))
        elif isinstance(t, (ast.Tuple, ast.List)):
            found += _f10_attr_targets(t.elts)
    return found


def _f10_module_bindings(stmts):
    """Top-level bindings incl. nested try/if bodies, never new scopes."""
    found = []
    for node in stmts:
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            found.append((node, {node.name}))
        elif isinstance(node, ast.Assign):
            found.append((node, _f10_bound_names(node.targets)))
        elif isinstance(node, ast.AnnAssign) and node.value is not None:
            found.append((node, _f10_bound_names([node.target])))
        elif isinstance(node, ast.Try):
            for sub in (node.body, node.orelse, node.finalbody):
                found += _f10_module_bindings(sub)
            for handler in node.handlers:
                found += _f10_module_bindings(handler.body)
        elif isinstance(node, ast.If):
            found += _f10_module_bindings(node.body)
            found += _f10_module_bindings(node.orelse)
    return found


def _f10_enclosing(tree, target):
    """The name of the innermost FunctionDef/AsyncFunctionDef containing TARGET, or None."""
    found = None
    for node in ast.walk(tree):
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            for child in ast.walk(node):
                if child is target:
                    found = node.name
    return found


class TestHandoffsStructural(WBase):
    """F10 structural proofs: facade identity, import direction and the one-way callback seam, whole-suite
    patch classification, and the real facade adapter/deferred-alias routes (spec §2/§3)."""

    def test_f10_facade_identity_and_callback_definition_exception(self):
        """Every moved name is the identical object in facade and core, with no facade definition or assignment.

        F11 moved `_handover_checks_safely` into `anjirlib.core.handover`; the facade name is now a plain
        identity alias to it, and core binds `handoffs._handover_checks_callback` to that same object. There is
        no facade definition left, so every name here must be a facade alias with no facade binding.

        Mutations: restore `def claim_text` in anjir.py, or assign `anjir.AUTO_KEY = ...` -> this must fail.
        """
        for name in F10_NAMES:
            with self.subTest(name=name):
                self.assertIs(getattr(anjir, name), getattr(handoffs, name))
        moved = set(F10_NAMES)
        for node, names in _f10_module_bindings(ast.parse(open(anjir.__file__).read(), anjir.__file__).body):
            clash = sorted(names & moved)
            with self.subTest(node=getattr(node, "name", type(node).__name__)):
                self.assertEqual(clash, [], f"anjir.py redefines moved name(s): {clash}")
        # the callback seam is new, not moved: the facade keeps its own definition and the core its wrapper.
        self.assertIsNot(anjir._handover_checks_safely, handoffs._handover_checks_safely)
        self.assertIs(handoffs._handover_checks_callback, anjir._handover_checks_safely)

    def test_f10_import_and_callback_binding(self):
        """handoffs imports only stdlib plus its four core collaborators, and its callback is read at call time.

        Mutations: add `import anjir` to handoffs.py; bypass the wrapper (drop the RuntimeError guard);
        capture the callback at definition time -> this must fail.
        """
        allowed = {"anjirlib.core.adapters", "anjirlib.core.db", "anjirlib.core.errors", "anjirlib.core.roster",
                   "anjirlib.core.sessions", "anjirlib.core.seat_names"}
        with open(handoffs.__file__) as f:
            tree = ast.parse(f.read(), handoffs.__file__)
        for node in ast.walk(tree):
            mods = ([a.name for a in node.names] if isinstance(node, ast.Import)
                    else ([node.module or ""] if isinstance(node, ast.ImportFrom) else []))
            for mod in mods:
                root = mod.split(".")[0]
                with self.subTest(import_=mod):
                    self.assertIn(root, sys.stdlib_module_names | {"anjirlib"}, f"non-stdlib import: {mod}")
                    if root == "anjirlib":
                        self.assertIn(mod, allowed, f"forbidden core import: {mod}")
                    self.assertNotEqual(root, "anjir", "handoffs must not import the facade")
        # setUp snapshots the binding and restores it, so the other tests keep the facade callback.
        saved = handoffs._handover_checks_callback
        self.addCleanup(handoffs._bind_handover_checks, saved)
        # unbound: a deterministic RuntimeError that names the binding, never a facade fallback.
        handoffs._bind_handover_checks(None)
        with self.assertRaises(RuntimeError) as cm:
            handoffs._handover_checks_safely(self.conn)
        self.assertIn("handover_checks", str(cm.exception))
        # late: the wrapper forwards conn/adapters/now to whatever the callback is *now*.
        seen = []
        handoffs._bind_handover_checks(lambda conn, adapters, now: seen.append((conn, adapters, now)))
        marker = object()
        handoffs._handover_checks_safely(self.conn, marker, 12.5)
        self.assertEqual(seen, [(self.conn, marker, 12.5)])

    def test_f10_patch_target_scan(self):
        """Whole-suite scan of every patch/rebind of the 50 names plus the callback seam.

        Only the exact A.4 facade-read allowlist may still name a moved name on the facade; `anjir.load_roster`,
        the F11 facade alias `anjir._handover_checks_safely` and unrelated `anjir.ADAPTERS` collaborators are out
        of scope. Mutations: target-side tuple/list facade assignment, a dynamic facade patch receiver,
        `mock.patch.object(anjir, "_seat_of", ...)`, a string-form `mock.patch("anjir._seat_of", ...)`,
        `setattr(anjir, "_seat_of", None)`, `mock.patch(target="anjir._seat_of")`,
        `mock.patch.multiple(anjir, _seat_of=None)`, or `for n in ["_seat_of"]: mock.patch(f"anjir.{n}")`
        -> each must fail. Import aliases (`patch as p`) are out of scope.
        """
        watch = set(F10_NAMES) | {"_handover_checks_callback"}
        test_dir = os.path.dirname(os.path.abspath(__file__))
        facade_hits = set()   # (file, enclosing test, name) still patched/rebound on the facade
        wrong_core = {}    # enclosing -> set of names patched on a non-handoffs core module
        dynamic_receivers = {}   # function name -> facade/core module receiving a dynamic target
        call_kwargs = {}   # function name -> set of literal keyword names passed at its call sites
        literal_iters = {}   # function name -> set of string literals iterated/patch-targeted dynamically
        files = ["support.py"] + sorted(f for f in os.listdir(test_dir)
                                        if f.startswith("test_") and f.endswith(".py"))
        trees = {}
        for fname in files:
            path = os.path.join(test_dir, fname)
            with open(path) as f:
                trees[fname] = ast.parse(f.read(), path)
        for fname, tree in trees.items():
            # call sites: literal keyword names and literals iterated in loops (the keyword-map form).
            for node in ast.walk(tree):
                if isinstance(node, ast.Call):
                    fn = node.func
                    callee = fn.attr if isinstance(fn, ast.Attribute) else (fn.id if isinstance(fn, ast.Name) else None)
                    if callee:
                        for kw in node.keywords:
                            if kw.arg:
                                call_kwargs.setdefault(callee, set()).add(kw.arg)
                if isinstance(node, ast.For):
                    lits = {e.value for e in ast.walk(node.iter)
                            if isinstance(e, ast.Constant) and isinstance(e.value, str)}
                    if lits:
                        literal_iters.setdefault(fname, set()).update(lits)
            for node in ast.walk(tree):
                if isinstance(node, ast.Call):
                    fn = node.func
                    attr = fn.attr if isinstance(fn, ast.Attribute) else None
                    if attr == "object" and len(node.args) >= 2:
                        mod = node.args[0]
                        receiver = mod.id if isinstance(mod, ast.Name) else None
                        tgt = node.args[1]
                        if isinstance(tgt, ast.Constant) and isinstance(tgt.value, str):
                            name = tgt.value
                            if name in watch and receiver == "anjir":
                                facade_hits.add((fname, _f10_enclosing(tree, node), name))
                            elif name in watch and receiver not in (None, "anjir", "handoffs", "core_handoffs"):
                                wrong_core.setdefault(fname, set()).add(name)
                        elif receiver in ("anjir", "handoffs", "core_handoffs"):
                            # a dynamic target: only a violation when the enclosing test really drives an
                            # F10 name through it (literal keyword at the call site or an iterated literal).
                            enclosing = _f10_enclosing(tree, node)
                            names = call_kwargs.get(enclosing, set()) | literal_iters.get(fname, set())
                            if names & watch:
                                dynamic_receivers.setdefault(f"{fname}::{enclosing}", set()).add(receiver)
                    # string-form patches: mock.patch("anjir.<n>", ...) / patch("<module>.<n>").
                    # Also covers the `target=` keyword and the `patch.multiple` keyword-map form.
                    is_patch = attr == "patch" or (isinstance(fn, ast.Name) and fn.id == "patch")
                    is_multiple = attr == "multiple" and bool(node.args) \
                        and isinstance(node.args[0], ast.Name) and node.args[0].id == "anjir"
                    if is_patch or is_multiple:
                        string_args = [a for a in node.args
                                       if isinstance(a, ast.Constant) and isinstance(a.value, str)]
                        for kw in node.keywords:
                            if kw.arg == "target" and isinstance(kw.value, ast.Constant) \
                                    and isinstance(kw.value.value, str):
                                string_args.append(kw.value)
                        for arg in string_args:
                            if "." not in arg.value:
                                continue
                            mod, _, name = arg.value.rpartition(".")
                            if name not in watch:
                                continue
                            if mod == "anjir":
                                facade_hits.add((fname, _f10_enclosing(tree, node), name))
                            elif mod != "anjirlib.core.handoffs":
                                wrong_core.setdefault(fname, set()).add(name)
                        # patch.multiple(anjir, <n>=...) rebinds each watched keyword name on the facade.
                        if is_multiple:
                            for kw in node.keywords:
                                if kw.arg in watch:
                                    facade_hits.add((fname, _f10_enclosing(tree, node), kw.arg))
                        # dynamic string patch: a JoinedStr/BinOp whose first constant part is "anjir." is a
                        # dynamic facade target, recorded only when the enclosing test drives a moved name
                        # (same rule as the `.object` branch).
                        if is_patch:
                            for arg in node.args:
                                head = None
                                if isinstance(arg, ast.JoinedStr) and arg.values \
                                        and isinstance(arg.values[0], ast.Constant) \
                                        and isinstance(arg.values[0].value, str):
                                    head = arg.values[0].value
                                elif isinstance(arg, ast.BinOp) and isinstance(arg.left, ast.Constant) \
                                        and isinstance(arg.left.value, str):
                                    head = arg.left.value
                                if head is not None and head.startswith("anjir."):
                                    enclosing = _f10_enclosing(tree, node)
                                    names = call_kwargs.get(enclosing, set()) | literal_iters.get(fname, set())
                                    if names & watch:
                                        dynamic_receivers.setdefault(f"{fname}::{enclosing}", set()).add("anjir")
                    # setattr(anjir, "<n>", ...) rebinds a moved name on the facade.
                    if isinstance(fn, ast.Name) and fn.id == "setattr" and len(node.args) >= 2:
                        recv, tgt = node.args[0], node.args[1]
                        if isinstance(recv, ast.Name) and recv.id == "anjir" \
                                and isinstance(tgt, ast.Constant) and isinstance(tgt.value, str) \
                                and tgt.value in watch:
                            facade_hits.add((fname, _f10_enclosing(tree, node), "!" + tgt.value))
                if isinstance(node, (ast.Assign, ast.AnnAssign)):
                    targets = node.targets if isinstance(node, ast.Assign) else [node.target]
                    for receiver, name in _f10_attr_targets(targets):
                        if name in watch and receiver == "anjir":
                            facade_hits.add((fname, _f10_enclosing(tree, node), "!" + name))
        bad_dynamic = {k: v for k, v in dynamic_receivers.items() if "anjir" in v}
        self.assertEqual(bad_dynamic, {},
                         f"dynamic patch of an F10 name on the facade: {bad_dynamic}")
        self.assertEqual(wrong_core, {}, f"moved name patched off its core module: {wrong_core}")
        # a reached moved-SUT test must route to core.handoffs: F9 moved the drain and thread helper into
        # core.outbox, so no facade patch or facade read of a moved name may remain (both allowlists empty).
        allowed_facade_patches = set()
        self.assertEqual(facade_hits - allowed_facade_patches, set(),
                         f"moved name patched on the facade: {facade_hits - allowed_facade_patches}")
        # the facade reads no moved name at all: the drain and thread helper now live in core.outbox and
        # reach their collaborators through the `handoffs` module (proved in the route test below).
        allowed_reads = set()
        with open(anjir.__file__) as f:
            ftree = ast.parse(f.read(), anjir.__file__)
        reads = set()
        for fn in [n for n in ast.walk(ftree) if isinstance(n, ast.FunctionDef)]:
            for n in ast.walk(fn):
                if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Load) and n.id in set(F10_NAMES):
                    reads.add((fn.name, n.id))
        self.assertEqual(reads, allowed_reads, f"unexpected facade reads of moved names: {reads}")

    def test_f10_facade_and_f9_core_routes(self):
        """The real facade `register --name` and `session_start_main` routes, plus F9's core drain/thread helpers.

        F9 moved `_drain_outbox` and `_thread_may_use` into `anjirlib.core.outbox`; they reach the moved
        handoffs names through the `handoffs` module (no facade read, no bare name, no from-import capture).
        Mutations: drop the facade `adapters=ADAPTERS` keyword; remove the wrapper call from the moved
        `session_start_main`; add a `handoffs.claim_text` read to the drain, or replace `handoffs._seat_of`
        with a from-imported `_seat_of` -> each must fail this test.
        """
        # 1. facade register --name passes the facade adapter map into the moved delivery helper.
        self.roster = {"pm": {"nickname": "P", "position": "PM"}}
        hid, _, _ = handoffs.write_handoff(self.conn, "claude", "sid", "pm@p", self.cwd, "t", "ROUTE-BODY")
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}), \
             mock.patch.object(handoffs.adapters_module, "ADAPTERS", self.ad), \
             mock.patch.object(handoffs, "_deliver_seat_handoff",
                               wraps=handoffs._deliver_seat_handoff) as spy, \
             contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(anjir.main(["register", "--name", "pm"]), 0)
        self.assertTrue(spy.called)
        self.assertIs(spy.call_args.kwargs["adapters"], self.ad)
        self.assertEqual(self.conn.execute("SELECT state FROM handoffs WHERE id=?", (hid,)).fetchone()[0], "claimed")
        # 2. the moved session_start_main calls the wrapper, which reads the binding at call time.
        calls = []
        self.addCleanup(handoffs._bind_handover_checks, handoffs._handover_checks_callback)
        handoffs._bind_handover_checks(lambda conn, adapters=None, now=None: calls.append(conn))
        payload = json.dumps({"session_id": "sid", "cwd": self.cwd, "source": "startup"})
        with mock.patch.object(sys, "stdin", io.StringIO(payload)), contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(anjir.session_start_main("claude"), 0)
        self.assertTrue(calls, "the moved session_start_main must call the bound handover-checks wrapper")
        # 2b. SO2a Fix 9 (finding 2): the hook's own connection is closed after every consumer is done with it
        # (`_handover_checks_safely` and the checkpoint) and before it returns; the wrapper still sees it open.
        real_connect = handoffs.db.connect
        opened = []

        def fresh_connect(*args, **kwargs):
            conn = real_connect(*args, **kwargs)
            opened.append(conn)
            return conn

        seen_open = []
        handoffs._bind_handover_checks(
            lambda conn, adapters=None, now=None: seen_open.append(conn.execute("SELECT 1").fetchone()[0]))
        with mock.patch.object(sys, "stdin", io.StringIO(payload)), \
             mock.patch.object(handoffs.db, "connect", side_effect=fresh_connect), \
             contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(anjir.session_start_main("claude"), 0)
        self.assertEqual(len(opened), 1, "session_start_main must open exactly one connection")
        self.assertEqual(seen_open, [1], "the handover checks must run while the connection is still open")
        with self.assertRaises(sqlite3.ProgrammingError):
            opened[0].execute("SELECT 1")  # closed before session_start_main returned
        # 3. F9's core thread helper reads `handoffs._auto_name` through the owner module, at call time.
        with mock.patch.object(handoffs, "_auto_name", return_value="codex-thread") as alias:
            self.assertTrue(core_outbox._thread_may_use(self.conn, "t1", "codex-thread", "terra"))
        alias.assert_called_once_with("codex", "t1")
        # 4. F9's core drain reads only handoffs.AUTO_KEY/_seat_of/write_handoff; no other moved name.
        drain = self._core_node("_drain_outbox")
        thread_fn = self._core_node("_thread_may_use")
        self.assertEqual(self._handoffs_attrs(drain), {"AUTO_KEY", "_seat_of", "write_handoff"},
                         "core drain must reach exactly these handoffs attributes")
        self.assertEqual(self._handoffs_attrs(thread_fn), {"_auto_name"},
                         "core thread helper must reach exactly handoffs._auto_name")
        for node, label in ((drain, "_drain_outbox"), (thread_fn, "_thread_may_use")):
            bare = {n.id for n in ast.walk(node)
                    if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Load) and n.id in set(F10_NAMES)}
            self.assertEqual(bare, set(), f"core {label} reads a moved name as a bare Name: {bare}")

    @staticmethod
    def _handoffs_attrs(node):
        return {n.attr for n in ast.walk(node)
                if isinstance(n, ast.Attribute) and isinstance(n.value, ast.Name) and n.value.id == "handoffs"}

    @staticmethod
    def _core_node(name):
        tree = ast.parse(open(core_outbox.__file__).read(), core_outbox.__file__)
        return next(n for n in tree.body if isinstance(n, ast.FunctionDef) and n.name == name)
