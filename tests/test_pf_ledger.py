"""PF Task 1 (spec R3, R6, R10): additive PF ledger storage, execution-only consumers and basis queries.

The pre-PF ledger fixtures below are written out literally (not derived by stripping the new schema),
so the migration assertions keep testing a real old ledger after the new columns land.
"""
import contextlib, importlib, io, json, os, sqlite3, threading, time, unittest
from unittest import mock

import support  # noqa: F401  shared test isolation and the facade guard
import anjir
import anjirlib.core.db as db
import anjirlib.core.preflight as preflight
import anjirlib.core.seat_runs as seat_runs
import anjirlib.core.sessions as sessions
import pf_helpers
from anjirlib.core.errors import AnjirError
from support import Base

T0 = 1699999200.0  # 2023-11-14 22:00:00 UTC

# A literal pre-PF ledger: exactly the tables and columns a version-2 ledger had before Task 1.
PRE_PF_SCHEMA = """
CREATE TABLE IF NOT EXISTS projects(
  project_id TEXT PRIMARY KEY, file TEXT, seen_at REAL NOT NULL, origin TEXT);
CREATE TABLE IF NOT EXISTS occupancies(
  id TEXT PRIMARY KEY, seat TEXT NOT NULL, project_id TEXT NOT NULL, actor TEXT,
  harness TEXT NOT NULL, native_id TEXT NOT NULL, model TEXT,
  state TEXT NOT NULL DEFAULT 'active', started_at REAL NOT NULL, started_by TEXT NOT NULL,
  ended_at REAL, ended_reason TEXT, config_hash TEXT);
CREATE INDEX IF NOT EXISTS occupancies_seat ON occupancies(seat, project_id, state);
CREATE INDEX IF NOT EXISTS occupancies_runtime ON occupancies(harness, native_id, state);
CREATE TABLE IF NOT EXISTS sessions(
  name TEXT PRIMARY KEY, harness TEXT NOT NULL, native_id TEXT NOT NULL, socket TEXT, cwd TEXT,
  project_id TEXT, last_model TEXT, model_source TEXT, tier TEXT, last_seen REAL,
  UNIQUE(harness, native_id));
CREATE TABLE IF NOT EXISTS conversations(
  id TEXT PRIMARY KEY, project_id TEXT, cross_project INTEGER NOT NULL DEFAULT 0,
  max_hops INTEGER NOT NULL DEFAULT 6, peer_extensions INTEGER NOT NULL DEFAULT 1,
  hops_used INTEGER NOT NULL DEFAULT 0, batches_granted INTEGER NOT NULL DEFAULT 1,
  peer_extensions_used INTEGER NOT NULL DEFAULT 0, state TEXT NOT NULL DEFAULT 'open', created_at REAL,
  hops_auto INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS messages(
  msg_id TEXT NOT NULL, recipient TEXT NOT NULL, conv_id TEXT NOT NULL, sender TEXT NOT NULL,
  sender_model TEXT, sender_tier TEXT, reply_to TEXT, body TEXT NOT NULL, status TEXT NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0, error TEXT, answered_by TEXT, hop INTEGER, created_at REAL,
  updated_at REAL, resend_of TEXT, expects_reply INTEGER NOT NULL DEFAULT 1,
  deadline_at REAL, late INTEGER NOT NULL DEFAULT 0, recipient_log_offset INTEGER,
  kind TEXT NOT NULL DEFAULT 'message', asks_verdict INTEGER NOT NULL DEFAULT 0, verdict TEXT,
  verdict_superseded_by TEXT, verdict_waived INTEGER NOT NULL DEFAULT 0, verdict_adopted_by TEXT,
  sender_occupancy TEXT,
  PRIMARY KEY(msg_id, recipient));
CREATE TABLE IF NOT EXISTS events(
  id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT, msg_id TEXT, detail TEXT);
CREATE TABLE IF NOT EXISTS notices(
  msg_id TEXT NOT NULL, recipient TEXT NOT NULL, condition TEXT NOT NULL, notice_msg_id TEXT, sent_at REAL,
  PRIMARY KEY(msg_id, recipient, condition));
CREATE TABLE IF NOT EXISTS handovers(
  id TEXT PRIMARY KEY, seat TEXT NOT NULL, from_name TEXT NOT NULL, from_harness TEXT NOT NULL,
  from_native TEXT NOT NULL, file TEXT NOT NULL, model TEXT, permission_mode TEXT NOT NULL DEFAULT 'auto',
  to_name TEXT, backup TEXT, state TEXT NOT NULL DEFAULT 'open', reason TEXT, accepted_by TEXT,
  created_at REAL NOT NULL, updated_at REAL NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS handovers_open_seat ON handovers(seat) WHERE state='open';
CREATE TABLE IF NOT EXISTS handover_notices(
  offer_id TEXT NOT NULL, condition TEXT NOT NULL, recipient TEXT, state TEXT NOT NULL, claimed_at REAL NOT NULL,
  PRIMARY KEY(offer_id, condition));
CREATE TABLE IF NOT EXISTS handoffs(
  id TEXT PRIMARY KEY, key TEXT, project_id TEXT, cwd TEXT,
  author_harness TEXT, author_native TEXT, author_name TEXT,
  title TEXT NOT NULL, body TEXT NOT NULL, state TEXT NOT NULL DEFAULT 'open',
  claimed_by TEXT, claimed_harness TEXT, claimed_native TEXT, created_at REAL NOT NULL, updated_at REAL NOT NULL,
  author_occupancy TEXT);
CREATE UNIQUE INDEX IF NOT EXISTS handoffs_open_key ON handoffs(key) WHERE state='open' AND key IS NOT NULL;
CREATE TABLE IF NOT EXISTS lineages(
  key TEXT PRIMARY KEY, harness TEXT NOT NULL, native_id TEXT NOT NULL, transcript TEXT, updated_at REAL NOT NULL);
CREATE TABLE IF NOT EXISTS seat_runs(
  id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL, seat TEXT NOT NULL, model TEXT NOT NULL,
  project_id TEXT, command TEXT NOT NULL, cwd TEXT NOT NULL, log TEXT NOT NULL,
  started_at REAL NOT NULL, ended_at REAL, exit_code INTEGER, verdict TEXT, verdict_line TEXT, override_reason TEXT,
  actor TEXT, seat_address TEXT, harness_ref TEXT);
CREATE INDEX IF NOT EXISTS seat_runs_slice ON seat_runs(slice, started_at);
"""

# PX8 owns `seat_runs.kind` (NULL or `seat` executed, `refusal`, `pm-session`); PF adds the four columns below.
PF_COLUMNS = ("pf_json", "containment", "containment_checked_at", "containment_detail")


def old_row(conn, rid="r-00000000old1", *, slice="pf", phase="develop", seat="developer", model="m1",
            project="proj", start=T0, end=T0 + 600, verdict="ok", actor="a-old", address="developer@proj",
            ref="/w/ref", override=None):
    conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                 "ended_at,exit_code,verdict,verdict_line,override_reason,actor,seat_address,harness_ref)"
                 " VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                 (rid, slice, phase, seat, model, project, "claude", "/w", f"/w/{rid}.log", start,
                  end, 0 if end is not None else None, verdict, verdict if end is not None else None,
                  override, actor, address, ref))


def identity(conn, rid=None, *, slice="pf", phase="develop", seat="developer", model="m1", project="proj",
             start=T0 + 60, override=None):
    return {"slice": slice, "phase": phase, "seat": seat, "model": model, "project_id": project,
            "command": "claude", "cwd": "/w", "log": f"/w/{rid or 'new'}.log", "now": start,
            "override_reason": override, "actor": "a-new", "seat_address": "developer@proj",
            "harness_ref": "/w/ref"}


def pf_payload(checks=None, version=1, **extra):
    payload = {"version": version, "evaluated_at": "2026-10-18T00:00:00Z",
               "checks": checks if checks is not None else [
                   {"id": "input", "state": "pass", "reasons": []},
                   {"id": "P1", "state": "fail", "reasons": [{"code": "tmpdir", "message": "P1: TMPDIR <unset> is not an absolute writable directory"}]},
                   {"id": "P2", "state": "not_evaluated", "reasons": []},
                   {"id": "P3", "state": "not_evaluated", "reasons": []},
                   {"id": "P4", "state": "inactive", "reasons": []}]}
    payload.update(extra)
    return payload


def containment_row(conn, rid, *, start, end, project="proj", slice="pf", state=None, kind="seat",
                    checked_at=None, detail=None, phase="develop", seat="developer", model="m1"):
    """Insert one literal seat_runs row with the given containment state (no writer, no PF payload)."""
    conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                 "ended_at,exit_code,verdict,verdict_line,kind,containment,containment_checked_at,"
                 "containment_detail) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                 (rid, slice, phase, seat, model, project, "claude", "/w", f"/w/{rid}.log", start,
                  end, 0 if end is not None else None, "ok" if end is not None else None,
                  "ok" if end is not None else None, kind, state, checked_at, detail))
    return rid


