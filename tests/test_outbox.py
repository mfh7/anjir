"""anjir tests: TestCodexStop, TestMidTurnReply, TestWrapCodex (moved verbatim from test_anjir.py, FT)."""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
import ast
import functools
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
from support import _PoisonAccess, _seat_tag  # noqa: F401  PX8 Task 11 seat-hook poison doubles
import anjirlib.core.db as core_db
import anjirlib.core.sessions as sessions
import anjirlib.core.outbox as core_outbox
import anjirlib.core.views as core_views
import anjirlib.core.notices as core_notices
import anjirlib.core.handover as core_handover

class TestCodexStop(Base):
    def setUp(self):
        super().setUp()
        self.work = os.path.join(self.tmp.name, "w")
        os.makedirs(self.work)
        self.fake = FakeCodex(started=time.time() - 60, model="unused")
        self.ad = {"claude": self.fake, "codex": self.fake}
        # SO Task 6 D12: every send needs a non-null project. The Codex drain resolves its cwd to p too.
        original, sessions.project_id = sessions.project_id, lambda cwd: "p"
        self.addCleanup(setattr, sessions, "project_id", original)
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, self.work, None, "t", adapters=self.ad)
        anjir.open_conversation(self.conn, "c1", "p", max_hops=6)
        self.thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"

    def payload(self, msg=""):
        return {"session_id": self.thread, "turn_id": "t1", "cwd": self.work,
                "model": "gpt-5.6-terra", "last_assistant_message": msg}

    def test_upsert_survives_is_alive_error(self):  # a broken liveness check keeps the name bound
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)  # registers codex-d6294e240f66
        class Boom:
            @staticmethod
            def is_alive(s):
                raise PermissionError("lsof denied")
        ad = {"claude": self.fake, "codex": Boom}
        with self.assertRaises(anjir.AnjirError) as cm:
            anjir.upsert_session(self.conn, "codex-d6294e240f66", "codex", "other-thread", None, self.work,
                                 None, "test", adapters=ad)
        self.assertIn("is bound to a live session", str(cm.exception))
        self.assertEqual(anjir.get_session(self.conn, "codex-d6294e240f66")["native_id"], self.thread)

    def test_upsert_default_name_and_payload_model(self):
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        s = anjir.get_session(self.conn, "codex-d6294e240f66")
        self.assertEqual((s["last_model"], s["model_source"]), ("gpt-5.6-terra", "stop_payload"))

    def test_default_names_differ_for_same_uuid7_prefix(self):  # the prefix is a timestamp, not entropy
        for thread in ("01a0c6d4-dd40-7472-85b5-d6294e240f66", "01a0c6d4-aaaa-bbbb-cccc-111122223333"):
            core_outbox.codex_stop(self.conn, {**self.payload(), "session_id": thread}, adapters=self.ad)
        names = [r["name"] for r in self.conn.execute("SELECT name FROM sessions WHERE harness='codex'")]
        self.assertEqual(sorted(names), ["codex-111122223333", "codex-d6294e240f66"])

    def test_registered_thread_keeps_its_legacy_name(self):  # a pre-set name is not replaced
        anjir.upsert_session(self.conn, "codex-01a0c6d4", "codex", self.thread, None, self.work, None,
                             "test", adapters=self.ad)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        rows = self.conn.execute("SELECT name FROM sessions WHERE harness='codex'").fetchall()
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["name"], "codex-01a0c6d4")

    def test_outbox_in_turn_is_delivered_and_removed(self):
        p = core_outbox.outbox_write(self.work, "c1", ["cc"], "hello from codex", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertFalse(os.path.exists(p))
        self.assertIn("model=gpt-5.6-terra", self.fake.sent[0][1].split("\n")[0])  # payload label, not adapter
        # PX8 Task 11 (R15/AC12), manual class-(b) M22 carrier: the direct hook's own seat guard. With a
        # nonempty ANJIR_SEAT_RUN `codex_stop` returns before any adapter/clock/payload access and never
        # touches or closes the caller-owned connection: the queued outbox file survives, nothing is delivered,
        # no event is written and nothing is printed. An empty or unset tag still takes the normal path.
        for tag, must_suppress in (("r-000000000000", True), ("x", True), ("", False), (None, False)):
            with self.subTest(seat_tag=tag):
                # Each subtest starts from an empty spool so the delivery count is unambiguous.
                spool = os.path.join(self.work, ".anjir", "outbox")
                for leftover in glob.glob(os.path.join(spool, "*.json")):
                    os.remove(leftover)
                kept = core_outbox.outbox_write(self.work, "c1", ["cc"], "held " + str(tag), thread=self.thread)
                before_sent = len(self.fake.sent)
                before_events = self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0]
                touched, log = [], []

                class RecordingConn:
                    """Records every attribute access; the suppressed hook must make none."""

                    def __getattr__(self, name):
                        touched.append(name)
                        raise AssertionError(f"seat hook touched the caller-owned connection ({name})")

                payload = _PoisonAccess(log, "payload") if must_suppress else self.payload()
                adapters = _PoisonAccess(log, "adapters") if must_suppress else self.ad
                now = _PoisonAccess(log, "now") if must_suppress else time.time()
                conn = RecordingConn() if must_suppress else self.conn
                out = io.StringIO()
                with _seat_tag(tag), contextlib.redirect_stdout(out), contextlib.redirect_stderr(io.StringIO()):
                    core_outbox.codex_stop(conn, payload, adapters=adapters, now=now)
                self.assertEqual(out.getvalue(), "")
                if must_suppress:
                    self.assertEqual(log, [], f"a seat-tagged codex_stop touched {log}")
                    self.assertEqual(touched, [], f"a seat-tagged codex_stop used the connection ({touched})")
                    self.assertTrue(os.path.exists(kept), "a seat-tagged codex_stop must not drain the outbox")
                    self.assertEqual(len(self.fake.sent), before_sent)
                    self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0], before_events)
                else:
                    self.assertFalse(os.path.exists(kept), "without the seat tag the outbox is drained")
                    self.assertEqual(len(self.fake.sent), before_sent + 1)
                    self.assertEqual(glob.glob(os.path.join(spool, "*.json")), [])

    def test_outbox_before_turn_kept_then_expired(self):
        p = core_outbox.outbox_write(self.work, "c1", ["cc"], "old", thread=self.thread)
        os.utime(p, (time.time() - 120, time.time() - 120))
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertTrue(os.path.exists(p))
        self.assertEqual(self.fake.sent, [])
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad, now=time.time() + core_outbox.OUTBOX_TTL)
        self.assertFalse(os.path.exists(p))
        kinds = [r[0] for r in self.conn.execute("SELECT kind FROM events")]
        self.assertIn("outbox_expired", kinds)

    def test_unknown_turn_window_sends_nothing(self):
        self.fake.started = None
        p = core_outbox.outbox_write(self.work, "c1", ["cc"], "x", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertTrue(os.path.exists(p))
        self.assertEqual(self.fake.sent, [])

    def test_reply_header_delivers_to_original_sender(self):
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)  # registers codex-d6294e240f66
        q, _ = anjir.send(self.conn, "c1", "cc", ["codex-d6294e240f66"], "question?", adapters=self.ad)
        self.fake.started = time.time() + 1  # the question was delivered before the answering turn started
        core_outbox.codex_stop(self.conn, self.payload(f"[reply_to={q}] the answer"), adapters=self.ad)
        target, text = self.fake.sent[-1]
        self.assertEqual(target, "sid")
        self.assertTrue(text.endswith("\n\nthe answer"))
        self.assertIn(f"reply_to={q}]", text.split("\n")[0])

    def test_reply_to_message_delivered_during_turn_refused(self):  # U2
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        q, _ = anjir.send(self.conn, "c1", "cc", ["codex-d6294e240f66"], "late?", adapters=self.ad)
        n = len(self.fake.sent)
        core_outbox.codex_stop(self.conn, self.payload(f"[reply_to={q}] too early"), adapters=self.ad)  # started < q
        self.assertEqual(len(self.fake.sent), n)
        ev = self.conn.execute("SELECT detail FROM events WHERE kind='reply_failed'").fetchone()
        self.assertEqual(json.loads(ev[0])["text"], "too early")

    def test_other_threads_outbox_is_skipped(self):
        p = core_outbox.outbox_write(self.work, "c1", ["cc"], "atria's", thread="another-thread")
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertTrue(os.path.exists(p))
        self.assertEqual(self.fake.sent, [])

    def test_extend_kind_and_bad_payload(self):
        core_outbox.outbox_write(self.work, "c1", [], "blocking: need one more batch", kind="extend", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertEqual(anjir.get_conv(self.conn, "c1")["batches_granted"], 2)
        core_outbox.codex_stop(self.conn, {"nope": 1}, adapters=self.ad)  # must not raise
        kinds = [r[0] for r in self.conn.execute("SELECT kind FROM events")]
        self.assertIn("stop_payload_invalid", kinds)

    def test_reply_delivered_despite_idle_wake_race(self):  # C1: turn starts between reserve() and finish()
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)  # registers codex-d6294e240f66
        orig_deliver = self.fake.deliver
        def deliver(s, text):
            orig_deliver(s, text)
            self.fake.started = time.time()  # codex wakes and starts the turn before finish() stamps updated_at
        self.fake.deliver = deliver
        q, _ = anjir.send(self.conn, "c1", "cc", ["codex-d6294e240f66"], "question", adapters=self.ad)
        self.fake.deliver = orig_deliver
        core_outbox.codex_stop(self.conn, self.payload(f"[reply_to={q}] the answer"), adapters=self.ad)
        self.assertTrue(self.fake.sent[-1][1].endswith("\n\nthe answer"))
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='reply_failed'").fetchone()[0], 0)

    def test_outbox_new_opens_conversation(self):  # A4: a Codex session can start a conversation
        with self.assertRaises(anjir.AnjirError):
            anjir.get_conv(self.conn, "cnew")
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='cc'")  # I5: a real project id, or
        orig, sessions.project_id = sessions.project_id, lambda cwd: "p"  # the assertion below cannot fail
        try:
            core_outbox.outbox_write(self.work, "cnew", ["cc"], "first words", new=True, thread=self.thread)
            core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        finally:
            sessions.project_id = orig
        conv = anjir.get_conv(self.conn, "cnew")
        self.assertEqual(conv["project_id"], "p")  # I5: the opened conversation inherits the project
        self.assertEqual(anjir.get_session(self.conn, "codex-d6294e240f66")["project_id"], "p")
        self.assertEqual(self.fake.sent[-1][0], "sid")  # delivered to cc, the registered claude session
        self.assertIn("conv=cnew", self.fake.sent[-1][1].split("\n")[0])

    def test_outbox_new_existing_conv_fails_without_sending(self):  # A4
        core_outbox.outbox_write(self.work, "c1", ["cc"], "nope", new=True, thread=self.thread)
        n = len(self.fake.sent)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertEqual(len(self.fake.sent), n)  # nothing sent: the message is not delivered twice
        ev = self.conn.execute("SELECT detail FROM events WHERE kind='outbox_failed'").fetchone()
        self.assertIn("already exists", json.loads(ev[0])["error"])

    def test_outbox_new_unknown_recipient_fails_without_opening(self):  # I1
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='cc'")
        orig, sessions.project_id = sessions.project_id, lambda cwd: "p"
        try:
            core_outbox.outbox_write(self.work, "cnew", ["ghost"], "first words", new=True, thread=self.thread)
            n = len(self.fake.sent)
            core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        finally:
            sessions.project_id = orig
        self.assertEqual(len(self.fake.sent), n)  # nothing was delivered
        with self.assertRaises(anjir.AnjirError):
            anjir.get_conv(self.conn, "cnew")  # and no conversation row was left behind
        ev = self.conn.execute("SELECT detail FROM events WHERE kind='outbox_failed'").fetchone()
        self.assertIn("unknown session ghost", json.loads(ev[0])["error"])

    def test_outbox_new_recipient_in_other_project_fails_without_opening(self):  # I1
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='cc'")
        anjir.upsert_session(self.conn, "far", "codex", "t9", None, "/other", None, "t", adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='q' WHERE name='far'")
        orig, sessions.project_id = sessions.project_id, lambda cwd: "p"
        try:
            core_outbox.outbox_write(self.work, "cnew", ["far"], "first words", new=True, thread=self.thread)
            n = len(self.fake.sent)
            core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        finally:
            sessions.project_id = orig
        self.assertEqual(len(self.fake.sent), n)
        with self.assertRaises(anjir.AnjirError):
            anjir.get_conv(self.conn, "cnew")
        ev = self.conn.execute("SELECT detail FROM events WHERE kind='outbox_failed'").fetchone()
        self.assertIn("crosses projects", json.loads(ev[0])["error"])

    def test_outbox_send_without_to_records_failure(self):  # I2
        p = core_outbox.outbox_write(self.work, "c1", [], "lost text", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertFalse(os.path.exists(p))
        ev = self.conn.execute("SELECT detail FROM events WHERE kind='outbox_failed'").fetchone()
        self.assertEqual(json.loads(ev[0])["text"], "lost text")

    def test_outbox_new_max_hops_reaches_the_conversation(self):  # spec §4 rule 2 through the drain
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        core_outbox.outbox_write(self.work, "cnew", ["cc"], "x", new=True, thread=self.thread, max_hops=2)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        c = anjir.get_conv(self.conn, "cnew")
        self.assertEqual((c["max_hops"], c["hops_auto"]), (2, 0))

    def test_outbox_max_hops_out_of_range_is_refused(self):  # a hand-written record cannot bypass the ceiling
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        core_outbox.outbox_write(self.work, "cbad", ["cc"], "x", new=True, thread=self.thread, max_hops=99)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        with self.assertRaises(anjir.AnjirError):
            anjir.get_conv(self.conn, "cbad")


    def report(self):
        p = os.path.join(self.work, ".anjir", "delivery", f"{self.thread}.json")
        if not os.path.exists(p):
            return None
        with open(p, encoding="utf-8") as f:  # closed: an unclosed handle outlives the tmpdir cleanup
            return json.load(f)

    def test_report_lists_sent_capped_and_failed(self):  # spec §6
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)  # register
        self.conn.execute("UPDATE conversations SET max_hops=1, hops_auto=0 WHERE id='c1'")
        ok = core_outbox.outbox_write(self.work, "c1", ["cc"], "first", thread=self.thread)
        capped = core_outbox.outbox_write(self.work, "c1", ["cc"], "second", thread=self.thread)
        bad = core_outbox.outbox_write(self.work, "c1", ["ghost"], "third", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        rep = self.report()
        self.assertEqual(rep["version"], 1)
        by_id = {r["outbox_id"]: r for r in rep["results"]}
        oid = lambda p: os.path.basename(p)[:-5]
        self.assertEqual(by_id[oid(ok)]["status"], "sent")
        self.assertEqual(by_id[oid(capped)]["status"], "capped")
        self.assertEqual((by_id[oid(bad)]["status"], by_id[oid(bad)]["msg_id"]), ("outbox_failed", None))
        self.assertIn("ghost", by_id[oid(bad)]["reason"])

    def test_empty_drain_leaves_report_and_unread_report_is_appended(self):  # spec §6, Fable B-1
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        core_outbox.outbox_write(self.work, "c1", ["cc"], "one", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)  # nothing to drain
        self.assertEqual(len(self.report()["results"]), 1)
        core_outbox.outbox_write(self.work, "c1", ["cc"], "two", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertEqual(len(self.report()["results"]), 2)  # unread: appended, not replaced

    def test_consumed_report_is_not_shown_again(self):
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        core_outbox.outbox_write(self.work, "c1", ["cc"], "one", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        p = os.path.join(self.work, ".anjir", "delivery", f"{self.thread}.json")
        os.replace(p, p + ".read")  # what the model does after handling it
        core_outbox.outbox_write(self.work, "c1", ["cc"], "two", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertEqual([r["text_head"] for r in self.report()["results"]], ["two"])

    def test_two_threads_get_separate_reports(self):
        other = "01a0c6d4-dd40-7472-85b5-000000000002"
        for t in (self.thread, other):
            core_outbox.codex_stop(self.conn, dict(self.payload(), session_id=t), adapters=self.ad)
            core_outbox.outbox_write(self.work, "c1", ["cc"], t, thread=t)
            core_outbox.codex_stop(self.conn, dict(self.payload(), session_id=t), adapters=self.ad)
        d = os.path.join(self.work, ".anjir", "delivery")
        self.assertEqual(sorted(os.listdir(d)), sorted([f"{self.thread}.json", f"{other}.json"]))

    def test_report_rejects_bad_thread_id(self):  # review focus 4
        core_outbox.write_delivery_report(self.conn, self.work, "../../x", [{"status": "sent"}], time.time())
        self.assertFalse(os.path.exists(os.path.join(self.work, ".anjir", "delivery")))
        n = self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='delivery_report_skipped'").fetchone()[0]
        self.assertEqual(n, 1)

    def test_final_answer_reply_is_reported(self):
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        name = f"codex-{self.thread[-12:]}"
        mid, _ = anjir.send(self.conn, "c1", "cc", [name], "q", adapters=self.ad)
        self.conn.execute("UPDATE messages SET created_at=? WHERE msg_id=?", (time.time() - 3600, mid))
        core_outbox.codex_stop(self.conn, self.payload(f"[reply_to={mid}] answer"), adapters=self.ad)
        self.assertEqual([(r["status"], r["to"]) for r in self.report()["results"]], [("sent", "cc")])

    def test_report_write_failure_is_recorded_not_raised(self):  # review M1
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.fake.dead.add("cc")  # the send below fails, so no report file is created on this stop
        core_outbox.outbox_write(self.work, "c1", ["cc"], "one", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)  # report path is created now
        p = os.path.join(self.work, ".anjir", "delivery", f"{self.thread}.json")
        os.replace(p, p + ".bak")  # then occupy the report path with an empty directory: the atomic
        os.makedirs(p, exist_ok=True)  # os.replace onto it fails, so the report write raises
        self.fake.dead.discard("cc")
        core_outbox.outbox_write(self.work, "c1", ["cc"], "two", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)  # must not raise
        n = self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='delivery_report_failed'").fetchone()[0]
        self.assertEqual(n, 1)
        os.rmdir(p)  # restore the report written before the failure, so the tmpdir still cleans up
        os.replace(p + ".bak", p)
        self.assertEqual([r["text_head"] for r in self.report()["results"]], ["one"])

    def test_final_answer_unmatched_is_reported(self):  # review M2
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        core_outbox.codex_stop(self.conn, self.payload("[reply_to=m-nope] answer"), adapters=self.ad)
        p = os.path.join(self.work, ".anjir", "delivery", f"{self.thread}.json")
        with open(p) as f:
            r = json.load(f)["results"][-1]
        self.assertEqual((r["status"], r["conv"]), ("unmatched", None))


class TestMidTurnReply(Base):
    def setUp(self):
        super().setUp()
        self.work = os.path.join(self.tmp.name, "w")
        os.makedirs(self.work)
        self.fake = FakeCodex(started=time.time() - 60, model="unused")
        self.ad = {"claude": self.fake, "codex": self.fake}
        # SO Task 6 D12: every send needs a non-null project. The Codex drain resolves its cwd to p too.
        original, sessions.project_id = sessions.project_id, lambda cwd: "p"
        self.addCleanup(setattr, sessions, "project_id", original)
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, self.work, None, "t", adapters=self.ad)
        anjir.open_conversation(self.conn, "c1", "p", max_hops=6)
        self.thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"

    def payload(self, msg=""):
        return {"session_id": self.thread, "turn_id": "t1", "cwd": self.work,
                "model": "gpt-5.6-terra", "last_assistant_message": msg}

    def test_reply_seen_in_a_tool_output_during_the_turn_is_accepted(self):
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        q, _ = anjir.send(self.conn, "c1", "cc", ["codex-d6294e240f66"], "late?", adapters=self.ad)
        self.fake.saw = True  # the model read q through `anjir status --inbox` in this turn
        core_outbox.codex_stop(self.conn, self.payload(f"[reply_to={q}] seen answer"), adapters=self.ad)
        self.assertTrue(self.fake.sent[-1][1].endswith("\n\nseen answer"))
        self.assertIsNone(self.conn.execute("SELECT 1 FROM events WHERE kind='reply_failed'").fetchone())
        self.assertEqual(self.fake.saw_calls[-1], (self.thread, self.fake.started, q, "late?"))

class TestWrapCodex(WBase):
    def setUp(self):
        super().setUp()
        self.box = os.path.join(self.tmp.name, "proj")
        os.makedirs(self.box)
        old = os.getcwd()
        os.chdir(self.box)
        self.addCleanup(os.chdir, old)

    def drain(self):
        return core_outbox._drain_outbox(self.conn, "terra", "t1", self.box, None, 0, time.time(), self.ad)

    def test_codex_wrap_queues_then_drain_saves(self):
        rc, out, _ = self.run_main(["wrap", "--title", "codex t"], body="CX-BODY", env={"CODEX_THREAD_ID": "t1"})
        self.assertEqual((rc, out.strip()), (0, "handoff queued; saved at the end of this turn"))
        self.assertEqual(self.rows(), [])
        res = self.drain()
        self.assertEqual([r["status"] for r in res], ["handoff_saved"])
        r = self.rows()[-1]
        self.assertEqual((r["author_harness"], r["author_native"], r["author_name"], r["title"], r["body"], r["id"]),
                         ("codex", "t1", "terra", "codex t", "CX-BODY", res[0]["reason"]))
        self.assertEqual(glob.glob(os.path.join(self.box, ".anjir", "outbox", "*.json")), [])

    def test_codex_wrap_unkeyed_flag_travels(self):
        self.roster = {"tera": {"nickname": "T", "position": "QA"}}
        self.run_main(["wrap", "--title", "t", "--unkeyed"], body="b", env={"CODEX_THREAD_ID": "t1"})
        self.assertEqual(self.rows(), [])  # queued, not written
        self.drain()
        self.assertEqual(self.rows()[-1]["key"], None)

    def test_codex_wrap_checks_limits_before_queueing(self):
        rc, _, _ = self.run_main(["wrap", "--title", "t"], body="x" * 8001, env={"CODEX_THREAD_ID": "t1"})
        self.assertEqual(rc, 2)
        self.assertEqual(self.rows(), [])
        self.assertFalse(os.path.exists(os.path.join(self.box, ".anjir", "outbox")))

    def test_key_and_name_are_decided_at_wrap_time(self):
        self.roster = {"tera": {"nickname": "T", "position": "QA"}}
        self.take_seat("terra", "tera")  # §3.9: terra holds terra@p, so wrap decides `seat:terra@p`
        self.run_main(["wrap", "--title", "t"], body="b", env={"CODEX_THREAD_ID": "t1"})
        self.assertEqual(self.rows(), [])  # queued, not written
        # the seat moves before the turn ends: §3.8 accept ends the sender's occupancy and records the offer
        self.conn.execute("UPDATE sessions SET name='codex-t1' WHERE name='terra'")
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='handover:h-1'"
                          " WHERE seat='tera' AND state='active'")
        self.conn.execute("INSERT INTO handovers(id, seat, from_name, from_harness, from_native, file, state,"
                          " created_at, updated_at) VALUES('h-1','tera@p','terra','codex','t1','','accepted',1,1)")
        core_outbox._drain_outbox(self.conn, "codex-t1", "t1", self.box, None, 0, time.time(), self.ad)
        r = self.rows()[-1]
        self.assertEqual((r["key"], r["author_name"]), ("seat:tera@p", "tera@p"))

    def test_drain_ignores_a_forged_key(self):
        for bad in ("seat:not-a-seat", "pane:claude|x", "anything"):
            core_outbox.outbox_write(self.box, None, (), "b", kind="wrap", thread="t1", title="t",
                               wrap_key=bad, has_wrap_key=True)
        self.assertEqual([r["status"] for r in self.drain()], ["handoff_saved"] * 3)  # never lost
        self.assertEqual({r["key"] for r in self.rows()}, {None})  # decided at drain instead
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='handoff_key_reset'")
                         .fetchone()[0], 3)

    def test_drain_ignores_a_seat_or_name_the_thread_never_held(self):
        self.roster = {"pm": {"nickname": "P", "position": "PM"}, "tera": {"nickname": "T", "position": "QA"}}
        self.take_seat("terra", "tera")
        pm, _, _ = anjir.write_handoff(self.conn, "claude", "sid", "pm@p", self.cwd, "pm", "PM-OWN")
        core_outbox.outbox_write(self.box, None, (), "b", kind="wrap", thread="t1", title="t",
                           wrap_key="seat:pm@p", has_wrap_key=True, wrap_name="pm@p")
        core_outbox.outbox_write(self.box, None, (), "b", kind="wrap", thread="t1", title="t",
                           wrap_key=None, has_wrap_key=True, wrap_name="pm-spoof")
        self.assertEqual([r["status"] for r in self.drain()], ["handoff_saved"] * 2)
        rows = self.rows()
        self.assertEqual({r["author_name"] for r in rows if r["author_native"] == "t1"}, {"terra"})
        self.assertNotIn("seat:pm", {r["key"] for r in rows if r["author_native"] == "t1"})
        self.assertEqual(self.conn.execute("SELECT state FROM handoffs WHERE id=?", (pm,)).fetchone()[0], "open")

    def test_name_held_before_a_rename_is_kept(self):
        core_outbox.outbox_write(self.box, None, (), "b", kind="wrap", thread="t1", title="t",
                           wrap_key=None, has_wrap_key=True, wrap_name="helper")
        with anjir.tx(self.conn):  # `anjir name` renamed t1 from helper to terra mid-turn (_bind_session event)
            anjir.event(self.conn, "session_renamed", old="helper", new="terra", harness="codex", native_id="t1")
        self.assertEqual([r["status"] for r in self.drain()], ["handoff_saved"])
        self.assertEqual(self.rows()[-1]["author_name"], "helper")

    def test_record_without_key_computes_at_drain(self):
        core_outbox.outbox_write(self.box, None, (), "b", kind="wrap", thread="t1", title="t")
        self.drain()
        self.assertEqual((self.rows()[-1]["key"], self.rows()[-1]["author_name"]), (None, "terra"))

    def test_drain_rechecks_limits(self):
        core_outbox.outbox_write(self.box, None, (), "b", kind="wrap", thread="t1", title="x" * 81)
        res = self.drain()
        self.assertEqual(res[0]["status"], "outbox_failed")
        self.assertEqual(self.rows(), [])
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='outbox_failed'").fetchone()[0], 1)

    def test_non_string_wrap_name_falls_back_to_the_current_name(self):  # C4 review #5
        core_outbox.outbox_write(self.box, None, (), "b", kind="wrap", thread="t1", title="t",
                           wrap_key=None, has_wrap_key=True, wrap_name=["not", "a", "name"])
        self.assertEqual([r["status"] for r in self.drain()], ["handoff_saved"])
        self.assertEqual(self.rows()[-1]["author_name"], "terra")

    def test_thread_may_use_filters_session_renamed_events_in_sql(self):  # C4 review #8
        with anjir.tx(self.conn):
            anjir.event(self.conn, "session_renamed", old="helper", new="terra", harness="codex", native_id="t1")
        stmts = []
        self.conn.set_trace_callback(stmts.append)
        self.assertTrue(core_outbox._thread_may_use(self.conn, "t1", "helper", "terra"))
        self.conn.set_trace_callback(None)
        self.assertTrue(any("session_renamed" in s and "LIKE" in s for s in stmts))

    def test_other_threads_wrap_is_not_drained(self):
        core_outbox.outbox_write(self.box, None, (), "b", kind="wrap", thread="t2", title="t")
        self.assertEqual(self.drain(), [])
        self.assertEqual(self.rows(), [])

    def _outbox_rec(self):
        path = glob.glob(os.path.join(self.box, ".anjir", "outbox", "*.json"))[0]
        with open(path) as f:
            rec = json.load(f)
        os.remove(path)
        return rec

    def test_wrap_key_reaches_the_outbox_only_for_a_seat(self):  # C4 review #1
        self.conn.execute("INSERT INTO lineages(key, harness, native_id, transcript, updated_at)"
                          " VALUES('k1','codex','t1',NULL,1)")
        anjir._checkpoint(self.conn)
        self.run_main(["wrap", "--title", "t"], body="b", env={"CODEX_THREAD_ID": "t1"})
        self.assertNotIn("wrap_key", self._outbox_rec())
        self.roster = {"tera": {"nickname": "T", "position": "QA"}}
        self.take_seat("terra", "tera")
        self.run_main(["wrap", "--title", "t2"], body="b", env={"CODEX_THREAD_ID": "t1"})
        self.assertEqual(self._outbox_rec()["wrap_key"], "seat:tera@p")




# ---------- F9 structural proofs (spec §2/§3) ----------
F9_CORE_ALIASES = {"anjirlib.core.adapters": "adapters_module", "anjirlib.core.db": "db",
                   "anjirlib.core.envelope": "envelope", "anjirlib.core.protocol": "protocol",
                   "anjirlib.core.sessions": "sessions", "anjirlib.core.send": "send",
                   "anjirlib.core.notices": "notices", "anjirlib.core.occupancy": "occupancy",
                   "anjirlib.core.handoffs": "handoffs", "anjirlib.core.handover": "handover"}
F9_COLLABORATORS = {"db", "sessions", "envelope", "protocol", "send", "notices", "occupancy", "handoffs",
                    "handover"}
F9_ALLOWED_RECEIVERS = {"core_outbox", "outbox", "anjirlib.core.outbox"}
F9_CODEX_STOP_PAIRS = {("db", "tx"), ("db", "event"), ("sessions", "session_by_native"),
                       ("sessions", "upsert_session"), ("envelope", "parse_reply_header"), ("send", "send"),
                       ("notices", "notify_codex_seen"), ("notices", "open_messages"),
                       ("notices", "start_watcher"), ("handover", "_handover_checks_safely")}
F9_DRAIN_PAIRS = {("db", "tx"), ("db", "event"), ("db", "occupancy_module"), ("handoffs", "_seat_of"),
                  ("handoffs", "write_handoff"),
                  ("protocol", "extend"), ("send", "resolve_resend"), ("sessions", "get_session"),
                  ("occupancy", "resolve"), ("protocol", "_check_scope"), ("protocol", "open_conversation"),
                  ("protocol", "get_conv"),
                  ("send", "send")}
F9_RESULT_PAIRS = {("protocol", "get_conv")}
F9_REPORT_PAIRS = {("db", "tx"), ("db", "event")}


def _f9_dotted(node):
    """The dotted receiver text for a Name/Attribute chain, else None."""
    if isinstance(node, ast.Name):
        return node.id
    if isinstance(node, ast.Attribute):
        base = _f9_dotted(node.value)
        return f"{base}.{node.attr}" if base else None
    return None


def _f9_fold(node, scope, dis, _depth=0):
    """Fold NODE to one constant string (literal, all-constant BinOp, f-string, `.format`), else None."""
    if _depth > 10:
        return None
    if isinstance(node, ast.Constant) and isinstance(node.value, str):
        return node.value
    if isinstance(node, ast.Name):
        if "bindings" in dis:
            return None
        b = scope.lookup(node.id)
        return b[1] if b is not None and b[0] == "const" else None
    if isinstance(node, ast.BinOp) and isinstance(node.op, ast.Add):
        if "binop_string" in dis:
            return None
        left = _f9_fold(node.left, scope, dis, _depth + 1)
        right = _f9_fold(node.right, scope, dis, _depth + 1)
        return left + right if left is not None and right is not None else None
    if isinstance(node, ast.BinOp) and isinstance(node.op, ast.Mod):
        if "mod_string" in dis:
            return None
        left = _f9_fold(node.left, scope, dis, _depth + 1)
        right = _f9_fold(node.right, scope, dis, _depth + 1)
        if left is None or right is None:
            return None
        try:
            return left % right
        except (TypeError, ValueError):
            return None
    if isinstance(node, ast.JoinedStr):
        if "joined_string" in dis:
            return None
        out = []
        for value in node.values:
            if isinstance(value, ast.Constant) and isinstance(value.value, str):
                out.append(value.value)
            elif isinstance(value, ast.FormattedValue):
                folded = _f9_fold(value.value, scope, dis, _depth + 1)
                if folded is None:
                    return None
                out.append(folded)
            else:
                return None
        return "".join(out)
    if isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute) and node.func.attr == "format":
        if "format_string" in dis:
            return None
        receiver = _f9_fold(node.func.value, scope, dis, _depth + 1)
        if receiver is None:
            return None
        args = []
        for arg in node.args:
            folded = _f9_fold(arg, scope, dis, _depth + 1)
            if folded is None:
                return None
            args.append(folded)
        try:
            return receiver.format(*args)
        except (IndexError, KeyError, ValueError):
            return None
    return None


def _f9_const_str(node, scope, dis):
    """A node that folds to one constant string (literal or a single constant Name binding), else None."""
    if isinstance(node, ast.Constant) and isinstance(node.value, str):
        return node.value
    if isinstance(node, ast.Name):
        if "bindings" in dis:
            return None
        b = scope.lookup(node.id)
        if b is not None and b[0] == "const":
            return b[1]
    return None


def _f9_resolve_loop(iter_node, scope, kwarg, fn_name, call_kwargs, dis):
    """The names a loop/comprehension target denotes: kwarg-driven, or a literal iterable."""
    if kwarg is not None:
        if isinstance(iter_node, ast.Name) and iter_node.id == kwarg:
            return None if "kwargs_names" in dis else set(call_kwargs.get(fn_name, set()))
        if isinstance(iter_node, ast.Call) and isinstance(iter_node.func, ast.Attribute) \
                and isinstance(iter_node.func.value, ast.Name) and iter_node.func.value.id == kwarg \
                and iter_node.func.attr in ("items", "keys", "values"):
            return None if "kwargs_items" in dis else set(call_kwargs.get(fn_name, set()))
    return _f9_literal_names(iter_node, scope, dis)


def _f9_iter_value(binding, dis):
    """The literal names an iterable binding denotes, or None when its switch is off or it is not one."""
    if binding is None:
        return None
    kind, payload = binding
    if kind == "iter":
        if "bindings" in dis:
            return None
        node, scope = payload
        return _f9_literal_names(node, scope, dis)
    if kind in ("for_iter", "comprehension_iter"):
        if kind in dis:
            return None
        iter_node, scope, kwarg, fn_name, call_kwargs = payload
        return _f9_resolve_loop(iter_node, scope, kwarg, fn_name, call_kwargs, dis)
    if kind == "kwiter":
        return None if "kwargs_names" in dis else set(payload)
    if kind == "kwitems":
        return None if "kwargs_items" in dis else set(payload)
    return None


def _f9_literal_names(node, scope, dis, _depth=0):
    """Every constant string a literal iterable yields, else None when it does not fold."""
    if _depth > 10:
        return None
    if isinstance(node, ast.Starred):
        return _f9_literal_names(node.value, scope, dis, _depth + 1)
    if isinstance(node, ast.Name):
        return _f9_iter_value(scope.lookup(node.id), dis)
    if isinstance(node, (ast.Tuple, ast.List, ast.Set)):
        found = set()
        for elt in node.elts:
            sub = _f9_literal_names(elt, scope, dis, _depth + 1)
            if sub is None:
                return None
            found |= sub
        return found
    value = _f9_fold(node, scope, dis)
    return {value} if value is not None else None


def _f9_dynamic_head(node, scope, dis):
    """The constant prefix of a partly-dynamic string expression, else None when it has none."""
    if isinstance(node, ast.BinOp) and isinstance(node.op, ast.Add):
        if "binop_string" in dis:
            return None
        return _f9_fold(node.left, scope, dis)
    if isinstance(node, ast.BinOp) and isinstance(node.op, ast.Mod):
        if "mod_string" in dis:
            return None
        return _f9_fold(node.left, scope, dis)
    if isinstance(node, ast.JoinedStr):
        out = []
        for value in node.values:
            if isinstance(value, ast.Constant) and isinstance(value.value, str):
                out.append(value.value)
            else:
                break
        return "".join(out)
    if isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute) and node.func.attr == "format":
        return _f9_const_str(node.func.value, scope, dis)
    return None


