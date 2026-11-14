"""SO Task 5: seat migration stage 1->2 and concurrent transition safety (AC44-AC47, AC62-AC63).

Every fixture is a disposable ledger under the default system temp directory; the roster beside it
is written by the test and never by production. The migration is exercised through ``db.connect``,
so the test asserts persistent state and output, not implementation mirrors.
"""
import contextlib
import io
import json
import os
import sqlite3
import sys
import tempfile
import time
import unittest
from pathlib import Path
from unittest import mock

import support  # noqa: F401 — shared test isolation and the facade guard
import anjir
from anjirlib.core import config, config_store, db, handoffs, occupancy, protocol
from anjirlib.core.errors import AnjirError

ROSTER = """
[actors.alpha]
name = "Alpha"
model = "model-a"
[actors.beta]
name = "Beta"
model = "model-b"
[actors.gamma]
name = "Gamma"
model = "model-c"

[seats.pm]
nickname = "Om Pusing"
position = "PM"
profile = "You are the PM."
actors = ["alpha"]

[seats.ba]
nickname = "Bina"
position = "BA"
actors = ["beta"]

[seats.qa]
nickname = "Quinn"
position = "QA"
actors = ["gamma"]

[seats.excluded]
nickname = "Ex"
position = "Ex"
actors = ["alpha"]
"""

PROJECT_FILE = 'schema=1\nid="proj"\nseats=["pm","ba","qa"]\nactors=["alpha","beta","gamma"]\n'


