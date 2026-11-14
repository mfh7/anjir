"""anjir tests: TestHandoverOffer, TestHandoverChecks, TestHandoverAccept, TestHandoverWiring, TestHandoverStatus, TestSeatHandoff (moved verbatim from test_anjir.py, FT)."""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3, core_roster  # noqa: F401  underscore names skip the star import
import ast
import anjirlib.cli.main as cli_main
import anjirlib.core.send as core_send
import anjirlib.core.db as core_db
import anjirlib.core.outbox as core_outbox
import anjirlib.core.adapters as adapters_module
import anjirlib.core.handoffs as handoffs
import anjirlib.core.handover as core_handover
import anjirlib.core.notices as notices
import anjirlib.core.occupancy as occupancy
from anjirlib.core.adapters import Pi
from test_pi_adapter import _PiInjector

class TestHandoverOffer(HBase):
    def test_offer_records_the_offer_and_prints_the_launch_line(self):
        out = self.offer(model="opus", backup="fab").splitlines()
        o = self.open_offer()
        self.assertRegex(o["id"], r"^h-[0-9a-f]{12}$")
        self.assertEqual(out[0], f"offer {o['id']} for seat project-manager: open until accepted or cancelled; you still hold project-manager.")
        prompt = f"Run anjir whoami, then run anjir handover accept --seat project-manager, then read {self.file} and continue as project-manager."
        self.assertEqual(out[1], "launch: claude --model opus --permission-mode auto " + anjir.shlex.quote(prompt))
        self.assertEqual((o["seat"], o["from_name"], o["from_harness"], o["from_native"], o["file"], o["model"],
                          o["permission_mode"], o["to_name"], o["backup"]),
                         ("project-manager@p", "claude-aaaa1111", "claude", "aaaa1111-pm", self.file, "opus", "auto", None, "fab"))
        self.assertEqual(len(self.events("handover_offered")), 1)
        self.assertEqual(self.fake.sent, [])  # an offer delivers nothing

    def test_launch_line_without_model_and_a_relative_file(self):
        rel = os.path.relpath(self.file)
        out = core_handover.handover_offer(self.conn, "pm", rel, permission_mode="default", env=self.env("aaaa1111-pm"))
        self.assertTrue(out.splitlines()[1].startswith("launch: claude --permission-mode default '"))
        self.assertEqual(self.open_offer()["file"], self.file)  # stored absolute

    def test_offer_refusals_exit_2(self):
        anjir.upsert_session(self.conn, "qa", "claude", "eeee5555-qa", None, "/w", None, "t", adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='qa'")
        # SO2a Fix 1 §3.6/R4: a caller whose recorded occupancy names a seat absent from the effective
        # configuration reaches the non-effective-seat refusal, now in config-era wording.
        self.conn.execute("INSERT INTO occupancies(id, seat, project_id, actor, harness, native_id, model,"
                          " state, started_at, started_by) VALUES('o-ghost','ghost','p',NULL,'claude',"
                          "'cccc3333-fab',NULL,'active',1.0,'test')")
        cases = [
            (lambda: core_handover.handover_offer(self.conn, "pm", self.file, env=self.env("bbbb2222-rx")),
             "you do not hold seat project-manager in this project"),
            (lambda: core_handover.handover_offer(self.conn, "pm", self.file, env={}), "you do not hold seat project-manager"),
            (lambda: core_handover.handover_offer(self.conn, "qa", self.file, env=self.env("eeee5555-qa")),
             "you do not hold seat behavior-verifier in this project"),
            (lambda: core_handover.handover_offer(self.conn, "ghost", self.file, env=self.env("cccc3333-fab")),
             "handover: ghost is not in the effective configuration of this project; add it with "
             "`anjir config export DIR; edit DIR; anjir config import DIR`"),
            (lambda: core_handover.handover_offer(self.conn, "pm", self.file + ".missing", env=self.env("aaaa1111-pm")),
             "does not exist"),
            (lambda: self.offer(backup="nobody"), "--backup nobody is not a registered session"),
            (lambda: self.offer(to="pm"), "handover --to/--backup take a session handle; pm is a seat"),
            (lambda: self.offer(to="claude-aaaa1111"), "holds seat project-manager@p; a session holds one seat"),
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
        self.assertIn("seat project-manager already has an open offer (anjir handover cancel --seat project-manager)", str(cm.exception))

    def test_invalid_roster_exits_2(self):
        # SO2a §3.4: the retired file is not a runtime source, so a bad one is ignored; the seeded user
        # layer still makes pm a seat. A store-level corruption is the refusing case.
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            f.write("this is not toml = = =\n")
        self.offer()  # the bad retired file changes nothing
        self.assertEqual(self.open_offer()["seat"], "project-manager@p")

    def test_cancel_by_the_sender_or_the_user_only(self):
        self.offer()
        with self.assertRaises(anjir.AnjirError) as cm:
            core_handover.handover_cancel(self.conn, "pm", env=self.env("bbbb2222-rx"))
        self.assertEqual(cm.exception.code, 2)
        with self.assertRaises(anjir.AnjirError):
            core_handover.handover_cancel(self.conn, "pm", by_user=True, isatty=False, env={})  # not the user's terminal
        core_handover.handover_cancel(self.conn, "pm", env=self.env("aaaa1111-pm"))
        self.assertEqual(tuple(self.conn.execute("SELECT state, reason FROM handovers").fetchone()),
                         ("cancelled", "cancelled by sender"))
        with self.assertRaises(anjir.AnjirError) as cm:
            core_handover.handover_cancel(self.conn, "pm", env=self.env("aaaa1111-pm"))
        self.assertIn("no open offer for seat project-manager", str(cm.exception))
        self.offer()  # a closed offer does not count against the one open offer per seat
        core_handover.handover_cancel(self.conn, "pm", by_user=True, isatty=True, env={})
        self.assertEqual([e["reason"] for e in self.events("handover_cancelled")], ["by sender", "by user"])
        self.assertIsNone(self.open_offer())

    def test_cli_offer_starts_the_senders_watcher_and_cancel(self):
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "aaaa1111-pm"}):
            self.assertEqual(anjir.main(["handover", "--seat", "pm"]), 2)  # no --file
            self.assertEqual(anjir.main(["handover", "--seat", "pm", "--file", self.file, "--model", "opus"]), 0)
            self.start_watcher.assert_called_once_with("pm")
            self.assertEqual(anjir.main(["handover", "cancel", "--seat", "pm"]), 0)
        self.assertIsNone(self.open_offer())

    def test_permission_mode_rejects_an_unknown_value(self):
        err = io.StringIO()
        with contextlib.redirect_stderr(err), self.assertRaises(SystemExit) as cm:
            anjir.main(["handover", "--seat", "pm", "--file", self.file, "--permission-mode", "bogus"])
        self.assertEqual(cm.exception.code, 2)
        self.assertIn("invalid choice: 'bogus'", err.getvalue())

    def test_read_only_database_exits_2(self):
        err = io.StringIO()
        with mock.patch.object(core_db, "connect", side_effect=sqlite3.OperationalError("attempt to write a readonly database")), \
             contextlib.redirect_stderr(err):
            for argv in (["handover", "--seat", "pm", "--file", self.file], ["handover", "accept", "--seat", "pm"],
                         ["handover", "cancel", "--seat", "pm"]):
                self.assertEqual(anjir.main(argv), 2)
        self.assertEqual(err.getvalue().count("handover needs a writable anjir database; run it outside the Codex "
                                              "sandbox"), 3)

    def test_a_locked_database_reports_the_real_error(self):
        err = io.StringIO()
        with mock.patch.object(core_db, "connect", side_effect=sqlite3.OperationalError("database is locked")), \
             contextlib.redirect_stderr(err):
            self.assertEqual(anjir.main(["handover", "accept", "--seat", "pm"]), 2)
        self.assertIn("handover: anjir database not writable or busy: database is locked", err.getvalue())