def _f9_name_set(node, scope, dis):
    """The names NODE denotes: a constant, a single bound Name, or a loop-target Name, else None."""
    if isinstance(node, ast.Constant) and isinstance(node.value, str):
        return {node.value}
    if isinstance(node, ast.Name):
        b = scope.lookup(node.id)
        if b is not None and b[0] == "const" and "bindings" not in dis:
            return {b[1]}
        return _f9_iter_value(b, dis)
    folded = _f9_fold(node, scope, dis)
    return {folded} if folded is not None else None


def _f9_dict_keys(node, scope, dis):
    """The string keys of a Dict literal or `dict(...)` call (resolving a bound name), else None."""
    if isinstance(node, ast.Name):
        if "bindings" in dis:
            return None
        b = scope.lookup(node.id)
        if b is not None and b[0] == "dict":
            inner, inner_scope = b[1]
            return _f9_dict_keys(inner, inner_scope, dis)
        return None
    if isinstance(node, ast.Dict):
        return [(_f9_const_str(k, scope, dis) if k is not None else None) for k in node.keys]
    if isinstance(node, ast.Call) and isinstance(node.func, ast.Name) and node.func.id == "dict":
        return [k.arg for k in node.keywords]
    return None


def _f9_dict_receiver(base, dis=()):
    """The receiver of a `vars(X)` / `X.__dict__` namespace dict, else None."""
    if isinstance(base, ast.Call) and isinstance(base.func, ast.Name) and base.func.id == "vars" and base.args:
        if "dict_vars" in dis:
            return None
        return _f9_dotted(base.args[0]) or "<unresolved>"
    if isinstance(base, ast.Attribute) and base.attr == "__dict__":
        return _f9_dotted(base.value) or "<unresolved>"
    return None


