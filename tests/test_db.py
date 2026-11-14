"""anjir tests: TestDb, TestB2aSchema, TestC3Schema (moved verbatim from test_anjir.py, FT)."""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import

class TestDb(Base):
    def test_schema_and_wal(self):
        tables = {r[0] for r in self.conn.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        self.assertTrue({"sessions", "conversations", "messages", "events"} <= tables)
        self.assertEqual(self.conn.execute("PRAGMA journal_mode").fetchone()[0], "wal")

    def test_tx_rolls_back_on_error(self):
        with self.assertRaises(RuntimeError):
            with anjir.tx(self.conn):
                anjir.event(self.conn, "x")
                raise RuntimeError("boom")
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0], 0)

    def test_event_detail_is_json(self):
        with anjir.tx(self.conn):
            anjir.event(self.conn, "k", "c1", "m1", a=1)
        row = self.conn.execute("SELECT * FROM events").fetchone()
        self.assertEqual((row["kind"], row["conv_id"], row["msg_id"]), ("k", "c1", "m1"))
        self.assertEqual(json.loads(row["detail"]), {"a": 1})

    def test_readonly_connection_cannot_write(self):
        ro = anjir.connect(self.db, readonly=True)
        with self.assertRaises(sqlite3.OperationalError):
            ro.execute("INSERT INTO events(kind) VALUES('x')")
        ro.close()

    def test_readonly_falls_back_to_immutable(self):
        self.conn.close()
        os.chmod(self.tmp.name, 0o555)  # like the Codex sandbox: no -shm/-wal can be created
        try:
            ro = anjir.connect(self.db, readonly=True)
            self.assertEqual(ro.execute("SELECT COUNT(*) FROM events").fetchone()[0], 0)
            ro.close()
        finally:
            os.chmod(self.tmp.name, 0o755)
            self.conn = anjir.connect(self.db)

    def test_project_id(self):
        repo = os.path.join(self.tmp.name, "r")
        os.makedirs(repo)
        run = lambda *a: subprocess.run(["git", "-C", repo, *a], check=True, capture_output=True)
        run("init", "-q")
        run("-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "root")
        root = subprocess.run(["git", "-C", repo, "rev-list", "--max-parents=0", "HEAD"],
                              capture_output=True, text=True).stdout.strip()
        self.assertEqual(anjir.project_id(repo), root)
        self.assertIsNone(anjir.project_id(self.tmp.name))

    def test_migrates_v1_database_and_readonly_reads_it(self):  # spec §9, review focus 1
        path = os.path.join(self.tmp.name, "v1.db")
        v1 = sqlite3.connect(path)
        v1.executescript(anjir.SCHEMA.replace(", hops_auto INTEGER NOT NULL DEFAULT 1", "")
                         .replace(", resend_of TEXT", ""))
        v1.execute("INSERT INTO conversations(id, max_hops) VALUES('old', 6)")
        v1.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at, updated_at)"
                   " VALUES('m','b','old','a','hi','sent',1,1)")
        v1.commit(); v1.close()
        # SO §3.13: a read-only connection at version 0 is refused before the seat migration, and writes nothing.
        before = open(path, "rb").read()
        with self.assertRaises(anjir.AnjirError) as caught:
            anjir.connect(path, readonly=True)
        self.assertEqual(caught.exception.code, 2)
        self.assertIn("predates the seat migration", str(caught.exception))
        self.assertEqual(open(path, "rb").read(), before)
        rw = anjir.connect(path)
        self.assertEqual(rw.execute("PRAGMA user_version").fetchone()[0], 2)
        cols = {r[1] for r in rw.execute("PRAGMA table_info(conversations)")}
        self.assertIn("hops_auto", cols)
        self.assertEqual(rw.execute("SELECT hops_auto FROM conversations WHERE id='old'").fetchone()[0], 1)
        self.assertIn("old", anjir.status_text(rw, all_projects=True))  # migrated: reads normally
        self.assertIn("msg_id=m", anjir.log_text(rw, "old"))
        rw.close()
        anjir.connect(path).close()  # second migration: duplicate column is ignored (Fable N-5)

    def test_migration_freezes_extended_and_exhausted_v1_conversations(self):  # review I1
        path = os.path.join(self.tmp.name, "v1b.db")
        v1 = sqlite3.connect(path)
        v1.executescript(anjir.SCHEMA.replace(", hops_auto INTEGER NOT NULL DEFAULT 1", "")
                         .replace(", resend_of TEXT", ""))
        v1.executemany("INSERT INTO conversations(id, max_hops, hops_used, batches_granted) VALUES(?,?,?,?)",
                       [("ext", 6, 13, 3), ("full", 6, 6, 1), ("fresh", 6, 2, 1)])
        v1.commit(); v1.close()
        rw = anjir.connect(path)
        got = dict(rw.execute("SELECT id, hops_auto FROM conversations").fetchall())
        self.assertEqual(got, {"ext": 0, "full": 0, "fresh": 1})
        rw.close()