class TestHandoverChecks(HBase):
    def claim(self, o, condition, at):
        with anjir.tx(self.conn):
            self.conn.execute("INSERT INTO handover_notices(offer_id, condition, recipient, state, claimed_at)"
                              " VALUES(?, ?, 'pm', 'claimed', ?)", (o["id"], condition, at))

    def timeout_text(self):
        return (f"handover of project-manager not accepted after 3 min: you still hold project-manager. Continue the work in {self.file}, or "
                "run anjir handover cancel --seat project-manager. Information only: do not reply to this message.")

    def test_no_open_offer_is_one_read_and_no_liveness_check(self):
        stmts = []
        self.conn.set_trace_callback(stmts.append)
        with mock.patch.object(self.fake, "is_alive", side_effect=AssertionError("no liveness without an offer")):
            core_handover.handover_checks(self.conn, self.ad)
        self.conn.set_trace_callback(None)
        self.assertEqual(len(stmts), 1)  # exactly the read of open offers: no write, no BEGIN
        self.assertIn("FROM handovers WHERE state='open'", stmts[0])

    def test_timeout_notice_once_to_the_sender(self):
        self.offer()
        o = self.open_offer()
        core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 179)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [])
        for _ in range(2):
            core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 180)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [self.timeout_text()])
        row = self.conn.execute("SELECT * FROM handover_notices").fetchone()
        self.assertEqual((row["condition"], row["recipient"], row["state"]), ("timeout", "project-manager@p", "sent"))
        self.assertEqual([e["ok"] for e in self.events("handover_notice")], [True])

    def test_a_claim_in_flight_elsewhere_sends_nothing(self):
        self.offer()
        o = self.open_offer()
        self.claim(o, "timeout", o["created_at"] + 150)  # another process claimed it 30 s ago
        core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 180)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [])
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM handover_notices").fetchone()[0], 1)
        core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 211)  # 61 s later the claim is stale
        self.assertEqual(self.sent_to("aaaa1111-pm"), [self.timeout_text()])

    def test_a_stale_claim_is_reclaimed(self):
        self.offer()
        o = self.open_offer()
        self.claim(o, "timeout", o["created_at"] + 110)  # its owner died 70 s ago, between claim and delivery
        core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 180)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [self.timeout_text()])
        self.assertEqual(self.conn.execute("SELECT state FROM handover_notices").fetchone()[0], "sent")

    def test_a_failed_delivery_is_retried_on_the_next_check(self):
        self.offer()
        o = self.open_offer()
        self.fake.fail.add("aaaa1111-pm")
        core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 180)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM handover_notices").fetchone()[0], 0)
        self.fake.fail.discard("aaaa1111-pm")
        core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 181)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [self.timeout_text()])
        self.assertEqual([e["ok"] for e in self.events("handover_notice")], [False, True])

    def test_dead_sender_notice_goes_to_the_live_backup(self):
        self.offer(backup="fab")
        o = self.open_offer()
        self.fake.dead.add("aaaa1111-pm")
        core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 1)
        self.assertEqual(self.sent_to("cccc3333-fab"), [
            f"(as backup for project-manager) sender of the project-manager offer is dead; project-manager has no owner until a session accepts. Continue "
            f"the work in {self.file} or launch a receiver. Information only: do not reply to this message."])
        self.assertEqual(self.events("handover_unowned"), [])

    def test_dead_sender_without_a_live_backup_is_unowned_once(self):
        self.offer(backup="fab")
        o = self.open_offer()
        self.fake.dead.update({"aaaa1111-pm", "cccc3333-fab"})
        for dt in (1, 200):
            core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + dt)
        self.assertEqual(self.fake.sent, [])
        self.assertEqual(len(self.events("handover_unowned")), 1)
        self.assertIsNotNone(self.open_offer())  # any ready session can still accept

    def test_a_dead_to_session_cancels_the_offer(self):
        self.offer(to="claude-bbbb2222")
        o = self.open_offer()
        self.fake.dead.add("bbbb2222-rx")
        core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 1)
        self.assertEqual(tuple(self.conn.execute("SELECT state, reason FROM handovers").fetchone()),
                         ("cancelled", "receiver dead"))
        self.assertEqual([e["reason"] for e in self.events("handover_cancelled")], ["receiver dead"])
        for dt in (200, 400):
            core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + dt)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [  # told once; no timeout for the closed offer
            "handover of project-manager cancelled: receiver dead. You still hold project-manager. Information only: do not reply to this "
            "message."])

    def test_a_rebound_seat_cancels_the_offer(self):
        self.offer(backup="fab")
        o = self.open_offer()
        self.fake.dead.add("aaaa1111-pm")
        self.take_seat("claude-dddd4444", "pm", native="dddd4444-new")  # like register --name pm: the holder is dead
        core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 200)
        self.assertEqual(tuple(self.conn.execute("SELECT state, reason FROM handovers").fetchone()),
                         ("cancelled", "seat rebound"))
        self.assertEqual([e["reason"] for e in self.events("handover_cancelled")], ["seat rebound"])
        self.assertEqual(self.fake.sent, [  # the sender is dead: its backup is told; no sender_dead, no timeout
            ("cccc3333-fab", "(as backup for project-manager) handover of project-manager cancelled: seat rebound to claude dddd4444. "
                             "Information only: do not reply to this message.")])

    def test_an_offer_without_to_never_auto_cancels(self):
        self.offer()
        o = self.open_offer()
        self.fake.dead.add("bbbb2222-rx")
        core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 3600)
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
            core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 200)
        self.assertEqual(self.fake.sent, [])
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM handover_notices").fetchone()[0], 0)

    def test_notices_render_a_fileless_offer_as_a_handoff_claim(self):  # C4 review #3
        hid = anjir.write_handoff(self.conn, "claude", "aaaa1111-pm", "pm", os.getcwd(), "pm state",
                                  "PM-HANDOFF")[0]
        core_handover.handover_offer(self.conn, "pm", None, env=self.env("aaaa1111-pm"), backup="fab")
        o = self.open_offer()
        self.assertEqual(o["file"], f"handoff:{hid}")
        self.fake.dead.add("aaaa1111-pm")
        core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 1)
        dead_text = self.sent_to("cccc3333-fab")[0]
        self.assertIn(f"anjir wrap claim {hid}", dead_text)
        self.assertNotIn(f"handoff:{hid}", dead_text)
        core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 180)
        timeout_text = self.sent_to("cccc3333-fab")[1]
        self.assertIn(f"anjir wrap claim {hid}", timeout_text)
        self.assertNotIn(f"handoff:{hid}", timeout_text)

    def test_liveness_is_checked_once_per_session_per_call(self):
        self.offer(backup="fab")
        o = self.open_offer()
        self.fake.dead.add("aaaa1111-pm")
        with mock.patch.object(self.fake, "is_alive", wraps=self.fake.is_alive) as m:
            core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 180)  # sender_dead and timeout both due
        self.assertEqual(sorted(c[0][0]["native_id"] for c in m.call_args_list), ["aaaa1111-pm", "cccc3333-fab"])
        self.assertEqual(len(self.sent_to("cccc3333-fab")), 2)