def _f9_dict_target(target, dis=()):
    """The receiver of a `patch.dict` target (`vars(X)`, `X.__dict__`, or a string), else None."""
    recv = _f9_dict_receiver(target, dis)
    if recv is not None:
        return recv
    if isinstance(target, ast.Constant) and isinstance(target.value, str):
        if "dict_string" in dis:
            return None
        value = target.value
        return value[:-len(".__dict__")] if value.endswith(".__dict__") else value
    return None


def _f9_callee_kind(func, scope, dis):
    """The patch-like kind of a callee: patch/object/multiple/dict/setattr/delattr, else None."""
    if isinstance(func, ast.Name):
        if func.id in ("setattr", "delattr"):
            return func.id
        if "alias" in dis:
            return None
        b = scope.lookup(func.id)
        if b is not None and b[0] == "patchalias":
            return b[1]
        return None
    if isinstance(func, ast.Attribute):
        attr = func.attr
        if attr in ("setattr", "delattr"):
            if "builtins_setattr" in dis:
                return None
            return attr if _f9_dotted(func.value) == "builtins" else None
        if attr == "patch":
            dotted = _f9_dotted(func.value)
            return "patch" if dotted is not None and dotted.split(".")[-1] == "mock" else None
        if attr in ("object", "multiple", "dict"):
            if "alias" in dis:
                return None
            base = func.value
            dotted = _f9_dotted(base)
            if dotted is not None and dotted.split(".")[-1] == "patch":
                return attr
            if isinstance(base, ast.Name):
                b = scope.lookup(base.id)
                if b is not None and b[0] == "patchalias" and b[1] == "patch":
                    return attr
            return None
        return None
    return None


