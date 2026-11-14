"""anjir tests: TestSend, TestResend, TestDeadline, TestB2aStates, TestSendScopeCli (moved verbatim from test_anjir.py, FT)."""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
from anjirlib.core import envelope as core_envelope
import anjirlib.core.send as core_send
import anjirlib.core.outbox as core_outbox
import anjirlib.core.sessions as sessions
from anjirlib.core import adapters  # noqa: F401  AC9: Pi.log_path / ADAPTERS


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

    def test_is_alive_error_reports_failed_not_raise(self):  # I4: a hung lsof is not a dead session
        class Boom:
            @staticmethod
            def is_alive(s):
                raise anjir.AnjirError("lsof timeout")
            @staticmethod
            def current_model(s):
                return None
            @staticmethod
            def deliver(s, text):
                self.fake.sent.append((s["native_id"], text))
        _, res = anjir.send(self.conn, "c1", "cc", ["terra"], "x",
                            adapters={"claude": Boom, "codex": Boom})
        self.assertEqual(res, {"terra": "failed"})
        self.assertEqual(self.fake.sent, [])  # never deliverable, so never delivered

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

    def test_partial_invalid_reply_to_can_be_retried(self):  # I1
        q, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "q", adapters=self.ad)
        with self.assertRaises(anjir.AnjirError):
            anjir.send(self.conn, "c1", "terra", ["cc"], "ans", reply_to=[q, "m-bogus"], adapters=self.ad)
        a, res = anjir.send(self.conn, "c1", "terra", ["cc"], "ans", reply_to=[q], adapters=self.ad)
        self.assertEqual(res, {"cc": "sent"})
        self.assertEqual(self.conn.execute("SELECT answered_by FROM messages WHERE msg_id=?", (q,)).fetchone()[0], a)