class TestPiHandoverNotices(HBase):
    """PI3 Task 1: a handover notice reaches a Pi session through the existing notice channel (an
    `[anjir notice msg_id=… to=…]` head the Pi adapter already accepts), with the information-only body
    unchanged, while the same notice to Claude/Codex keeps its exact legacy text."""

    def _pi_backup(self, *, no_ack_close=False):
        """A real Pi session `pib` (harness pi, native id pi3-b) backed by a real acking fake injector on a
        short relative root; only a socket bind PermissionError skips."""
        os.makedirs('.devrun/pi3/s', exist_ok=True)
        root = os.path.relpath(tempfile.mkdtemp(dir='.devrun/pi3/s', prefix='h-'))
        self.addCleanup(shutil.rmtree, root, ignore_errors=True)
        env = mock.patch.dict(os.environ, {'ANJIR_PI_HOME': root})
        env.start()
        self.addCleanup(env.stop)
        nid = 'pi3-b'
        d = os.path.join(root, 'pi', nid)
        os.makedirs(d)
        with open(os.path.join(d, 'facts.json'), 'w') as f:
            json.dump({'schema': 1, 'session_id': nid, 'pid': os.getpid(), 'model': 'prov/mid', 'idle': True,
                       'endpoint': os.path.join(d, 'anjir.sock')}, f)
        try:
            inj = _PiInjector(os.path.join(d, 'anjir.sock'), no_ack_close=no_ack_close)
        except PermissionError:
            self.skipTest('sandbox denies bind() on a unix socket path')
        self.addCleanup(inj.close)
        self.ad['pi'] = Pi
        anjir.upsert_session(self.conn, 'pib', 'pi', nid, None, '/w', None, 't', adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='pib'")
        return inj

    def backup_body(self):
        return (f"sender of the project-manager offer is dead; project-manager has no owner until a session accepts. Continue the work in "
                f"{self.file} or launch a receiver. Information only: do not reply to this message.")

    def test_pi3_handover_to_pi_backup(self):
        inj = self._pi_backup()
        self.offer(backup='pib')
        o = self.open_offer()
        self.fake.dead.add('aaaa1111-pm')
        spy = mock.Mock(wraps=adapters_module._side_head_text)
        with mock.patch.object(adapters_module, '_side_head_text', spy):
            for dt in (1, 2):  # the second check must not send again
                core_handover.handover_checks(self.conn, self.ad, now=o['created_at'] + dt)
        lines = inj.wait_for(1)
        self.assertEqual(len(lines), 1)
        line = lines[0]
        # PI3 Task 3: the Pi-only prefix is built by the one shared builder, not a second literal.
        spy.assert_called_once_with('notice', msg_id=line['id'], target='pib')
        self.assertRegex(line['id'], r'^m-[0-9a-f]{12}$')
        head = f"[anjir notice msg_id={line['id']} to=pib]"
        self.assertEqual(line['header'], head + ' ')
        self.assertEqual(line['text'], head + '\n' + '(as backup for project-manager) ' + self.backup_body())
        row = self.conn.execute("SELECT offer_id, condition, recipient, state FROM handover_notices").fetchone()
        self.assertEqual(tuple(row), (o['id'], 'sender_dead', 'pib', 'sent'))
        self.assertEqual([e['ok'] for e in self.events('handover_notice')], [True])
        self.assertEqual(self.conn.execute('SELECT COUNT(*) FROM messages').fetchone()[0], 0)
        self.assertEqual(self.conn.execute('SELECT COUNT(*) FROM conversations').fetchone()[0], 0)
        self.assertIsNotNone(self.open_offer())  # the offer stays open for a receiver
        # PI3 Fix 2 (finding 1): the Pi head is built inside the delivery try, so a builder failure is a
        # failed delivery (claim deleted, ok=False event, no wire line) and the next call retries it.
        with self.subTest(harness='pi-builder-failure'):
            core_handover.handover_cancel(self.conn, 'pm', env=self.env('aaaa1111-pm'))
            self.offer(backup='pib')
            o2 = self.open_offer()
            text2 = 'body:boom' + core_handover.HANDOVER_TAIL
            with mock.patch.object(adapters_module, '_side_head_text', side_effect=ValueError('boom')):
                self.assertIs(core_handover._handover_notice(self.conn, o2, 'sender_dead', text2, self.ad), False)
            self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM handover_notices WHERE offer_id=? AND"
                                               " condition='sender_dead'", (o2['id'],)).fetchone()[0], 0)
            last = self.events('handover_notice')[-1]
            self.assertEqual((last['ok'], last['error']), (False, 'boom'))
            self.assertEqual(len(inj.wait_for(1)), 1)  # no line reached the Pi endpoint for the failed attempt
            # unpatched, the same call retries and delivers once, with the exact head and body
            self.assertIs(core_handover._handover_notice(self.conn, o2, 'sender_dead', text2, self.ad), True)
            lines2 = inj.wait_for(2)
            self.assertEqual(len(lines2), 2)
            self.assertEqual(lines2[1]['text'],
                             f"[anjir notice msg_id={lines2[1]['id']} to=pib]\n(as backup for project-manager) " + text2)
            self.assertEqual(self.conn.execute("SELECT state FROM handover_notices WHERE offer_id=? AND"
                                               " condition='sender_dead'", (o2['id'],)).fetchone()[0], 'sent')

    def test_pi3_handover_conditions_retry_and_other_harnesses(self):
        inj = self._pi_backup()
        self.offer(backup='pib')
        o = self.open_offer()
        self.fake.dead.add('aaaa1111-pm')
        conditions = ('accepted', 'cancelled:receiver dead', 'timeout', 'sender_dead', 'refused:not alive')
        for c in conditions:
            self.assertIs(core_handover._handover_notice(
                self.conn, o, c, f'body:{c}' + core_handover.HANDOVER_TAIL, self.ad), True)
            self.assertIs(core_handover._handover_notice(
                self.conn, o, c, f'body:{c}' + core_handover.HANDOVER_TAIL, self.ad), False)
        lines = inj.wait_for(5)
        self.assertEqual(len(lines), 5)
        self.assertEqual(len({line['id'] for line in lines}), 5)
        for line in lines:
            self.assertRegex(line['id'], r'^m-[0-9a-f]{12}$')
        self.assertEqual([line['text'] for line in lines], [
            f"[anjir notice msg_id={line['id']} to=pib]\n(as backup for project-manager) body:{c}"
            + core_handover.HANDOVER_TAIL for line, c in zip(lines, conditions)])
        self.assertEqual(self.conn.execute('SELECT COUNT(*) FROM messages').fetchone()[0], 0)
        # a failed delivery (no ack) deletes the claim, records ok=False, and a retry sends once
        core_handover.handover_cancel(self.conn, 'pm', env=self.env('aaaa1111-pm'))
        self.offer(backup='pib')
        o2 = self.open_offer()
        dead = self._pi_backup(no_ack_close=True)
        text = 'body:retry' + core_handover.HANDOVER_TAIL
        self.assertIs(core_handover._handover_notice(self.conn, o2, 'timeout', text, self.ad), False)
        failed = dead.wait_for(1)
        self.assertEqual(len(failed), 1)
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM handover_notices WHERE offer_id=? AND"
                                           " condition='timeout'", (o2['id'],)).fetchone()[0], 0)
        self.assertEqual([e['ok'] for e in self.events('handover_notice')], [True] * 5 + [False])
        live = self._pi_backup()
        self.assertIs(core_handover._handover_notice(self.conn, o2, 'timeout', text, self.ad), True)
        lines2 = live.wait_for(1)
        self.assertEqual(len(lines2), 1)
        # PI3 Fix 2 (finding 3): the retried line's fresh id and its exact head are pinned too, like the five
        # first-attempt lines above; the id is per delivery attempt, so it differs from the failed one.
        self.assertRegex(lines2[0]['id'], r'^m-[0-9a-f]{12}$')
        self.assertNotEqual(lines2[0]['id'], failed[0]['id'])
        self.assertEqual(lines2[0]['header'], f"[anjir notice msg_id={lines2[0]['id']} to=pib] ")
        self.assertEqual(lines2[0]['text'],
                         f"[anjir notice msg_id={lines2[0]['id']} to=pib]\n(as backup for project-manager) " + text)
        self.assertIn(text, lines2[0]['text'])
        self.assertEqual(self.conn.execute("SELECT state FROM handover_notices WHERE offer_id=? AND"
                                           " condition='timeout'", (o2['id'],)).fetchone()[0], 'sent')
        self.assertIs(core_handover._handover_notice(self.conn, o2, 'timeout', text, self.ad), False)
        self.assertEqual(len(live.wait_for(1)), 1)
        self.assertEqual([e['ok'] for e in self.events('handover_notice')], [True] * 5 + [False, True])
        # non-Pi harnesses keep their exact legacy text: the Claude sender, alive, gets the bare body
        with self.subTest(harness='claude-sender'):
            self.fake.dead.discard('aaaa1111-pm')
            self.assertEqual(core_handover._handover_notice(
                self.conn, o2, 'accepted', text, self.ad), True)
            self.assertEqual(self.sent_to('aaaa1111-pm'), [text])
            self.assertNotIn('[anjir', text)
        # the dead sender's live Codex backup terra gets the existing `(as backup for project-manager) ` prefix
        with self.subTest(harness='codex-backup'):
            core_handover.handover_cancel(self.conn, 'pm', env=self.env('aaaa1111-pm'))
            self.offer(backup='terra')
            o3 = self.open_offer()
            self.fake.dead.add('aaaa1111-pm')
            self.assertEqual(core_handover._handover_notice(
                self.conn, o3, 'cancelled:receiver dead', text, self.ad), True)
            self.assertEqual(self.sent_to('t1'), ['(as backup for project-manager) ' + text])
            self.assertNotIn('[anjir', self.sent_to('t1')[0])