def _f9_rebind(targets, scope, dis, record):
    """Record every F9 name a set of assignment/deletion targets rebinds; `Starred` is unwrapped."""
    for t in targets:
        if isinstance(t, ast.Starred):
            if "starred" not in dis:
                _f9_rebind([t.value], scope, dis, record)
        elif isinstance(t, ast.Attribute):
            record(_f9_dotted(t.value) or "<unresolved>", t.attr, scope)
        elif isinstance(t, ast.Subscript):
            if "subscript" in dis:
                continue
            recv = _f9_dict_receiver(t.value, dis)
            if recv is None:
                continue
            key = _f9_const_str(t.slice, scope, dis)
            if key is None:
                record(recv, "<unresolved>", scope)
            else:
                record(recv, key, scope)
        elif isinstance(t, (ast.Tuple, ast.List)):
            _f9_rebind(t.elts, scope, dis, record)


class _F9Scope:
    """One lexical scope: name -> its single binding, else unresolved when bound more than once."""

    __slots__ = ("parent", "events", "name", "walk", "shadow")

    def __init__(self, parent, name=None):
        self.parent = parent
        self.events = {}
        self.name = name
        self.walk = parent.walk if parent is not None else True
        self.shadow = parent.shadow if parent is not None else True

    def bind(self, name, kind, value):
        if name in self.events and not self.shadow:
            return
        self.events.setdefault(name, []).append((kind, value))

    def lookup(self, name):
        scope = self
        while scope is not None:
            events = scope.events.get(name)
            if events:
                return events[0] if len(events) == 1 else None
            if not scope.walk:
                break
            scope = scope.parent
        return None


def _f9_bind_value(name, value, scope):
    """Bind NAME to the single kind VALUE denotes: a patch alias, a constant, an iterable, or a dict."""
    alias = _f9_callee_kind(value, scope, ())
    if alias is not None:
        scope.bind(name, "patchalias", alias)
        return
    folded = _f9_fold(value, scope, ())
    if folded is not None:
        scope.bind(name, "const", folded)
        return
    if isinstance(value, (ast.Tuple, ast.List, ast.Set)):
        scope.bind(name, "iter", (value, scope))
        return
    if isinstance(value, ast.Dict) or (isinstance(value, ast.Call) and isinstance(value.func, ast.Name)
                                       and value.func.id == "dict"):
        scope.bind(name, "dict", (value, scope))
        return
    scope.bind(name, "other", None)


def _f9_collect(tree, dis=()):
    """One recursive pass: the node->scope map, every name binding, call keywords and outbox imports."""
    root = _F9Scope(None)
    root.walk = "outer_scope" not in dis
    root.shadow = "shadow" not in dis
    node_scope = {}
    outbox_imports = set()
    call_kwargs = {}
    for node in ast.walk(tree):
        if isinstance(node, ast.Call):
            fn = node.func
            callee = fn.attr if isinstance(fn, ast.Attribute) else (fn.id if isinstance(fn, ast.Name) else None)
            if callee:
                for kw in node.keywords:
                    if kw.arg:
                        call_kwargs.setdefault(callee, set()).add(kw.arg)

    def bind_target(target, kind, value, scope):
        for sub in ast.walk(target):
            if isinstance(sub, ast.Name):
                scope.bind(sub.id, kind, value)

    def walk(node, scope, kwarg, fn_name):
        node_scope[node] = scope
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            child = _F9Scope(scope, node.name)
            args = node.args
            for arg in list(args.posonlyargs) + list(args.args) + list(args.kwonlyargs):
                child.bind(arg.arg, "param", None)
            if args.vararg:
                child.bind(args.vararg.arg, "param", None)
            if args.kwarg:
                child.bind(args.kwarg.arg, "param", None)
            for default in list(args.defaults) + [d for d in args.kw_defaults if d is not None]:
                walk(default, scope, kwarg, fn_name)
            for dec in node.decorator_list:
                walk(dec, scope, kwarg, fn_name)
            inner_kwarg = args.kwarg.arg if args.kwarg else None
            for stmt in node.body:
                walk(stmt, child, inner_kwarg, node.name)
            return
        if isinstance(node, ast.ClassDef):
            for stmt in node.body:
                walk(stmt, scope, kwarg, fn_name)
            return
        if isinstance(node, (ast.For, ast.AsyncFor)):
            walk(node.iter, scope, kwarg, fn_name)
            bind_target(node.target, "for_iter", (node.iter, scope, kwarg, fn_name, call_kwargs), scope)
            for stmt in node.body:
                walk(stmt, scope, kwarg, fn_name)
            for stmt in node.orelse:
                walk(stmt, scope, kwarg, fn_name)
            return
        if isinstance(node, (ast.ListComp, ast.SetComp, ast.GeneratorExp, ast.DictComp)):
            for gen in node.generators:
                walk(gen.iter, scope, kwarg, fn_name)
                bind_target(gen.target, "comprehension_iter",
                            (gen.iter, scope, kwarg, fn_name, call_kwargs), scope)
            for child in ast.iter_child_nodes(node):
                walk(child, scope, kwarg, fn_name)
            return
        if isinstance(node, ast.Assign):
            for target in node.targets:
                if isinstance(target, ast.Name):
                    _f9_bind_value(target.id, node.value, scope)
            walk(node.value, scope, kwarg, fn_name)
            return
        if isinstance(node, ast.AnnAssign) and node.value is not None and isinstance(node.target, ast.Name):
            _f9_bind_value(node.target.id, node.value, scope)
            walk(node.value, scope, kwarg, fn_name)
            return
        if isinstance(node, ast.Import):
            for alias in node.names:
                if alias.name == "anjirlib.core.outbox":
                    outbox_imports.add(alias.asname or "outbox")
            return
        if isinstance(node, ast.ImportFrom):
            mod = node.module or ""
            for alias in node.names:
                if mod == "anjirlib.core" and alias.name == "outbox":
                    outbox_imports.add(alias.asname or "outbox")
                elif mod.split(".")[-1] == "mock" and alias.name == "patch":
                    scope.bind(alias.asname or "patch", "patchalias", "patch")
            return
        for child in ast.iter_child_nodes(node):
            walk(child, scope, kwarg, fn_name)

    for stmt in tree.body:
        walk(stmt, root, None, None)
    return root, node_scope, call_kwargs, outbox_imports


# Dynamic sites that already exist in the real suite and touch no F9 name: (file, function, receiver text).
F9_DYNAMIC_SITE_ALLOWLIST = {
    ("test_handoffs.py", "main_", "handoffs"):
        "F10 helper loop patches handoffs members by keyword; no F9 name flows through it",
}