class TestResend(Base):
    def setUp(self):
        super().setUp()
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("terra", "codex", "t1"), ("fable", "claude", "f1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "test", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        anjir.open_conversation(self.conn, "c1", "p")
        self.mid, _ = anjir.send(self.conn, "c1", "cc", ["terra", "fable"], "original", adapters=self.ad)
        # status_text derives its project from cwd; the fixture's cwd is the project p here.
        original, sessions.project_id = sessions.project_id, lambda cwd: "p"
        self.addCleanup(setattr, sessions, "project_id", original)

    def test_default_recipients_are_the_undelivered_ones(self):  # spec §7
        self.conn.execute("UPDATE messages SET status='capped' WHERE msg_id=? AND recipient='fable'", (self.mid,))
        conv, rcpts, text, rt = anjir.resolve_resend(self.conn, "cc", self.mid, [], None)
        self.assertEqual((conv, rcpts, text, rt), ("c1", ["fable"], "original", []))

    def test_default_recipients_skip_reserved(self):  # review M5
        self.conn.execute("UPDATE messages SET status='reserved' WHERE msg_id=? AND recipient='fable'", (self.mid,))
        self.conn.execute("UPDATE messages SET status='failed' WHERE msg_id=? AND recipient='terra'", (self.mid,))
        self.assertEqual(anjir.resolve_resend(self.conn, "cc", self.mid, [], None)[1], ["terra"])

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
        anjir.open_conversation(self.conn, "c2", "p", max_hops=1)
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
        core_outbox.codex_stop(self.conn, {"session_id": thread, "turn_id": "t", "cwd": work}, adapters=ad)
        name = f"codex-{thread[-12:]}"
        self.conn.execute("UPDATE sessions SET project_id=? WHERE name=?", ("p", name))
        mid, _ = anjir.send(self.conn, "c1", name, ["cc"], "from codex", adapters=ad)
        core_outbox.outbox_write(work, None, ["cc"], None, thread=thread, resend_of=mid)  # cc got it, so name it
        core_outbox.codex_stop(self.conn, {"session_id": thread, "turn_id": "t2", "cwd": work}, adapters=ad)
        row = self.conn.execute("SELECT body, recipient FROM messages WHERE resend_of=?", (mid,)).fetchone()
        self.assertEqual((row["body"], row["recipient"]), ("from codex", "cc"))



    def test_resent_failure_leaves_needs_attention(self):  # item 1
        self.conn.execute("UPDATE messages SET status='capped' WHERE msg_id=? AND recipient='fable'", (self.mid,))
        self.assertIn(f"{self.mid} cc->fable capped", anjir.status_text(self.conn, cwd="/w", adapters=self.ad))
        conv, rcpts, text, rt = anjir.resolve_resend(self.conn, "cc", self.mid, [], None)
        anjir.send(self.conn, conv, "cc", rcpts, text, adapters=self.ad, resend_of=self.mid)
        self.assertNotIn(f"{self.mid} cc->fable capped", anjir.status_text(self.conn, cwd="/w", adapters=self.ad))

    def test_resend_chain_is_followed(self):  # open item 2: A capped, B (resend of A) failed, C (resend of B) sent
        self.conn.execute("UPDATE messages SET status='capped' WHERE msg_id=? AND recipient='fable'", (self.mid,))
        anjir._put_message(self.conn, "m-b", "fable", "c1", "cc", "x", None, None, None, "failed", 1,
                           resend_of=self.mid)
        self.assertIn(f"{self.mid} cc->fable capped", anjir.status_text(self.conn, cwd="/w", adapters=self.ad))
        anjir._put_message(self.conn, "m-c", "fable", "c1", "cc", "x", None, None, None, "sent", 1, 3,
                           resend_of="m-b")
        out = anjir.status_text(self.conn, cwd="/w", adapters=self.ad)
        self.assertNotIn(f"{self.mid} cc->fable capped", out)
        self.assertNotIn("m-b cc->fable failed", out)


class TestDeadline(Base):
    def setUp(self):
        super().setUp()
        self.logdir = os.path.join(self.tmp.name, "logs"); os.makedirs(self.logdir)
        self.fake = FakeLog(self.logdir)
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("terra", "codex", "t1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        anjir.open_conversation(self.conn, "c1", "p")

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
        path = core_outbox.outbox_write(work, "c1", ["cc"], "q", thread=thread, deadline=2)
        with open(path) as f:
            self.assertEqual(json.load(f)["deadline"], 2)
        with open(path) as f:
            rec = json.load(f)
        rec["written_at"] = time.time() - 1800  # written 30 min before the drain
        with open(path, "w") as f:
            json.dump(rec, f)
        fake = FakeCodex(started=time.time() - 3600)
        t0 = time.time()
        original, sessions.project_id = sessions.project_id, lambda cwd: "p"
        try:
            core_outbox.codex_stop(self.conn, {"session_id": thread, "turn_id": "u", "cwd": work, "model": "m",
                                         "last_assistant_message": ""}, adapters={"claude": fake, "codex": fake})
        finally:
            sessions.project_id = original
        r = self.conn.execute("SELECT * FROM messages WHERE body='q' AND recipient='cc'").fetchone()
        self.assertAlmostEqual(r["deadline_at"], t0 + 120, delta=5)

    def test_cli_rejects_deadline_with_fyi_or_extend(self):
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        self.assertEqual(anjir.main(["outbox-write", "--conv", "c1", "--to", "cc", "--deadline", "5", "--fyi", "x"]), 2)
        self.assertEqual(anjir.main(["outbox-write", "--conv", "c1", "--kind", "extend", "--deadline", "5", "x"]), 2)
        self.assertEqual(anjir.main(["outbox-write", "--conv", "c1", "--to", "cc", "--deadline", "0", "x"]), 2)


class TestB2aStates(Base):
    def setUp(self):
        super().setUp()
        self.logdir = os.path.join(self.tmp.name, "logs"); os.makedirs(self.logdir)
        self.fake = FakeLog(self.logdir)
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("fab", "claude", "fid")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        anjir.open_conversation(self.conn, "c1", "p")
        self.mid, _ = anjir.send(self.conn, "c1", "cc", ["fab"], "q", adapters=self.ad)
        self.h = core_envelope.envelope_header("c1", self.mid)
        # status_text derives its project from cwd; the fixture's cwd is the project p here.
        original, sessions.project_id = sessions.project_id, lambda cwd: "p"
        self.addCleanup(setattr, sessions, "project_id", original)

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


class TestPiSend(Base):
    """AC9: a fake Pi adapter plus a real events log; reply_state reports queued/busy/seen as the log grows."""

    def setUp(self):
        super().setUp()
        # PX8 §14/AC14: the run area inside a seat, a byte-checked TMPDIR fixture outside one; never /tmp.
        self.root = fixture_root(self, "pi-send")
        os.environ["ANJIR_PI_HOME"] = self.root
        self.addCleanup(os.environ.pop, "ANJIR_PI_HOME", None)
        # A fixture-specific native id keeps this fixture's owned `pi/<nid>` subtree distinct inside one shared
        # run area; `fixture_child` cleans only that subtree, never the area (spec §14).
        self.nid = "01a13de1-0b13-7326-8174-d64fcd10179e"
        self.dir = fixture_child(self, self.root, "pi", self.nid)
        os.makedirs(self.dir)
        from anjirlib.core.adapters import Pi
        self.path = Pi.log_path({"native_id": self.nid})

        class FakePi:
            @staticmethod
            def log_path(s):
                return self.path

            @staticmethod
            def current_model(s):
                return "prov/mid"

            @staticmethod
            def is_alive(s):
                return True

            @staticmethod
            def deliver(s, text):
                return None

        self.ad = {"claude": Fake(), "pi": FakePi}
        p = in_project_p()
        p.start()
        self.addCleanup(p.stop)
        for name, h, nid in [("cc", "claude", "sid"), ("piseat", "pi", self.nid)]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "test", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        anjir.open_conversation(self.conn, "c1", "p")

    def log(self, *objs):
        with open(self.path, "a") as f:
            f.write(jl(*objs))

    def test_pi_delivery_through_send(self):
        mid, results = anjir.send(self.conn, "c1", "cc", ["piseat"], "q", adapters=self.ad)
        self.assertEqual(results, {"piseat": "sent"})
        row = self.conn.execute("SELECT * FROM messages WHERE msg_id=?", (mid,)).fetchone()
        self.assertIsNotNone(row["recipient_log_offset"])
        h = core_envelope.envelope_header("c1", mid)
        self.assertEqual(anjir.reply_state(self.conn, row, time.time(), self.ad, {}), "unacked")
        self.log({"event": "accepted", "header": h, "msg_id": mid, "at": "t"})
        self.assertEqual(anjir.reply_state(self.conn, row, time.time(), self.ad, {}), "queued")
        self.log({"event": "injected", "header": h, "msg_id": mid, "at": "t"})
        self.assertEqual(anjir.reply_state(self.conn, row, time.time(), self.ad, {}), "busy")
        self.log({"event": "turn_done", "header": h, "msg_id": mid, "at": "t"})
        self.assertEqual(anjir.reply_state(self.conn, row, time.time(), self.ad, {}), "seen")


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
             mock.patch.object(core_send.adapters_module, "ADAPTERS", self.ad), contextlib.redirect_stdout(io.StringIO()), \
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

    def test_new_send_refused_inside_send_rolls_back_the_empty_conversation(self):
        """C5 (Opus review): --fyi --verdict passes the scope pre-check (Task 1) but send() itself refuses; the
        conversation --new just opened must not be left behind empty."""
        rc, err = self.send("--new", "--conv", "y1", "--to", "near", "--fyi", "--verdict", "hi")
        self.assertEqual(rc, 2)
        self.assertIn("--verdict and --fyi exclude each other", err)
        self.assertEqual(self.convs("y1"), [])
        rc, _ = self.send("--new", "--conv", "y1", "--to", "near", "hi")
        self.assertEqual(rc, 0)

if __name__ == "__main__":
    unittest.main()
