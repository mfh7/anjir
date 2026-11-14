"""PI-N1 Task 6 (R9, AC9): the accepted handover notice's body is selected from the recipient the routing
actually selected, after the accept commit.

In-process only: fake adapters/delivery (support.Fake through the HBase fixture) and the fixture's patched
project resolution; no child process, socket or Git fixture. Each case pins the whole delivered text, so the
`(as backup for <seat>) ` prefix and `HANDOVER_TAIL` stay byte-for-byte unchanged.
"""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import core_roster  # noqa: F401  HBase patches core_roster.load_roster
import re

import anjirlib.core.handover as core_handover
import anjirlib.core.occupancy as occupancy
import anjirlib.core.sessions as sessions_module
from test_handover import HBase

TAIL = " Information only: do not reply to this message."
PREFIX = "(as backup for project-manager) "
SENDER_BODY = "handover of project-manager accepted by {rx}; you no longer hold project-manager."
BACKUP_HOLDS = ("handover of project-manager accepted by {rx}; you are the backup recipient and now hold"
                " project-manager.")
BACKUP_NOT_HOLDS = ("handover of project-manager accepted by {rx}; you are the backup recipient and do not hold"
                    " project-manager.")

CASES = ("live-sender", "live-sender-backup-is-receiver", "dead-sender-backup-is-receiver",
         "dead-sender-backup-is-not-receiver")