class TestHandoverAccept(HBase):
    def accept(self, nid="bbbb2222-rx"):
        return core_handover.handover_accept(self.conn, "pm", adapters=self.ad, env=self.env(nid))

    def refused(self, nid="bbbb2222-rx"):
        with self.assertRaises(anjir.AnjirError) as cm:
            self.accept(nid)
        self.assertEqual(cm.exception.code, 2)
        return str(cm.exception)

    def test_each_check_refuses_in_order_and_leaves_the_offer_open(self):
        self.assertEqual(self.refused(), "handover accept: no open offer for seat project-manager")  # check 1
        self.offer(model="opus")
        self.assertIn("this session is not registered", self.refused("ffff6666-new"))  # check 2
        self.assertIn("you hold seat project-manager@p; a session holds one seat", self.refused("aaaa1111-pm"))  # check 2
        # the sender check (check 3) is reached only by a receiver that holds no occupancy yet is the
        # recorded sender; exercise the shared rule directly (a rebound offer would otherwise cancel first)
        sender_me = {"name": "pm@p", "harness": "claude", "native_id": "aaaa1111-pm", "occupancy": None,
                     "project_id": "p", "last_model": None}
        self.assertEqual(core_handover._accept_refusal(self.conn, self.open_offer(), sender_me, "pm", self.ad),
                         "you are the sender of this offer")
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
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["native_id"], "aaaa1111-pm")
        self.assertEqual(len(self.events("handover_refused")), 8)

    def test_model_match_is_case_insensitive(self):
        self.offer(model="Opus")
        self.fake.model = "claude-opus-5-5"
        self.assertEqual(self.accept(), "you now hold seat project-manager (from claude-aaaa1111)")

    def test_to_restricts_who_may_accept(self):
        self.offer(to="claude-bbbb2222")
        self.assertIn("the project-manager offer is for claude-bbbb2222, not fab", self.refused("cccc3333-fab"))  # check 2
        self.assertEqual(self.accept(), "you now hold seat project-manager (from claude-aaaa1111)")

    def test_a_session_holding_another_seat_is_refused(self):
        self.offer()
        with anjir.tx(self.conn):  # fab takes a different seat (an active occupancy, not a roster name)
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "fab"), "ba", None, "register")
        self.assertEqual(self.refused("cccc3333-fab"),
                         "handover accept: you hold seat spec-reviewer@p; a session holds one seat")  # check 2
        self.assertEqual(anjir.get_session(self.conn, "fab")["native_id"], "cccc3333-fab")
        self.assertIsNotNone(self.open_offer())

    def test_an_invalid_roster_is_a_refusal_not_a_crash(self):
        self.offer()
        # SO2a §3.4: the retired file is not a runtime source, so a bad one no longer refuses the accept;
        # the seeded user seat still resolves and the receiver becomes the holder.
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            f.write("this is not toml = = =\n")
        result = self.accept()
        self.assertIn("you now hold seat project-manager", result)
        self.assertIsNone(self.open_offer())

    def test_no_timeout_notice_after_a_concurrent_accept(self):
        self.offer()
        o = self.open_offer()
        c2 = anjir.connect(self.db)
        self.addCleanup(c2.close)
        orig, done = self.fake.is_alive, []
        def alive(s):  # another process accepts while these checks are between their read and their claim
            if not done:
                done.append(1)
                core_handover.handover_accept(c2, "pm", adapters=self.ad, env=self.env("bbbb2222-rx"))
            return orig(s)
        with mock.patch.object(self.fake, "is_alive", side_effect=alive):
            core_handover.handover_checks(self.conn, self.ad, now=o["created_at"] + 200)
        self.assertEqual(self.conn.execute("SELECT state FROM handovers").fetchone()[0], "accepted")
        self.assertEqual(self.sent_to("aaaa1111-pm"), [
            "handover of project-manager accepted by bbbb2222-rx; you no longer hold project-manager. Information only: do not reply to this "
            "message."])

    def test_accept_moves_the_seat_and_the_history_stays_with_it(self):
        anjir.open_conversation(self.conn, "c1", "p", max_hops=30)
        send = lambda frm, to, text, **kw: anjir.send(self.conn, "c1", frm, [to], text, adapters=self.ad, **kw)[0]
        q = send("pm@p", "terra", "please review")
        b = send("terra", "pm@p", "blocking: fix x", reply_to=[q])
        self.conn.execute("UPDATE messages SET verdict='blocking' WHERE msg_id=?", (b,))
        ask = send("terra", "pm@p", "a question for pm")
        mine = send("claude-bbbb2222", "fab", "hello from the receiver")
        self.offer()
        self.assertEqual(self.accept(), "you now hold seat project-manager (from claude-aaaa1111)")
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["native_id"], "bbbb2222-rx")
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "aaaa1111-pm")["name"], "claude-aaaa1111")
        self.assertEqual([x["msg_id"] for x in anjir.open_blocks(self.conn, requester="project-manager@p")], [b])
        self.assertIn(ask, anjir.inbox_text(self.conn, "project-manager@p"))
        who = lambda mid: self.conn.execute("SELECT sender FROM messages WHERE msg_id=?", (mid,)).fetchone()[0]
        self.assertEqual((who(q), who(mine)), ("project-manager@p", "project-manager@p"))  # the receiver's own history joined the seat
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM messages WHERE 'claude-aaaa1111' IN (sender, recipient)"
                                           " OR 'claude-bbbb2222' IN (sender, recipient)").fetchone()[0], 0)
        o = self.conn.execute("SELECT * FROM handovers").fetchone()
        self.assertEqual((o["state"], o["accepted_by"]), ("accepted", "bbbb2222-rx"))
        self.assertEqual(len(self.events("handover_accepted")), 1)
        self.assertTrue(any("You are the PM." in t for t in self.sent_to("bbbb2222-rx")))  # the seat profile
        self.assertEqual(len(self.events("profile_sent")), 1)
        self.assertIn("handover of project-manager accepted by bbbb2222-rx; you no longer hold project-manager. Information only: do not reply "
                      "to this message.", self.sent_to("aaaa1111-pm"))

    def test_a_second_accept_finds_no_open_offer(self):
        self.offer()
        self.accept()
        self.assertEqual(self.refused("cccc3333-fab"), "handover accept: no open offer for seat project-manager")

    def test_accept_after_a_rebound_refuses_closes_the_offer_and_the_new_holder_keeps_the_seat(self):
        self.offer(backup="fab")
        self.fake.dead.add("aaaa1111-pm")
        self.take_seat("claude-dddd4444", "pm", native="dddd4444-new")  # like register --name pm: the holder is dead
        self.fake.modes["bbbb2222-rx"] = "plan"  # the rebound check comes before the six checks
        self.assertEqual(self.refused(), "handover accept: no open offer for seat project-manager")
        self.assertEqual(self.sent_to("cccc3333-fab"), [
            "(as backup for project-manager) handover of project-manager cancelled: seat rebound to claude dddd4444. Information only: do "
            "not reply to this message."])
        self.assertIsNone(self.open_offer())
        self.assertEqual(tuple(self.conn.execute("SELECT state, reason FROM handovers").fetchone()),
                         ("cancelled", "seat rebound"))
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["native_id"], "dddd4444-new")
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "bbbb2222-rx")["name"], "claude-bbbb2222")
        self.assertEqual(self.events("handover_accepted"), [])

    def test_a_failure_inside_the_transaction_leaves_the_sender_holding_the_seat(self):
        self.offer()
        with mock.patch.object(core_handover.sessions, "_bind_session", side_effect=sqlite3.IntegrityError("boom")):
            with self.assertRaises(sqlite3.IntegrityError):
                self.accept()
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["native_id"], "aaaa1111-pm")
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "bbbb2222-rx")["name"], "claude-bbbb2222")
        self.assertIsNotNone(self.open_offer())
        self.assertEqual(self.fake.sent, [])

    def test_refusal_notice_goes_out_at_once_and_once_per_reason(self):
        self.offer()
        self.fake.modes["bbbb2222-rx"] = "plan"
        self.refused()
        self.refused()
        self.assertEqual(self.sent_to("aaaa1111-pm"), [
            "handover of project-manager refused for claude-bbbb2222: permission mode is plan, need auto. You still hold project-manager. "
            "Information only: do not reply to this message."])
        self.fake.modes["bbbb2222-rx"] = "default"
        self.refused()
        self.assertEqual(len(self.sent_to("aaaa1111-pm")), 2)
        self.assertEqual([e["reason"] for e in self.events("handover_refused")],
                         ["permission mode is plan, need auto"] * 2 + ["permission mode is default, need auto"])

    def test_refusal_notice_to_a_backup_is_prefixed(self):
        self.offer(backup="fab")
        self.fake.dead.add("aaaa1111-pm")
        self.fake.modes["bbbb2222-rx"] = "plan"
        self.refused()
        self.assertTrue(self.sent_to("cccc3333-fab")[0].startswith("(as backup for project-manager) "))

    def test_a_failed_profile_never_undoes_the_move(self):
        self.offer()
        self.fake.fail.add("bbbb2222-rx")
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.accept()
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["native_id"], "bbbb2222-rx")
        self.assertIn("profile for seat project-manager not delivered: codex queue failed: x; run anjir whoami", out.getvalue())
        self.assertEqual(len(self.events("profile_failed")), 1)

    def test_sender_gone_before_accept_the_notice_goes_to_the_backup(self):
        self.offer(backup="fab")
        self.fake.dead.add("aaaa1111-pm")
        self.assertEqual(self.accept(), "you now hold seat project-manager (from claude-aaaa1111)")
        # PI-N1 Task 6 (R9, AC9): the backup recipient did not receive the seat, so its body says so; the
        # `(as backup for project-manager) ` prefix and the tail are unchanged.
        self.assertTrue(any(t.startswith("(as backup for project-manager) handover of project-manager accepted by "
                                         "bbbb2222-rx; you are the backup recipient and do not hold project-manager.")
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
        timeout = "handover of project-manager not accepted after 3 min: (delivered by the other process)"
        def other_process_delivers(n):
            if n == 3:
                self.fake.sent.append(("aaaa1111-pm", timeout))
                self.conn.execute("UPDATE handover_notices SET state='sent' WHERE offer_id=?", (o["id"],))
        sleep, clock, polls = self.fake_clock(other_process_delivers)
        core_handover.handover_accept(self.conn, "pm", adapters=self.ad, env=self.env("bbbb2222-rx"), sleep=sleep, clock=clock)
        self.assertEqual(len(polls), 3)
        self.assertEqual(self.sent_to("aaaa1111-pm"), [timeout, "handover of project-manager accepted by bbbb2222-rx; you no longer "
                                                                "hold project-manager. Information only: do not reply to this message."])

    def test_accepted_is_sent_anyway_after_the_wait_bound(self):
        self.offer()
        self.claimed_timeout()  # its delivery hangs and never finishes
        sleep, clock, polls = self.fake_clock()
        core_handover.handover_accept(self.conn, "pm", adapters=self.ad, env=self.env("bbbb2222-rx"), sleep=sleep, clock=clock)
        self.assertGreaterEqual(sum(polls), anjir.HANDOVER_ACCEPTED_WAIT)
        self.assertLess(sum(polls), anjir.HANDOVER_ACCEPTED_WAIT + 2 * anjir.HANDOVER_ACCEPTED_POLL)
        self.assertEqual(len(self.sent_to("aaaa1111-pm")), 1)  # the accepted notice
        self.assertIn("accepted by bbbb2222-rx", self.sent_to("aaaa1111-pm")[0])

    def test_a_failing_check_after_the_commit_still_reports_the_new_seat(self):
        self.offer()
        out = io.StringIO()
        with mock.patch.object(core_handover, "handover_checks", side_effect=RuntimeError("boom")), \
             mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "bbbb2222-rx"}), \
             mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad), contextlib.redirect_stdout(out):
            self.assertEqual(anjir.main(["handover", "accept", "--seat", "pm"]), 0)
        self.assertIn("you now hold seat project-manager (from claude-aaaa1111)", out.getvalue())
        self.assertEqual([e["error"] for e in self.events("handover_checks_failed")], ["boom"])

    def test_each_post_commit_step_failing_still_reports_the_new_seat(self):
        for step, target in (("send_profile", "_send_profile_callback"), ("wait_for_claims", "_wait_for_claims"),
                             ("accepted_notice", "_handover_notice")):
            self.offer()
            with mock.patch.object(core_handover, target, side_effect=RuntimeError("boom")):
                self.assertEqual(self.accept(), "you now hold seat project-manager (from claude-aaaa1111)")
            self.assertEqual([e["error"] for e in self.events("handover_post_commit_failed") if e["step"] == step],
                             ["boom"])
            self.undo_accept()

    def undo_accept(self):
        """Return the fixture to its pre-accept state: the receiver's occupancy ends and the sender holds project-manager."""
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='released'"
                          " WHERE seat='project-manager' AND state='active'")
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-aaaa1111"), "pm", None, "register")

    def test_cli_accept(self):
        self.offer()
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "bbbb2222-rx"}), \
             mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["handover", "accept", "--seat", "pm"]), 0)
            self.assertEqual(anjir.main(["handover", "accept", "--seat", "pm"]), 2)
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["native_id"], "bbbb2222-rx")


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
        notes = [t for t in self.sent_to("cccc3333-fab") if t.startswith("(as backup for project-manager) sender of the project-manager "
                                                                         "offer is dead")]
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
             mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["register"]), 0)
        self.assert_backup_told()

    def test_stranded_claim_reclaimed_by_codex_stop(self):
        self.stranded()
        core_outbox.codex_stop(self.conn, {"session_id": "01a0c6d4-dd40-7472-85b5-d6294e240f66", "turn_id": "x",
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
        self.assertEqual(anjir.watch(self.conn, "pm@p", self.ad, wait=lambda *a: None, max_loops=2), "max loops")
        core_handover.handover_cancel(self.conn, "pm", env=self.env("aaaa1111-pm"))
        self.assertEqual(anjir.watch(self.conn, "pm@p", self.ad, wait=lambda *a: None), "nothing open")

    def test_a_failing_check_never_breaks_the_command_and_is_recorded(self):
        anjir.open_conversation(self.conn, "c1", "p")
        with mock.patch.object(core_handover, "handover_checks", side_effect=RuntimeError("boom")), \
             mock.patch.object(core_send.adapters_module, "ADAPTERS", self.ad):
            with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "dddd4444-new"}):
                self.assertEqual(anjir.main(["register"]), 0)
            with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "cccc3333-fab"}):
                self.assertEqual(anjir.main(["send", "--conv", "c1", "--to", "terra", "hi"]), 0)
            self.assertEqual(anjir.watch(self.conn, "terra", self.ad, wait=lambda *a: None), "nothing open")
            core_outbox.codex_stop(self.conn, {"session_id": "01a0c6d4-dd40-7472-85b5-d6294e240f66", "turn_id": "x",
                                         "cwd": self.tmp.name, "model": "m", "last_assistant_message": ""},
                             adapters=self.ad)
        errors = [e["error"] for e in self.events("handover_checks_failed")]
        self.assertGreaterEqual(len(errors), 4)  # register, send, at least one watcher loop, codex-stop
        self.assertEqual(set(errors), {"boom"})
        self.assertEqual(self.events("notice_error"), [])  # codex-stop's own guard, not notify_codex_seen's

    def test_send_runs_the_checks(self):
        self.offer()
        self.conn.execute("UPDATE handovers SET created_at=created_at-200")
        anjir.open_conversation(self.conn, "c1", "p")
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "cccc3333-fab"}), \
             mock.patch.object(core_send.adapters_module, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["send", "--conv", "c1", "--to", "terra", "hi"]), 0)
        self.assertEqual(len([t for t in self.sent_to("aaaa1111-pm") if "not accepted after 3 min" in t]), 1)