def _f9_scan(source, disabled=(), filename="<virtual>"):
    """Return the set of (name, receiver) violations for every patch/rebind of an F9 name in SOURCE.

    This is a *static literal/loop complement*, not a complete defence against arbitrary Python. It folds
    the forms it can see (`mock.patch`/aliases, `patch.object`/`multiple`/`dict` including the
    `in_dict=`/`values=` keyword forms with constant keys, `setattr`/`delattr`/`builtins.setattr`, and the
    `Assign`/`AnnAssign`/`AugAssign`/`For`/`With`/`Delete` targets, `Starred` unwrapped, `X.__dict__`/
    `vars(X)` subscripts and `.update`) through a scope-correct, single, unambiguous binding. An F9 name on
    a verified `core_outbox`/`outbox`/`anjirlib.core.outbox` import is clean; an F9 name on any other
    receiver, or any receiver/name that does not fold, is flagged `<unresolved>` unless the exact (file,
    function, receiver) site is in `F9_DYNAMIC_SITE_ALLOWLIST`. A non-literal or deliberately obfuscated
    form the scanner does not model is out of scope: the runtime facade guard in `tests/support.py` is the
    exact enforcement for every patch mechanism that reaches attribute assignment or deletion of an F9 name
    on the `anjir` facade. `disabled` names the scanner branch a control proves load-bearing.
    """
    dis = set(disabled)
    tree = ast.parse(source, "<virtual>")
    root, node_scope, call_kwargs, outbox_imports = _f9_collect(tree, dis)
    if dis:
        full_root, full_node_scope, _, _ = _f9_collect(tree, ())
    else:
        full_root, full_node_scope = root, node_scope

    def make_processor(disabled, root, node_scope):
        def is_allowed(receiver):
            if "verify_allowed" in disabled:
                return receiver in F9_ALLOWED_RECEIVERS
            if receiver == "anjirlib.core.outbox":
                return True
            if receiver in ("core_outbox", "outbox"):
                return receiver in outbox_imports
            return False

        def process(node):
            found = set()

            def record(receiver, name, scope):
                if "wrong_core" in disabled and receiver not in ("anjir", "anjir.outbox", "<unresolved>"):
                    return
                if is_allowed(receiver):
                    return
                if "unresolved" in disabled and (receiver == "<unresolved>" or name == "<unresolved>"):
                    return
                if "name_unresolved" in disabled and name == "<unresolved>":
                    return
                if name == "<unresolved>":
                    fn = scope.name if scope is not None and scope.name else ""
                    if (filename, fn, receiver) in F9_DYNAMIC_SITE_ALLOWLIST \
                            and ("allowlist_kwarg" in disabled
                                 or not (call_kwargs.get(fn, set()) & set(F9_NAMES))):
                        return
                    found.add((name, receiver))
                elif name in F9_NAMES:
                    found.add((name, receiver))

            def receiver_text(node):
                if isinstance(node, ast.Constant) and isinstance(node.value, str):
                    return node.value
                return _f9_dotted(node) or "<unresolved>"

            def driven(node, scope):
                out = set()
                for sub in ast.walk(node):
                    if isinstance(sub, ast.Name):
                        names = _f9_iter_value(scope.lookup(sub.id), disabled)
                        if names:
                            out |= names
                return out

            def emit_names(recv, names, scope):
                if names is None:
                    record(recv, "<unresolved>", scope)
                else:
                    for nm in names:
                        record(recv, nm, scope)

            def emit_map(recv, keys, key_node, scope, unresolved_switch):
                if keys is not None and all(k is not None for k in keys):
                    for key in keys:
                        record(recv, key, scope)
                    return
                names = driven(key_node, scope) if key_node is not None else set()
                if names:
                    for nm in names:
                        record(recv, nm, scope)
                elif unresolved_switch not in disabled:
                    record(recv, "<unresolved>", scope)

            def patch_arg(node, scope, kw):
                if kw and "target" in disabled:
                    return
                if isinstance(node, ast.Constant) and isinstance(node.value, str) and "string" in disabled:
                    return
                if isinstance(node, ast.Starred):
                    if "missing" not in disabled:
                        record("<unresolved>", "<unresolved>", scope)
                    return
                folded = _f9_fold(node, scope, disabled)
                if folded is not None:
                    if "." in folded:
                        recv, _, nm = folded.rpartition(".")
                        record(recv, nm, scope)
                    else:
                        record("<unresolved>", folded, scope)
                    return
                if (kw and "target_dynamic" in disabled) or (not kw and "dynamic" in disabled):
                    return
                head = _f9_dynamic_head(node, scope, disabled)
                if not head:
                    record("<unresolved>", "<unresolved>", scope)
                    return
                if head.endswith("."):
                    recv = head[:-1]
                elif "." in head:
                    recv = head.rsplit(".", 1)[0]
                else:
                    recv = "<unresolved>"
                names = driven(node, scope)
                if names:
                    for nm in names:
                        record(recv, nm, scope)
                else:
                    record(recv, "<unresolved>", scope)

            if isinstance(node, ast.Call):
                scope = node_scope.get(node) or root
                kind = _f9_callee_kind(node.func, scope, disabled)
                if kind == "patch":
                    args = node.args
                    has_target = any(k.arg == "target" for k in node.keywords)
                    if args and isinstance(args[0], ast.Starred):
                        if "missing" not in disabled:
                            record("<unresolved>", "<unresolved>", scope)
                    elif args:
                        patch_arg(args[0], scope, False)
                    for k in node.keywords:
                        if k.arg == "target":
                            patch_arg(k.value, scope, True)
                    if not args and not has_target and "missing" not in disabled:
                        record("<unresolved>", "<unresolved>", scope)
                elif kind == "object":
                    recv_node = node.args[0] if node.args else None
                    name_node = node.args[1] if len(node.args) >= 2 else None
                    kw_form = False
                    for k in node.keywords:
                        if k.arg == "target":
                            recv_node, kw_form = k.value, True
                        elif k.arg == "attribute":
                            name_node, kw_form = k.value, True
                    if kw_form and "object_keyword" in disabled:
                        pass
                    elif isinstance(recv_node, ast.Starred) or isinstance(name_node, ast.Starred):
                        if "missing" not in disabled:
                            record("<unresolved>", "<unresolved>", scope)
                    elif recv_node is None and name_node is None:
                        record("<unresolved>", "<unresolved>", scope)
                    elif isinstance(name_node, ast.Constant) and "object" in disabled:
                        pass
                    elif not isinstance(name_node, ast.Constant) and "object_dynamic" in disabled:
                        pass
                    else:
                        recv = receiver_text(recv_node) if recv_node is not None else "<unresolved>"
                        if name_node is None:
                            record(recv, "<unresolved>", scope)
                        else:
                            emit_names(recv, _f9_name_set(name_node, scope, disabled), scope)
                elif kind == "multiple":
                    recv_node = node.args[0] if node.args else None
                    kw_form = False
                    for k in node.keywords:
                        if k.arg == "target":
                            recv_node, kw_form = k.value, True
                    if kw_form and "multiple_keyword" in disabled:
                        pass
                    elif isinstance(recv_node, ast.Constant) and "multiple_string" in disabled:
                        pass
                    else:
                        recv = receiver_text(recv_node) if recv_node is not None else "<unresolved>"
                        for k in node.keywords:
                            if k.arg and k.arg != "target" and "multiple" not in disabled:
                                record(recv, k.arg, scope)
                            elif k.arg is None and "multiple_map" not in disabled:
                                emit_map(recv, _f9_dict_keys(k.value, scope, disabled), k.value, scope,
                                         "multiple_map")
                elif kind == "dict" and "patch_dict" not in disabled:
                    target_node = node.args[0] if node.args else None
                    for k in node.keywords:
                        if k.arg == "in_dict":
                            target_node = k.value
                    recv = _f9_dict_target(target_node, disabled) if target_node is not None else None
                    if recv is not None:
                        keys_node = node.args[1] if len(node.args) >= 2 else None
                        for k in node.keywords:
                            if k.arg in (None, "values"):
                                keys_node = k.value
                        keys = _f9_dict_keys(keys_node, scope, disabled) if keys_node is not None else None
                        emit_map(recv, keys, keys_node, scope, "dict_unresolved_keys")
                elif kind in ("setattr", "delattr"):
                    if kind == "delattr" and "delattr" in disabled:
                        pass
                    elif len(node.args) < 2:
                        if "missing" not in disabled:
                            record("<unresolved>", "<unresolved>", scope)
                    else:
                        recv_node, name_node = node.args[0], node.args[1]
                        if isinstance(recv_node, ast.Starred) or isinstance(name_node, ast.Starred):
                            if "missing" not in disabled:
                                record("<unresolved>", "<unresolved>", scope)
                        elif kind == "setattr" and isinstance(name_node, ast.Constant) and "setattr" in disabled:
                            pass
                        elif kind == "setattr" and not isinstance(name_node, ast.Constant) \
                                and "setattr_dynamic" in disabled:
                            pass
                        else:
                            recv = receiver_text(recv_node)
                            emit_names(recv, _f9_name_set(name_node, scope, disabled), scope)
                if "update" not in disabled and isinstance(node.func, ast.Attribute) and node.func.attr == "update":
                    recv = _f9_dict_receiver(node.func.value, disabled)
                    if recv is not None:
                        for k in node.keywords:
                            if k.arg:
                                record(recv, k.arg, scope)
                            elif k.arg is None:
                                emit_map(recv, _f9_dict_keys(k.value, scope, disabled), k.value, scope,
                                         "dict_unresolved_keys")
            else:
                scope = node_scope.get(node) or root
                targets = None
                if isinstance(node, ast.Assign) and "assign" not in disabled:
                    targets = node.targets
                elif isinstance(node, ast.AnnAssign) and "assign" not in disabled:
                    targets = [node.target]
                elif isinstance(node, ast.AugAssign) and "augassign" not in disabled:
                    targets = [node.target]
                elif isinstance(node, (ast.For, ast.AsyncFor)) and "for_target" not in disabled:
                    targets = [node.target]
                elif isinstance(node, ast.Delete) and "delete" not in disabled:
                    targets = node.targets
                elif isinstance(node, (ast.With, ast.AsyncWith)) and "with_target" not in disabled:
                    targets = [item.optional_vars for item in node.items if item.optional_vars is not None]
                if targets:
                    _f9_rebind(targets, scope, disabled, record)
            return found

        return process

    proc_cur = make_processor(dis, root, node_scope)
    proc_full = make_processor(set(), full_root, full_node_scope) if dis else None
    hits = set()
    for node in ast.walk(tree):
        current = proc_cur(node)
        if not current:
            continue
        if proc_full is not None and not any(nm != "<unresolved>" for nm, _ in current):
            if any(nm != "<unresolved>" for nm, _ in proc_full(node)):
                continue
        hits |= current
    return hits


_F9_BRANCH_BADS = {
    "object": ('mock.patch.object(anjir, "codex_stop")', {"object"}),
    "string": ('mock.patch("anjir.codex_stop")', {"string"}),
    "target": ('mock.patch(target="anjir._drain_outbox")', {"target"}),
    "multiple": ('mock.patch.multiple(anjir, codex_stop=None)', {"multiple"}),
    "setattr": ('setattr(anjir, "outbox_write", None)', {"setattr"}),
    "tuple_list": ('anjir.codex_stop, y = None, None', {"assign"}),
    "joinedstr_binop": ('for n in ["codex_stop"]:\n    mock.patch(f"anjir.{n}")', {"dynamic"}),
    "keyword_helper": ('def _p(**m):\n    for k in m:\n        mock.patch(f"anjir.{k}")\n'
                       'def _q():\n    _p(codex_stop=None)', {"kwargs_names"}),
    "object_loop": ('for n in ("codex_stop",):\n    mock.patch.object(anjir, n)', {"object_dynamic"}),
    "setattr_loop": ('for n in ("codex_stop",):\n    setattr(anjir, n, None)', {"setattr_dynamic"}),
    "multiple_map": ('mock.patch.multiple(anjir, **{"codex_stop": None})', {"multiple_map"}),
    "wrong_core": ('mock.patch.object(core_notices, "codex_stop")', {"wrong_core"}),
    "object_loop_outbox": ('for n in ("codex_stop",):\n    mock.patch.object(anjir.outbox, n)',
                           {"object_dynamic"}),
    "object_loop_wrong_core": ('for n in ("codex_stop",):\n    mock.patch.object(core_notices, n)',
                               {"object_dynamic"}),
    "setattr_loop_outbox": ('for n in ("codex_stop",):\n    setattr(anjir.outbox, n, None)',
                            {"setattr_dynamic"}),
    "dynamic_string_wrong_core": ('for n in ["codex_stop"]:\n    mock.patch(f"anjirlib.core.notices.{n}")',
                                  {"dynamic"}),
    "multiple_string_anjir": ('mock.patch.multiple("anjir", codex_stop=None)', {"multiple_string"}),
    "multiple_string_outbox": ('mock.patch.multiple("anjir.outbox", codex_stop=None)', {"multiple_string"}),
    "target_dynamic": ('for n in ["codex_stop"]:\n    mock.patch(target=f"anjir.{n}")', {"target_dynamic"}),
    "object_keyword": ('mock.patch.object(anjir, attribute="codex_stop")', {"object_keyword"}),
    "object_target_keyword": ('mock.patch.object(target=anjir, attribute="codex_stop")', {"object_keyword"}),
    "multiple_keyword": ('mock.patch.multiple(target=anjir, codex_stop=None)', {"multiple_keyword"}),
    "binop_string": ('mock.patch("anjir." + "codex_stop")', {"binop_string"}),
    "mod_string": ('for n in ["codex_stop"]:\n    mock.patch("anjir.%s" % n)', {"mod_string"}),
    "joined_string": ('M = "anjir"\nmock.patch(f"{M}.codex_stop")', {"joined_string"}),
    "comprehension_iter": ('[mock.patch.object(anjir, n) for n in ("codex_stop",)]', {"comprehension_iter"}),
    "named_iter": ('N = ("codex_stop",)\nfor n in N:\n    mock.patch.object(anjir, n)', {"bindings"}),
    "outer_scope_iter": ('def _o():\n    for n in ("codex_stop",):\n        def _i():\n'
                         '            mock.patch.object(anjir, n)\n        _i()', {"outer_scope"}),
    "map_loop": ('for n in ("codex_stop",):\n    mock.patch.multiple(anjir, **{n: None})', {"multiple_map"}),
    "map_name": ('d = {"codex_stop": None}\nmock.patch.multiple(anjir, **d)', {"multiple_map"}),
    "map_dict_call": ('mock.patch.multiple(anjir, **dict(codex_stop=None))', {"multiple_map"}),
    "unresolved_object": ('mock.patch.object(importlib.import_module("anjir"), "codex_stop")', {"unresolved"}),
    "unresolved_subscript": ('mock.patch.object(sys.modules["anjir"], "codex_stop")', {"unresolved"}),
    "unresolved_setattr": ('setattr(sys.modules["anjir"], "codex_stop", None)', {"unresolved"}),
    "starred_target": ('a, *anjir.codex_stop = 1, 2', {"starred"}),
    "augassign_target": ('anjir.OUTBOX_TTL += 1', {"augassign"}),
    "with_target": ('with x as anjir.codex_stop:\n    pass', {"with_target"}),
    "for_target": ('for anjir.codex_stop in ():\n    pass', {"for_target"}),
    "patch_dict": ('mock.patch.dict(anjir.__dict__, {"codex_stop": None})', {"patch_dict"}),
    "dict_values_kw": ('mock.patch.dict(anjir.__dict__, values={"codex_stop": None})', {"patch_dict"}),
    "dict_in_dict": ('mock.patch.dict(in_dict=anjir.__dict__, values={"codex_stop": None})',
                     {"patch_dict"}),
    "dict_in_dict_vars": ('mock.patch.dict(in_dict=vars(anjir), values={"codex_stop": None})',
                          {"patch_dict"}),
    # round 4: names, receivers and targets must fold through a scope-correct, single binding.
    "f1_unrelated_loop": ('def f(name):\n    for x in ("a",):\n        pass\n'
                          '    mock.patch.object(anjir, name)', {"object_dynamic"}),
    "f1_module_loop": ('for x in ("a",):\n    pass\ndef f(name):\n    setattr(anjir, name, None)',
                       {"setattr_dynamic"}),
    "f1_kwargs_helper": ('def _p(obj, **m):\n    for k in m:\n        pass\n'
                         '    mock.patch.object(obj, name)', {"object_dynamic"}),
    "f1_dynamic_string": ('def f(name):\n    for x in ("a",):\n        pass\n'
                          '    mock.patch("anjir." + name)', {"dynamic"}),
    "f2_rebind": ('T = "anjir.safe"\nT = "anjir.codex_stop"\nmock.patch(T)', {"shadow"}),
    "f2_cross_scope": ('def g():\n    n = "safe"\ndef f(names):\n    for n in names:\n'
                       '        mock.patch.object(anjir, n)', {"object_dynamic"}),
    "f3_kwargs_items": ('def _p(**m):\n    for k, v in m.items():\n        mock.patch.object(handoffs, k)\n'
                        '_p(codex_stop=None)', {"kwargs_items"}),
    "f4_alias_assign": ('po = mock.patch.object\npo(anjir, "codex_stop")', {"alias"}),
    "f4_alias_import": ('from unittest.mock import patch as p\np("anjir.codex_stop")', {"alias"}),
    "f4_builtins_setattr": ('import builtins\nbuiltins.setattr(anjir, "codex_stop", None)',
                            {"builtins_setattr"}),
    "f4_starred_args": ('a = None\nmock.patch.object(*a)', {"missing"}),
    "f5_vars": ('mock.patch.dict(vars(anjir), {"codex_stop": None})', {"dict_vars"}),
    "f5_string_dict": ('mock.patch.dict("anjir.__dict__", {"codex_stop": None})', {"dict_string"}),
    "f5_unresolved_keys": ('d = something()\nmock.patch.dict(anjir.__dict__, d)', {"dict_unresolved_keys"}),
    "f7_del": ('del anjir.codex_stop', {"delete"}),
    "f7_delattr": ('delattr(anjir, "codex_stop")', {"delattr"}),
    "f7_dict_subscript": ('anjir.__dict__["codex_stop"] = x', {"subscript"}),
    "f7_vars_subscript": ('vars(anjir)["codex_stop"] = x', {"subscript"}),
    "f7_dict_update": ('anjir.__dict__.update(codex_stop=None)', {"update"}),
    "f8_alias_receiver": ('import anjir as core_outbox\nmock.patch.object(core_outbox, "codex_stop")',
                          {"verify_allowed"}),
    "f3_allowlist_kwarg": ('def main_(self, **patches):\n'
                           '    for k, v in os.environ.items():\n        pass\n'
                           '    for k, v in patches.items():\n        mock.patch.object(handoffs, k)\n'
                           'def _q():\n    self.main_({}, codex_stop=None)',
                           {"allowlist_kwarg"}, "test_handoffs.py"),
}