class TestHandoverBackupNotice(HBase):
    """AC9: sender-recipient (including configured-backup-is-receiver), backup-is-receiver and
    backup-is-not-receiver accepted notices, once as a Claude payload and once as a Pi envelope."""

    WORLDS = {
        "claude": {"sender": ("claude-aaaa1111", "aaaa1111-pm"),
                   "receiver": ("claude-bbbb2222", "bbbb2222-rx"),
                   "other": ("fab", "cccc3333-fab")},
        "pi": {"sender": ("pi-aaaa1111", "pa-aaaa1111"),
               "receiver": ("pi-bbbb2222", "pb-bbbb2222"),
               "other": ("pi-cccc4444", "pc-cccc4444")},
    }

    def _world(self, harness):
        """The three sessions of HARNESS, with the pm seat held by that world's sender."""
        table = self.WORLDS[harness]
        if harness == "pi":
            self.ad["pi"] = self.fake
            for handle, nid in table.values():
                if sessions_module.find_session(self.conn, handle) is None:
                    sessions_module.upsert_session(self.conn, handle, "pi", nid, None, "/w", "prov/mid",
                                                   "extension", adapters=self.ad)
                    self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (handle,))
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='released'"
                          " WHERE seat='project-manager' AND state='active'")
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, sessions_module.get_session(self.conn, table["sender"][0]), "project-manager", None,
                             "register")
        return {role: harness for role in table}

    def _reset(self):
        """Between subtests of the one method: no open offer, no notice rows, no recorded deliveries."""
        self.conn.execute("UPDATE handovers SET state='cancelled', reason='test reset' WHERE state='open'")
        self.conn.execute("DELETE FROM handover_notices")
        self.fake.sent.clear()
        self.fake.dead.clear()

    @staticmethod
    def _env(harness, nid):
        return {"PI_SESSION_ID": nid} if harness == "pi" else {"CLAUDE_CODE_SESSION_ID": nid}

    def _accept(self, harness, receiver_nid):
        # the profile step is pinned by test_handover, not here: this method is about the accepted notice
        with mock.patch.object(core_handover, "_send_profile_safely", return_value=None):
            if harness == "pi":  # the operation route: explicit identity through the Pi env marker
                return core_handover.handover_accept_data(
                    self.conn, "project-manager", {"harness": "pi", "native_id": receiver_nid},
                    adapters=self.ad)["text"]
            return core_handover.handover_accept(self.conn, "project-manager", adapters=self.ad,
                                                 env=self._env(harness, receiver_nid))

    def _notice_events(self, offer_id):
        rows = self.conn.execute("SELECT detail FROM events WHERE kind='handover_notice' ORDER BY id")
        return [e for e in (json.loads(r[0]) for r in rows) if e["offer"] == offer_id]

    def _sent_texts(self, nid):
        return [t for n, t in self.fake.sent if n == nid]

    def _case(self, harness, case):
        table = self.WORLDS[harness]
        self._world(harness)
        self._reset()
        sender_h, sender_nid = table["sender"]
        rx_h, rx_nid = table["receiver"]
        other_h, other_nid = table["other"]
        if case == "live-sender":
            backup, dead, target, body, prefixed = None, False, sender_nid, SENDER_BODY, False
        elif case == "live-sender-backup-is-receiver":
            backup, dead, target, body, prefixed = rx_h, False, sender_nid, SENDER_BODY, False
        elif case == "dead-sender-backup-is-receiver":
            backup, dead, target, body, prefixed = rx_h, True, rx_nid, BACKUP_HOLDS, True
        elif case == "dead-sender-backup-is-not-receiver":
            backup, dead, target, body, prefixed = other_h, True, other_nid, BACKUP_NOT_HOLDS, True
        else:  # pragma: no cover - CASES enumerates every branch
            raise AssertionError(case)
        if dead:
            self.fake.dead.add(sender_nid)
        core_handover.handover_offer(self.conn, "project-manager", self.file, backup=backup,
                                     env=self._env(harness, sender_nid))
        offer = self.open_offer()
        self.assertEqual((offer["seat"], offer["from_harness"], offer["from_native"], offer["backup"]),
                         ("project-manager@p", harness, sender_nid, backup))
        out = self._accept(harness, rx_nid)
        self.assertTrue(out.startswith("you now hold seat project-manager (from"), out)

        body_text = (PREFIX if prefixed else "") + body.format(rx=rx_nid) + TAIL
        target_view = sessions_module.session_by_native(self.conn, harness, target)
        delivered = self._sent_texts(target)
        self.assertEqual(len(delivered), 1, self.fake.sent)
        if harness == "pi":
            head, sep, rest = delivered[0].partition("\n")
            self.assertEqual(sep, "\n")
            self.assertRegex(head, r"^\[anjir notice msg_id=m-[0-9a-f]{12} to=%s\]$" % re.escape(target_view["handle"]))
            self.assertEqual(rest, body_text)
        else:
            self.assertEqual(delivered, [body_text])
            self.assertNotIn("[anjir", delivered[0])
        for nid in (sender_nid, rx_nid, other_nid):
            if nid != target:
                self.assertEqual(self._sent_texts(nid), [])

        row = self.conn.execute("SELECT offer_id, condition, recipient, state FROM handover_notices"
                                " WHERE condition='accepted'").fetchone()
        self.assertEqual(tuple(row), (offer["id"], "accepted", target_view["name"], "sent"))
        self.assertEqual(self._notice_events(offer["id"]),
                         [{"offer": offer["id"], "condition": "accepted", "recipient": target_view["name"],
                           "ok": True, "error": None}])
        committed = self.conn.execute("SELECT state, accepted_by FROM handovers WHERE id=?",
                                      (offer["id"],)).fetchone()
        self.assertEqual(tuple(committed), ("accepted", rx_nid))
        active = self.conn.execute("SELECT harness, native_id FROM occupancies"
                                   " WHERE seat='project-manager' AND state='active'").fetchall()
        self.assertEqual([tuple(r) for r in active], [(harness, rx_nid)])
        self.assertEqual(self.conn.execute(
            "SELECT COUNT(*) FROM occupancies WHERE harness=? AND native_id=? AND state='active'",
            (harness, sender_nid)).fetchone()[0], 0)

    def test_exact_bytes(self):
        self.assertEqual(core_handover.HANDOVER_TAIL, TAIL)  # unchanged bytes, pinned literally
        for harness in ("claude", "pi"):
            for case in CASES:
                with self.subTest(harness=harness, case=case):
                    self._case(harness, case)
        with self.subTest(case="mixed-harness-equal-native-id-backup"):
            # Sessions are unique by (harness, native_id), so a configured backup of another harness may carry
            # the receiver's own native id. That backup is not the receiver and must read the `do not hold`
            # body; only the claude receiver's occupancy becomes active.
            harness = "claude"
            table = self.WORLDS[harness]
            self._world(harness)
            self._reset()
            sender_h, sender_nid = table["sender"]
            rx_h, rx_nid = table["receiver"]
            other_h, other_nid = table["other"]
            backup_handle = "codex-" + rx_nid
            sessions_module.upsert_session(self.conn, backup_handle, "codex", rx_nid, None, "/w", None, "t",
                                           adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (backup_handle,))
            self.fake.dead.add(sender_nid)
            core_handover.handover_offer(self.conn, "project-manager", self.file, backup=backup_handle,
                                         env=self._env(harness, sender_nid))
            offer = self.open_offer()
            self.assertEqual((offer["from_harness"], offer["from_native"], offer["backup"]),
                             (harness, sender_nid, backup_handle))
            out = self._accept(harness, rx_nid)
            self.assertTrue(out.startswith("you now hold seat project-manager (from"), out)

            backup_view = sessions_module.session_by_native(self.conn, "codex", rx_nid)
            self.assertEqual((backup_view["name"], backup_view["harness"]), (backup_handle, "codex"))
            self.assertEqual(self._sent_texts(rx_nid), [PREFIX + BACKUP_NOT_HOLDS.format(rx=rx_nid) + TAIL])
            for nid in (sender_nid, other_nid):
                self.assertEqual(self._sent_texts(nid), [])
            row = self.conn.execute("SELECT offer_id, condition, recipient, state FROM handover_notices"
                                    " WHERE condition='accepted'").fetchone()
            self.assertEqual(tuple(row), (offer["id"], "accepted", backup_handle, "sent"))
            committed = self.conn.execute("SELECT state, accepted_by FROM handovers WHERE id=?",
                                          (offer["id"],)).fetchone()
            self.assertEqual(tuple(committed), ("accepted", rx_nid))
            active = self.conn.execute("SELECT harness, native_id FROM occupancies"
                                       " WHERE seat='project-manager' AND state='active'").fetchall()
            self.assertEqual([tuple(r) for r in active], [(harness, rx_nid)])
        with self.subTest(case="committed-row-and-step-name"):
            # the accepted body reads the committed offer row (state accepted, accepted_by the receiver) rather
            # than the stale pre-accept object, and the delivering post-commit step keeps its name, which only
            # the `handover_post_commit_failed` event's `step` field exposes.
            harness = "claude"
            table = self.WORLDS[harness]
            self._world(harness)
            self._reset()
            sender_h, sender_nid = table["sender"]
            rx_h, rx_nid = table["receiver"]
            core_handover.handover_offer(self.conn, "project-manager", self.file, env=self._env(harness, sender_nid))
            offer = self.open_offer()
            seen = []

            def stale_offer_must_not_be_used(conn, passed, condition, text, *a, **k):
                seen.append((passed["id"], dict(passed)["state"], dict(passed)["accepted_by"], condition))
                raise RuntimeError("boom")

            with mock.patch.object(core_handover, "_send_profile_safely", return_value=None), \
                    mock.patch.object(core_handover, "_handover_notice",
                                      side_effect=stale_offer_must_not_be_used):
                out = core_handover.handover_accept(self.conn, "project-manager", adapters=self.ad,
                                                    env=self._env(harness, rx_nid))
            self.assertTrue(out.startswith("you now hold seat project-manager (from"), out)
            self.assertEqual(seen, [(offer["id"], "accepted", rx_nid, "accepted")])
            failed = [json.loads(r[0]) for r in self.conn.execute(
                "SELECT detail FROM events WHERE kind='handover_post_commit_failed' ORDER BY id")]
            self.assertEqual([e["step"] for e in failed], ["accepted_notice"])
            self.assertEqual([e["error"] for e in failed], ["boom"])
            self.assertEqual(tuple(self.conn.execute("SELECT state, accepted_by FROM handovers WHERE id=?",
                                                    (offer["id"],)).fetchone()), ("accepted", rx_nid))