class PFLedgerTest(Base):
    def setUp(self):
        super().setUp()
        # Never resolve a real home or temporary root from a ledger test.
        home = os.path.join(self.tmp.name, "home")
        os.makedirs(home)
        env = mock.patch.dict(os.environ, {"HOME": home})
        env.start()
        self.addCleanup(env.stop)

    # ---------- fixtures ----------
    def literal_ledger(self, name, version, *, rows=(), index_collision=False):
        """A literal pre-PF ledger at VERSION, optionally with old seat_runs rows."""
        path = os.path.join(self.tmp.name, name)
        raw = sqlite3.connect(path, isolation_level=None)
        raw.executescript(PRE_PF_SCHEMA)
        if version == 0:
            # a genuine pre-SO ledger: no SO schema at all
            raw.executescript("DROP TABLE occupancies; DROP TABLE lineages;")
        raw.execute(f"PRAGMA user_version={int(version)}")
        raw.execute("INSERT OR REPLACE INTO projects(project_id, file, seen_at) VALUES('proj', NULL, 1.0)")
        raw.execute("INSERT INTO sessions(name, harness, native_id) VALUES('s1', 'claude', 'n1')")
        if index_collision:
            raw.execute("CREATE INDEX pf_metadata ON seat_runs(id)")
        for row in rows:
            old_row(raw, **row)
        raw.commit()
        raw.close()
        return path

    def connect(self, path):
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            conn = db.connect(path)
        self.addCleanup(conn.close)
        return conn

    def fresh(self, name):
        """A brand-new migrated ledger under this test's temporary directory."""
        path = os.path.join(self.tmp.name, name)
        return path, self.connect(path)
    def columns(self, conn, table="seat_runs"):
        return [r["name"] for r in conn.execute(f"PRAGMA table_info({table})")]

    # ---------- AC3: additive migration ----------
    def test_pf_additive_migration_v2(self):
        """AC3 ledger part: additive PF columns/table on version 0/1/2, old rows executed, rollback."""
        for version in (0, 1, 2):
            with self.subTest(version=version):
                path = self.literal_ledger(f"v{version}.db", version,
                                           rows=[dict(rid="r-00000000old1", start=T0, end=T0 + 60)])
                conn = self.connect(path)
                cols = self.columns(conn)
                self.assertTrue(set(PF_COLUMNS) <= set(cols), cols)
                self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2,
                                 "PF must not bump or repurpose the SO user_version")
                self.assertIsNotNone(conn.execute(
                    "SELECT name FROM sqlite_master WHERE type='table' AND name='pf_metadata'").fetchone())
                row = conn.execute("SELECT * FROM seat_runs WHERE id='r-00000000old1'").fetchone()
                self.assertIsNone(row["kind"], "a pre-PF row stays NULL-kind: PX8 reads NULL as an executed seat")
                for column in ("pf_json", "containment", "containment_checked_at", "containment_detail"):
                    self.assertIsNone(row[column])
                # old data, actor/address/harness_ref and identity are untouched
                self.assertEqual((row["slice"], row["phase"], row["seat"], row["model"], row["project_id"],
                                  row["verdict"], row["exit_code"]), ("pf", "develop", "developer", "m1",
                                                                      "proj", "ok", 0))
                self.assertEqual((row["actor"], row["seat_address"], row["harness_ref"]),
                                 ("a-old", "developer@proj", "/w/ref"))

        with self.subTest(case="declared PF column types and the singleton constraint"):
            # The migration must add the exact declared types, not merely columns with those names, and
            # `pf_metadata` must stay a one-row table: Task 5 stores an immutable cutoff in it.
            conn = self.connect(self.literal_ledger("types.db", 2))
            declared = {r["name"]: (r["type"], r["notnull"], r["dflt_value"])
                        for r in conn.execute("PRAGMA table_info(seat_runs)")}
            self.assertEqual(declared["kind"], ("TEXT", 0, None))  # PX8 §11's column, not a PF one
            self.assertEqual(declared["pf_json"], ("TEXT", 0, None))
            self.assertEqual(declared["containment"], ("TEXT", 0, None))
            self.assertEqual(declared["containment_checked_at"], ("REAL", 0, None))
            self.assertEqual(declared["containment_detail"], ("TEXT", 0, None))
            metadata = {r["name"]: (r["type"], r["notnull"]) for r in conn.execute("PRAGMA table_info(pf_metadata)")}
            self.assertEqual(metadata, {"singleton": ("INTEGER", 0), "p4_active_since": ("REAL", 1)})
            conn.execute("INSERT INTO pf_metadata(singleton, p4_active_since) VALUES(1, 100.0)")
            with self.assertRaises(sqlite3.IntegrityError):
                conn.execute("INSERT INTO pf_metadata(singleton, p4_active_since) VALUES(2, 200.0)")
            with self.assertRaises(sqlite3.IntegrityError):
                conn.execute("INSERT INTO pf_metadata(singleton, p4_active_since) VALUES(1, 300.0)")
            conn.execute("DELETE FROM pf_metadata")

        with self.subTest(case="no activation row"):
            conn = self.connect(self.literal_ledger("noact.db", 2))
            self.assertEqual(conn.execute("SELECT COUNT(*) FROM pf_metadata").fetchone()[0], 0,
                             "Task 1 creates storage, not activation")

        with self.subTest(case="fresh"):
            conn = self.connect(os.path.join(self.tmp.name, "fresh.db"))
            self.assertTrue(set(PF_COLUMNS) <= set(self.columns(conn)))
            self.assertEqual(conn.execute("SELECT COUNT(*) FROM pf_metadata").fetchone()[0], 0)

        with self.subTest(case="repeated connect"):
            path = self.literal_ledger("repeat.db", 2, rows=[dict(rid="r-00000000old1")])
            first = self.connect(path)
            dump = "\n".join(first.iterdump())
            first.close()
            again = self.connect(path)
            self.assertEqual("\n".join(again.iterdump()), dump)  # idempotent, no replay of SO stages

        with self.subTest(case="rollback on failure"):
            path = self.literal_ledger("rollback.db", 2, rows=[dict(rid="r-00000000old1")],
                                       index_collision=True)
            with self.assertRaises(sqlite3.Error):
                db.connect(path)
            raw = sqlite3.connect(path)
            try:
                self.assertNotIn("pf_json", [r[1] for r in raw.execute("PRAGMA table_info(seat_runs)")])
                self.assertIsNone(raw.execute(
                    "SELECT name FROM sqlite_master WHERE type='table' AND name='pf_metadata'").fetchone())
                self.assertEqual(raw.execute("PRAGMA user_version").fetchone()[0], 2)
                raw.execute("DROP INDEX pf_metadata")
                raw.commit()
            finally:
                raw.close()
            conn = self.connect(path)
            self.assertTrue(set(PF_COLUMNS) <= set(self.columns(conn)), "a later connect still migrates")

        with self.subTest(case="the completion probe is exact and fails closed"):
            # F1 boundary: `<=` (every PF name present) is the condition, not a strict subset, and a probe that
            # cannot read the schema must migrate the slow way rather than claim completion.
            exact = sqlite3.connect(":memory:", isolation_level=None)
            self.addCleanup(exact.close)
            exact.execute("CREATE TABLE seat_runs(" + ", ".join(f"{n} {d}" for n, d in db.PF_COLUMNS) + ")")
            metadata = ("CREATE TABLE pf_metadata(singleton INTEGER PRIMARY KEY CHECK(singleton=1),"
                        " p4_active_since REAL NOT NULL)")
            exact.execute(metadata)
            # the column set is exactly the PF set: `<=` holds, a strict `<` would not
            self.assertEqual([r[1] for r in exact.execute("PRAGMA table_info(seat_runs)")],
                             [n for n, _ in db.PF_COLUMNS])
            self.assertTrue(db._pf_complete(exact), "an exact PF column set is complete")
            exact.execute("DROP TABLE pf_metadata")
            self.assertFalse(db._pf_complete(exact), "columns without pf_metadata are not complete")
            exact.execute(metadata)
            exact.execute("ALTER TABLE seat_runs ADD COLUMN extra TEXT")
            self.assertTrue(db._pf_complete(exact), "extra columns are still complete")
            exact.execute("ALTER TABLE seat_runs DROP COLUMN pf_json")
            self.assertFalse(db._pf_complete(exact), "a missing PF column is not complete")

            class Unreadable:
                def execute(self, *a, **k):
                    raise sqlite3.OperationalError("database is locked")
            self.assertFalse(db._pf_complete(Unreadable()),
                             "an unreadable probe must fall back to the migrating path, not skip it")

        # F1 (docs/evidence/pf/pr-1-pm-answers.md): an already PF-complete ledger must not turn every writable
        # connect into a write-lock acquisition. A second writer holds BEGIN IMMEDIATE; connect must still return
        # immediately, and only a ledger missing the stage may wait for the lock.
        path = self.literal_ledger("complete.db", 2, rows=[dict(rid="r-00000000old1")])
        self.connect(path).close()  # first writable connect completes the PF stage

        holder = sqlite3.connect(path, timeout=10, isolation_level=None)
        self.addCleanup(holder.close)
        holder.execute("BEGIN IMMEDIATE")  # an unrelated writer holds the ledger's write lock
        self.addCleanup(lambda: holder.in_transaction and holder.execute("ROLLBACK"))

        with self.subTest(case="PF-complete connect succeeds without waiting"):
            started = time.monotonic()
            conn = db.connect(path, timeout=0.5)
            self.addCleanup(conn.close)
            elapsed = time.monotonic() - started
            self.assertLess(elapsed, 0.4, f"connect waited {elapsed:.2f}s for the write lock")
            self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
            # the fast path changes no bytes and takes no lock: the writer's lock is still ours
            self.assertFalse(conn.in_transaction)
            self.assertEqual(self.columns(conn)[-4:], list(PF_COLUMNS))

        with self.subTest(case="an incomplete ledger still needs the lock"):
            partial = self.literal_ledger("partial.db", 2)
            raw = sqlite3.connect(partial, isolation_level=None)
            raw.executescript("DROP TABLE IF EXISTS pf_metadata")
            raw.execute("PRAGMA user_version=2")
            raw.execute("PRAGMA journal_mode=WAL")  # no pending WAL conversion: only the PF stage needs the lock
            raw.commit()
            raw.close()
            holder.execute("ROLLBACK")
            partial_holder = sqlite3.connect(partial, timeout=10, isolation_level=None)
            self.addCleanup(partial_holder.close)
            partial_holder.execute("BEGIN IMMEDIATE")
            self.addCleanup(lambda: partial_holder.in_transaction and partial_holder.execute("ROLLBACK"))
            with self.assertRaises(sqlite3.OperationalError):
                db.connect(partial, timeout=0.2)
            partial_holder.execute("ROLLBACK")
            conn = self.connect(partial)
            self.assertTrue(set(PF_COLUMNS) <= set(self.columns(conn)))
            self.assertIsNotNone(conn.execute(
                "SELECT name FROM sqlite_master WHERE type='table' AND name='pf_metadata'").fetchone())

    # ---------- AC3: refusals are not execution ----------
    def test_pf_refusals_do_not_count_as_execution(self):
        """AC3: old executed history plus a refusal; guards, counts, basis, totals and metrics exclude it."""
        conn = self.conn
        old_row(conn, rid="r-00000000old1", phase="develop", model="m1", end=T0 + 600)
        with db.tx(conn):
            refused = seat_runs.record_pf_attempt(conn, identity(conn), pf_payload(), refused=True,
                                                  ended_at=T0 + 60, messages=[
                                                      "anjir: seat-run: pf: P1: TMPDIR <unset> is not an absolute writable directory"])
        with self.subTest(case="refusal row shape"):
            self.assertRegex(refused, r"^r-[0-9a-f]{12}$")
            row = conn.execute("SELECT * FROM seat_runs WHERE id=?", (refused,)).fetchone()
            self.assertEqual(row["kind"], "refusal")
            # F10: the identity is passed through to `_start` unchanged, including the optional keys.
            self.assertEqual((row["actor"], row["seat_address"], row["harness_ref"]),
                             ("a-new", "developer@proj", "/w/ref"))
            self.assertEqual((row["command"], row["cwd"], row["log"], row["started_at"]),
                             ("claude", "/w", "/w/new.log", T0 + 60))
            self.assertEqual((row["exit_code"], row["verdict"]), (2, "blocked"))
            self.assertEqual(row["ended_at"], T0 + 60)
            self.assertEqual(row["verdict_line"],
                             "anjir: seat-run: pf: P1: TMPDIR <unset> is not an absolute writable directory")
            self.assertIsNone(row["containment"])
            self.assertEqual(json.loads(row["pf_json"])["version"], 1)
            # F10: the stored payload is canonical JSON: sorted keys, non-ASCII kept as characters.
            payload = {"version": 1, "b": "é", "a": [1, 2]}
            with db.tx(conn):
                canonical = seat_runs.record_pf_attempt(conn, identity(conn, "canon", slice="pfcanon"), payload,
                                                       refused=True, ended_at=T0, messages=["x"])
            stored = conn.execute("SELECT pf_json FROM seat_runs WHERE id=?", (canonical,)).fetchone()[0]
            self.assertEqual(stored, '{"a": [1, 2], "b": "é", "version": 1}')

        with self.subTest(case="authorization row shape"):
            with db.tx(conn):
                allowed = seat_runs.record_pf_attempt(conn, identity(conn, "auth", slice="pfauth"),
                                                      pf_payload([]), refused=False, ended_at=None,
                                                      messages=[])
            row = conn.execute("SELECT * FROM seat_runs WHERE id=?", (allowed,)).fetchone()
            self.assertEqual((row["kind"], row["ended_at"], row["exit_code"], row["verdict"]), ("seat", None, None, None))
            self.assertEqual((row["actor"], row["seat_address"], row["harness_ref"]),
                             ("a-new", "developer@proj", "/w/ref"))
            # F6: an authorization carries no refusal message and therefore no verdict line, even if a caller
            # passes one; the row keeps its executed (`seat`) kind and the payload it was given.
            self.assertIsNone(row["verdict_line"])
            self.assertEqual(json.loads(row["pf_json"]), pf_payload([]))

        with self.subTest(case="refusal message selection and truncation"):
            # F6: the first element is the stored message, truncated to the existing 200-character limit; no
            # other element is consulted and no prefix stripping happens.
            first = "anjir: seat-run: pf: P1: " + "x" * 300
            with db.tx(conn):
                long_ref = seat_runs.record_pf_attempt(conn, identity(conn, "longmsg", slice="pflong"),
                                                       pf_payload(), refused=True, ended_at=T0,
                                                       messages=[first, "anjir: seat-run: pf: second"])
            row = conn.execute("SELECT * FROM seat_runs WHERE id=?", (long_ref,)).fetchone()
            self.assertEqual(row["verdict_line"], first[:200])
            self.assertEqual(len(row["verdict_line"]), 200)
            self.assertTrue(row["verdict_line"].startswith("anjir: seat-run: pf: P1: "))
            with db.tx(conn):
                empty_ref = seat_runs.record_pf_attempt(conn, identity(conn, "nomsg", slice="pfnomsg"),
                                                        pf_payload(), refused=True, ended_at=T0, messages=[])
            row = conn.execute("SELECT * FROM seat_runs WHERE id=?", (empty_ref,)).fetchone()
            self.assertEqual((row["kind"], row["verdict"], row["exit_code"]), ("refusal", "blocked", 2))
            self.assertIsNone(row["verdict_line"])
            # a refusal without an ended_at is a programming error, not a row
            with db.tx(conn):
                with self.assertRaises(ValueError) as caught:
                    seat_runs.record_pf_attempt(conn, identity(conn, "noend", slice="pfnoend"), pf_payload(),
                                                refused=True, ended_at=None, messages=["x"])
            self.assertEqual(str(caught.exception), "a PF refusal needs an ended_at")

        with self.subTest(case="refuses outside a caller transaction"):
            # F5: without a caller transaction every statement autocommits and a refusal row can be half-written
            # (the identity row present, `kind` still executed). The writer therefore refuses to run outside one.
            self.assertFalse(conn.in_transaction)
            with self.assertRaises(RuntimeError) as caught:
                seat_runs.record_pf_attempt(conn, identity(conn, "no-tx"), pf_payload(), refused=True,
                                            ended_at=T0, messages=["x"])
            self.assertEqual(str(caught.exception),
                             "record_pf_attempt must run inside a caller-owned transaction")
            self.assertIsNone(conn.execute("SELECT id FROM seat_runs WHERE log='/w/no-tx.log'").fetchone())
            with self.assertRaises(RuntimeError):
                seat_runs.record_pf_attempt(conn, identity(conn, "no-tx-auth"), pf_payload(), refused=False,
                                            ended_at=None, messages=[])
            self.assertIsNone(conn.execute("SELECT id FROM seat_runs WHERE log='/w/no-tx-auth.log'").fetchone())
            self.assertFalse(conn.in_transaction, "the refusal must not open a transaction of its own")

        with self.subTest(case="override reason is recorded"):
            # F10: the override reason reaches the row, so an override attempt is distinguishable later.
            with db.tx(conn):
                overridden = seat_runs.record_pf_attempt(conn, identity(conn, "ovr", slice="pfovr", override="why"),
                                                         pf_payload(), refused=True, ended_at=T0, messages=["x"])
            row = conn.execute("SELECT * FROM seat_runs WHERE id=?", (overridden,)).fetchone()
            self.assertEqual(row["override_reason"], "why")

        with self.subTest(case="caller owns the transaction"):
            with self.assertRaises(RuntimeError):
                with db.tx(conn):
                    seat_runs.record_pf_attempt(conn, identity(conn, "tx"), pf_payload(), refused=True,
                                                ended_at=T0, messages=["x"])
                    raise RuntimeError("caller rollback")
            self.assertIsNone(conn.execute("SELECT id FROM seat_runs WHERE log='/w/tx.log'").fetchone())

        with self.subTest(case="guard rules"):
            # A refusal in first-pass/qa must not satisfy the first-pass prerequisite or the model separation.
            with db.tx(conn):
                seat_runs.record_pf_attempt(conn, identity(conn, "ref-fp", slice="pf", phase="first-pass",
                                                           seat="reviewer", model="m2"),
                                            pf_payload(), refused=True, ended_at=T0 + 120, messages=["x"])
            self.assertEqual(seat_runs.guard_rules(conn, "pf", "qa", "qa", "m2", "proj"),
                             [seat_runs.Rule("no-first-pass", "slice pf has no first-pass run")])
            # A refusal must not become a Claude verdict history entry either.
            with db.tx(conn):
                for n in (1, 2):
                    seat_runs.record_pf_attempt(conn, identity(conn, f"ref-cl{n}", model="claude-x",
                                                               seat="developer", phase="develop"),
                                                pf_payload(), refused=True, ended_at=T0 + 200 + n,
                                                messages=["x"])
            self.assertEqual(seat_runs.guard_rules(conn, "pf", "develop", "developer", "claude-x", "proj"), [])

        with self.subTest(case="open and stale counts"):
            # Plan review round 1 minor 1: the executed filters in open_run_counts/stale_open_runs are
            # defense-in-depth. A row written by record_pf_attempt is always ended, so a real refusal can never
            # reach the open/stale queries; only a hypothetical open refusal row does. Pin the first property,
            # then seed the pathological rows the filter is there for.
            refusal_row = conn.execute("SELECT * FROM seat_runs WHERE id=?", (refused,)).fetchone()
            self.assertIsNotNone(refusal_row["ended_at"],
                                 "a PF refusal is ended, so the executed filter is defense-in-depth only")
            before = seat_runs.open_run_counts(conn, "proj", T0)
            stale_before = seat_runs.stale_open_runs(conn, T0)
            for rid, started, address in (("r-00000000opn1", T0 - 1000, "refused@proj"),      # inside the window
                                          ("r-00000000opn2", T0 - 90000, "stale@proj")):    # older than 24 hours
                conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                             "started_at,ended_at,seat_address,kind) VALUES(?,?,?,?,?,?,?,?,?,?,NULL,?,?)",
                             (rid, "pfopen", "develop", "developer", "m1", "proj", "claude", "/w",
                              f"/w/{rid}.log", started, address, "refusal"))
            self.assertEqual(seat_runs.open_run_counts(conn, "proj", T0), before)
            self.assertEqual(before, {"developer@proj": 1})  # the authorized open executed row
            self.assertEqual(seat_runs.stale_open_runs(conn, T0), stale_before)
            self.assertEqual([r["id"] for r in seat_runs.stale_open_runs(conn, T0)
                              if r["id"].startswith("r-00000000opn")], [])

        with self.subTest(case="basis"):
            reasons = seat_runs.pf_basis_reasons(conn, "proj", "m1", "develop", refused)
            self.assertEqual([r["code"] for r in reasons], ["basis"])
            self.assertEqual(reasons[0]["message"],
                             f"P2: basis {refused} is not an ended executed run of model m1 in this project")

        with self.subTest(case="execution totals and report"):
            data = seat_runs.report_data(conn, "pf")
            self.assertEqual([r["id"] for r in data["rows"]], ["r-00000000old1"])
            self.assertEqual(data["total"]["runs"], 1)
            self.assertEqual(data["total"]["minutes"], 10.0)
            self.assertIn(refused, [r["id"] for r in data["refusals"]])
            self.assertNotIn(allowed, [r["id"] for r in data["refusals"]])
            self.assertTrue(all(r["kind"] == "refusal" for r in data["refusals"]))
            rc, text = seat_runs.report_text(conn, "pf")
            self.assertEqual(rc, 0)
            self.assertIn(f"Refusals: {len(data['refusals'])}", text)
            # per-phase and per-seat execution blocks never count refusal rows
            for name, block in data["phases"] + [("total", data["total"])]:
                self.assertEqual(block["runs"], 1 if name in ("develop", "total") else 0, name)
                self.assertEqual(block["counts"], [1, 0, 0, 0, 0] if name in ("develop", "total") else [0, 0, 0, 0, 0], name)
                self.assertEqual(block["open"], 0, name)
            # header wall/last-end aggregation also excludes refusal timestamps
            self.assertEqual((data["wall"], data["last"], data["first"]),
                             (10.0, T0 + 600, T0))
            for key, block in data["groups"]:
                self.assertEqual(key, ("develop", "developer", "m1"))
                self.assertEqual((block["runs"], block["minutes"], block["counts"]), (1, 10.0, [1, 0, 0, 0, 0]))
            self.assertIn("## PF refusals", text)
            self.assertIn("| Id | Failed checks/reasons |", text)
            self.assertIn(refused, text.split("## PF refusals")[1])
            self.assertIn("P1: tmpdir", text)
            self.assertNotIn(allowed, text.split("## PF refusals")[1])
            self.assertIn("Runs: 1 (open: 0)", text)
            # F4: the block bytes are fixed: after the Runs table, blank line, `Refusals: N`, blank line,
            # heading, blank line, two-cell header, separator, then one row per refusal `Id | check: code: message`.
            n = len(data["refusals"])
            marker = f"\n\nRefusals: {n}\n\n## PF refusals\n\n| Id | Failed checks/reasons |\n| --- | --- |\n"
            self.assertIn(marker, text)
            self.assertEqual(text.count("## PF refusals"), 1)
            self.assertEqual(text.count("Refusals: "), 1)
            self.assertEqual(text.split(marker)[1].splitlines(), [
                f"| {r['id']} | P1: tmpdir: P1: TMPDIR <unset> is not an absolute writable directory |"
                for r in data["refusals"]])
            self.assertEqual(text.split(marker)[0].splitlines()[-1][:2], "| ")

        with self.subTest(case="refusal only"):
            with db.tx(conn):
                seat_runs.record_pf_attempt(conn, identity(conn, "only", slice="pfonly"),
                                            pf_payload(), refused=True, ended_at=T0, messages=["x"])
            rc, text = seat_runs.report_text(conn, "pfonly")
            self.assertEqual(rc, 0, text)
            self.assertIn("Runs: 0 (open: 0)", text)
            self.assertIn("Refusals: 1", text)
            self.assertIn("| total | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |", text)
            # F4: a refusal-only slice still renders the execution tables (zeroed) and the fixed refusal block.
            runs_table = text.split("## Runs", 1)[1].split("\n\nRefusals: ", 1)[0]
            self.assertEqual(runs_table.count("\n| r-"), 0, "no refusal may appear in the Runs table")
            self.assertIn("| total | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |", text)
            # F4 placement: the refusal block follows the last Runs-table line, separated by one blank line.
            self.assertIn("| Verdict line | Override |\n| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n"
                          "\nRefusals: 1\n", text)
            self.assertIn("\n\nRefusals: 1\n\n## PF refusals\n\n| Id | Failed checks/reasons |\n| --- | --- |\n| r-", text)

        with self.subTest(case="report escaping"):
            with db.tx(conn):
                seat_runs.record_pf_attempt(
                    conn, identity(conn, "esc", slice="pfesc"),
                    pf_payload([{"id": "P3", "state": "fail",
                                 "reasons": [{"code": "argv", "message": "P3: a|b\nc\x07d"}]}]),
                    refused=True, ended_at=T0, messages=["x"])
            rc, text = seat_runs.report_text(conn, "pfesc")
            self.assertEqual(rc, 0)
            cell = [ln for ln in text.splitlines() if "P3: argv" in ln][0]
            self.assertIn("a\\|b", cell)
            # every control character is rendered as a visible `\xNN` escape, so the cell stays one physical
            # line and the report has no raw control bytes at all.
            self.assertIn("\\x0a", cell)
            self.assertIn("\\x07", cell)
            self.assertNotIn("\x07", text)
            self.assertNotIn("\x00", text)
            refusal_block = text.split("## PF refusals", 1)[1]
            self.assertTrue(all(ch.isprintable() or ch == "\n" for ch in refusal_block),
                            "the refusal table carries no raw control character")

        with self.subTest(case="pre-PF read-only ledger keeps its readers"):
            # F2: a legacy version-2 ledger opened read-only has no `kind`, so the executed-only predicate must
            # be omitted rather than raising `no such column: kind` on status/roster/doctor reads.
            path = os.path.join(self.tmp.name, "prepf-ro.db")
            raw = sqlite3.connect(path, isolation_level=None)
            raw.executescript(PRE_PF_SCHEMA)
            raw.execute("PRAGMA user_version=2")
            old_row(raw, rid="r-00000000ro01", slice="pfro", model="m1", project="proj",
                    start=T0 - 90000, end=T0 - 89940)
            raw.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                        "started_at,ended_at,seat_address) VALUES('r-00000000ro02','pfro','develop','developer',"
                        "'m1','proj','claude','/w','/w/ro02.log',?,NULL,'developer@proj')", (T0 - 1000,))
            raw.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                        "started_at,ended_at,seat_address) VALUES('r-00000000ro03','pfro','develop','developer',"
                        "'m1','proj','claude','/w','/w/ro03.log',?,NULL,'developer@proj')", (T0 - 90000,))
            raw.commit()
            raw.close()
            with contextlib.closing(sqlite3.connect(path)) as probe:
                last_column = [r[1] for r in probe.execute("PRAGMA table_info(seat_runs)")][-1:]
            self.assertEqual(last_column, ["harness_ref"], "the fixture must be a genuine pre-PF ledger")
            ro = db.connect(path, readonly=True)
            self.addCleanup(ro.close)
            self.assertNotIn("kind", self.columns(ro))
            self.assertEqual(seat_runs.open_run_counts(ro, "proj", T0), {"developer@proj": 1})
            self.assertEqual([r["id"] for r in seat_runs.stale_open_runs(ro, T0)], ["r-00000000ro03"])
            self.assertEqual(seat_runs.guard_rules(ro, "pfro", "qa", "qa", "m2", "proj"),
                             [seat_runs.Rule("no-first-pass", "slice pfro has no first-pass run")])
            self.assertEqual(seat_runs.pf_basis_reasons(ro, "proj", "m1", "develop", "r-00000000ro01"), [])
            self.assertEqual(seat_runs.pf_basis_reasons(ro, "proj", "m1", "develop", "first-of-kind"),
                             [{"code": "basis", "message": "P2: first-of-kind conflicts with run r-00000000ro01"}])
            rc, text = seat_runs.report_text(ro, "pfro")
            self.assertEqual(rc, 0)
            self.assertIn("| r-00000000ro01 | develop | developer | m1 |", text)
            data = seat_runs.report_data(ro, "pfro")
            self.assertEqual(data["refusals"], [])
            # an old read-only row keeps PX8's legacy NULL kind, which every consumer reads as an executed seat
            self.assertEqual({r["kind"] for r in data["rows"]}, {None})

        with self.subTest(case="read error in the kind probe fails closed"):
            # F2: a probe error must not be read as "no kind". That fallback would silently count PF refusals
            # as execution on a ledger that has `kind`, so the probe error propagates to the caller.
            class BrokenProbe:
                def __init__(self, conn):
                    self._conn = conn

                def execute(self, sql, *a, **k):
                    if sql.startswith("PRAGMA table_info"):
                        raise sqlite3.OperationalError("database is locked")
                    return self._conn.execute(sql, *a, **k)

            for call in (lambda c: seat_runs.open_run_counts(c, "proj", T0),
                         lambda c: seat_runs.stale_open_runs(c, T0),
                         lambda c: seat_runs.guard_rules(c, "pf", "qa", "qa", "m2", "proj"),
                         lambda c: seat_runs.pf_basis_reasons(c, "proj", "m1", "develop", "first-of-kind")):
                with self.assertRaises(sqlite3.OperationalError):
                    call(BrokenProbe(conn))

        with self.subTest(case="reason text rendering"):
            # F10: the refusal table's reason cell is derived from the stored payload with fixed bytes.
            self.assertEqual(seat_runs._reason_text(None), "none")
            self.assertEqual(seat_runs._reason_text(""), "none")
            self.assertEqual(seat_runs._reason_text("{}"), "none")
            self.assertEqual(seat_runs._reason_text('{"checks": []}'), "none")
            self.assertEqual(seat_runs._reason_text("not json"), "unreadable pf_json")
            self.assertEqual(seat_runs._reason_text('{"checks": [{"id": "P1", "state": "pass", "reasons": []}]}'),
                             "none")
            self.assertEqual(
                seat_runs._reason_text(json.dumps({"checks": [
                    {"id": "P1", "state": "fail", "reasons": [{"code": "a", "message": "m1"},
                                                              {"code": "b", "message": "m2"}]},
                    {"id": "P2", "state": "not_evaluated", "reasons": [{"code": "c", "message": "m3"}]},
                    {"id": "P4", "state": "inactive", "reasons": [{"code": "d", "message": "m4"}]}]})),
                "P1: a: m1, P1: b: m2")
            # cr-1 pm answers minor 4: R8 keeps an inactive P4 without reasons, so the renderer's reason cell is
            # restricted to `fail` checks. An inactive check contributes nothing, even if a payload carried
            # reasons for it (which the recorder never writes).
            self.assertEqual(seat_runs._reason_text(json.dumps({"checks": [
                {"id": "P4", "state": "inactive", "reasons": [{"code": "d", "message": "m4"}]}]})), "none")
            self.assertEqual(seat_runs._reason_text(json.dumps({"checks": [
                {"id": "P4", "state": "pass", "reasons": [{"code": "d", "message": "m4"}]}]})), "none")
            # non-dict entries are skipped, not fatal and not a reason to stop scanning later checks
            self.assertEqual(
                seat_runs._reason_text(json.dumps({"checks": [
                    "not a check",
                    {"id": "P1", "state": "fail", "reasons": ["not a reason", {"code": "a", "message": "m1"}]},
                    {"id": "P3", "state": "fail", "reasons": [{"code": "b", "message": "m2"}]}]})),
                "P1: a: m1, P3: b: m2")

        with self.subTest(case="refusal log stays a context pointer"):
            # F7: a refusal's exclusively created log is still a `run-log` context pointer (occupancy reads every
            # seat_runs row). This assertion is retained so later recorder work cannot drop refusal logs.
            import anjirlib.core.occupancy as occupancy
            pointers = occupancy.context_pointers(conn)
            self.assertIn({"kind": "run-log", "id": refused, "seat_address": "developer@proj",
                           "ref": "/w/new.log"}, pointers)
            self.assertIn("/w/new.log", [p["ref"] for p in pointers
                                         if p["kind"] == "run-log" and p.get("id") == refused])
            # a refusal never contributes containment state, and its log is the pointer that keeps its messages
            row = conn.execute("SELECT * FROM seat_runs WHERE id=?", (refused,)).fetchone()
            self.assertIsNone(row["containment"])
            self.assertIsNone(row["containment_checked_at"])
            self.assertIsNone(row["containment_detail"])

        with self.subTest(case="zero refusals stays byte-identical"):
            rc, text = seat_runs.report_text(conn, "no-refusals")
            self.assertEqual(rc, 1)
            self.assertEqual(text, "slice no-refusals: no seat runs")

    # ---------- AC9: basis and first-of-kind ----------
    def test_p2_basis_and_first_of_kind(self):
        """AC9: named basis and the first-of-kind sentinel, deterministic ties and fail-closed reads."""
        conn = self.conn
        old_row(conn, rid="r-00000000good", model="m1", phase="develop", slice="pf", end=T0 + 10, verdict="ok")
        old_row(conn, rid="r-00000000fail", model="m1", phase="plan", slice="other", end=T0 + 20, verdict="error")
        old_row(conn, rid="r-00000000open", model="m9", phase="develop", slice="pf", end=None)
        old_row(conn, rid="r-00000000prj2", model="m1", phase="develop", slice="pf", project="other", end=T0 + 30)
        with db.tx(conn):
            ref_basis = seat_runs.record_pf_attempt(conn, identity(conn, "refbasis", model="m7"), pf_payload(),
                                                    refused=True, ended_at=T0 + 40, messages=["x"])

        ok = []
        cases = [
            # (project, model, phase, basis, expected reasons)
            ("proj", "m1", "develop", "r-00000000good", ok),          # named row, same phase/slice
            ("proj", "m1", "qa", "r-00000000fail", ok),               # other phase, failed verdict: allowed
            ("proj", "m1", "qa", "r-00000000prj2",
             [("basis", "P2: basis r-00000000prj2 is not an ended executed run of model m1 in this project")]),
            ("proj", "m2", "develop", "r-00000000good",
             [("basis", "P2: basis r-00000000good is not an ended executed run of model m2 in this project")]),
            ("proj", "m9", "develop", "r-00000000open",                 # open row never qualifies
             [("basis", "P2: basis r-00000000open is not an ended executed run of model m9 in this project")]),
            ("proj", "m7", "develop", ref_basis,                        # refusal never becomes basis
             [("basis", f"P2: basis {ref_basis} is not an ended executed run of model m7 in this project")]),
            ("proj", "m7", "develop", "first-of-kind", ok),             # a refusal is not a sentinel conflict
            ("proj", "m1", "develop", "r-00000000miss",
             [("basis", "P2: basis r-00000000miss is not an ended executed run of model m1 in this project")]),
            # first-of-kind: no ended executed row of this model+phase in this project
            ("proj", "m3", "develop", "first-of-kind", ok),
            ("proj", "m1", "qa", "first-of-kind", ok),                 # different phase
            ("proj", "m9", "develop", "first-of-kind", ok),            # only an open row
            ("fresh", "m1", "develop", "first-of-kind", ok),           # other project
            ("proj", "m1", "develop", "first-of-kind",
             [("basis", "P2: first-of-kind conflicts with run r-00000000good")]),
            ("proj", "m1", "plan", "first-of-kind",
             [("basis", "P2: first-of-kind conflicts with run r-00000000fail")]),
        ]
        for project, model, phase, basis, expected in cases:
            with self.subTest(project=project, model=model, phase=phase, basis=basis):
                reasons = seat_runs.pf_basis_reasons(conn, project, model, phase, basis)
                if expected is ok:
                    self.assertEqual(reasons, [])
                else:
                    self.assertEqual([(r["code"], r["message"]) for r in reasons], expected)
                for reason in reasons:
                    self.assertEqual(set(reason), {"code", "message"})  # no quality/comparison claim

        with self.subTest(case="deterministic tie"):
            old_row(conn, rid="r-00000000tieB", model="mt", phase="develop", slice="pf", start=T0 + 500,
                    end=T0 + 600)
            old_row(conn, rid="r-00000000tieA", model="mt", phase="develop", slice="pf", start=T0 + 500,
                    end=T0 + 600)
            self.assertEqual(seat_runs.pf_basis_reasons(conn, "proj", "mt", "develop", "first-of-kind"),
                             [{"code": "basis", "message": "P2: first-of-kind conflicts with run r-00000000tieA"}])
            # earliest by (started_at, id), not insertion or rowid order
            old_row(conn, rid="r-00000000early", model="me", phase="develop", slice="pf", start=T0 + 1,
                    end=T0 + 2)
            old_row(conn, rid="r-00000000late", model="me", phase="develop", slice="pf", start=T0 + 3,
                    end=T0 + 4)
            self.assertEqual(seat_runs.pf_basis_reasons(conn, "proj", "me", "develop", "first-of-kind"),
                             [{"code": "basis", "message": "P2: first-of-kind conflicts with run r-00000000early"}])

        with self.subTest(case="read error fails closed"):
            before = "\n".join(conn.iterdump())

            class Broken:
                def execute(self, *a, **k):
                    raise sqlite3.OperationalError("database is locked")
            with self.assertRaises(sqlite3.OperationalError):
                seat_runs.pf_basis_reasons(Broken(), "proj", "m1", "develop", "first-of-kind")
            self.assertEqual("\n".join(conn.iterdump()), before, "a basis query never mutates the ledger")
            self.assertFalse(conn.in_transaction)

    # ---------- AC13: inactive P4, immutable activation and fresh history ----------
    def test_p4_activation_and_history(self):
        """AC13: code-owned inactive P4, one immutable cutoff, fail-closed metadata, fresh ordered history."""
        conn = self.conn
        with self.subTest(case="the capability is a code constant, never an environment switch"):
            self.assertIs(preflight.PX8_PF_CONTAINMENT_V1, False)
            # M19: an env lookup at import time would enable the capability. Reload the module with every
            # plausible spelling set and require the constant to stay `False`; then restore and smoke-test it.
            bypass = {"PX8_PF_CONTAINMENT_V1": "1", "PX8_PF_CONTAINMENT": "1", "ANJIR_PX8_CONTAINMENT": "1",
                      "ANJIR_PF_CONTAINMENT": "1", "PF_CONTAINMENT": "1", "PX8_CONTAINMENT": "1"}
            with mock.patch.dict(os.environ, bypass):
                importlib.reload(preflight)
                self.assertIs(preflight.PX8_PF_CONTAINMENT_V1, False,
                              "no environment value may enable P4")
            importlib.reload(preflight)
            self.assertIs(preflight.PX8_PF_CONTAINMENT_V1, False)
            self.assertEqual(preflight.lint_brief(b"a plain brief\n"), ())
            self.assertEqual(preflight.parse_estimate("5pct").text, "5pct")

        with self.subTest(case="inactive activation writes no cutoff and never reads as active"):
            path, fresh = self.fresh("inactive.db")
            self.assertIsNone(db.pf_activation(fresh, capable=False, now=T0))
            self.assertIsNone(db.pf_activation(fresh, capable=False, now=T0 + 500))
            self.assertEqual(fresh.execute("SELECT COUNT(*) FROM pf_metadata").fetchone()[0], 0,
                             "inactive code never initializes a cutoff")

        with self.subTest(case="the inactive result is `inactive`, carries no reasons and is never pass"):
            # cr-1 pm answers minor 4: R8 keeps an inactive P4 without reasons, so the renderer must not show
            # one and the check must never be a pass.
            leaked = [{"code": "containment", "message": "P4: run r-000000000001 containment is missing; "
                                                         "run anjir seat-run-check r-000000000001"}]
            check, notice = preflight.p4_check(capable=False, reasons=leaked)
            self.assertEqual((check.id, check.state, check.reasons), ("P4", "inactive", ()))
            self.assertEqual(notice, "anjir: seat-run: pf: P4 inactive; manual containment check required")
            self.assertNotEqual(check.state, "pass")
            self.assertEqual(check.as_dict(), {"id": "P4", "state": "inactive", "reasons": []})
            self.assertEqual(seat_runs._reason_text(json.dumps({"checks": [check.as_dict()]})), "none",
                             "an inactive check renders no reason cell")

        with self.subTest(case="capable startup initializes one immutable cutoff"):
            path, fresh = self.fresh("capable.db")
            # a prior ended executed run with no containment mark, and an open one, both before activation
            containment_row(fresh, "r-0000000pre2", start=T0 - 50, end=T0 - 10, state=None)
            containment_row(fresh, "r-0000000pre3", start=T0 - 40, end=None, state=None)
            self.assertEqual(db.pf_activation(fresh, capable=True, now=T0), T0)
            self.assertEqual(fresh.execute("SELECT COUNT(*) FROM pf_metadata").fetchone()[0], 1)
            self.assertEqual([tuple(r) for r in fresh.execute("SELECT singleton, p4_active_since FROM"
                                                              " pf_metadata").fetchall()],
                             [(1, T0)])
            # R8: no backfill. Earlier rows keep their null mark and stay outside the post-cutoff history.
            self.assertEqual([tuple(r) for r in fresh.execute(
                "SELECT containment, containment_checked_at, containment_detail FROM seat_runs ORDER BY id")],
                [(None, None, None), (None, None, None)])
            self.assertEqual(seat_runs.pf_containment_reasons(fresh, "proj", "pf", T0), [],
                             "pre-cutoff rows are never backfilled into the history")
            # never reset by a later startup, a restart or an earlier clock value
            self.assertEqual(db.pf_activation(fresh, capable=True, now=T0 + 500), T0)
            self.assertEqual(db.pf_activation(fresh, capable=True, now=T0 - 500), T0)
            again = self.connect(path)
            self.assertEqual(db.pf_activation(again, capable=True, now=T0 + 999), T0,
                             "the cutoff survives restarts unchanged")
            self.assertEqual(again.execute("SELECT COUNT(*) FROM pf_metadata").fetchone()[0], 1)

        with self.subTest(case="simultaneous connectors store exactly one cutoff"):
            path = os.path.join(self.tmp.name, "race.db")  # no connection of this test's own
            results, errors = [], []
            barrier = threading.Barrier(3)

            def startup(now):
                try:
                    own = db.connect(path)
                except Exception as error:  # pragma: no cover - a connect failure is the test's own bug
                    errors.append(error)
                    return
                try:
                    barrier.wait(timeout=10)
                    results.append(db.pf_activation(own, capable=True, now=now))
                except Exception as error:
                    errors.append(error)
                finally:
                    own.close()

            threads = [threading.Thread(target=startup, args=(now,)) for now in (T0, T0 + 1)]
            for thread in threads:
                thread.start()
            barrier.wait(timeout=10)
            for thread in threads:
                thread.join(timeout=20)
            self.assertEqual(errors, [])
            self.assertEqual(len(results), 2)
            self.assertEqual(len(set(results)), 1, f"one persistent cutoff, got {results}")
            self.assertIn(results[0], (T0, T0 + 1))
            observed = self.connect(path)
            self.assertEqual(observed.execute("SELECT COUNT(*) FROM pf_metadata").fetchone()[0], 1)
            self.assertEqual(observed.execute("SELECT p4_active_since FROM pf_metadata").fetchone()[0],
                             results[0])
        with self.subTest(case="capability removed after activation fails closed"):
            path, fresh = self.fresh("removed.db")
            self.assertEqual(db.pf_activation(fresh, capable=True, now=T0), T0)
            with self.assertRaises(AnjirError) as caught:
                db.pf_activation(fresh, capable=False, now=T0 + 10)
            self.assertEqual(str(caught.exception), "P4: PX8 containment capability unavailable")
            self.assertEqual(caught.exception.code, 2)
            self.assertEqual(fresh.execute("SELECT p4_active_since FROM pf_metadata").fetchone()[0], T0,
                             "the stored cutoff is never silently cleared")

        with self.subTest(case="missing metadata that cannot be initialized is a failure, not inactive"):
            path, fresh = self.fresh("readonly.db")
            fresh.close()
            read_only = db.connect(path, readonly=True)
            self.addCleanup(read_only.close)
            self.assertEqual(read_only.execute("SELECT COUNT(*) FROM pf_metadata").fetchone()[0], 0)
            with self.assertRaises(AnjirError) as caught:
                db.pf_activation(read_only, capable=True, now=T0)
            self.assertIn("cannot initialize", str(caught.exception))
            self.assertEqual(caught.exception.code, 2)

        with self.subTest(case="corrupt or unreadable metadata never reads as inactive"):
            path, fresh = self.fresh("corrupt.db")
            fresh.execute("INSERT INTO pf_metadata(singleton, p4_active_since) VALUES(1, 'oops')")
            with self.assertRaises(AnjirError) as caught:
                db.pf_activation(fresh, capable=True, now=T0)
            self.assertIn("cannot read containment activation", str(caught.exception))
            self.assertEqual(caught.exception.code, 2, "a read error is an exit-2 refusal")
            with self.assertRaises(AnjirError) as caught:
                db.pf_activation(fresh, capable=False, now=T0)
            self.assertEqual(caught.exception.code, 2,
                             "inactive code still refuses unreadable metadata instead of deactivating")
            fresh.execute("DELETE FROM pf_metadata")
            fresh.execute("DROP TABLE pf_metadata")
            with self.assertRaises(AnjirError):
                db.pf_activation(fresh, capable=True, now=T0)

            class Broken:
                def execute(self, *a, **k):
                    raise sqlite3.OperationalError("database is locked")
            with self.assertRaises(AnjirError) as caught:
                db.pf_activation(Broken(), capable=True, now=T0)
            self.assertEqual(caught.exception.code, 2)
            self.assertIn("database is locked", str(caught.exception))

        with self.subTest(case="the stored value must be a finite, non-boolean epoch"):
            class Stored:
                def __init__(self, value):
                    self.value = value

                def execute(self, *a, **k):
                    class Rows:
                        def __init__(self, value):
                            self.value = value

                        def fetchone(self):
                            return (self.value,)
                    return Rows(self.value)

            self.assertEqual(db._pf_cutoff(Stored(1234)), 1234.0)
            self.assertEqual(db._pf_cutoff(Stored(12.5)), 12.5)
            class Absent:
                def execute(self, *a, **k):
                    return type("Rows", (), {"fetchone": lambda self: None})()
            self.assertIsNone(db._pf_cutoff(Absent()), "no singleton row is inactive, not corrupt")
            for bad in (True, float("inf"), float("nan"), "1234", None):
                with self.subTest(value=bad):
                    with self.assertRaises(ValueError) as caught:
                        db._pf_cutoff(Stored(bad))
                    self.assertEqual(str(caught.exception),
                                     f"p4_active_since is not a finite epoch: {bad!r}")
                    with self.assertRaises(AnjirError) as refused:
                        db.pf_activation(Stored(bad), capable=True, now=T0)
                    self.assertEqual(refused.exception.code, 2)

        with self.subTest(case="history: strict cutoff, identity, kind, ended and order"):
            path, hist = self.fresh("history.db")
            cutoff = 1000.0
            containment_row(hist, "r-0000000pre1", start=999.0, end=1000.5, state=None)
            containment_row(hist, "r-0000000at01", start=1000.0, end=1001.0, state=None)
            containment_row(hist, "r-0000000pass", start=1001.0, end=1100.0, state="pass", checked_at=1100.0)
            containment_row(hist, "r-0000000miss", start=1002.0, end=1100.0, state=None)
            containment_row(hist, "r-0000000fail", start=1003.0, end=1100.0, state="fail")
            containment_row(hist, "r-0000000erro", start=1004.0, end=1100.0, state="error")
            containment_row(hist, "r-0000000open", start=1005.0, end=None, state=None)
            containment_row(hist, "r-0000000oldp", start=100.0, end=None, state=None)
            # open rows of every age: long before the cutoff, just after it, and far after it (well past the
            # 24-hour run window). Each stays exempt and none may trigger a liveness probe.
            containment_row(hist, "r-0000000opn3", start=1001.0, end=None, state=None)
            containment_row(hist, "r-0000000opn4", start=1001.0 + 90 * 86400, end=None, state=None)
            containment_row(hist, "r-0000000opn5", start=1001.0 + 400 * 86400, end=None, state=None,
                            kind="refusal")
            containment_row(hist, "r-0000000prj2", start=1006.0, end=1100.0, state=None, project="other")
            containment_row(hist, "r-0000000sli2", start=1007.0, end=1100.0, state=None, slice="alt")
            containment_row(hist, "r-0000000refu", start=1008.0, end=1100.0, state=None, kind="refusal")
            containment_row(hist, "r-0000000pm01", start=1009.0, end=1100.0, state=None, kind="pm-session")
            with mock.patch("os.kill") as kill, mock.patch("os.getpgid") as getpgid:
                reasons = seat_runs.pf_containment_reasons(hist, "proj", "pf", cutoff)
                self.assertEqual(kill.call_args_list, [], "an open row never triggers a liveness probe")
                self.assertEqual(getpgid.call_args_list, [], "an open row never triggers a liveness probe")
            self.assertEqual([(r["code"], r["message"]) for r in reasons], [
                ("containment", "P4: run r-0000000miss containment is missing; "
                                "run anjir seat-run-check r-0000000miss"),
                ("containment", "P4: run r-0000000fail containment is fail; "
                                "run anjir seat-run-check r-0000000fail"),
                ("containment", "P4: run r-0000000erro containment is error; "
                                "run anjir seat-run-check r-0000000erro")])

        with self.subTest(case="history: ties order by id and an older unpassed row is not skipped"):
            path, hist = self.fresh("ties.db")
            containment_row(hist, "r-0000000000b2", start=2000.0, end=2100.0, state=None)
            containment_row(hist, "r-0000000000a1", start=2000.0, end=2100.0, state=None)
            containment_row(hist, "r-0000000000c3", start=2100.0, end=2200.0, state="fail")
            reasons = seat_runs.pf_containment_reasons(hist, "proj", "pf", 1000.0)
            self.assertEqual([r["message"].split()[2] for r in reasons],
                             ["r-0000000000a1", "r-0000000000b2", "r-0000000000c3"])

        with self.subTest(case="history: no rows and an all-pass ledger are clean"):
            path, empty = self.fresh("empty.db")
            self.assertEqual(seat_runs.pf_containment_reasons(empty, "proj", "pf", 1000.0), [])
            containment_row(empty, "r-0000000pass", start=1001.0, end=1100.0, state="pass")
            self.assertEqual(seat_runs.pf_containment_reasons(empty, "proj", "pf", 1000.0), [])

        with self.subTest(case="a completion committed before the final history read refuses"):
            path, live = self.fresh("late.db")
            containment_row(live, "r-0000000late", start=1001.0, end=None, state=None)
            self.assertEqual(seat_runs.pf_containment_reasons(live, "proj", "pf", 1000.0), [],
                             "an open row is exempt while it has no ended_at")
            live.execute("UPDATE seat_runs SET ended_at=1100.0, exit_code=0, verdict='ok' WHERE id='r-0000000late'")
            reasons = seat_runs.pf_containment_reasons(live, "proj", "pf", 1000.0)
            self.assertEqual([r["message"] for r in reasons],
                             ["P4: run r-0000000late containment is missing; "
                              "run anjir seat-run-check r-0000000late"],
                             "the fresh read sees the completion committed before it; no cached pass")
            live.execute("UPDATE seat_runs SET containment='pass' WHERE id='r-0000000late'")
            self.assertEqual(seat_runs.pf_containment_reasons(live, "proj", "pf", 1000.0), [])

        with self.subTest(case="a ledger read error is a `ledger` reason, never a pass"):
            class Broken:
                def execute(self, *a, **k):
                    raise sqlite3.OperationalError("database is locked")
            reasons = seat_runs.pf_containment_reasons(Broken(), "proj", "pf", 1000.0)
            self.assertEqual([r["code"] for r in reasons], ["ledger"])
            self.assertTrue(reasons[0]["message"].startswith("P4: cannot read containment history: "))

        with self.subTest(case="a pre-PF read-only ledger fails closed instead of crashing or passing"):
            path = self.literal_ledger("p4-ro.db", 2, rows=[dict(rid="r-0000000old1", start=2000.0,
                                                                 end=2100.0)])
            ro = db.connect(path, readonly=True)
            self.addCleanup(ro.close)
            reasons = seat_runs.pf_containment_reasons(ro, "proj", "pf", 1000.0)
            self.assertEqual([r["code"] for r in reasons], ["ledger"],
                             "no containment column is an unreadable history, never an empty pass")

    # ---------- AC19: the served-ledger isolation gap ----------
    def test_served_ledger_isolation_gap(self):
        """AC19: two served databases share project and slice but never share P2/P4 history."""
        # The project identity comes from a real external Git fixture (root commit), not from a mock: the
        # served-ledger leg must resolve the same project the product would.
        repo = pf_helpers.git_fixture(os.path.join(self.tmp.name, "served"))
        os.makedirs(os.path.join(repo, ".devrun", "pf"), exist_ok=True)
        project = sessions.project_id(repo)
        self.assertRegex(project, r"^[0-9a-f]{40}$")
        self.assertEqual(project, sessions.project_id(repo), "one stable project identity")
        slice, model, phase = "pf", "m1", "develop"
        conn_a = self.conn
        # A is the ledger the launch serves: `ANJIR_DB` (Base sets it to this test's database).
        self.assertEqual(os.environ.get("ANJIR_DB"), self.db)
        self.assertEqual(db.db_path(), self.db)
        # B: the default path-service resolution (SO2a: ANJIR_DB, bootstrap `stores.state`, ANJIR_HOME, bootstrap
        # `home`, `~/.anjir`), with ANJIR_DB unset only inside this block. `Base` isolates ANJIR_HOME and HOME,
        # so B names a fresh ANJIR_HOME and `<home>/state.db` is the default ledger.
        home = os.path.join(self.tmp.name, "fresh-home")
        os.makedirs(home)
        default = os.path.join(home, "state.db")
        with mock.patch.dict(os.environ):
            os.environ.pop("ANJIR_DB", None)
            os.environ["HOME"] = home
            os.environ["ANJIR_HOME"] = home
            self.assertNotIn("ANJIR_DB", os.environ)
            self.assertEqual(db.db_path(), default)
            os.environ.pop("ANJIR_HOME")  # no ANJIR_HOME and no bootstrap file: the `~/.anjir` fallback
            self.assertEqual(db.db_path(), os.path.join(home, ".anjir", "state.db"))
            os.environ["ANJIR_HOME"] = home
            self.assertFalse(os.path.exists(default), "no pre-existing default ledger")
            conn_b = db.connect()
            self.addCleanup(conn_b.close)
            self.assertTrue(os.path.exists(default), "the default ledger is created where db_path says")
        self.assertEqual(conn_b.execute("PRAGMA database_list").fetchone()[2], os.path.realpath(default))

        with db.tx(conn_a):
            run_a = seat_runs.record_pf_attempt(conn_a, identity(conn_a, "inA", model=model, phase=phase,
                                                                 project=project),
                                                pf_payload([]), refused=False, ended_at=None, messages=[])
        conn_a.execute("UPDATE seat_runs SET ended_at=?, exit_code=0, verdict='ok' WHERE id=?",
                       (T0 + 60, run_a))
        seat_runs.store_containment(conn_a, run_a, "pass", T0 + 60, "fixture: A's own run already checked")

        with self.subTest(case="a named basis present only in A refuses when B serves the launch"):
            self.assertEqual(seat_runs.pf_basis_reasons(conn_a, project, model, phase, run_a), [])
            self.assertEqual(seat_runs.pf_basis_reasons(conn_b, project, model, phase, run_a),
                             [{"code": "basis",
                               "message": f"P2: basis {run_a} is not an ended executed run of model {model} "
                                          f"in this project"}])
        with self.subTest(case="B's empty history permits first-of-kind for the same model and phase"):
            self.assertEqual(seat_runs.pf_basis_reasons(conn_b, project, model, phase, "first-of-kind"), [])
            self.assertEqual(seat_runs.pf_basis_reasons(conn_a, project, model, phase, "first-of-kind"),
                             [{"code": "basis", "message": f"P2: first-of-kind conflicts with run {run_a}"}])
        with self.subTest(case="both databases initialize their own immutable cutoff"):
            self.assertEqual(db.pf_activation(conn_a, capable=True, now=T0), T0)
            self.assertEqual(db.pf_activation(conn_b, capable=True, now=T0), T0)
            self.assertEqual(conn_a.execute("SELECT COUNT(*) FROM pf_metadata").fetchone()[0], 1)
            self.assertEqual(conn_b.execute("SELECT COUNT(*) FROM pf_metadata").fetchone()[0], 1)
        with self.subTest(case="an unpassed post-cutoff row only in A blocks A and not B"):
            containment_row(conn_a, "r-0000000gap1", start=T0 + 10, end=T0 + 20, project=project,
                            slice=slice, state=None)
            blocked = seat_runs.pf_containment_reasons(conn_a, project, slice, T0)
            self.assertEqual([r["message"] for r in blocked],
                             ["P4: run r-0000000gap1 containment is missing; "
                              "run anjir seat-run-check r-0000000gap1"])
            self.assertEqual(seat_runs.pf_containment_reasons(conn_b, project, slice, T0), [],
                             "B's history does not include A's rows (accepted gap, not a defect)")
        with self.subTest(case="the served connection is the only history consulted"):
            # A holds the only post-cutoff row and the only basis row; B holds neither.
            self.assertEqual(conn_b.execute("SELECT COUNT(*) FROM seat_runs").fetchone()[0], 0)
            self.assertEqual(conn_a.execute("SELECT COUNT(*) FROM seat_runs").fetchone()[0], 2)
            self.assertEqual(conn_b.execute("SELECT COUNT(*) FROM seat_runs WHERE id=?",
                                            ("r-0000000gap1",)).fetchone()[0], 0)

        with self.subTest(case="capable P4 renders fail with the ordered reasons and pass without any"):
            reasons = (preflight.Reason("containment", "P4: run r-0000000miss containment is missing; "
                                                       "run anjir seat-run-check r-0000000miss"),
                       preflight.Reason("containment", "P4: run r-0000000fail containment is fail; "
                                                       "run anjir seat-run-check r-0000000fail"))
            check, notice = preflight.p4_check(capable=True, reasons=reasons)
            self.assertEqual((check.id, check.state, check.reasons), ("P4", "fail", reasons))
            self.assertIsNone(notice, "a capable launch prints no inactive notice")
            self.assertEqual(check.as_dict()["reasons"][0],
                             {"code": "containment",
                              "message": "P4: run r-0000000miss containment is missing; "
                                         "run anjir seat-run-check r-0000000miss"})
            # a reason-cell renderer shows a capable failure (it is `fail`, not `inactive`)
            self.assertEqual(seat_runs._reason_text(json.dumps({"checks": [check.as_dict()]})),
                             "P4: containment: P4: run r-0000000miss containment is missing; "
                             "run anjir seat-run-check r-0000000miss, "
                             "P4: containment: P4: run r-0000000fail containment is fail; "
                             "run anjir seat-run-check r-0000000fail")
            clear, notice = preflight.p4_check(capable=True, reasons=())
            self.assertEqual((clear.id, clear.state, clear.reasons), ("P4", "pass", ()))
            self.assertIsNone(notice)
            self.assertEqual(clear.as_dict(), {"id": "P4", "state": "pass", "reasons": []})
            # the reasons are stored as an immutable tuple, never aliased to the caller's list
            mutable = [reasons[0]]
            held, _ = preflight.p4_check(capable=True, reasons=mutable)
            mutable.append(reasons[1])
            self.assertEqual(len(held.reasons), 1)