def _f9_module_bindings(stmts):
    found = []
    for node in stmts:
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            found.append({node.name})
        elif isinstance(node, ast.Assign):
            found.append({t.id for t in node.targets if isinstance(t, ast.Name)})
        elif isinstance(node, ast.AnnAssign) and node.value is not None and isinstance(node.target, ast.Name):
            found.append({node.target.id})
        elif isinstance(node, ast.Try):
            for sub in (node.body, node.orelse, node.finalbody):
                found += _f9_module_bindings(sub)
            for handler in node.handlers:
                found += _f9_module_bindings(handler.body)
        elif isinstance(node, ast.If):
            found += _f9_module_bindings(node.body) + _f9_module_bindings(node.orelse)
    return found


def _f9_all_imports(tree):
    """Every module imported anywhere in the tree, including nested functions/classes."""
    imported = set()
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            imported |= {a.name.split(".")[0] for a in node.names}
        elif isinstance(node, ast.ImportFrom) and node.module:
            imported.add(node.module.split(".")[0])
    return imported


def _f9_module_level_imports(stmts):
    """Imports reachable at module initialization only: top-level statements, descending into top-level
    `if`/`try` blocks (never into functions or classes)."""
    found = set()
    for node in stmts:
        if isinstance(node, ast.Import):
            found |= {a.name.split(".")[0] for a in node.names}
        elif isinstance(node, ast.ImportFrom) and node.module:
            found.add(node.module.split(".")[0])
        elif isinstance(node, ast.Try):
            subs = list(node.body) + list(node.orelse) + list(node.finalbody)
            for handler in node.handlers:
                subs += list(handler.body)
            found |= _f9_module_level_imports(subs)
        elif isinstance(node, ast.If):
            found |= _f9_module_level_imports(list(node.body) + list(node.orelse))
    return found


# finding 1: when True the `support` import must be at module initialization. Disabling it (the mutation)
# makes the virtual-bad control below accept a nested `import support`, so this named test fails on the
# first run -- proving the module-level restriction is load-bearing.
_F9_IMPORT_MODULE_LEVEL_ONLY = True


def _f9_support_import_violation(mod_tree, module_level_only):
    """True when a module imports `anjir`/`anjirlib` but not `support` at module initialization."""
    all_imports = _f9_all_imports(mod_tree)
    if not (all_imports & {"anjir", "anjirlib"}):
        return False
    source = _f9_module_level_imports(mod_tree.body) if module_level_only else all_imports
    return "support" not in source


class _RecordingMap:
    def __init__(self, inner):
        self.inner, self.indexed = inner, []

    def __getitem__(self, key):
        self.indexed.append(key)
        return self.inner[key]

    def get(self, key):
        return self.inner.get(key)