class TestB2aSchema(Base):
    def test_new_columns_and_notices_table(self):
        cols = {r[1] for r in self.conn.execute("PRAGMA table_info(messages)")}
        self.assertTrue({"deadline_at", "late", "recipient_log_offset", "kind"} <= cols)
        pk = [r[1] for r in sorted(self.conn.execute("PRAGMA table_info(notices)"), key=lambda r: r[5]) if r[5]]
        self.assertEqual(pk, ["msg_id", "recipient", "condition"])

    def old_db(self):
        path = os.path.join(self.tmp.name, "b1.db")
        old = sqlite3.connect(path)
        old.executescript(anjir.SCHEMA.replace(B2A_COLS, "").split("CREATE TABLE IF NOT EXISTS notices")[0])
        old.execute("INSERT INTO conversations(id, max_hops) VALUES('old', 6)")
        old.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at, updated_at)"
                    " VALUES('m','b','old','a','hi','sent',1,1)")
        old.commit(); old.close()
        return path

    def test_b1_database_is_migrated(self):
        path = self.old_db()
        rw = anjir.connect(path)
        cols = {r[1] for r in rw.execute("PRAGMA table_info(messages)")}
        self.assertTrue({"deadline_at", "late", "recipient_log_offset", "kind"} <= cols)
        self.assertEqual(tuple(rw.execute("SELECT kind, late FROM messages").fetchone()), ("message", 0))
        self.assertIsNotNone(rw.execute("SELECT name FROM sqlite_master WHERE name='notices'").fetchone())
        rw.close()

    def test_readonly_unmigrated_reader_copes(self):  # review focus 4, SO §3.13
        path = self.old_db()
        before = open(path, "rb").read()
        with self.assertRaises(anjir.AnjirError) as caught:
            anjir.connect(path, readonly=True)
        self.assertEqual(caught.exception.code, 2)
        self.assertIn("predates the seat migration", str(caught.exception))
        self.assertEqual(open(path, "rb").read(), before)  # refusal writes nothing
        migrated = anjir.connect(path)
        self.assertIn("old", anjir.status_text(migrated, all_projects=True))
        self.assertIn("msg_id=m", anjir.log_text(migrated, "old"))
        self.assertIn("INBOX b", anjir.inbox_text(migrated, "b"))
        migrated.close()

    def test_upsert_records_session_bound(self):  # B2b execution review: a repair once dropped this event
        anjir.upsert_session(self.conn, "x", "claude", "sx", None, "/w", None, "t",
                             adapters={"claude": Fake(), "codex": Fake()})
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='session_bound'").fetchone()[0], 1)

    def test_name_anjir_is_reserved(self):  # plan correction 4
        with self.assertRaises(anjir.AnjirError):
            anjir.upsert_session(self.conn, "anjir", "claude", "sid", None, "/w", None, "t",
                                 adapters={"claude": Fake(), "codex": Fake()})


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

if __name__ == "__main__":
    unittest.main()