class TestSeatMigration(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.base = Path(self.tmp.name)
        occupancy.reset_deferred()
        self.addCleanup(occupancy.reset_deferred)

    # ---------- fixtures ----------
    def _one_ledger(self, path, roster_text):
        raw = sqlite3.connect(path, isolation_level=None)
        raw.executescript(db.SCHEMA)
        raw.execute("PRAGMA user_version=1")
        raw.commit()
        raw.close()
        if roster_text is not None:
            Path(path).parent.joinpath("roster.toml").write_text(roster_text)

    def _zero_ledger(self, path):
        """A genuine pre-SO version-0 ledger (the 0→1 stage adds the SO schema and copy)."""
        raw = sqlite3.connect(path, isolation_level=None)
        raw.executescript(db.SCHEMA.replace(db.OCCUPANCIES_SCHEMA, ""))
        raw.execute("INSERT INTO sessions(name,harness,native_id) VALUES('original','claude','orig1')")
        raw.commit()
        raw.close()

    def _m01_fixture(self):
        path = self.base / "state.db"
        raw = sqlite3.connect(path, isolation_level=None)
        raw.executescript(db.SCHEMA)
        raw.execute("PRAGMA user_version=1")
        project_file = self.base / "project-p.toml"
        project_file.write_text(PROJECT_FILE)
        raw.execute("INSERT INTO projects(project_id, file, seen_at) VALUES('proj', ?, 1.0)", (str(project_file),))
        for name, harness, native, project, model in [
                ("pm", "claude", "pmnative1", "proj", "model-a"),
                ("ba", "claude", "banative1", "proj", "model-b"),
                ("qa", "codex", "qanative1", None, "model-c"),
                ("excluded", "claude", "exnative1", "proj", "model-a")]:
            raw.execute("INSERT INTO sessions(name,harness,native_id,socket,cwd,project_id,last_model,"
                        "model_source,last_seen) VALUES(?,?,?,?,?,?,?,?,?)",
                        (name, harness, native, None, "/w", project, model, "t", 100.0))
        for conv, project, cross in [("c1", "proj", 0), ("c2", None, 0), ("c3", "proj", 1), ("c4", None, 1)]:
            raw.execute("INSERT INTO conversations(id,project_id,cross_project,created_at) VALUES(?,?,?,1)",
                        (conv, project, cross))
        for msg_id, recipient, conv, sender, adopted in [
                ("m1", "ba", "c1", "pm", None),
                ("m2", "qa", "c2", "pm", None),
                ("m3", "pm", "c3", "ba", None),
                ("m4", "pm", "c4", "qa", None),
                ("m-conf", "pm", "c1", "ba", None),
                ("m-conf", "pm@proj", "c1", "ba", None),
                ("m-adopt", "ba", "c1", "ba", "pm")]:
            raw.execute("INSERT INTO messages(msg_id,recipient,conv_id,sender,body,status,created_at,updated_at,"
                        "verdict_adopted_by) VALUES(?,?,?,?,'b','sent',1,1,?)",
                        (msg_id, recipient, conv, sender, adopted))
        raw.execute("INSERT INTO notices(msg_id,recipient,condition,sent_at) VALUES('m1','ba','expired',1)")
        raw.execute("INSERT INTO handoffs(id,key,project_id,author_harness,author_native,author_name,title,body,"
                    "state,claimed_by,created_at,updated_at) VALUES('w-seat','seat:pm','proj','claude','pmnative1',"
                    "'pm','t','b','open','pm',1,1)")
        raw.execute("INSERT INTO handoffs(id,key,project_id,author_harness,author_native,author_name,title,body,"
                    "state,created_at,updated_at) VALUES('w-closed','seat:ba','proj','claude','banative1','ba','t','b',"
                    "'closed',1,1)")
        raw.execute("INSERT INTO handovers(id,seat,from_name,from_harness,from_native,file,to_name,backup,state,"
                    "accepted_by,created_at,updated_at) VALUES('h-open','pm','pm','claude','pmnative1','/f','ba','qa',"
                    "'open','native-abc',1,1)")
        raw.execute("INSERT INTO handovers(id,seat,from_name,from_harness,from_native,file,state,created_at,"
                    "updated_at) VALUES('h-null','qa','qa','codex','qanative1','/f','open',1,1)")
        raw.execute("INSERT INTO handovers(id,seat,from_name,from_harness,from_native,file,state,accepted_by,"
                    "created_at,updated_at) VALUES('h-closed','pm','pm','claude','pmnative1','/f','closed',"
                    "'native-xyz',1,1)")
        raw.execute("INSERT INTO handover_notices(offer_id,condition,recipient,state,claimed_at)"
                    " VALUES('h-open','timeout','pm','sent',1)")
        raw.commit()
        raw.close()
        (self.base / "roster.toml").write_text(ROSTER)
        return path

    # ---------- AC44 ----------
    def test_m01_seat_mapping(self):
        path = self._m01_fixture()
        conn = db.connect(path)
        self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
        handles = {r[0] for r in conn.execute("SELECT name FROM sessions")}
        self.assertEqual(handles, {"claude-pmnative", "claude-banative", "codex-qanative", "claude-exnative"})
        occ = {r["seat"]: dict(r) for r in conn.execute("SELECT * FROM occupancies")}
        self.assertEqual(set(occ), {"pm", "ba", "excluded"})
        self.assertEqual(occ["pm"]["project_id"], "proj")
        self.assertEqual(occ["pm"]["actor"], "alpha")
        self.assertEqual(occ["ba"]["actor"], "beta")
        self.assertIsNone(occ["excluded"]["actor"])  # selected-out seat keeps a historical occupancy
        self.assertEqual(occ["pm"]["started_by"], "migration")
        self.assertEqual(occ["pm"]["harness"], "claude")

        def msg(msg_id, recipient):
            return conn.execute("SELECT * FROM messages WHERE msg_id=? AND recipient=?",
                                (msg_id, recipient)).fetchone()

        self.assertEqual((msg("m1", "ba@proj")["sender"], msg("m1", "ba@proj")["recipient"]),
                         ("pm@proj", "ba@proj"))
        self.assertEqual(msg("m2", "qa")["sender"], "pm")  # null-project conversation stays bare
        self.assertEqual((msg("m3", "pm@proj")["sender"], msg("m3", "pm@proj")["recipient"]), ("ba@proj", "pm@proj"))
        self.assertEqual(msg("m4", "pm@proj")["sender"], "qa")  # cross-project without step-1 project stays bare
        self.assertIsNotNone(msg("m-conf", "pm"))  # conflicting recipient left bare, not deleted
        self.assertIsNotNone(msg("m-conf", "pm@proj"))
        self.assertEqual(msg("m-adopt", "ba@proj")["verdict_adopted_by"], "pm@proj")

        self.assertEqual(conn.execute("SELECT recipient FROM notices WHERE msg_id='m1'").fetchone()[0], "ba@proj")
        handoff = conn.execute("SELECT * FROM handoffs WHERE id='w-seat'").fetchone()
        self.assertEqual((handoff["key"], handoff["author_name"], handoff["claimed_by"]),
                         ("seat:pm@proj", "pm@proj", "pm@proj"))
        closed = conn.execute("SELECT * FROM handoffs WHERE id='w-closed'").fetchone()
        self.assertEqual((closed["key"], closed["author_name"]), ("seat:ba@proj", "ba@proj"))

        open_offer = conn.execute("SELECT * FROM handovers WHERE id='h-open'").fetchone()
        self.assertEqual((open_offer["seat"], open_offer["from_name"], open_offer["to_name"], open_offer["backup"]),
                         ("pm@proj", "claude-pmnative", "claude-banative", "codex-qanative"))
        self.assertEqual(open_offer["accepted_by"], "native-abc")  # native id, never rewritten
        null_offer = conn.execute("SELECT * FROM handovers WHERE id='h-null'").fetchone()
        self.assertEqual((null_offer["state"], null_offer["reason"]), ("cancelled", "seat migration"))
        history = conn.execute("SELECT * FROM handovers WHERE id='h-closed'").fetchone()
        self.assertEqual((history["seat"], history["accepted_by"]), ("pm", "native-xyz"))
        self.assertEqual(conn.execute("SELECT recipient FROM handover_notices WHERE offer_id='h-open'").fetchone()[0],
                         "claude-pmnative")

        dump = "\n".join(conn.iterdump())
        self.assertNotIn("@None", dump)
        detail = json.loads(conn.execute("SELECT detail FROM events WHERE kind='seat_migration'").fetchone()[0])
        self.assertEqual(detail["seats"], 4)
        self.assertEqual(detail["occupancies"], 3)
        self.assertEqual(detail["excluded"], 1)
        self.assertEqual(detail["conflicts"], 1)
        self.assertGreaterEqual(detail["messages"], 5)
        self.assertEqual(detail["notices"], 1)
        self.assertEqual(detail["handoffs"], 2)
        self.assertEqual(detail["handovers"], 1)
        self.assertEqual(detail["cancelled"], 1)

        conn.close()
        again = db.connect(path)
        self.assertEqual(again.execute("PRAGMA user_version").fetchone()[0], 2)
        self.assertEqual("\n".join(again.iterdump()), dump)  # repeat connect changes nothing
        self.assertEqual(again.execute("SELECT COUNT(*) FROM events WHERE kind='seat_migration'").fetchone()[0], 1)
        again.close()

    # ---------- AC45 ----------
    def test_m02_invalid_deferred(self):
        # SO2a §3.4: an invalid roster no longer defers the migration. The import is skipped (version 1,
        # zero user rows), the skipped-import stderr line prints once, and the seat migration completes 1->2
        # with S empty so newly shipped default seat ids cannot rename unrelated old handles.
        from anjirlib.core import config_store
        config_store.reset_skipped_report()
        path = self.base / "state.db"
        self._zero_ledger(path)
        (self.base / "roster.toml").write_text("this is not toml [[[")
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            conn = db.connect(path)
        self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
        conn.close()
        self.assertEqual(len(list(self.base.glob("state.db.pre-so-*"))), 1)
        self.assertIn("roster.toml not imported", err.getvalue())
        self.assertEqual(err.getvalue().count("roster.toml not imported"), 1)
        self.assertNotIn("seat migration deferred", err.getvalue())

        # the retired file is never a runtime source, so a later edit changes nothing and prints nothing
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            conn = db.connect(path)
        conn.close()
        self.assertEqual(err.getvalue(), "")
        self.assertEqual(len(list(self.base.glob("state.db.pre-so-*"))), 1)

        env = mock.patch.dict(os.environ, {"ANJIR_DB": str(path)})
        env.start()
        self.addCleanup(env.stop)
        with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(anjir.main(["status"]), 0)  # plain-name commands stay usable

        # hook paths complete the migration silently
        payload = json.dumps({"session_id": "s1", "cwd": str(self.base), "source": "startup"})
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(handoffs.session_start_main("claude", stdin=io.StringIO(payload), env={}), 0)
        with mock.patch.dict(os.environ, {"ANJIR_DB": str(path), "CODEX_THREAD_ID": "t1"}), \
                contextlib.redirect_stderr(io.StringIO()), contextlib.redirect_stdout(io.StringIO()), \
                mock.patch.object(sys, "stdin", io.StringIO("{}")):
            self.assertEqual(anjir.main(["codex-stop"]), 0)

        # a valid roster present before the first open is imported (not retried afterwards)
        valid = self.base / "valid"
        valid.mkdir()
        path_v = valid / "state.db"
        self._zero_ledger(path_v)
        (valid / "roster.toml").write_text(ROSTER)
        conn = db.connect(path_v)
        self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
        # the valid roster was imported into config.db (user rows), independent of old session names
        snapshot = config_store.read(conn)
        self.assertEqual(snapshot["import_outcome"]["kind"], "roster_imported")
        self.assertEqual(snapshot["import_outcome"]["detail"]["seats"], ["pm", "ba", "qa", "excluded"])
        conn.close()
        self.assertEqual(len(list(valid.glob("state.db.pre-so-*"))), 1)

        # a missing roster finalizes with S empty and no seat re-keying
        missing = self.base / "missing"
        missing.mkdir()
        path2 = missing / "state.db"
        self._zero_ledger(path2)
        conn = db.connect(path2)
        self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
        self.assertEqual(conn.execute("SELECT COUNT(*) FROM occupancies").fetchone()[0], 0)
        conn.close()
        self.assertEqual(len(list(missing.glob("state.db.pre-so-*"))), 1)

        # An empty version-1 ledger (no sessions rows) migrates to 2 with zero seats too.
        empty = self.base / "empty"
        empty.mkdir()
        path3 = empty / "state.db"
        raw = sqlite3.connect(path3, isolation_level=None)
        raw.executescript(db.SCHEMA)
        raw.execute("PRAGMA user_version=1")
        raw.commit()
        raw.close()
        conn = db.connect(path3)
        self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
        conn.close()

    # ---------- AC46 ----------
    def test_m03_readonly(self):
        zero = self.base / "zero"
        zero.mkdir()
        p0 = zero / "state.db"
        self._zero_ledger(p0)
        with self.assertRaises(AnjirError) as caught:
            db.connect(p0, readonly=True)
        self.assertEqual(caught.exception.code, 2)
        self.assertIn("predates the seat migration", str(caught.exception))

        one = self.base / "one"
        one.mkdir()
        p1 = one / "state.db"
        self._one_ledger(p1, ROSTER)
        with self.assertRaises(AnjirError):
            db.connect(p1, readonly=True)

        miss = self.base / "miss"
        miss.mkdir()
        p2 = miss / "state.db"
        self._one_ledger(p2, None)
        with self.assertRaises(AnjirError):
            db.connect(p2, readonly=True)

        bad = self.base / "bad"
        bad.mkdir()
        p3 = bad / "state.db"
        self._one_ledger(p3, "not valid toml [[[")
        before = p3.read_bytes()
        # SO2a §3.4: a pending version-1 state is refused read-only without a retired-file probe and
        # writes nothing; a writable open completes the migration with S empty.
        with self.assertRaises(AnjirError) as caught_bad:
            db.connect(p3, readonly=True)
        self.assertEqual(caught_bad.exception.code, 2)
        self.assertIn("predates the seat migration", str(caught_bad.exception))
        self.assertEqual(p3.read_bytes(), before)
        with contextlib.redirect_stderr(io.StringIO()):
            migrated = db.connect(p3)
        self.assertEqual(migrated.execute("PRAGMA user_version").fetchone()[0], 2)
        migrated.close()

        two = self.base / "two"
        two.mkdir()
        p4 = two / "state.db"
        self._one_ledger(p4, ROSTER)
        db.connect(p4).close()
        ro = db.connect(p4, readonly=True)
        self.assertEqual(ro.execute("PRAGMA user_version").fetchone()[0], 2)
        ro.close()

        env = mock.patch.dict(os.environ, {"ANJIR_DB": str(p0), "CLAUDE_CODE_SESSION_ID": "sid"})
        env.start()
        self.addCleanup(env.stop)
        with mock.patch.object(db, "connect",
                               side_effect=AnjirError(occupancy.PREDATES_SEAT_MIGRATION, 2)), \
                contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(anjir.main(["gate"]), 0)  # the gate command fails open

    # ---------- AC47 ----------
    def test_m04_post_migration_seat(self):
        path = self.base / "state.db"
        conn = db.connect(path)  # fresh install: no roster, version 2, one empty migration event
        self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
        before_events = conn.execute("SELECT COUNT(*) FROM events WHERE kind='seat_migration'").fetchone()[0]
        conn.execute("INSERT INTO sessions(name,harness,native_id) VALUES('claude-abc12345','claude','abc12345xyz')")
        conn.close()
        (self.base / "roster.toml").write_text('[seats.claude-abc12345]\nnickname="Late"\nposition="Late"\n')
        conn = db.connect(path)
        self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
        self.assertIsNotNone(conn.execute(
            "SELECT 1 FROM sessions WHERE name='claude-abc12345'").fetchone())  # no rename/backfill
        self.assertEqual(conn.execute("SELECT COUNT(*) FROM occupancies").fetchone()[0], 0)
        self.assertEqual(conn.execute("SELECT COUNT(*) FROM events WHERE kind='seat_migration'").fetchone()[0],
                         before_events)  # no repeat migration
        # SO2a §3.4: the retired file is never a runtime source after migration, so the added seat id is
        # not effective; the shipped defaults are.
        self.assertNotIn("claude-abc12345", config.effective(conn, None)["seats"])
        self.assertIn("code-writer", config.effective(conn, None)["seats"])
        conn.close()