class TestOutboxStructural(Base):
    """F9 structural proofs: facade identity/no duplicate, one-way imports and module-attribute routes,
    the exhaustive patch-target scan, and the spool->drain->report->notices->handover integration."""

    def setUp(self):
        super().setUp()
        self.box = os.path.join(self.tmp.name, "proj")
        os.makedirs(self.box)
        self.thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"
        self.fake = FakeCodex(started=time.time() - 60, model="m")
        self.ad = {"claude": self.fake, "codex": self.fake}
        # SO Task 6 D12: every send needs a non-null project. The Codex drain resolves its cwd to p too.
        original, sessions.project_id = sessions.project_id, lambda cwd: "p"
        self.addCleanup(setattr, sessions, "project_id", original)
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, self.box, None, "t", adapters=self.ad)
        anjir.open_conversation(self.conn, "c1", "p", max_hops=6)

    def test_f9_facade_identity_and_no_duplicate(self):
        """All eleven moved names are the identical object in facade and core, with no facade binding.

        Mutations: restore `OUTBOX_TTL = 1800` in the facade, or define a facade `codex_stop`
        -> the identity/AST assertion must fail.
        """
        for name in F9_NAMES:
            with self.subTest(name=name):
                self.assertIs(getattr(anjir, name), getattr(core_outbox, name))
        moved = set(F9_NAMES)
        with open(anjir.__file__) as f:
            facade_tree = ast.parse(f.read(), anjir.__file__)
        for names in _f9_module_bindings(facade_tree.body):
            clash = sorted(names & moved)
            with self.subTest(node=sorted(names)):
                self.assertEqual(clash, [], f"anjir.py redefines moved name(s): {clash}")
        self.assertIn("UNDELIVERED_EVENTS", vars(anjir))
        self.assertNotIn("UNDELIVERED_EVENTS", vars(core_outbox))
        self.assertIs(anjir.outbox, core_outbox)

    def test_f9_import_direction_and_facade_routes(self):
        """outbox.py imports only stdlib plus its nine core module aliases and `AnjirError`; its collaborator
        calls are module-attribute reads at call time; the facade routes reach the outbox module attributes.

        Mutations: `import anjir`; a facade `open_messages`; default/local capture of `notices.open_messages`;
        `_DEFAULT = adapters_module.ADAPTERS`; `from ...adapters import ADAPTERS`; drop the CLI adapters keyword
        -> each breaks a named AST/default/map/spy assertion below.
        """
        with open(core_outbox.__file__) as f:
            tree = ast.parse(f.read(), core_outbox.__file__)
        aliases, from_imports = {}, []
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
                    self.assertNotEqual(mod.split(".")[0], "anjir", "outbox.py must not import the facade")
                if mod.startswith("anjirlib."):
                    from_imports.append((mod, [a.name for a in node.names]))
        self.assertEqual(aliases, F9_CORE_ALIASES)
        self.assertEqual(from_imports, [("anjirlib.core.errors", ["AnjirError"])],
                         "AnjirError must be the sole core ImportFrom")
        funcs = {n.name: n for n in tree.body if isinstance(n, ast.FunctionDef)}
        # no collaborator attribute is captured in a function default (proves call-time lookup).
        for name, node in funcs.items():
            for d in list(node.args.defaults) + [x for x in node.args.kw_defaults if x is not None]:
                for sub in ast.walk(d):
                    if isinstance(sub, ast.Attribute) and isinstance(sub.value, ast.Name) \
                            and sub.value.id in F9_COLLABORATORS:
                        self.fail(f"{name} captures {sub.value.id}.{sub.attr} in a default")
        # spec §4: capturing a dependency in a module-level assignment must fail (e.g. `_gc = protocol.get_conv`).
        for node in tree.body:
            if not isinstance(node, (ast.Assign, ast.AnnAssign)):
                continue
            for sub in ast.walk(node.value):
                if isinstance(sub, ast.Attribute) and isinstance(sub.value, ast.Name) \
                        and sub.value.id in F9_COLLABORATORS:
                    self.fail(f"module-level assignment captures {sub.value.id}.{sub.attr}")
        # exact core collaborator call-pair sets (also catch a module-level capture used inside a function).
        def pairs(node):
            return {(c.func.value.id, c.func.attr) for c in ast.walk(node)
                    if isinstance(c, ast.Call) and isinstance(c.func, ast.Attribute)
                    and isinstance(c.func.value, ast.Name) and c.func.value.id in F9_COLLABORATORS}
        self.assertEqual(pairs(funcs["codex_stop"]), F9_CODEX_STOP_PAIRS)
        self.assertEqual(pairs(funcs["_drain_outbox"]), F9_DRAIN_PAIRS)
        self.assertEqual(pairs(funcs["_result"]), F9_RESULT_PAIRS)
        self.assertEqual(pairs(funcs["write_delivery_report"]), F9_REPORT_PAIRS)
        # default adapter map: codex_stop with no adapters reads core_outbox.adapters_module.ADAPTERS at call time.
        recmap = _RecordingMap(self.ad)
        payload = {"session_id": self.thread, "turn_id": "t1", "cwd": self.box, "model": "m",
                   "last_assistant_message": ""}
        with mock.patch.object(core_outbox.adapters_module, "ADAPTERS", recmap):
            core_outbox.codex_stop(self.conn, payload)
        self.assertIn("codex", recmap.indexed)
        # the codex-stop arm passes `adapters_module.ADAPTERS` (identical to `anjir.ADAPTERS`) explicitly (read,
        # never patched: the F6 scanner forbids an F9 facade ADAPTERS patch, so the identity is asserted
        # against the real object). SO2a Fix 9 (finding 2): `main` closes the connection it opens, so this
        # fixture hands it a fresh connection instead of the test's own shared `self.conn`, and asserts that
        # `main` closed it.
        real_connect = core_db.connect
        opened = []

        def fresh_connect(*args, **kwargs):
            conn = real_connect(*args, **kwargs)
            opened.append(conn)
            return conn

        with mock.patch.object(core_outbox, "codex_stop", return_value=None) as stop_spy, \
             mock.patch.object(core_db, "connect", side_effect=fresh_connect), \
             mock.patch.object(sys, "stdin", io.StringIO(json.dumps(payload))):
            self.assertEqual(anjir.main(["codex-stop"]), 0)
        stop_spy.assert_called_once()
        self.assertIs(stop_spy.call_args.kwargs["adapters"], anjir.ADAPTERS)
        self.assertEqual(len(opened), 1, "the codex-stop arm must be handed its own connection")
        with self.assertRaises(sqlite3.ProgrammingError):
            opened[0].execute("SELECT 1")  # closed by `main` before it returned
        self.assertEqual(self.conn.execute("SELECT 1").fetchone()[0], 1)  # the test's own conn is untouched
        # outbox-write and Codex wrap route to outbox.outbox_write; cwd is a temporary dir, restored after.
        old = os.getcwd()
        os.chdir(self.box)
        self.addCleanup(os.chdir, old)
        with mock.patch.object(core_outbox, "outbox_write", return_value="p") as write_spy, \
             contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(anjir.main(["outbox-write", "--conv", "c1", "--to", "cc", "hi"]), 0)
        write_spy.assert_called_once()
        with mock.patch.object(core_outbox, "outbox_write", return_value="p") as wrap_spy, \
             mock.patch.dict(os.environ, {"CODEX_THREAD_ID": self.thread}), \
             mock.patch.object(sys, "stdin", io.StringIO("body")), \
             contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(anjir.main(["wrap", "--title", "t"]), 0)
        wrap_spy.assert_called_once()

    def test_f9_whole_suite_patch_target_scan(self):
        """Whole-suite AST scan of every patch/rebind of the eleven F9 names, plus the runtime facade guard.

        The AST scan is a *static literal/loop complement*: it folds the forms it can see through a
        scope-correct, single, unambiguous binding and flags a non-verified receiver (or an unresolved name)
        as `<unresolved>`. It is not complete against arbitrary dynamic Python. The runtime guard installed
        by `tests/support.py` is the exact enforcement for every patch mechanism that reaches attribute
        assignment or deletion of an F9 name on the `anjir` facade; a dynamic wrong-core target, or a write
        that bypasses `type(anjir).__setattr__`/`__delattr__` (non-literal `__dict__`/`vars` writes,
        `types.ModuleType.__setattr__`, replacing the module class or `sys.modules["anjir"]`, or swallowing
        the guard error), is deliberate evasion and out of scope.

        Each scanner branch is proved load-bearing by a virtual-bad subtest and the real suite is clean. The
        runtime proof executes one control each for string `mock.patch`, `patch.object`, `patch.multiple`,
        `setattr`, `delattr`/`del`, an alias, `functools.partial`, and `getattr(mock.patch, "object")`; each
        must raise the guard `AssertionError` (naming the member and `core_outbox`) and leave the protected
        attribute unchanged. It performs no bypass write.
        """
        test_dir = os.path.dirname(os.path.abspath(__file__))
        # The runtime proof below is driven by the facade's own re-export of the moved names -- the
        # authoritative `from anjirlib.core.outbox import (...)` in anjir.py -- not by F9_NAMES itself, so a
        # member missing from the sole F9_NAMES tuple fails that member's own runtime assertion. This is not
        # a second name list; it is the source F9_NAMES must match.
        with open(anjir.__file__) as f:
            facade_tree = ast.parse(f.read(), anjir.__file__)
        reexport = set()
        for node in ast.walk(facade_tree):
            if isinstance(node, ast.ImportFrom) and node.module == "anjirlib.core.outbox":
                reexport |= {a.name for a in node.names}
        files = ["support.py"] + sorted(f for f in os.listdir(test_dir)
                                        if f.startswith("test_") and f.endswith(".py"))
        # import rule (plan revision 5 step 3): every discovered test_*.py that imports `anjir` or
        # `anjirlib` must import `support` at module initialization; the two named script loaders are exempt.
        F9_SUPPORT_EXEMPT = {"test_atria_usage.py", "test_quota.py"}
        for fname in files:
            if fname == "support.py":
                continue
            with open(os.path.join(test_dir, fname)) as f:
                mod_tree = ast.parse(f.read(), fname)
            imported = _f9_all_imports(mod_tree)
            with self.subTest(import_rule=fname):
                if fname in F9_SUPPORT_EXEMPT:
                    self.assertNotIn("anjir", imported)
                    self.assertNotIn("anjirlib", imported)
                else:
                    self.assertFalse(
                        _f9_support_import_violation(mod_tree, _F9_IMPORT_MODULE_LEVEL_ONLY),
                        f"{fname} imports anjir/anjirlib but not support at module initialization")
        # finding 1: an `import support` nested in a function (or class) must not satisfy the rule, because
        # the guard is then not installed at module load. This virtual-bad control depends on the
        # module-level restriction: disabling it makes the control (and so this test) fail on the first run.
        nested_support = ast.parse("import anjir\ndef _load():\n    import support\n")
        self.assertTrue(
            _f9_support_import_violation(nested_support, _F9_IMPORT_MODULE_LEVEL_ONLY),
            "a nested `import support` must be rejected by the module-level import rule")
        violations = set()
        for fname in files:
            with open(os.path.join(test_dir, fname)) as f:
                violations |= {(fname,) + hit for hit in _f9_scan(f.read(), filename=fname)}
        self.assertEqual(violations, set(), f"F9 name patched off core.outbox: {violations}")
        # each scanner branch is load-bearing: its virtual-bad input is caught, and disabling the branch drops it.
        for branch, spec in _F9_BRANCH_BADS.items():
            bad, dis = spec[0], spec[1]
            fname = spec[2] if len(spec) > 2 else "<virtual>"
            with self.subTest(branch=branch):
                self.assertTrue(_f9_scan(bad, filename=fname),
                                f"control: {branch} must detect its bad input")
                self.assertFalse(_f9_scan(bad, dis, filename=fname),
                                 f"disabling {branch} must drop the detection")
        # finding 3: the F10 helper's allowlist entry must not swallow an F9 keyword passed at a call site.
        with open(os.path.join(test_dir, "test_handoffs.py")) as f:
            handoffs_src = f.read()
        injected = handoffs_src.replace('start_text=slow, SESSION_START_BUDGET=1)', 'codex_stop=None)')
        self.assertNotEqual(injected, handoffs_src, "the injection anchor moved")
        self.assertTrue(_f9_scan(injected, filename="test_handoffs.py"),
                        "an F9 keyword at the allowlisted helper's call site must be flagged")
        self.assertEqual(_f9_scan(handoffs_src, filename="test_handoffs.py"), set())
        # good controls: the owning core receivers (verified by import) and unrelated names are clean.
        core_import = "import anjirlib.core.outbox as core_outbox\n"
        outbox_import = "import anjirlib.core.outbox as outbox\n"
        for ok in (core_import + 'mock.patch.object(core_outbox, "codex_stop")',
                   'mock.patch("anjirlib.core.outbox.outbox_write")',
                   core_import + 'mock.patch(target="core_outbox._drain_outbox")',
                   'mock.patch.object(handoffs, "_auto_name")',
                   'mock.patch.object(core_notices, "open_messages")',
                   'mock.patch.multiple(adapters_module, ADAPTERS=None)',
                   core_import + 'for n in ("codex_stop",):\n    mock.patch.object(core_outbox, n)',
                   outbox_import + 'for n in ("codex_stop",):\n    mock.patch.object(outbox, n)',
                   core_import + 'for n in ("codex_stop",):\n    setattr(core_outbox, n, None)',
                   'for n in ["codex_stop"]:\n    mock.patch(f"anjirlib.core.outbox.{n}")',
                   'mock.patch.multiple("anjirlib.core.outbox", codex_stop=None)',
                   outbox_import + 'mock.patch.multiple(outbox, codex_stop=None)',
                   core_import + 'mock.patch.object(core_outbox, attribute="codex_stop")',
                   core_import + 'mock.patch.object(target=core_outbox, attribute="codex_stop")',
                   core_import + 'mock.patch.multiple(target=core_outbox, codex_stop=None)',
                   core_import + 'for n in ["codex_stop"]:\n    mock.patch(target=f"core_outbox.{n}")',
                   core_import + 'mock.patch("core_outbox." + "codex_stop")',
                   core_import + 'for n in ["codex_stop"]:\n    mock.patch("core_outbox.%s" % n)',
                   core_import + 'M = "core_outbox"\nmock.patch(f"{M}.codex_stop")',
                   core_import + '[mock.patch.object(core_outbox, n) for n in ("codex_stop",)]',
                   core_import + 'N = ("codex_stop",)\nfor n in N:\n    mock.patch.object(core_outbox, n)',
                   core_import + 'def _o():\n    for n in ("codex_stop",):\n        def _i():\n'
                   '            mock.patch.object(core_outbox, n)\n        _i()',
                   core_import + 'for n in ("codex_stop",):\n    mock.patch.multiple(core_outbox, **{n: None})',
                   core_import + 'd = {"codex_stop": None}\nmock.patch.multiple(core_outbox, **d)',
                   core_import + 'mock.patch.multiple(core_outbox, **dict(codex_stop=None))',
                   core_import + 'mock.patch.dict(core_outbox.__dict__, {"codex_stop": None})',
                   core_import + 'with x as core_outbox.codex_stop:\n    pass',
                   core_import + 'for core_outbox.codex_stop in ():\n    pass',
                   core_import + 'core_outbox.OUTBOX_TTL += 1',
                   core_import + 'a, *core_outbox.codex_stop = 1, 2',
                   # round 4: the same forms on a verified import stay clean.
                   core_import + 'mock.patch.dict(vars(core_outbox), {"codex_stop": None})',
                   core_import + 'mock.patch.dict(in_dict=core_outbox.__dict__, values={"codex_stop": None})',
                   core_import + 'mock.patch.dict(in_dict=vars(core_outbox), values={"codex_stop": None})',
                   core_import + 'mock.patch.dict("core_outbox.__dict__", {"codex_stop": None})',
                   core_import + 'vars(core_outbox)["codex_stop"] = x',
                   core_import + 'core_outbox.__dict__["codex_stop"] = x',
                   core_import + 'core_outbox.__dict__.update(codex_stop=None)',
                   core_import + 'del core_outbox.codex_stop',
                   core_import + 'delattr(core_outbox, "codex_stop")',
                   'import builtins\n' + core_import + 'builtins.setattr(core_outbox, "codex_stop", None)',
                   core_import + 'po = mock.patch.object\npo(core_outbox, "codex_stop")',
                   core_import + 'from unittest.mock import patch as p\np("core_outbox.codex_stop")',
                   'mock.patch.dict(os.environ, {"X": "1"})',
                   'mock.patch.object(os.environ, "get")'):
            with self.subTest(ok=ok):
                self.assertEqual(_f9_scan(ok), set(), f"control falsely flagged: {ok}")

        # runtime proof: the facade guard installed by tests/support.py is the exact enforcement for every
        # patch mechanism that reaches attribute assignment/deletion of an F9 name on the facade. Each
        # control below runs through exec so the literal `anjir.<name>` text does not itself trip the static
        # scanner (which correctly forbids such a target); the guard still sees the real assignment. No
        # bypass write is performed.
        def guard_raises(code):
            with self.assertRaises(AssertionError) as cm:
                exec(code, {"anjir": anjir, "mock": mock, "functools": functools})
            return str(cm.exception)

        for name in sorted(reexport):
            with self.subTest(mechanism="setattr", name=name):
                self.assertIn(name, F9_NAMES,
                              f"moved name {name!r} must be in the sole F9_NAMES tuple")
                msg = guard_raises(f"setattr(anjir, {name!r}, None)")
                self.assertIn(name, msg)
                self.assertIn("core_outbox", msg)
                self.assertIs(getattr(anjir, name), getattr(core_outbox, name))
            with self.subTest(mechanism="delattr", name=name):
                msg = guard_raises(f"delattr(anjir, {name!r})")
                self.assertIn(name, msg)
                self.assertIn("core_outbox", msg)
                self.assertIs(getattr(anjir, name), getattr(core_outbox, name))

        for mechanism, code in (
            ("mock.patch string", 'mock.patch("anjir.OUTBOX_TTL").start()'),
            ("patch.object", 'mock.patch.object(anjir, "OUTBOX_TTL").start()'),
            ("patch.multiple", 'mock.patch.multiple(anjir, OUTBOX_TTL=1).start()'),
            ("setattr", 'setattr(anjir, "OUTBOX_TTL", 1)'),
            ("delattr", 'delattr(anjir, "OUTBOX_TTL")'),
            ("del", 'del anjir.OUTBOX_TTL'),
            ("alias", 'po = mock.patch.object\npo(anjir, "OUTBOX_TTL").start()'),
            ("functools.partial",
             'functools.partial(mock.patch.object, anjir, "OUTBOX_TTL")().start()'),
            ("getattr(mock.patch, \"object\")",
             'getattr(mock.patch, "object")(anjir, "OUTBOX_TTL").start()'),
        ):
            with self.subTest(mechanism=mechanism):
                msg = guard_raises(code)
                self.assertIn("OUTBOX_TTL", msg)
                self.assertIn("core_outbox", msg)
                self.assertIs(anjir.OUTBOX_TTL, core_outbox.OUTBOX_TTL)

    def test_f9_drain_stop_integration(self):
        """Spool write -> stop -> drain -> report, with a shared call log proving failure/expiry order and the
        post-drain notice/handover order.

        Mutations: swap the expiry remove/event order; omit the failure event; bypass `open_messages`; bypass
        the handover call; call a facade collaborator -> each breaks the log or module-call AST assertion.
        """
        log = []
        real_event = core_outbox.db.event
        real_remove = os.remove
        real_report = core_outbox.write_delivery_report
        base_watcher = self.start_watcher

        def _event(conn, kind, *a, **k):
            if kind in ("outbox_failed", "outbox_expired"):
                path = k.get("detail_path")
                log.append((kind, path, os.path.exists(path) if path else None))
            return real_event(conn, kind, *a, **k)

        def _remove(path):
            log.append(("remove", path))
            return real_remove(path)

        def _report(*a, **k):
            log.append("report")
            return real_report(*a, **k)

        def _open(*a, **k):
            log.append("open")
            return [object()]

        def _watcher(*a, **k):
            log.append("watcher")
            return base_watcher(*a, **k)

        def _handover(*a, **k):
            log.append("handover")

        patches = [mock.patch.object(core_outbox.db, "event", side_effect=_event),
                   mock.patch.object(core_outbox.os, "remove", side_effect=_remove),
                   mock.patch.object(core_outbox, "write_delivery_report", side_effect=_report),
                   mock.patch.object(core_notices, "notify_codex_seen",
                                     side_effect=lambda *a, **k: log.append("notify")),
                   mock.patch.object(core_notices, "open_messages", side_effect=_open),
                   mock.patch.object(core_notices, "start_watcher", side_effect=_watcher),
                   mock.patch.object(core_handover, "_handover_checks_safely", side_effect=_handover)]
        for p in patches:
            p.start()
            self.addCleanup(p.stop)

        bad = core_outbox.outbox_write(self.box, "c1", [], "lost", thread=self.thread)
        exp = core_outbox.outbox_write(self.box, "c1", ["cc"], "old", thread=self.thread)
        os.utime(exp, (time.time() - 2000, time.time() - 2000))  # older than OUTBOX_TTL
        pre = core_outbox.outbox_write(self.box, "c1", ["cc"], "pre-turn", thread=self.thread)
        os.utime(pre, (self.fake.started - 5, self.fake.started - 5))
        other = core_outbox.outbox_write(self.box, "c1", ["cc"], "other", thread="another-thread")
        core_outbox.outbox_write(self.box, "c1", ["cc"], "hello", thread=self.thread)
        payload = {"session_id": self.thread, "turn_id": "t1", "cwd": self.box, "model": "m",
                   "last_assistant_message": ""}
        core_outbox.codex_stop(self.conn, payload, adapters=self.ad)
        # files that are not this turn's are left alone.
        self.assertTrue(os.path.exists(pre))
        self.assertTrue(os.path.exists(other))
        self.assertFalse(os.path.exists(bad))
        self.assertFalse(os.path.exists(exp))
        # bad record: event recorded while the file exists, then removed.
        self.assertEqual([x for x in log if isinstance(x, tuple) and x[0] == "outbox_failed"],
                         [("outbox_failed", bad, True)])
        self.assertLess(log.index(("outbox_failed", bad, True)), log.index(("remove", bad)))
        # expired record: removed first, event recorded while the file is absent.
        self.assertEqual([x for x in log if isinstance(x, tuple) and x[0] == "outbox_expired"],
                         [("outbox_expired", exp, False)])
        self.assertLess(log.index(("remove", exp)), log.index(("outbox_expired", exp, False)))
        # post-drain order: report, notify, open, watcher, handover.
        self.assertEqual([x for x in log if isinstance(x, str)],
                         ["report", "notify", "open", "watcher", "handover"])
        with open(os.path.join(self.box, ".anjir", "delivery", f"{self.thread}.json")) as f:
            rep = json.load(f)
        self.assertEqual(set(rep), {"version", "drained_at", "results"})
        # no facade collaborator is reachable from the moved module.
        with open(core_outbox.__file__) as f:
            src = ast.parse(f.read(), core_outbox.__file__)
        facade = [n.id for n in ast.walk(src) if isinstance(n, ast.Name) and n.id == "anjir"]
        self.assertEqual(facade, [], "core.outbox must not name the facade")