class TestHandoverStatus(HBase):
    def status(self, conn=None):
        return anjir.status_text(conn or self.conn, all_projects=True, adapters=self.ad)

    def test_handover_section_only_while_an_offer_is_open(self):
        self.assertNotIn("HANDOVER", self.status())
        self.offer(model="opus", backup="fab")
        out = self.status()
        self.assertIn("\nHANDOVER\n  project-manager@p  from claude-aaaa1111 (claude aaaa1111)  open 0 min  model~opus mode=auto  "
                      "to=any  backup=fab\nCONVERSATIONS\n", out)
        core_handover.handover_cancel(self.conn, "pm", env=self.env("aaaa1111-pm"))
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
        self.assertIn("  handover of project-manager@p: sender dead, no live backup, seat unowned\n", na)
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


class TestSeatHandoff(HBase):
    def seat_handoff(self, body="PM-HANDOFF"):
        return anjir.write_handoff(self.conn, "claude", "aaaa1111-pm", "claude-aaaa1111", os.getcwd(), "pm state",
                                   body)[0]

    def release_seat(self):
        """§3.6: end the pm address's active occupancy, so a new session may take it."""
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='released'"
                          " WHERE seat='project-manager' AND state='active'")

    def state(self, hid):
        return self.conn.execute("SELECT state, claimed_by FROM handoffs WHERE id=?", (hid,)).fetchone()

    def test_accept_prints_and_claims_the_seat_handoff(self):
        hid = self.seat_handoff()
        self.offer()
        out = core_handover.handover_accept(self.conn, "pm", adapters=self.ad, env=self.env("bbbb2222-rx"))
        self.assertTrue(out.startswith("you now hold seat project-manager (from claude-aaaa1111)"))
        self.assertIn("PM-HANDOFF", out)
        self.assertEqual(tuple(self.state(hid)), ("claimed", "project-manager@p"))

    def test_accept_without_handoff_is_unchanged(self):
        self.offer()
        self.assertEqual(core_handover.handover_accept(self.conn, "pm", adapters=self.ad, env=self.env("bbbb2222-rx")),
                         "you now hold seat project-manager (from claude-aaaa1111)")

    def test_offer_without_file_needs_an_open_seat_handoff(self):
        with self.assertRaises(anjir.AnjirError) as cm:
            core_handover.handover_offer(self.conn, "pm", None, env=self.env("aaaa1111-pm"))
        self.assertIn("handover needs --file PATH or an open handoff for project-manager (anjir wrap)", str(cm.exception))
        hid = self.seat_handoff()
        out = core_handover.handover_offer(self.conn, "pm", None, env=self.env("aaaa1111-pm"))
        self.assertIn("then continue as project-manager from the handoff it prints.", out)
        self.assertEqual(self.open_offer()["file"], f"handoff:{hid}")

    def test_accept_prints_a_newer_seat_handoff_written_after_the_offer(self):
        old = self.seat_handoff("OLD-STATE")
        core_handover.handover_offer(self.conn, "pm", None, env=self.env("aaaa1111-pm"))
        new = self.seat_handoff("NEW-STATE")  # supersedes OLD-STATE
        out = core_handover.handover_accept(self.conn, "pm", adapters=self.ad, env=self.env("bbbb2222-rx"))
        self.assertIn("NEW-STATE", out)
        self.assertNotIn("OLD-STATE", out)
        self.assertEqual(self.state(new)[0], "claimed")

    def test_accept_prints_the_offers_handoff_even_if_already_claimed(self):
        hid = self.seat_handoff()
        core_handover.handover_offer(self.conn, "pm", None, env=self.env("aaaa1111-pm"))
        anjir._claim(self.conn, hid, "claude-eeee", "claude", "eeee")  # a plain session in pm's pane took it (rule b)
        out = core_handover.handover_accept(self.conn, "pm", adapters=self.ad, env=self.env("bbbb2222-rx"))
        self.assertIn("PM-HANDOFF", out)
        self.assertEqual(tuple(self.state(hid)), ("claimed", "claude-eeee"))

    def test_register_name_delivers_and_claims(self):
        hid = self.seat_handoff()
        self.release_seat()  # the holder died, seat unbound
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "dddd4444-new"}), \
             mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad), \
             mock.patch.object(handoffs, "_deliver_seat_handoff",
                               wraps=handoffs._deliver_seat_handoff) as spy, \
             contextlib.redirect_stdout(io.StringIO()) as out:
            self.assertEqual(anjir.main(["register", "--name", "pm"]), 0)
        self.assertIn(f"handoff {hid} for seat project-manager@p delivered", out.getvalue())
        self.assertTrue(any("PM-HANDOFF" in t for t in self.sent_to("dddd4444-new")))
        self.assertEqual(tuple(self.state(hid)), ("claimed", "project-manager@p"))
        self.assertTrue(spy.called)
        self.assertIs(spy.call_args.kwargs["adapters"], self.ad)

    def test_failed_delivery_leaves_it_open(self):
        hid = self.seat_handoff()
        self.release_seat()
        self.fake.dead.add("dddd4444-new")
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "dddd4444-new"}), \
             mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad), \
             mock.patch.object(handoffs, "_deliver_seat_handoff",
                               wraps=handoffs._deliver_seat_handoff) as spy, \
             contextlib.redirect_stdout(io.StringIO()) as out:
            anjir.main(["register", "--name", "pm"])
        self.assertIn(f"handoff {hid} for seat project-manager@p not delivered; run anjir wrap claim {hid}", out.getvalue())
        self.assertEqual(self.state(hid)[0], "open")
        self.assertTrue(spy.called)
        self.assertIs(spy.call_args.kwargs["adapters"], self.ad)

    def test_name_command_delivers_to_codex(self):
        hid = self.seat_handoff()
        self.release_seat()
        sdir = os.path.join(os.environ["CODEX_HOME"], "sessions", "x")
        os.makedirs(sdir, exist_ok=True)
        with open(os.path.join(sdir, "rollout-2026-x-t9.jsonl"), "w") as f:
            f.write('{"type": "turn_context", "payload": {"cwd": "/w", "model": "m"}}\n')
        with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad), \
             mock.patch.object(handoffs, "_deliver_seat_handoff",
                               wraps=handoffs._deliver_seat_handoff) as spy, \
             contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(anjir.main(["name", "--codex-thread", "t9", "pm"]), 0)
        self.assertTrue(any("PM-HANDOFF" in t for t in self.sent_to("t9")))
        self.assertEqual(self.state(hid)[0], "claimed")
        self.assertTrue(spy.called)
        self.assertIs(spy.call_args.kwargs["adapters"], self.ad)

    def test_register_without_name_never_delivers(self):
        self.seat_handoff()
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "aaaa1111-pm"}), \
             mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad), \
             mock.patch.object(handoffs, "_deliver_seat_handoff",
                               wraps=handoffs._deliver_seat_handoff) as spy, \
             contextlib.redirect_stdout(io.StringIO()):
            anjir.main(["register"])
        self.assertEqual(self.conn.execute("SELECT state FROM handoffs").fetchone()[0], "open")
        self.assertFalse(spy.called)

