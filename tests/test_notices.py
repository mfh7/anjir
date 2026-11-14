"""anjir tests: TestNotices, TestCodexSeen, TestWatcher, TestB2aReviewFixes (moved verbatim from test_anjir.py, FT)."""
import ast
import importlib.util
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
import anjirlib.core.notices as core_notices
import anjirlib.core.adapters as adapters_module
import anjirlib.core.send as core_send
import anjirlib.core.db as core_db
import anjirlib.core.outbox as core_outbox
import anjirlib.core.handover as core_handover
import anjirlib.core.sessions as sessions

class TestNotices(Base):
    def setUp(self):
        super().setUp()
        self.logdir = os.path.join(self.tmp.name, "logs"); os.makedirs(self.logdir)
        self.fake = FakeLog(self.logdir)
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("fab", "claude", "fid"), ("terra", "codex", "t1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        anjir.open_conversation(self.conn, "c1", "p")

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
        self.assertNotIn(nid, [m["msg_id"] for m in anjir.open_messages(self.conn, "cc")])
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

    def test_pi3_notice_producers_share_head(self):
        """PI3 Task 3 R2/AC3: the real notice producers (flush_notices and waive) build their head with
        the one shared builder, and the emitted text stays byte-identical."""
        spy = mock.Mock(wraps=adapters_module._side_head_text)
        with mock.patch.object(adapters_module, "_side_head_text", spy):
            mid, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q", adapters=self.ad)
            hops = anjir.get_conv(self.conn, "c1")["hops_used"]
            self.seen_by("fid", mid)
            nid = self.run_once()
        self.assertIsNotNone(nid)
        spy.assert_called_once_with("notice", msg_id=nid, target="cc")
        [text] = self.notices_to("sid")
        self.assertTrue(text.startswith(
            f"[anjir notice msg_id={nid} to=cc]\nanjir: state of requests you are waiting on."), text)
        row = self.conn.execute("SELECT * FROM messages WHERE msg_id=?", (nid,)).fetchone()
        self.assertEqual((row["kind"], row["status"], row["hop"]), ("notice", "sent", None))
        self.assertEqual(anjir.get_conv(self.conn, "c1")["hops_used"], hops)
        spy.reset_mock()
        mid2, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q2", adapters=self.ad)
        self.conn.execute("UPDATE messages SET asks_verdict=1 WHERE msg_id=?", (mid2,))
        with mock.patch.object(adapters_module, "_side_head_text", spy):
            self.assertEqual(core_notices.waive(self.conn, mid2, "done", adapters=self.ad, by_user=True,
                                                isatty=True, env={}), ["fab"])
        spy.assert_called_once()
        args, kwargs = spy.call_args
        self.assertEqual(args, ("notice",))
        newid = kwargs["msg_id"]
        self.assertEqual(set(kwargs), {"msg_id", "target"})
        self.assertEqual(kwargs["target"], "fab")
        self.assertRegex(newid, r"^m-[0-9a-f]{12}$")
        self.assertEqual([t for n, t in self.fake.sent if n == "fid" and t.startswith("[anjir notice")], [
            f"[anjir notice msg_id={newid} to=fab]\nanjir: information only; do not reply.\n\n"
            f"the user waived your verdict on {mid2}: done"])

    def test_n03_flush_to_pi_sends_notice(self):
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
        mid, _ = anjir.send(self.conn, 'c1', 'pip', ['cc'], 'q', adapters=self.ad)
        hops = anjir.get_conv(self.conn, 'c1')['hops_used']
        self.seen_by('sid', mid)
        [m] = anjir.open_messages(self.conn, 'pip')
        self.assertEqual(anjir.conditions(self.conn, m, time.time(), self.ad, with_seen=True),
                         ['seen, no reply'])
        now = time.time()
        nid = self.run_once(sender='pip', now=now)
        self.assertIsNotNone(nid)
        row = self.conn.execute('SELECT * FROM messages WHERE msg_id=?', (nid,)).fetchone()
        self.assertEqual((row['sender'], row['kind'], row['expects_reply'], row['status'],
                          row['hop'], row['recipient']), ('anjir', 'notice', 0, 'sent', None, 'pip'))
        got = inj.wait_for(1)
        self.assertEqual(len(got), 1)
        self.assertEqual(got[0]['id'], nid)
        self.assertEqual(got[0]['header'], f'[anjir notice msg_id={nid} to=pip] ')
        self.assertTrue(got[0]['text'].startswith(f'[anjir notice msg_id={nid} to=pip]'))
        self.assertIn(f'{mid} c1 cc: seen, no reply', got[0]['text'])
        tracked = self.conn.execute("SELECT * FROM notices WHERE msg_id=? AND recipient='cc'",
                                    (mid,)).fetchone()
        self.assertEqual((tracked['notice_msg_id'], tracked['sent_at']), (nid, now))
        self.assertEqual(anjir.get_conv(self.conn, 'c1')['hops_used'], hops)
        self.assertIs(self.ad['pi'], Pi)
        self.assertFalse(any(t.startswith('[anjir notice') for _, t in self.fake.sent))

    def test_n04_flush_to_pi_notices_are_sent_once(self):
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
        mid, _ = anjir.send(self.conn, 'c1', 'pip', ['cc'], 'q1', adapters=self.ad)
        self.seen_by('sid', mid)
        t0 = time.time()
        hops = anjir.get_conv(self.conn, 'c1')['hops_used']
        nid = self.run_once(sender='pip', now=t0)
        self.assertIsNotNone(nid)
        row = self.conn.execute('SELECT status FROM messages WHERE msg_id=?', (nid,)).fetchone()
        self.assertEqual(row['status'], 'sent')
        self.assertEqual(len(inj.wait_for(1)), 1)
        self.assertIsNone(self.run_once(sender='pip', now=t0 + 10))
        m2, _ = anjir.send(self.conn, 'c1', 'pip', ['cc'], 'q2', adapters=self.ad)
        self.seen_by('sid', m2)
        hops2 = anjir.get_conv(self.conn, 'c1')['hops_used']
        self.assertEqual(hops2, hops + 1)
        self.assertIsNone(self.run_once(sender='pip', now=t0 + 60))
        self.assertEqual(len(inj.received()), 1)
        self.assertEqual(anjir.pending_notices(self.conn, 'pip'), 1)
        self.assertEqual(self.conn.execute(
            "SELECT COUNT(*) FROM events WHERE kind='notice_suppressed'").fetchone()[0], 1)
        nid2 = anjir.flush_notices(self.conn, 'pip', self.ad, t0 + 301)
        self.assertIsNotNone(nid2)
        got = inj.wait_for(2)
        self.assertEqual(len(got), 2)
        self.assertEqual([g['id'] for g in got], [nid, nid2])
        self.assertIn(f'{m2} c1 cc: seen, no reply', got[1]['text'])
        for mid_, nid_, at_ in ((mid, nid, t0), (m2, nid2, t0 + 301)):
            r = self.conn.execute("SELECT * FROM notices WHERE msg_id=? AND recipient='cc'",
                                  (mid_,)).fetchone()
            self.assertEqual((r['notice_msg_id'], r['sent_at']), (nid_, at_))
        self.assertEqual(anjir.pending_notices(self.conn, 'pip'), 0)
        self.assertEqual(anjir.get_conv(self.conn, 'c1')['hops_used'], hops2)


class TestCodexSeen(Base):
    def setUp(self):
        super().setUp()
        self.work = os.path.join(self.tmp.name, "w"); os.makedirs(self.work)
        self.logdir = os.path.join(self.tmp.name, "logs"); os.makedirs(self.logdir)
        self.fake = FakeCodexLog(self.logdir, started=time.time() - 60)
        self.ad = {"claude": self.fake, "codex": self.fake}
        self.thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"
        self.name = "codex-d6294e240f66"
        original, sessions.project_id = sessions.project_id, lambda cwd: "p"
        self.addCleanup(setattr, sessions, "project_id", original)
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, self.work, None, "t", adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='cc'")
        anjir.open_conversation(self.conn, "c1", "p")
        self.stop()  # registers the Codex session
        self.mid, _ = anjir.send(self.conn, "c1", "cc", [self.name], "q", adapters=self.ad)
        h = anjir.envelope_header("c1", self.mid)
        with open(os.path.join(self.logdir, self.thread + ".jsonl"), "a") as f:
            f.write(jl(x_user(h)))  # no task_complete yet: the Stop hook runs before Codex writes it (hands-on H1)

    def stop(self, msg=""):
        core_outbox.codex_stop(self.conn, {"session_id": self.thread, "turn_id": "u", "cwd": self.work,
                                     "model": "m", "last_assistant_message": msg}, adapters=self.ad)

    def notices(self):
        return [t for n, t in self.fake.sent if n == "sid" and t.startswith("[anjir notice")]

    def test_seen_without_reply_notifies_sender(self):
        self.stop()
        [text] = self.notices()
        self.assertIn(f"{self.mid} c1 {self.name}: seen, no reply", text)

    def test_reply_through_outbox_suppresses_false_seen(self):  # spec §6, Fable B-1
        core_outbox.outbox_write(self.work, "c1", ["cc"], "answer", reply_to=[self.mid], thread=self.thread)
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
        core_outbox.outbox_write(self.work, "c1", ["cc"], "question back", thread=self.thread)
        self.start_watcher.reset_mock()
        self.stop()
        self.start_watcher.assert_any_call(self.name)

    def test_notice_failure_never_breaks_the_stop_hook(self):
        with mock.patch.object(core_notices, "notify_codex_seen", side_effect=RuntimeError("boom")):
            self.stop()
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='notice_error'").fetchone()[0], 1)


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
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        anjir.open_conversation(self.conn, "c1", "p")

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
             mock.patch.object(core_send.adapters_module, "ADAPTERS", self.ad):
            anjir.main(["send", "--conv", "c1", "--to", "fab", "q"])
            anjir.main(["send", "--conv", "c1", "--to", "fab", "--fyi", "note"])
        self.start_watcher.assert_called_once_with("cc")


class TestB2aReviewFixes(Base):
    """Opus review of the B2a branch, 2026-09-24."""
    def setUp(self):
        super().setUp()
        self.logdir = os.path.join(self.tmp.name, "logs"); os.makedirs(self.logdir)
        self.fake = FakeLog(self.logdir)
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("fab", "claude", "fid"), ("terra", "codex", "t1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        anjir.open_conversation(self.conn, "c1", "p")

    def send(self, frm, to, text, **kw):
        return anjir.send(self.conn, "c1", frm, [to], text, adapters=self.ad, **kw)[0]

    def seen_by(self, nid, mid):
        h = anjir.envelope_header("c1", mid)
        with open(os.path.join(self.logdir, nid + ".jsonl"), "a") as f:
            f.write(jl(c_enqueue(h), C_DEQUEUE, c_user(h), C_END))

    def run_once(self, sender="cc", now=None):
        now = now or time.time()
        items = []
        for m in anjir.open_messages(self.conn, sender):
            h = anjir.get_session(self.conn, m["recipient"])["harness"]
            items += [(m, c) for c in anjir.conditions(self.conn, m, now, self.ad, with_seen=h == "claude")]
        anjir.record_notices(self.conn, items)
        return anjir.flush_notices(self.conn, sender, self.ad, now)

    def open_ids(self, sender):
        return [m["msg_id"] for m in anjir.open_messages(self.conn, sender)]

    def test_replies_are_not_tracked_unless_they_have_a_deadline(self):  # review #1
        q = self.send("cc", "fab", "question")
        self.send("fab", "cc", "answer", reply_to=[q])
        self.assertEqual(self.open_ids("fab"), [])
        q2 = self.send("cc", "fab", "question 2")
        r2 = self.send("fab", "cc", "answer, and decide by 5 min", reply_to=[q2], deadline=5)
        self.assertEqual(self.open_ids("fab"), [r2])

    def test_seen_or_dead_notice_closes_the_message(self):  # review #2
        m1 = self.send("cc", "fab", "q1")
        self.seen_by("fid", m1)
        t0 = time.time()
        self.assertIsNotNone(self.run_once(now=t0))
        self.assertEqual(self.open_ids("cc"), [])
        m2 = self.send("cc", "terra", "q2")
        self.fake.dead.add("t1")
        self.assertIsNotNone(self.run_once(now=t0 + 400))
        self.assertEqual(self.open_ids("cc"), [])

    def test_pending_notice_dropped_after_the_answer(self):  # review #3
        m1 = self.send("cc", "fab", "q1")
        self.seen_by("fid", m1)
        t0 = time.time()
        self.run_once(now=t0)
        m2 = self.send("cc", "fab", "q2")
        self.seen_by("fid", m2)
        self.assertIsNone(self.run_once(now=t0 + 60))
        self.assertEqual(anjir.pending_notices(self.conn, "cc"), 1)
        self.send("fab", "cc", "late answer", reply_to=[m2])
        self.assertEqual(anjir.pending_notices(self.conn, "cc"), 0)
        self.assertIsNone(anjir.flush_notices(self.conn, "cc", self.ad, t0 + 301))

    def test_suppressed_event_once_per_window(self):  # review #4
        m1 = self.send("cc", "fab", "q1")
        self.seen_by("fid", m1)
        t0 = time.time()
        self.run_once(now=t0)
        m2 = self.send("cc", "fab", "q2")
        self.seen_by("fid", m2)
        self.run_once(now=t0 + 60)
        self.run_once(now=t0 + 70)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='notice_suppressed'").fetchone()[0], 1)

    def test_flush_keeps_rows_when_the_target_is_gone(self):  # review #6
        m1 = self.send("cc", "fab", "q1")
        self.seen_by("fid", m1)
        anjir.record_notices(self.conn, [(anjir.open_messages(self.conn, "cc")[0], "seen, no reply")])
        self.conn.execute("DELETE FROM sessions WHERE name='cc'")
        self.assertIsNone(anjir.flush_notices(self.conn, "cc", self.ad, time.time()))
        self.assertEqual(anjir.pending_notices(self.conn, "cc"), 1)

    def test_nan_and_inf_deadlines_refused(self):  # review #7
        for d in (float("nan"), float("inf")):
            with self.assertRaises(anjir.AnjirError):
                self.send("cc", "fab", "q", deadline=d)

    def test_notice_failures_show_in_status(self):  # review #5
        self.assertTrue({"notice_failed", "notice_error"} <= set(anjir.UNDELIVERED_EVENTS))


# ---------- F8 structural proofs (spec §6) ----------

# The exact F8 notice/watcher move inventory (spec §2): 16 names.
NOTICE_NAMES = ("NOTICE_SENDER", "NOTICE_RATE", "BUSY_NOTICE_AFTER", "open_messages", "conditions",
                "record_notices", "_pending_rows", "pending_notices", "_deliver_from_anjir", "waive",
                "flush_notices", "_safe", "_wait_for_logs", "watch", "notify_codex_seen", "start_watcher")


def _bound_names(targets):
    """Names bound by Assign/AnnAssign targets, walking Tuple/List elements recursively (F6 helper)."""
    found = set()
    for t in targets:
        if isinstance(t, ast.Name):
            found.add(t.id)
        elif isinstance(t, (ast.Tuple, ast.List)):
            found |= _bound_names(t.elts)
    return found


def _attr_targets(targets):
    """Every `<Name>.<attr>` attribute target, walking Tuple/List elements recursively."""
    found = []
    for t in targets:
        if isinstance(t, ast.Attribute) and isinstance(t.value, ast.Name):
            found.append(t)
        elif isinstance(t, (ast.Tuple, ast.List)):
            found += _attr_targets(t.elts)
    return found


def _dotted(node):
    """The dotted name of a Name/Attribute chain, or None."""
    parts = []
    while isinstance(node, ast.Attribute):
        parts.append(node.attr)
        node = node.value
    if isinstance(node, ast.Name):
        parts.append(node.id)
        return ".".join(reversed(parts))
    return None


def _patch_targets(node):
    """Yield (module, attribute) for every patch target in `node` (mock.patch.object / mock.patch)."""
    fn = node.func
    attr = fn.attr if isinstance(fn, ast.Attribute) else None
    if attr == "object" and len(node.args) >= 2 and isinstance(node.args[1], ast.Constant) \
            and isinstance(node.args[1].value, str):
        mod = _dotted(node.args[0])
        if mod is not None:
            yield mod, node.args[1].value
    if attr == "patch" or (isinstance(fn, ast.Name) and fn.id == "patch"):
        for arg in node.args:
            if isinstance(arg, ast.Constant) and isinstance(arg.value, str) and "." in arg.value:
                mod, _, name = arg.value.rpartition(".")
                yield mod, name


def _module_bindings(path):
    """Yield (node, bound-name-set) for every module-level definition/assignment in `path` (F6 helper)."""
    with open(path) as f:
        tree = ast.parse(f.read(), path)
    found = []
    for node in tree.body:
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            found.append((node, {node.name}))
        elif isinstance(node, ast.Assign):
            found.append((node, _bound_names(node.targets)))
        elif isinstance(node, ast.AnnAssign) and node.value is not None:
            found.append((node, _bound_names([node.target])))
        elif isinstance(node, ast.Try):
            for sub in (node.body, node.orelse, node.finalbody):
                for n in sub:
                    if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                        found.append((n, {n.name}))
                    elif isinstance(n, ast.Assign):
                        found.append((n, _bound_names(n.targets)))
            for handler in node.handlers:
                for n in handler.body:
                    if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                        found.append((n, {n.name}))
                    elif isinstance(n, ast.Assign):
                        found.append((n, _bound_names(n.targets)))
    return found


class _RecordingMap:
    """A real adapters-map double that records use and raises on any unexpected access.

    Indexing and `.get` are explicit; anything else raises, so a test that never reaches the map fails
    loudly instead of leaving a MagicMock that would swallow the call.
    """
    def __init__(self, adapter):
        self.adapter = adapter
        self.indexed = []

    def __getitem__(self, key):
        self.indexed.append(key)
        return self.adapter

    def get(self, key, default=None):
        self.indexed.append(key)
        return self.adapter

    def __contains__(self, key):
        self.indexed.append(key)
        return True


class _RaisingMap:
    """A facade ADAPTERS double that fails on every lookup/use: the core fake must be the one used."""
    def __getitem__(self, key):
        raise AssertionError(f"facade ADAPTERS must not be indexed ({key})")

    def get(self, key, default=None):
        raise AssertionError(f"facade ADAPTERS must not be read ({key})")

    def __contains__(self, key):
        raise AssertionError(f"facade ADAPTERS must not be probed ({key})")


class TestNoticesStructural(unittest.TestCase):
    """F8 structural proofs for the notices/watcher extraction (spec §3, §6).

    Deliberately not a `support.Base` subclass: the shared `notices.start_watcher` patch would hide the
    real spawn and invalidate the identity/spawn controls. It makes its own DB/environment and restores
    every module binding it touches in cleanup.
    """

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.db = os.path.join(self.tmp.name, "state.db")
        env = mock.patch.dict(os.environ, {"ANJIR_DB": self.db, "CLAUDE_HOME": os.path.join(self.tmp.name, "claude"),
                                           "CODEX_HOME": os.path.join(self.tmp.name, "codex")})
        env.start()
        self.addCleanup(env.stop)
        self.conn = anjir.connect(self.db)
        self.addCleanup(self.conn.close)
        # Snapshot the three notice bindings and restore them however the test leaves the module.
        self._saved_bindings = (core_notices._delivery_state_callback, core_notices._handover_checks_callback,
                                core_notices._entry_script)
        self.addCleanup(lambda: (core_notices._bind_delivery_state(self._saved_bindings[0]),
                                 core_notices._bind_handover_checks(self._saved_bindings[1]),
                                 core_notices._bind_entry_script(self._saved_bindings[2])))

    def test_notices_facade_reexports_by_identity_and_has_no_definitions(self):
        """Every moved name is the identical object in the facade and core, with no facade definition/binding.

        Mutation: restore `def flush_notices` or wrap `waive` in anjir.py -> this must fail.
        """
        for name in NOTICE_NAMES:
            with self.subTest(name=name):
                self.assertIs(getattr(anjir, name), getattr(core_notices, name))
        moved = set(NOTICE_NAMES)
        for node, names in _module_bindings(anjir.__file__):
            clash = sorted(names & moved)
            with self.subTest(node=getattr(node, "name", type(node).__name__)):
                self.assertEqual(clash, [], f"anjir.py redefines moved name(s): {clash}")

    def test_notices_import_graph_and_cross_slice_bindings(self):
        """The notices import allowlist, the three stored bindings, and their deterministic unbound errors.

        Mutation: add `import anjir`/`core.send`/`from anjirlib.core.adapters import ADAPTERS`, bind a stale
        callable, remove a bind, or leave the entry script unbound -> this must fail.
        """
        # 1. Exact import allowlist: stdlib plus the named core module aliases, nothing else.
        with open(core_notices.__file__) as f:
            tree = ast.parse(f.read(), core_notices.__file__)
        aliases = {}
        for node in ast.walk(tree):
            if isinstance(node, ast.Import):
                for a in node.names:
                    with self.subTest(import_=a.name):
                        self.assertIn(a.name.split(".")[0], sys.stdlib_module_names | {"anjirlib"})
                    if a.name.startswith("anjirlib."):
                        aliases[a.name] = a.asname
            if isinstance(node, ast.ImportFrom):
                mod = node.module or ""
                with self.subTest(importfrom=mod):
                    self.assertIn(mod.split(".")[0], sys.stdlib_module_names | {"anjirlib"})
                if mod.startswith("anjirlib."):
                    # A `from anjirlib.core.X import name` copy is forbidden except the error class: otherwise a
                    # copied ADAPTERS/NOTICE_* name would slip past the module-alias rule.
                    for a in node.names:
                        with self.subTest(importfrom_name=a.name, module=mod):
                            self.assertEqual(a.name, "AnjirError",
                                             "core names must be reached through module aliases, not copied")
        self.assertEqual(aliases, {"anjirlib.core.adapters": "adapters_module",
                                   "anjirlib.core.db": "db",
                                   "anjirlib.core.envelope": "envelope",
                                   "anjirlib.core.protocol": "protocol",
                                   "anjirlib.core.sessions": "sessions"})
        for forbidden in ("anjir", "anjirlib.core.send", "anjirlib.api", "anjirlib.core.handover",
                          "anjirlib.core.outbox", "anjirlib.core.handoffs", "anjirlib.core.views"):
            with self.subTest(forbidden=forbidden):
                self.assertNotIn(forbidden, aliases)

        # 2. The facade stored the facade delivery/handover callables and the facade entry-script path.
        self.assertIs(core_notices._delivery_state_callback, anjir.delivery_state)
        self.assertIs(core_notices._handover_checks_callback, anjir._handover_checks_safely)
        self.assertEqual(core_notices._entry_script, os.path.realpath(anjir.__file__))
        if importlib.util.find_spec("anjirlib.core.send") is not None:
            # F7-present tree: the facade delivery_state is core.send's identity alias (module-scope import).
            self.assertIs(core_notices._delivery_state_callback, core_send.delivery_state)

        # 3. Each cleared binding raises its named RuntimeError; the entry-script error precedes any spawn work.
        ad = {"claude": Fake(), "codex": Fake()}
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, "/w", None, "t", adapters=ad)
        anjir.open_conversation(self.conn, "c1", None)

        core_notices._bind_delivery_state(None)
        with self.assertRaises(RuntimeError) as cm:
            core_notices._delivery_state(self.conn, {"recipient": "cc", "conv_id": "c1", "msg_id": "m-x",
                                                     "recipient_log_offset": None}, ad)
        self.assertIn("delivery_state", str(cm.exception))
        core_notices._bind_delivery_state(self._saved_bindings[0])

        core_notices._bind_handover_checks(None)
        with mock.patch.object(core_notices.subprocess, "Popen"):
            with self.assertRaises(RuntimeError) as cm:
                core_notices.watch(self.conn, "cc", ad, wait=lambda *a: None, max_loops=1)
        self.assertIn("handover_checks", str(cm.exception))
        core_notices._bind_handover_checks(self._saved_bindings[1])

        core_notices._bind_entry_script(None)
        made, opened = [], []
        with mock.patch.object(core_notices.subprocess, "Popen") as popen, \
             mock.patch.object(core_notices.os, "makedirs", side_effect=lambda *a, **k: made.append(a)), \
             mock.patch.object(core_notices, "open", side_effect=lambda *a, **k: opened.append(a), create=True):
            with self.assertRaises(RuntimeError) as cm:
                core_notices.start_watcher("cc")
        self.assertIn("entry_script", str(cm.exception))
        self.assertEqual(made, [], "the unbound entry-script error must precede os.makedirs")
        self.assertEqual(opened, [], "the unbound entry-script error must precede opening the log")
        self.assertFalse(popen.called)
        core_notices._bind_entry_script(self._saved_bindings[2])

    def test_notices_patch_targets_and_assignment_scanner(self):
        """Whole-suite AST classification: no reached notice SUT is patched/rebound on the facade.

        Mutation: rebind `anjir.NOTICE_RATE`, patch `anjir.flush_notices`, or hide either assignment inside a
        tuple/list target -> this must fail.
        """
        test_dir = os.path.dirname(os.path.abspath(__file__))
        patched = {}   # "file::key" -> set of (module, name)
        assigned = {}  # "file::key" -> set of (module, name)
        files = [os.path.join(test_dir, f) for f in sorted(os.listdir(test_dir))
                 if f.startswith("test_") and f.endswith(".py")]
        files.append(os.path.join(test_dir, "support.py"))
        for path in files:
            fname = os.path.basename(path)
            with open(path) as f:
                tree = ast.parse(f.read(), path)
            for node in ast.walk(tree):
                if isinstance(node, ast.Call):
                    for mod, name in _patch_targets(node):
                        patched.setdefault(f"{fname}::{name}", set()).add((mod, name))
                if isinstance(node, (ast.Assign, ast.AnnAssign)):
                    targets = node.targets if isinstance(node, ast.Assign) else [node.target]
                    for t in _attr_targets(targets):
                        assigned.setdefault(f"{fname}::{t.attr}", set()).add((t.value.id, t.attr))

        moved = set(NOTICE_NAMES)
        # Every moved notice name, `open_messages` included, must be patched on the core module: F9 moved the
        # stop hook's `open_messages` call to `notices.open_messages` and ended the temporary facade route.
        moved_sut = moved
        # No reached moved notice SUT is patched or rebound through the facade.
        for key, hits in {**patched, **assigned}.items():
            fname, _, name = key.partition("::")
            if name not in moved_sut:
                continue
            for mod, _ in hits:
                with self.subTest(key=key, mod=mod):
                    self.assertNotEqual(mod.split(".")[-1], "anjir",
                                        f"moved notice name {name} must not be patched on the facade")

        # The shared fixture patches the core watcher seam by module attribute (not a copied facade alias).
        self.assertIn(("anjirlib.core.notices", "start_watcher"), patched.get("support.py::start_watcher", set()),
                      "tests/support.py must patch core notices.start_watcher")
        self.assertTrue(any(mod == "core_notices" and nm == "notify_codex_seen"
                            for (mod, nm) in patched.get("test_notices.py::notify_codex_seen", set())),
                        "the facade codex_stop failure test must patch core notices.notify_codex_seen")

        # Real mappings/objects: indexing and attribute use raise, so a bogus guard can never pass vacuously.
        with self.assertRaises(AssertionError):
            _RaisingMap()["claude"]
        with self.assertRaises(AssertionError):
            _RaisingMap().get("claude")
        rm = _RecordingMap(Fake())
        self.assertIsNotNone(rm["claude"])
        self.assertIsNotNone(rm.get("claude"))
        self.assertEqual(rm.indexed, ["claude", "claude"])

    def test_notices_start_watcher_spawn_is_byte_identical(self):
        """The core spawn, the facade caller routes, the bound handover callback, the facade lock, and the
        default-binding adapter control.

        Mutation: alter the spawned command, bypass a `notices` module attribute, direct-import handover, or
        move lock handling into `start_watcher` -> this must fail.
        """
        # (0) The shared fixture really patches core.notices.start_watcher, and stops at doCleanups.
        throwaway = Base("setUp")
        throwaway.setUp()
        try:
            self.assertIsInstance(core_notices.start_watcher, mock.Mock,
                                  "tests/support.py must patch core notices.start_watcher")
        finally:
            throwaway.doCleanups()
            # SO2a Fix 10 (cr-4 gate line): the throwaway fixture's own state connection (opened by
            # `tests/support.py` `Base.setUp`) and its temporary directory are released through the
            # fixture's own `tearDown`. `doCleanups()` alone stops the cleanups registered in `setUp`
            # (the environment patch and the `start_watcher` patch) but never closes `self.conn`, which
            # left an unclosed sqlite3 connection for the collector to warn about during a later test.
            throwaway.tearDown()
        self.assertNotIsInstance(core_notices.start_watcher, mock.Mock,
                                 "the shared patch must stop at doCleanups")

        logdir = os.path.join(self.tmp.name, "state")
        name = "../evil name"
        ad = {"claude": Fake(), "codex": Fake()}
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, "/w", None, "t", adapters=ad)
        anjir.open_conversation(self.conn, "c1", None)

        # (1) Byte-identical detached spawn: the pre-move command, stdio, new session and sanitized log path.
        with mock.patch.object(core_notices.subprocess, "Popen") as popen:
            core_notices.start_watcher(name)
        self.assertEqual(popen.call_count, 1)
        args, kwargs = popen.call_args
        self.assertEqual(args[0], [sys.executable, os.path.realpath(anjir.__file__), "watch", "--session", name])
        self.assertIs(kwargs["stdin"], subprocess.DEVNULL)
        self.assertIs(kwargs["stdout"], kwargs["stderr"])
        want_log = os.path.join(os.path.dirname(anjir.db_path()), f"watch-{core_notices._safe(name)}.log")
        self.assertEqual(kwargs["stdout"].name, want_log)
        self.assertEqual(kwargs["stdout"].mode, "ab")
        self.assertIs(kwargs["start_new_session"], True)
        # start_watcher itself takes no lock: no watch-*.lock file exists after the spawn.
        self.assertEqual(glob.glob(os.path.join(os.path.dirname(anjir.db_path()), "watch-*.lock")), [])

        # (2) notify_codex_seen reaches the notices.start_watcher module attribute.
        with anjir.tx(self.conn):
            anjir._put_message(self.conn, "m-cx", "codex-x", "c1", "cc", "q", None, None, None, "sent", 1,
                               expects_reply=1, kind="message")
        self.conn.execute("UPDATE messages SET recipient_log_offset=1 WHERE msg_id='m-cx'")
        with mock.patch.object(core_notices, "start_watcher") as watcher, \
             mock.patch.object(core_notices, "flush_notices", return_value="m-n"), \
             mock.patch.object(core_notices, "pending_notices", return_value=1), \
             mock.patch.object(core_notices, "_delivery_state", return_value="seen"):
            core_notices.notify_codex_seen(self.conn, "codex-x", ad, time.time())
        self.assertTrue(watcher.called, "notify_codex_seen must call the notices.start_watcher seam")
        self.assertEqual(watcher.call_args, mock.call("cc"))

        # (3) Each facade route reaches the notices module attributes; anjir.send/handover_offer are stubbed.
        conf = os.path.join(self.tmp.name, "roster.toml")
        with open(conf, "w") as f:
            f.write("[seats.pm]\nnickname = \"Om\"\nposition = \"PM\"\n")
        os.environ["ANJIR_DB"] = os.path.join(self.tmp.name, "state.db")
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        # SO2a Fix 9 (finding 2): `main` owns and closes every connection it opens, so this fixture hands it a
        # fresh connection per call instead of the test's own shared `self.conn` (which the test keeps using
        # afterwards and `Base.tearDown` closes), and asserts `main` closed each one it was given.
        real_connect = core_db.connect
        opened = []

        def fresh_connect(*args, **kwargs):
            conn = real_connect(*args, **kwargs)
            opened.append(conn)
            return conn

        with mock.patch.object(core_db, "connect", side_effect=fresh_connect), \
             mock.patch.object(core_notices, "start_watcher") as watcher, \
             mock.patch.object(core_handover, "handover_offer", return_value="offered"), \
             mock.patch.object(core_send, "send", return_value=("m-1", {"fab": "sent"})), \
             mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}), \
             contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(anjir.main(["handover", "--seat", "pm", "--file", conf]), 0)
            watcher.assert_any_call("pm")
            watcher.reset_mock()
            self.assertEqual(anjir.main(["send", "--conv", "c1", "--to", "fab", "q"]), 0)
            watcher.assert_any_call("cc")
        self.assertEqual(len(opened), 2, "each CLI call must be handed its own connection")
        for conn in opened:
            with self.assertRaises(sqlite3.ProgrammingError):
                conn.execute("SELECT 1")  # closed by `main` before it returned
        self.assertEqual(self.conn.execute("SELECT 1").fetchone()[0], 1)  # the test's own conn is untouched

        # (4) The moved core_outbox.codex_stop reaches the notices module attributes (explicit adapters, so
        # ADAPTERS is unused). F9 moved the stop hook's open_messages call to notices.open_messages, so all
        # three seams are patched on the core module.
        cad = {"claude": FakeCodex(), "codex": FakeCodex()}
        with mock.patch.object(core_notices, "notify_codex_seen") as seen, \
             mock.patch.object(core_notices, "start_watcher") as watcher, \
             mock.patch.object(core_notices, "open_messages", return_value=[object()]) as openm:
            core_outbox.codex_stop(self.conn, {"session_id": "01a0c6d4-dd40-7472-85b5-d6294e240f66", "turn_id": "u",
                                         "cwd": self.tmp.name, "model": "m", "last_assistant_message": ""},
                             adapters=cad)
        self.assertTrue(seen.called)
        self.assertTrue(openm.called, "codex_stop must call the notices.open_messages seam")
        self.assertTrue(watcher.called, "codex_stop must call the notices.start_watcher seam")

        # (5) The bound handover callback is what watch reaches, not a direct handover import.
        got = []
        core_notices._bind_handover_checks(lambda conn, adapters, now: got.append((conn, adapters, now)))
        try:
            self.assertEqual(core_notices.watch(self.conn, "cc", ad, wait=lambda *a: None, max_loops=1), "max loops")
        finally:
            core_notices._bind_handover_checks(self._saved_bindings[1])
        self.assertTrue(got, "watch must call the bound handover callback")
        self.assertIs(got[0][1], ad)

        # (6) The facade lock stays independent: its first acquisition succeeds and the second is refused.
        first = anjir.watch_lock("cc")
        self.assertIsNotNone(first)
        try:
            self.assertIsNone(anjir.watch_lock("cc"))
        finally:
            first.close()

        # (7) Default-binding control: with a registered session, a moved no-explicit-adapters path reads the
        # core notices.adapters_module.ADAPTERS fake. The recording handover callback also sees the core fake,
        # so the control cannot pass vacuously.
        rec_map = _RecordingMap(Fake())
        handover_args = []
        core_notices._bind_handover_checks(lambda conn, adapters, now: handover_args.append(adapters))
        try:
            with mock.patch.object(core_notices.adapters_module, "ADAPTERS", rec_map):
                reason = core_notices.watch(self.conn, "cc", None, wait=lambda *a: None, max_loops=1)
        finally:
            core_notices._bind_handover_checks(self._saved_bindings[1])
        self.assertIn(reason, ("max loops", "nothing open"))
        self.assertIn("claude", rec_map.indexed, "the core notices.adapters_module.ADAPTERS fake must be used")
        self.assertTrue(handover_args, "the bound handover callback must be reached")
        self.assertIs(handover_args[0], rec_map, "the handover callback must receive the core adapters fake")

    def test_core_send_is_module_scope_only(self):
        """F8 lint: this test module imports core.send once at module scope; no function-local equivalent remains."""
        with open(__file__) as f:
            tree = ast.parse(f.read(), __file__)

        def _send_imports(stmts):
            found = []
            for node in stmts:
                if isinstance(node, ast.Import):
                    for a in node.names:
                        if a.name == "anjirlib.core.send":
                            found.append(a.asname or a.name.rsplit(".", 1)[-1])
                elif isinstance(node, ast.ImportFrom) and (node.module or "") == "anjirlib.core.send":
                    for a in node.names:
                        found.append(a.asname or a.name)
            return found

        self.assertEqual(_send_imports(tree.body), ["core_send"],
                         "one module-scope core.send import, aliased core_send")
        for fn in ast.walk(tree):
            if isinstance(fn, (ast.FunctionDef, ast.AsyncFunctionDef)):
                nested = [n for n in ast.walk(fn) if isinstance(n, (ast.Import, ast.ImportFrom))]
                with self.subTest(function=fn.name):
                    self.assertEqual(_send_imports(nested), [],
                                     "no function-local core.send import may remain")


if __name__ == "__main__":
    unittest.main()