if __name__ == "__main__":
    unittest.main()


class TestMP2EventProvenance(Base):
    """MP2 Task 1 (R3, AC3): conversationless payload-cwd event ownership across all ten writers."""

    def setUp(self):
        super().setUp()
        self.work = os.path.join(self.tmp.name, "w")
        os.makedirs(self.work)
        self.fake = FakeCodex(started=time.time() - 60, model="unused")
        self.ad = {"claude": self.fake, "codex": self.fake}
        self.thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, self.work, None, "t", adapters=self.ad)
        anjir.upsert_session(self.conn, "terra", "codex", "t1", None, self.work, None, "t", adapters=self.ad)
        anjir.open_conversation(self.conn, "c1", "p", max_hops=6)
        self.repo = self.git_project("repoA", "proj-a")
        self.rootrepo = self.git_root("rootB")

    def git(self, repo, *args):
        return subprocess.run(["git", "-C", repo, *args], check=True, capture_output=True, text=True,
                              stdin=subprocess.DEVNULL, timeout=20)

    def git_project(self, name, project):
        repo = os.path.join(self.tmp.name, name)
        os.makedirs(repo)
        self.git(repo, "init", "-q")
        os.makedirs(os.path.join(repo, ".anjir"))
        with open(os.path.join(repo, ".anjir", "project.toml"), "w") as f:
            f.write(f'schema = 1\nid = "{project}"\n')
        self.git(repo, "add", ".anjir/project.toml")
        self.git(repo, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "-m", "root")
        return repo

    def git_root(self, name):
        repo = os.path.join(self.tmp.name, name)
        os.makedirs(repo)
        self.git(repo, "init", "-q")
        self.git(repo, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "root")
        return repo

    def payload(self, **kw):
        base = {"session_id": self.thread, "turn_id": "t1", "cwd": self.repo, "model": "m",
                "last_assistant_message": ""}
        base.update(kw)
        return base

    def stamp(self, kind, index=-1):
        rows = self.conn.execute("SELECT conv_id, project_id, detail FROM events WHERE kind=? ORDER BY id",
                                 (kind,)).fetchall()
        return types.SimpleNamespace(**dict(rows[index]))

    def test_mp2_payload_provenance_writer_audit(self):
        # R3 resolver variants: tracked explicit id, linked-worktree fallback, root-commit id.
        self.assertEqual(core_outbox._payload_project_id({"cwd": self.repo}), "proj-a")
        worktree = os.path.join(self.tmp.name, "wt")
        self.git(self.repo, "worktree", "add", "-q", "--detach", "--no-checkout", worktree, "HEAD")
        self.assertEqual(core_outbox._payload_project_id({"cwd": worktree}), "proj-a")
        root_sha = self.git(self.rootrepo, "rev-list", "--max-parents=0", "HEAD").stdout.strip()
        self.assertEqual(core_outbox._payload_project_id({"cwd": self.rootrepo}), root_sha)
        # R3 invalid cwd/metadata is null, never a guessed or process cwd value.
        bad = os.path.join(self.tmp.name, "badmeta")
        os.makedirs(os.path.join(bad, ".anjir"))
        with open(os.path.join(bad, ".anjir", "project.toml"), "w") as f:
            f.write('schema = 1\nid = "NOT VALID"\n')
        self.git(bad, "init", "-q")
        for value in (None, "", "w", os.path.join(self.tmp.name, "nope"), 3, "/tmp/\0x", bad):
            with self.subTest(cwd=value):
                self.assertIsNone(core_outbox._payload_project_id({"cwd": value}))
        self.assertIsNone(core_outbox._payload_project_id({}))
        # operational fallback versus provenance: process cwd is A, payload cwd absent -> null.
        old = os.getcwd()
        os.chdir(self.repo)
        self.addCleanup(os.chdir, old)
        self.assertIsNone(core_outbox._payload_project_id(self.payload(cwd=None)))
        before = tuple(self.conn.execute(f"SELECT COUNT(*) FROM {t}").fetchone()[0] for t in ("sessions", "projects"))
        core_outbox.codex_stop(self.conn, {"cwd": self.repo, "model": "m"}, adapters=self.ad)
        self.assertEqual(self.stamp("stop_payload_invalid").project_id, "proj-a")
        core_outbox.codex_stop(self.conn, {}, adapters=self.ad)
        self.assertIsNone(self.stamp("stop_payload_invalid").project_id)  # empty-key payload stays null
        after = tuple(self.conn.execute(f"SELECT COUNT(*) FROM {t}").fetchone()[0] for t in ("sessions", "projects"))
        self.assertEqual(after, before)  # attribution upserts no session and writes no project pointer
        # turn_window_unknown: supplied by codex_stop's resolved payload project.
        self.fake.started = None
        core_outbox.outbox_write(self.repo, "c1", ["cc"], "held", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertEqual(self.stamp("turn_window_unknown").project_id, "proj-a")
        for leftover in glob.glob(os.path.join(self.repo, ".anjir", "outbox", "*.json")):
            os.remove(leftover)
        # reply_failed: an unmatched reply header, stamped with the payload project.
        self.fake.started = time.time() - 60
        core_outbox.codex_stop(self.conn, self.payload(last_assistant_message="[reply_to=m-nope] answer"),
                               adapters=self.ad)
        self.assertEqual(self.stamp("reply_failed").project_id, "proj-a")
        # delivery_report_failed: a report write failure after a delivered result.
        report = os.path.join(self.repo, ".anjir", "delivery", f"{self.thread}.json")
        core_outbox.outbox_write(self.repo, "c1", ["cc"], "one", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        os.replace(report, report + ".bak")
        os.makedirs(report)  # occupy the report path: the atomic replace raises
        core_outbox.outbox_write(self.repo, "c1", ["cc"], "two", thread=self.thread)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertEqual(self.stamp("delivery_report_failed").project_id, "proj-a")
        os.rmdir(report)
        os.replace(report + ".bak", report)
        # notice_error: the notice step raising never loses the payload attribution.
        with mock.patch.object(core_notices, "notify_codex_seen", side_effect=RuntimeError("notice boom")):
            core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        self.assertEqual(self.stamp("notice_error").project_id, "proj-a")
        # delivery_report_skipped: keyword provenance on the helper, and the codex_stop caller passing it.
        core_outbox.write_delivery_report(self.conn, self.repo, "../../x", [{"status": "sent"}], time.time(),
                                          event_project_id="proj-a")
        self.assertEqual(self.stamp("delivery_report_skipped").project_id, "proj-a")
        core_outbox.outbox_write(self.repo, "c1", ["cc"], "skip", thread="../../x")
        core_outbox.codex_stop(self.conn, self.payload(session_id="../../x"), adapters=self.ad)
        self.assertEqual(self.stamp("delivery_report_skipped").project_id, "proj-a")
        # outbox_failed: a malformed record with no valid conversation still carries the payload project.
        spool = os.path.join(self.repo, ".anjir", "outbox")
        os.makedirs(spool, exist_ok=True)
        for leftover in glob.glob(os.path.join(spool, "*.json")):
            os.remove(leftover)
        with open(os.path.join(spool, "bad.json"), "w") as f:
            json.dump({"thread": self.thread, "conv": "missing-conv", "to": [], "text": "boom"}, f)
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad)
        event = self.stamp("outbox_failed")
        self.assertEqual((event.conv_id, event.project_id), ("missing-conv", "proj-a"))
        self.assertIn("boom", event.detail)
        # outbox_expired: another thread's expired file does not change the payload's cwd provenance.
        expired = os.path.join(spool, "expired.json")
        with open(expired, "w") as f:
            json.dump({"thread": "01a0c6d4-dd40-7472-85b5-000000000002", "conv": "c1", "to": ["cc"], "text": "old"}, f)
        os.utime(expired, (time.time() - 7200, time.time() - 7200))
        core_outbox.codex_stop(self.conn, self.payload(), adapters=self.ad, now=time.time())
        self.assertEqual(self.stamp("outbox_expired").project_id, "proj-a")
        # codex_stop_error: the outer CLI hook failure, stamped from the payload it already parsed.
        real_connect = core_db.connect
        with mock.patch.object(core_outbox, "codex_stop", side_effect=RuntimeError("outer boom")), \
                mock.patch.object(core_db, "connect", side_effect=real_connect), \
                mock.patch.object(sys, "stdin", io.StringIO(json.dumps({"cwd": self.repo}))):
            self.assertEqual(anjir.main(["codex-stop"]), 0)
        self.assertEqual(self.stamp("codex_stop_error").project_id, "proj-a")
        # notice_failed: conversation-backed notice ownership; an absent conversation invents no stamp.
        with core_db.tx(self.conn):
            self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                              " updated_at, expects_reply, recipient_log_offset) VALUES"
                              "('m-notice','terra','c1','cc','waiting','sent',?,?,1,0)", (time.time(), time.time()))
            self.conn.execute("INSERT INTO notices(msg_id, recipient, condition, sent_at)"
                              " VALUES('m-notice','terra','dead',NULL)")
        self.ad["claude"].dead.add("sid")  # the notice goes to the asking session (cc, claude sid)
        core_notices.flush_notices(self.conn, "cc", self.ad, time.time())
        event = self.stamp("notice_failed")
        self.assertEqual((event.conv_id, event.project_id), ("c1", None))
        p = core_views.status_data(self.conn, proj="p", conv=None, all_projects=False, all_sessions=False,
                                   adapters=self.ad, roster={}, actors={}, roster_warning=None)
        self.assertIn("notice_failed", [e["kind"] for e in p["undelivered_events"]])
        other = core_views.status_data(self.conn, proj="other", conv=None, all_projects=False, all_sessions=False,
                                      adapters=self.ad, roster={}, actors={}, roster_warning=None)
        self.assertNotIn("notice_failed", [e["kind"] for e in other["undelivered_events"]])

    def run_hook(self, body):
        out, err = io.StringIO(), io.StringIO()
        with mock.patch.object(core_outbox, "codex_stop", side_effect=RuntimeError("hook boom")), \
                mock.patch.object(sys, "stdin", io.StringIO(body)), \
                contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = anjir.main(["codex-stop"])
        return rc, out.getvalue(), err.getvalue()

    def last_outer(self):
        return self.conn.execute("SELECT project_id, detail FROM events WHERE kind='codex_stop_error'"
                                 " ORDER BY id DESC LIMIT 1").fetchone()

    def test_mp2_outer_hook_error_provenance(self):
        # AC3/R3: the outer error event uses the parsed object's cwd, never the CLI cwd.
        old = os.getcwd()
        os.chdir(self.repo)  # process cwd is project A for every case below
        self.addCleanup(os.chdir, old)
        rc, out, err = self.run_hook(json.dumps({"cwd": self.repo}))
        self.assertEqual((rc, out, err), (0, "", ""))  # hook exit 0 and a text-less error are preserved
        row = self.last_outer()
        self.assertEqual(row["project_id"], "proj-a")
        self.assertNotIn("text", json.loads(row["detail"]))  # the original reply text never escapes
        rc, _, _ = self.run_hook(json.dumps({"session_id": "s"}))  # no cwd -> null, not the CLI cwd
        self.assertEqual((rc, self.last_outer()["project_id"]), (0, None))
        rc, _, _ = self.run_hook(json.dumps({"cwd": os.path.join(self.tmp.name, "gone")}))
        self.assertEqual((rc, self.last_outer()["project_id"]), (0, None))
        rc, _, _ = self.run_hook("{not json")  # invalid JSON -> null
        self.assertEqual((rc, self.last_outer()["project_id"]), (0, None))
        rc, _, _ = self.run_hook(json.dumps([self.repo]))  # non-object -> null
        self.assertEqual((rc, self.last_outer()["project_id"]), (0, None))
        rc, _, _ = self.run_hook("")
        self.assertEqual((rc, self.last_outer()["project_id"]), (0, None))