F11_NAMES = ("HANDOVER_NOTICE_AFTER", "HANDOVER_CLAIM_STALE", "HANDOVER_TAIL", "HANDOVER_OPEN_ONLY",
             "HANDOVER_ACCEPTED_WAIT", "HANDOVER_ACCEPTED_POLL", "_open_offer", "handover_offer",
             "handover_cancel", "_handover_recipient", "_seat_rebound", "_offer_is_open", "_cancel_offer",
             "_cancel_notice", "_handover_notice", "_offer_file_text", "handover_checks",
             "_handover_checks_safely", "_accept_refusal", "_wait_for_claims", "handover_accept")
# The moved names plus the new F11 profile seam: the scanner watches both.
F11_WATCH = set(F11_NAMES) | {"_send_profile_callback"}
F11_CORE_RECEIVERS = ("anjirlib.core.handover", "core_handover", "handover")
# The one permitted CLI-arm collaborator stub: the named test drives `anjir.main` and stubs the core
# handover offer it reaches, so it is not a moved-SUT patch. Every listed test must really patch each name.
F11_CLI_STUB_TESTS = {
    "TestNoticesStructural.test_notices_start_watcher_spawn_is_byte_identical": {"handover_offer"},
}
REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def _f11_dotted(node):
    """The dotted name of a Name/Attribute chain, or None."""
    parts = []
    while isinstance(node, ast.Attribute):
        parts.append(node.attr)
        node = node.value
    if isinstance(node, ast.Name):
        parts.append(node.id)
        return ".".join(reversed(parts))
    return None


def _f11_bound_names(targets):
    found = set()
    for t in targets:
        if isinstance(t, ast.Name):
            found.add(t.id)
        elif isinstance(t, (ast.Tuple, ast.List)):
            found |= _f11_bound_names(t.elts)
    return found


def _f11_attr_targets(targets):
    found = []
    for t in targets:
        if isinstance(t, ast.Attribute) and isinstance(t.value, ast.Name):
            found.append((t.value.id, t.attr))
        elif isinstance(t, (ast.Tuple, ast.List)):
            found += _f11_attr_targets(t.elts)
    return found


def _f11_module_bindings(stmts):
    """Top-level bindings incl. nested try/if bodies, never new scopes."""
    found = []
    for node in stmts:
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            found.append((node, {node.name}))
        elif isinstance(node, ast.Assign):
            found.append((node, _f11_bound_names(node.targets)))
        elif isinstance(node, ast.AnnAssign) and node.value is not None:
            found.append((node, _f11_bound_names([node.target])))
        elif isinstance(node, ast.Try):
            for sub in (node.body, node.orelse, node.finalbody):
                found += _f11_module_bindings(sub)
            for handler in node.handlers:
                found += _f11_module_bindings(handler.body)
        elif isinstance(node, ast.If):
            found += _f11_module_bindings(node.body)
            found += _f11_module_bindings(node.orelse)
    return found


def _f11_enclosing(tree, target):
    """(function name, class name) of the innermost FunctionDef containing TARGET, or (None, None)."""
    found = (None, None)
    for node in ast.walk(tree):
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            for child in ast.walk(node):
                if child is target:
                    cls = next((c.name for c in ast.walk(tree) if isinstance(c, ast.ClassDef)
                                and any(g is node for g in ast.walk(c))), None)
                    found = (node.name, cls)
    return found


def _f11_scan_patches(source, filename="<virtual>"):
    """(facade_hits, wrong_core, core_stubs) for every patch/rebind of a moved handover name (or the profile seam).

    `core_stubs` maps each enclosing test's qualified name to the moved names it patches on the core handover
    receiver; the CLI-arm allowlist is checked against it.

    Mirrors the F10 whole-suite scanner for the F11 names: `mock.patch.object`, bare/qualified string patch,
    `target=`, `patch.multiple`, `setattr`, tuple/list attribute rebinds, JoinedStr/BinOp dynamic heads, and
    literal-loop/keyword-map targets. Import aliases (`patch as p`) are out of scope.
    """
    tree = ast.parse(source, filename)
    # keyed by the enclosing function: a keyword-map call site inside the same test names the moved name it
    # drives dynamically, so the lookup below matches (the F10 scanner keys by function name, not by callee).
    call_kwargs, literal_iters = {}, set()
    for node in ast.walk(tree):
        if isinstance(node, ast.Call):
            for kw in node.keywords:
                if kw.arg:
                    call_kwargs.setdefault(_f11_enclosing(tree, node)[0], set()).add(kw.arg)
        if isinstance(node, ast.For):
            for e in ast.walk(node.iter):
                if isinstance(e, ast.Constant) and isinstance(e.value, str):
                    literal_iters.add(e.value)
    facade_hits, wrong_core, core_stubs = set(), {}, {}

    def classify(mod, name, enclosing, cls=None):
        if mod in F11_CORE_RECEIVERS:
            if enclosing and cls:
                core_stubs.setdefault(f"{cls}.{enclosing}", set()).add(name)
            return
        if mod == "anjir":
            facade_hits.add((filename, enclosing, name))
        else:
            wrong_core.setdefault(enclosing or filename, set()).add(name)

    for node in ast.walk(tree):
        if isinstance(node, ast.Call):
            fn = node.func
            attr = fn.attr if isinstance(fn, ast.Attribute) else None
            if attr == "object" and len(node.args) >= 2 and isinstance(node.args[1], ast.Constant) \
                    and isinstance(node.args[1].value, str):
                name, mod = node.args[1].value, _f11_dotted(node.args[0])
                if name in F11_WATCH and mod is not None:
                    classify(mod, name, *_f11_enclosing(tree, node))
            is_patch = attr == "patch" or (isinstance(fn, ast.Name) and fn.id == "patch")
            is_multiple = attr == "multiple" and bool(node.args)
            if is_patch or is_multiple:
                string_args = [a for a in node.args if isinstance(a, ast.Constant) and isinstance(a.value, str)]
                for kw in node.keywords:
                    if kw.arg == "target" and isinstance(kw.value, ast.Constant) and isinstance(kw.value.value, str):
                        string_args.append(kw.value)
                for arg in string_args:
                    if "." not in arg.value:
                        continue
                    mod, _, name = arg.value.rpartition(".")
                    if name in F11_WATCH:
                        classify(mod, name, *_f11_enclosing(tree, node))
                if is_multiple:  # patch.multiple(<receiver>, <name>=...): classify by the receiver module
                    receiver = _f11_dotted(node.args[0])
                    for kw in node.keywords:
                        if kw.arg in F11_WATCH:
                            classify(receiver, kw.arg, *_f11_enclosing(tree, node))
                if is_patch:
                    for arg in node.args:
                        head = None
                        if isinstance(arg, ast.JoinedStr) and arg.values and isinstance(arg.values[0], ast.Constant) \
                                and isinstance(arg.values[0].value, str):
                            head = arg.values[0].value
                        elif isinstance(arg, ast.BinOp) and isinstance(arg.left, ast.Constant) \
                                and isinstance(arg.left.value, str):
                            head = arg.left.value
                        if head is not None and head.startswith("anjir."):
                            names = call_kwargs.get(_f11_enclosing(tree, node)[0], set()) | literal_iters
                            if names & F11_WATCH:
                                facade_hits.add((filename, _f11_enclosing(tree, node), "dynamic"))
            if isinstance(fn, ast.Name) and fn.id == "setattr" and len(node.args) >= 2:
                recv, tgt = node.args[0], node.args[1]
                if isinstance(recv, ast.Name) and recv.id == "anjir" and isinstance(tgt, ast.Constant) \
                        and isinstance(tgt.value, str) and tgt.value in F11_WATCH:
                    facade_hits.add((filename, _f11_enclosing(tree, node), tgt.value))
        if isinstance(node, (ast.Assign, ast.AnnAssign)):
            targets = node.targets if isinstance(node, ast.Assign) else [node.target]
            for recv, name in _f11_attr_targets(targets):
                if name in F11_WATCH and recv == "anjir":
                    facade_hits.add((filename, _f11_enclosing(tree, node), "!" + name))
    return facade_hits, wrong_core, core_stubs


class TestHandoverStructural(HBase):
    """F11 structural proofs (spec §1-§2): facade identity/no duplicate, one-way imports and both callback
    seams, the exhaustive loop/CLI-stub patch scan, and the real offer/accept/check integration."""

    def test_f11_facade_identity_and_callback_bindings(self):
        """Every moved name is the identical object in facade and core; no facade definition/assignment.

        SO §3.10: `_send_profile` moved by identity to occupancy (no longer a CLI definition); core
        reaches it through the `_send_profile_callback` seam, and core binds the moved check into F10
        `handoffs`. Mutations: a duplicate facade definition, moving the handoffs bind back to the
        facade, or a lambda/None profile bind -> each must fail.
        """
        for name in F11_NAMES:
            with self.subTest(name=name):
                self.assertIs(getattr(anjir, name), getattr(core_handover, name))
        tree = ast.parse(open(anjir.__file__).read(), anjir.__file__)
        moved = set(F11_NAMES)
        for node, names in _f11_module_bindings(tree.body):
            clash = sorted(names & moved)
            with self.subTest(node=getattr(node, "name", type(node).__name__)):
                self.assertEqual(clash, [], f"anjir.py redefines moved name(s): {clash}")
        with open(cli_main.__file__) as f:
            cli_defs = {n.name for n in ast.parse(f.read()).body if isinstance(n, ast.FunctionDef)}
        self.assertNotIn("_send_profile", cli_defs)  # SO §3.10: the definition moved to occupancy
        self.assertIs(occupancy._send_profile, occupancy.send_profile)
        self.assertFalse(hasattr(core_handover, "_send_profile"))
        # exact bindings: profile -> main.py definition re-exported by the facade; handoffs/notices -> the moved core check.
        self.assertIs(core_handover._send_profile_callback, anjir._send_profile)
        self.assertIs(handoffs._handover_checks_callback, core_handover._handover_checks_safely)
        self.assertIsNot(handoffs._handover_checks_safely, core_handover._handover_checks_safely)
        self.assertIs(notices._handover_checks_callback, core_handover._handover_checks_safely)
        # importing only core proves the handoffs bind happened at core import time.
        code = ("import anjirlib.core.handover as h, anjirlib.core.handoffs as ho;"
                "print(ho._handover_checks_callback is h._handover_checks_safely)")
        out = subprocess.run([sys.executable, "-c", code], capture_output=True, text=True, cwd=REPO_ROOT)
        self.assertEqual(out.stdout.strip(), "True", out.stderr)
        # mutation: a duplicate facade definition is an AST clash.
        dup = ast.parse(open(anjir.__file__).read(), anjir.__file__)
        dup.body.append(ast.parse("def handover_offer(*a, **k):\n    return None\n").body[0])
        self.assertTrue(any(sorted(ns & moved) for _, ns in _f11_module_bindings(dup.body)))
        # mutation: a distinct bad wrapper or None in place of the core check makes the real identity
        # assertion above fail, so each bind is a real mutation of the binding under test.
        saved_h = handoffs._handover_checks_callback
        self.addCleanup(handoffs._bind_handover_checks, saved_h)
        for bad in (None, lambda *a: None):
            handoffs._bind_handover_checks(bad)
            with self.assertRaises(AssertionError):
                self.assertIs(handoffs._handover_checks_callback, core_handover._handover_checks_safely)
        # mutation: a None or lambda profile bind makes the real profile identity assertion fail.
        saved_p = core_handover._send_profile_callback
        self.addCleanup(core_handover._bind_send_profile, saved_p)
        for bad in (None, lambda *a: None):
            core_handover._bind_send_profile(bad)
            with self.assertRaises(AssertionError):
                self.assertIs(core_handover._send_profile_callback, anjir._send_profile)

    def test_f11_import_direction_and_callback_failures(self):
        """One-way imports, the unbound/late profile seam, and the equivalent core reads of F10 helpers.

        `handover` imports only stdlib plus adapters/db/errors/handoffs/protocol/roster/sessions, never the
        facade; `handoffs` never imports `handover`. The profile wrapper raises while unbound and forwards late.
        The core reads `handoffs._seat_handoff`, `_auto_name` and `_claim_seat_handoff_text` through the module
        attribute. Mutations: a facade import, a bypass of the wrapper, a definition-time capture -> must fail.
        """
        src = open(core_handover.__file__).read()
        tree = ast.parse(src, core_handover.__file__)
        allowed = {"anjirlib.core.adapters", "anjirlib.core.db", "anjirlib.core.errors",
                   "anjirlib.core.handoffs", "anjirlib.core.protocol", "anjirlib.core.roster",
                   "anjirlib.core.sessions",
                   "anjirlib.core.seat_names"}  # ROSTER: the pure leaf resolver (imports only errors)
        for node in ast.walk(tree):
            mods = ([a.name for a in node.names] if isinstance(node, ast.Import)
                    else ([node.module or ""] if isinstance(node, ast.ImportFrom) else []))
            for mod in mods:
                root = mod.split(".")[0]
                with self.subTest(import_=mod):
                    self.assertIn(root, sys.stdlib_module_names | {"anjirlib"})
                    if root == "anjirlib":
                        self.assertIn(mod, allowed, f"forbidden core import: {mod}")
                    self.assertNotEqual(root, "anjir", "handover must not import the facade")
        for node in ast.walk(ast.parse(open(handoffs.__file__).read(), handoffs.__file__)):
            mods = ([a.name for a in node.names] if isinstance(node, ast.Import)
                    else ([node.module or ""] if isinstance(node, ast.ImportFrom) else []))
            for mod in mods:
                with self.subTest(reverse=mod):
                    self.assertNotEqual(mod, "anjirlib.core.handover", "handoffs must not import handover")
        # unbound: a deterministic RuntimeError that names the seam, never a facade fallback.
        saved = core_handover._send_profile_callback
        self.addCleanup(core_handover._bind_send_profile, saved)
        core_handover._bind_send_profile(None)
        with self.assertRaises(RuntimeError) as cm:
            core_handover._send_profile_safely(self.conn, "pm")
        self.assertIn("send_profile", str(cm.exception))
        # late: the wrapper forwards the current callback and every argument.
        seen = []
        core_handover._bind_send_profile(lambda conn, name, adapters=None: seen.append((conn, name, adapters)))
        marker = object()
        core_handover._send_profile_safely(self.conn, "pm", marker)
        self.assertEqual(seen, [(self.conn, "pm", marker)])
        # no definition-time capture: the wrapper has no default and reads the seam name at call time.
        fn = next(n for n in tree.body if isinstance(n, ast.FunctionDef) and n.name == "_send_profile_safely")
        # no definition-time capture: the only default is the plain None `adapters`, never the seam name.
        self.assertTrue(all(isinstance(d, ast.Constant) and d.value is None for d in fn.args.defaults))
        self.assertIn("_send_profile_callback",
                      {n.id for n in ast.walk(fn) if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Load)})
        # the equivalent core reads of the F10 handoff helpers, through the `handoffs` module attribute.
        loads = {(n.value.id, n.attr) for n in ast.walk(tree)
                 if isinstance(n, ast.Attribute) and isinstance(n.value, ast.Name)}
        for name in ("_seat_handoff", "_auto_name", "_claim_seat_handoff_text"):
            with self.subTest(read=name):
                self.assertIn(("handoffs", name), loads)
        # a real recording spy proves the late forwarding reaches the facade definition's caller shape.
        rec = []
        core_handover._bind_send_profile(lambda conn, name, adapters=None: rec.append(name) or "ok")
        self.assertEqual(core_handover._send_profile_safely(self.conn, "pm"), "ok")
        self.assertEqual(rec, ["pm"])

    def test_f11_loop_and_cli_stub_patch_scan(self):
        """Whole-suite scan of every patch/rebind of the moved names plus the profile seam.

        Every mutation and control is a virtual Python source fed in-memory to `_f11_scan_patches`; no real
        patch call is made here, so the older F6/F10 scanners see no false target. The one permitted CLI-arm
        collaborator stub is `core_handover.handover_offer` in `TestNoticesStructural` (classified by its own
        F11-local rule, not by `FACADE_SEND_STUBS`).
        """
        test_dir = os.path.dirname(os.path.abspath(__file__))
        facade_hits, wrong_core, core_stubs = set(), {}, {}
        files = ["support.py"] + sorted(f for f in os.listdir(test_dir)
                                        if f.startswith("test_") and f.endswith(".py"))
        for fname in files:
            fh, wc, cs = _f11_scan_patches(open(os.path.join(test_dir, fname)).read(), fname)
            facade_hits |= fh
            for key, names in wc.items():
                wrong_core.setdefault(key, set()).update(names)
            for key, names in cs.items():
                core_stubs.setdefault(key, set()).update(names)
        self.assertEqual(facade_hits, set(), f"moved handover name patched on the facade: {facade_hits}")
        self.assertEqual(wrong_core, {}, f"moved handover name patched off core.handover: {wrong_core}")
        # the exact CLI-arm allowlist: the named test really patches exactly its allowed core stub.
        for key, allowed in F11_CLI_STUB_TESTS.items():
            with self.subTest(stub=key):
                self.assertEqual(core_stubs.get(key, set()), set(allowed),
                                 f"{key} must patch exactly {sorted(allowed)} on core.handover")
        # other core.handover patches are reached moved-SUT patches (the correct target), not stubs, so only
        # the named CLI-arm stub needs an explicit classification.
        # virtual facade mutations: each must be flagged.
        for bad in ("mock.patch.object(anjir, 'handover_offer')",
                    "mock.patch('anjir.handover_offer')",
                    "mock.patch(target='anjir._wait_for_claims')",
                    "mock.patch.multiple(anjir, handover_accept=None)",
                    "setattr(anjir, 'handover_cancel', None)",
                    "anjir._handover_recipient = None",
                    "anjir.handover_checks, x = None, None",
                    "for n in ['handover_checks']:\n    mock.patch(f'anjir.{n}')",
                    "mock.patch.object(anjir, 'handover_offer', **{'new': None})",
                    "def t():\n    helper(handover_offer=None)\n    mock.patch(f'anjir.{n}')"):
            with self.subTest(bad=bad):
                fh, wc, _cs = _f11_scan_patches(bad)
                self.assertTrue(fh, f"virtual facade mutation not flagged: {bad}")
        # virtual wrong-core mutations: a moved name on a non-handover core module must be flagged.
        for bad in ("mock.patch.object(adapters_module, 'handover_checks')",
                    "mock.patch('anjirlib.core.handoffs.handover_offer')",
                    "mock.patch.object(core_notices, 'handover_accept')",
                    "mock.patch('anjir.handover.handover_offer')",
                    "mock.patch.multiple(core_notices, handover_accept=None)"):
            with self.subTest(bad=bad):
                fh, wc, _cs = _f11_scan_patches(bad)
                self.assertTrue(wc, f"virtual wrong-core mutation not flagged: {bad}")
        # controls: the correct core receivers and nonwatched names are clean.
        for ok in ("mock.patch.object(core_handover, 'handover_offer')",
                   "mock.patch('anjirlib.core.handover._wait_for_claims')",
                   "mock.patch(target='anjirlib.core.handover.handover_accept')",
                   "mock.patch.object(handoffs, '_seat_handoff')",
                   "mock.patch.multiple(adapters_module, ADAPTERS=None)",
                   "for n in ['ADAPTERS']:\n    mock.patch(f'anjir.{n}')"):
            with self.subTest(ok=ok):
                fh, wc, _cs = _f11_scan_patches(ok)
                self.assertEqual((fh, wc), (set(), {}), f"control falsely flagged: {ok}")

    def test_f11_offer_accept_check_integration(self):
        """The real facade offer/accept/check flow, F12 status while open, F10 injection/claim, bounded wait.

        Mutations: a dropped accept `adapters` keyword, a removed route, a facade loop target, or dropping
        `clock() >= end` (or changing that bound) -> each must fail.
        """
        self.fake.model = "claude-opus-5-5"  # the offer's model must match the receiver (accept check 5)
        with mock.patch.object(core_handover.adapters_module, "ADAPTERS", self.ad), \
             mock.patch.object(handoffs, "_claim_seat_handoff_text",
                               wraps=handoffs._claim_seat_handoff_text) as claim:
            # 1. real facade offer flow (offer alone retains the sender watcher).
            with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "aaaa1111-pm"}), \
                 contextlib.redirect_stdout(io.StringIO()) as out:
                self.assertEqual(anjir.main(["handover", "--seat", "pm", "--file", self.file, "--model", "opus"]), 0)
            self.assertIn("you still hold project-manager", out.getvalue())
            self.start_watcher.assert_called_once_with("pm")
            o = self.open_offer()
            self.assertEqual((o["file"], o["model"], o["permission_mode"]), (self.file, "opus", "auto"))
            # 2. F12 status runs while the offer is open; a spy on the recipient proves it writes nothing.
            before = self._ledger()
            with mock.patch.object(core_handover, "_handover_recipient",
                                   wraps=core_handover._handover_recipient) as spy:
                status = anjir.status_text(self.conn, all_projects=True, adapters=self.ad)
            self.assertIn("HANDOVER", status)
            self.assertIn("  project-manager@p  from claude-aaaa1111 (claude aaaa1111)  open 0 min", status)
            self.assertTrue(spy.called)
            self.assertEqual(self._ledger(), before)
            # 3. real facade accept flow: profile, F10 injection/claim, accepted notice.
            hid = anjir.write_handoff(self.conn, "claude", "aaaa1111-pm", "pm", os.getcwd(), "pm state",
                                      "PM-HANDOFF")[0]
            with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "bbbb2222-rx"}), \
                 contextlib.redirect_stdout(io.StringIO()) as out:
                self.assertEqual(anjir.main(["handover", "accept", "--seat", "pm"]), 0)
            self.assertIn("you now hold seat project-manager (from claude-aaaa1111)", out.getvalue())
            self.assertIn("PM-HANDOFF", out.getvalue())
            self.assertEqual(anjir.get_session(self.conn, "pm@p")["native_id"], "bbbb2222-rx")
            self.assertEqual(len(self.events("handover_accepted")), 1)
            self.assertEqual(len(self.events("profile_sent")), 1)
            self.assertEqual(self.conn.execute("SELECT state FROM handoffs WHERE id=?", (hid,)).fetchone()[0],
                             "claimed")
            self.assertTrue(claim.called)  # the F10 claim helper was reached through the core
            # 4. the unchanged wait loop, with an injected clock/sleep, proves the contractual bound.
            self._undo_accept()
            self.offer()
            o = self.open_offer()
            with anjir.tx(self.conn):
                self.conn.execute("INSERT INTO handover_notices(offer_id, condition, recipient, state, claimed_at)"
                                  " VALUES(?, 'timeout', 'pm', 'claimed', ?)", (o["id"], time.time()))
            t, polls = [0.0], []
            core_handover.handover_accept(self.conn, "pm", adapters=self.ad, env=self.env("bbbb2222-rx"),
                                          sleep=lambda s: (t.__setitem__(0, t[0] + s), polls.append(s)),
                                          clock=lambda: t[0])
            self.assertGreaterEqual(sum(polls), core_handover.HANDOVER_ACCEPTED_WAIT)
            self.assertLess(sum(polls),
                            core_handover.HANDOVER_ACCEPTED_WAIT + 2 * core_handover.HANDOVER_ACCEPTED_POLL)
        # 5. mutations proved structurally.
        src = open(cli_main.__file__).read()
        tree = ast.parse(src, cli_main.__file__)
        call = next(n for n in ast.walk(tree) if isinstance(n, ast.Call)
                    and isinstance(n.func, ast.Attribute) and n.func.attr == "handover_accept")
        self.assertIn("adapters", {kw.arg for kw in call.keywords})  # dropped keyword -> KeyError here
        attr_calls = {n.func.attr for n in ast.walk(tree) if isinstance(n, ast.Call)
                      and isinstance(n.func, ast.Attribute)}
        self.assertIn("handover_accept", attr_calls)  # route removal -> absent
        self.assertIs(core_handover.handover_accept, anjir.handover_accept)  # duplicate -> not identical
        self.assertIs(anjir._wait_for_claims, core_handover._wait_for_claims)  # facade loop target is the core
        self.assertIn("clock() >= end", open(core_handover.__file__).read())  # dropping it -> bound fails

    def _ledger(self):
        return (self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0],
                self.conn.execute("SELECT COUNT(*) FROM handover_notices").fetchone()[0],
                [r[0] for r in self.conn.execute("SELECT state FROM handovers ORDER BY id")])

    def _undo_accept(self):
        # §3.6: end the receiver's occupancy and restore the sender's pm address (no rename in the fixture).
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='released'"
                          " WHERE seat='project-manager' AND state='active'")
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-aaaa1111"), "pm", None, "register")


if __name__ == "__main__":
    unittest.main()
