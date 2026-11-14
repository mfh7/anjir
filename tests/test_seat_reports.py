"""PX8 Task 1 (R2, R12; AC9): the containment ledger and executed-kind filtering. In-process only."""
import json, os, sqlite3, subprocess, sys, threading, time, unittest
from unittest import mock

import anjirlib.core.db as db
import anjirlib.core.roster as roster
from anjirlib.core import process_identity, seat_runs
from support import Base

# The historical 18-column seat_runs declaration, copied from the pre-PX8 SCHEMA (db.py:96-101) instead of
# slicing the post-PX8 SCHEMA, so the fixture cannot silently gain the 16 new columns.
OLD_SEAT_RUNS_DDL = """CREATE TABLE IF NOT EXISTS seat_runs(
  id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL, seat TEXT NOT NULL, model TEXT NOT NULL,
  project_id TEXT, command TEXT NOT NULL, cwd TEXT NOT NULL, log TEXT NOT NULL,
  started_at REAL NOT NULL, ended_at REAL, exit_code INTEGER, verdict TEXT, verdict_line TEXT, override_reason TEXT,
  actor TEXT, seat_address TEXT, harness_ref TEXT);
CREATE INDEX IF NOT EXISTS seat_runs_slice ON seat_runs(slice, started_at);
"""
# PX8 Task 1 (dr-5 F1): a pre-PX8 *installed* v2 ledger also holds the historical `projects` and `sessions`
# tables. Without them `db.connect` runs `PROJECTS_SCHEMA` (a real CREATE) before its `BEGIN IMMEDIATE`, so the
# second connector can block inside that statement and never reach its instrumented begin-entry; the
# concurrency release rule would then be unobservable. These are the pre-PX8 declarations, not PX8 slices.
OLD_PROJECTS_DDL = """CREATE TABLE IF NOT EXISTS projects(
  project_id TEXT PRIMARY KEY, file TEXT, seen_at REAL NOT NULL, origin TEXT);
"""
OLD_SESSIONS_DDL = """CREATE TABLE IF NOT EXISTS sessions(
  name TEXT PRIMARY KEY, harness TEXT NOT NULL, native_id TEXT NOT NULL, socket TEXT, cwd TEXT,
  project_id TEXT, last_model TEXT, model_source TEXT, tier TEXT, last_seen REAL,
  UNIQUE(harness, native_id));
"""
OLD_SEAT_RUNS_COLUMNS = ("id", "slice", "phase", "seat", "model", "project_id", "command", "cwd", "log",
                         "started_at", "ended_at", "exit_code", "verdict", "verdict_line", "override_reason",
                         "actor", "seat_address", "harness_ref")
NEW_COLUMNS = ("kind", "sandbox_backend", "write_list_hash", "write_list_json", "self_test",
               "self_test_detail", "recorder_marker", "recorder_peak_rate", "pi_session_dir", "run_area",
               "refusal_reason", "host_platform", "runner_pid", "leader_pid", "process_group",
               "leader_started_at")
# PF Task 1 (merged onto PX8): the four PF columns follow PX8's sixteen; PF adds no `kind` of its own.
PF_NEW_COLUMNS = ("pf_json", "containment", "containment_checked_at", "containment_detail")
# COMPETENCE R2: the two nullable task labels follow PF's four.
COMPETENCE_NEW_COLUMNS = ("stack", "tier")
# VERDICT-GUARD C1: the optional task id follows the competence labels.
TASK_NEW_COLUMNS = ("task",)
ALL_NEW_COLUMNS = NEW_COLUMNS + PF_NEW_COLUMNS + COMPETENCE_NEW_COLUMNS + TASK_NEW_COLUMNS
OLD_ROW = ("r-old", "px8", "develop", "dev", "m", "p", "claude", "/w", "/w/old.log", 10.0, 20.0, 0, "ok",
           "OK", "why", "a-1", "dev@p", "href")
T0 = 1700000000.0
NOW = T0

PRE_SEAT_DDL = """CREATE TABLE IF NOT EXISTS sessions(
  name TEXT PRIMARY KEY, harness TEXT NOT NULL, native_id TEXT NOT NULL, socket TEXT, cwd TEXT,
  project_id TEXT, last_model TEXT, model_source TEXT, tier TEXT, last_seen REAL,
  UNIQUE(harness, native_id));
"""

REPORT_COLUMNS = (
    ("id", "INTEGER", 0, None, 1),
    ("run_id", "TEXT", 1, None, 0),
    ("project_id", "TEXT", 0, None, 0),
    ("class", "TEXT", 1, None, 0),
    ("process", "TEXT", 0, None, 0),
    ("pid", "INTEGER", 0, None, 0),
    ("operation", "TEXT", 1, None, 0),
    ("path", "TEXT", 0, None, 0),
    ("at", "REAL", 1, None, 0),
    ("late", "INTEGER", 1, "0", 0),
    ("count", "INTEGER", 1, "1", 0),
    ("detail", "TEXT", 0, None, 0),
    ("source_key", "TEXT", 1, None, 0),
)
CURSOR_COLUMNS = (
    ("source", "TEXT", 0, None, 1),
    ("device", "INTEGER", 0, None, 0),
    ("inode", "INTEGER", 0, None, 0),
    ("generation", "TEXT", 1, None, 0),
    ("byte_offset", "INTEGER", 1, None, 0),
    ("updated_at", "REAL", 1, None, 0),
)


def old_ledger(path, user_version, rows=(OLD_ROW,)):
    """A full pre-PX8 installed ledger: the 18 historical columns plus the historical projects/sessions tables."""
    raw = sqlite3.connect(path, isolation_level=None)
    raw.executescript(OLD_PROJECTS_DDL + OLD_SESSIONS_DDL + OLD_SEAT_RUNS_DDL)
    raw.execute("INSERT INTO projects(project_id, file, seen_at, origin) VALUES('p', '/w', 1.0, 'git')")
    raw.execute("INSERT INTO sessions(name, harness, native_id) VALUES('s-old', 'claude', 'n-old')")
    for row in rows:
        raw.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                    "ended_at,exit_code,verdict,verdict_line,override_reason,actor,seat_address,harness_ref)"
                    " VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", row)
    raw.execute(f"PRAGMA user_version={user_version}")
    raw.close()


def pre_seat_ledger(path, user_version):
    raw = sqlite3.connect(path, isolation_level=None)
    raw.executescript(PRE_SEAT_DDL)
    raw.execute("INSERT INTO sessions(name, harness, native_id) VALUES('s-old', 'claude', 'n-old')")
    raw.execute(f"PRAGMA user_version={user_version}")
    raw.close()


def seat_columns(conn):
    return [row[1] for row in conn.execute("PRAGMA table_info(seat_runs)")]


def tables(conn):
    return {row[0] for row in conn.execute("SELECT name FROM sqlite_master WHERE type='table'")}


def assert_pre_px8(test, path):
    raw = sqlite3.connect(path)
    try:
        cols = seat_columns(raw)
        test.assertEqual(tuple(cols), OLD_SEAT_RUNS_COLUMNS)
        test.assertFalse(set(cols) & set(NEW_COLUMNS))
        names = tables(raw)
        test.assertNotIn("seat_write_reports", names)
        test.assertNotIn("seat_recorder_cursors", names)
        # PX8 Task 1 (dr-5 F1): a pre-PX8 *installed* v2 ledger also holds projects/sessions. Asserting them
        # here keeps the concurrency fixture from silently reverting to the bare 18-column form, on which the
        # holder's bounded wait never fires (the release rule becomes unobservable).
        test.assertIn("projects", names, "the fixture must be a full historical v2 ledger (no bare seat_runs)")
        test.assertIn("sessions", names, "the fixture must be a full historical v2 ledger (no bare seat_runs)")
    finally:
        raw.close()


class _Shim:
    """A sqlite3 stand-in whose connect() returns the instrumented wrapper (db.py holds the module)."""

    def __init__(self, real, make):
        object.__setattr__(self, "_real", real)
        object.__setattr__(self, "_make", make)

    def __getattr__(self, name):
        return getattr(object.__getattribute__(self, "_real"), name)

    def connect(self, *args, **kwargs):
        real = object.__getattribute__(self, "_real")
        make = object.__getattribute__(self, "_make")
        return make(real.connect(*args, **kwargs))


class _Conn:
    """Forwards execute/attribute reads/assignments/in_transaction/close and records lock events.

    Attribute assignment goes through object.__setattr__: the frozen whole-suite F9 scanner rejects a
    plain setattr on a receiver it cannot fold, and this wrapper's receiver is a fixture connection.
    """

    def __init__(self, real, label, events, gates):
        object.__setattr__(self, "_real", real)
        object.__setattr__(self, "_label", label)
        object.__setattr__(self, "_events", events)
        object.__setattr__(self, "_gates", gates)

    def __getattr__(self, name):
        return getattr(object.__getattribute__(self, "_real"), name)

    def __setattr__(self, name, value):
        object.__setattr__(object.__getattribute__(self, "_real"), name, value)

    def execute(self, sql, *args):
        events = object.__getattribute__(self, "_events")
        label = object.__getattribute__(self, "_label")
        gates = object.__getattribute__(self, "_gates")
        upper = " ".join(str(sql).split()).upper()
        if upper == "BEGIN IMMEDIATE":
            # SO2a's readiness probe and config-store cycles also issue BEGIN IMMEDIATE before the migration
            # lock. Only the one `db.connect` itself issues around `_apply_schema` is the migration lock, so
            # only that one is gated: the second connector is then provably queued on the holder's held lock.
            caller = sys._getframe(1)
            migration = (caller.f_code.co_name == "connect"
                         and os.path.basename(caller.f_code.co_filename) == "db.py")
            events.append((label, "begin-entry"))
            if migration:
                events.append((label, "migration-begin-entry"))
                if label == "second":
                    gates["second_begin_entry"].set()
                    gates["holder_locked"].wait(5.0)
                    # the last event before the real, blocking BEGIN IMMEDIATE below
                    events.append((label, "migration-begin-issued"))
                    gates["second_begin_issued"].set()
                elif label == "holder" and gates["second_begin_entry"].wait(5.0):
                    # the second has finished its readiness cycles and waits at its migration BEGIN, so the
                    # holder takes the lock first and the second's BEGIN is the one that queues behind it
                    events.append((label, "second-at-migration-entry"))
            cursor = object.__getattribute__(self, "_real").execute(sql, *args)
            events.append((label, "begin-acquired"))
            if migration:
                events.append((label, "migration-acquired"))
                if label == "holder":
                    gates["holder_locked"].set()
            return cursor
        if upper == "COMMIT":
            cursor = object.__getattribute__(self, "_real").execute(sql, *args)
            events.append((label, "commit"))
            return cursor
        if upper == "ROLLBACK":
            cursor = object.__getattribute__(self, "_real").execute(sql, *args)
            events.append((label, "rollback"))
            return cursor
        if upper == "PRAGMA USER_VERSION":
            events.append((label, "read-version"))
        return object.__getattribute__(self, "_real").execute(sql, *args)

    def close(self):
        object.__getattribute__(self, "_events").append((object.__getattribute__(self, "_label"), "close"))
        return object.__getattribute__(self, "_real").close()


class LedgerTest(Base):
    def test_ledger_migration(self):
        self._schema_declaration()
        self._concurrent_first_connect()
        self._double_connect_matrix()
        self._readonly_kindless_metrics()
        self._connect_lock_rollback()

    # ---------- schema declaration ----------
    def _schema_declaration(self):
        with self.subTest(case="seat_write_reports-columns"):
            info = [(r[1], r[2], r[3], r[4], r[5])
                    for r in self.conn.execute("PRAGMA table_info(seat_write_reports)")]
            self.assertEqual(info, list(REPORT_COLUMNS))
        with self.subTest(case="seat_recorder_cursors-columns"):
            info = [(r[1], r[2], r[3], r[4], r[5])
                    for r in self.conn.execute("PRAGMA table_info(seat_recorder_cursors)")]
            self.assertEqual(info, list(CURSOR_COLUMNS))
        with self.subTest(case="seat_runs-columns"):
            cols = seat_columns(self.conn)
            self.assertEqual(len(cols), 41)
            self.assertEqual(tuple(cols[:18]), OLD_SEAT_RUNS_COLUMNS)
            self.assertEqual(tuple(cols[18:]), ALL_NEW_COLUMNS)
        with self.subTest(case="four-class-check"):
            with self.assertRaises(sqlite3.IntegrityError):
                self.conn.execute("INSERT INTO seat_write_reports(run_id, class, operation, at, source_key)"
                                  " VALUES('r-x','violation','open',1.0,'k-bad')")
            self.conn.execute("INSERT INTO seat_write_reports(run_id, class, operation, at, source_key)"
                              " VALUES('r-x','expected-denied','open',1.0,'k-ok')")
            self.conn.execute("DELETE FROM seat_write_reports")
        with self.subTest(case="source-key-unique"):
            self.conn.execute("INSERT INTO seat_write_reports(run_id, class, operation, at, source_key)"
                              " VALUES('r-x','denied','open',1.0,'k-dup')")
            with self.assertRaises(sqlite3.IntegrityError):
                self.conn.execute("INSERT INTO seat_write_reports(run_id, class, operation, at, source_key)"
                                  " VALUES('r-x','denied','open',1.0,'k-dup')")
            self.conn.execute("DELETE FROM seat_write_reports")
        with self.subTest(case="explicit-index"):
            entries = [r for r in self.conn.execute("PRAGMA index_list(seat_write_reports)")]
            created = [r for r in entries if r[3] == "c"]
            self.assertEqual([r[1] for r in created], ["seat_write_reports_project"])
            self.assertEqual(created[0][2], 0)  # not unique
            self.assertEqual(tuple(r[2] for r in self.conn.execute(
                "PRAGMA index_info(seat_write_reports_project)")), ("project_id", "run_id", "at", "id"))
        with self.subTest(case="unique-autoindex"):
            entries = [r for r in self.conn.execute("PRAGMA index_list(seat_write_reports)")]
            auto = [r for r in entries if r[3] == "u"]
            self.assertEqual([r[1] for r in auto], ["sqlite_autoindex_seat_write_reports_1"])
            self.assertEqual(auto[0][2], 1)  # unique
            self.assertEqual(tuple(r[2] for r in self.conn.execute(
                "PRAGMA index_info(sqlite_autoindex_seat_write_reports_1)")), ("source_key",))
        with self.subTest(case="statement-order"):
            schema = db.SCHEMA
            reports_marker = "CREATE TABLE IF NOT EXISTS seat_write_reports"
            index_marker = "CREATE INDEX IF NOT EXISTS seat_write_reports_project"
            cursors_marker = "CREATE TABLE IF NOT EXISTS seat_recorder_cursors"
            runs_marker = "CREATE TABLE IF NOT EXISTS seat_runs("
            for marker in (runs_marker, reports_marker, index_marker, cursors_marker):
                self.assertIn(marker, schema, f"SCHEMA lacks {marker}")
            start = schema.index(runs_marker)
            end = schema.index(");", start) + 2
            reports = schema.index(reports_marker)
            index = schema.index(index_marker)
            cursors = schema.index(cursors_marker)
            self.assertLess(end, reports, "seat_write_reports is not after the seat_runs statement")
            self.assertLess(reports, index, "the index is not after its table")
            self.assertLess(index, cursors, "seat_recorder_cursors is not last")
            self.assertNotIn("ALTER TABLE", schema)
            actor_pos = schema.index("actor TEXT, seat_address TEXT, harness_ref TEXT", start)
            self.assertLess(actor_pos, reports, "the 16 columns are not inside the seat_runs statement")
            self.assertLess(actor_pos, end)
            for column in NEW_COLUMNS:
                self.assertIn(column, schema[start:end], column)

    # ---------- concurrent first connect ----------
    def _concurrent_first_connect(self):
        with self.subTest(case="concurrent-first-connect"):
            path = os.path.join(self.tmp.name, "concurrent.db")
            old_ledger(path, 2)
            assert_pre_px8(self, path)
            events, results, errors = [], {}, {}
            gates = {"holder_locked": threading.Event(), "second_begin_entry": threading.Event(),
                     "second_begin_issued": threading.Event()}
            labels = {}
            real_apply = db._apply_schema

            def apply_wrapper(conn):
                label = getattr(conn, "_label", None)
                if label == "holder":
                    # The second is released from its gate once the holder holds the migration lock; the holder
                    # applies and commits only after the second has issued its migration BEGIN IMMEDIATE.
                    gates["second_begin_issued"].wait(5.0)
                events.append((label, "apply-schema"))
                return real_apply(conn)

            def make(real):
                return _Conn(real, labels[threading.get_ident()], events, gates)

            def worker(label):
                labels[threading.get_ident()] = label
                try:
                    conn = db.connect(path)
                except BaseException as error:  # noqa: BLE001 - recorded for the parent
                    errors[label] = error
                    return
                try:
                    results[label] = {
                        "cols": seat_columns(conn),
                        "tables": tables(conn),
                        "row": tuple(conn.execute("SELECT * FROM seat_runs WHERE id='r-old'").fetchone()),
                        "version": conn.execute("PRAGMA user_version").fetchone()[0],
                    }
                except BaseException as error:  # noqa: BLE001 - recorded for the parent
                    errors[label] = error
                finally:
                    conn.close()

            holder = threading.Thread(target=worker, args=("holder",), daemon=True)
            second = threading.Thread(target=worker, args=("second",), daemon=True)
            try:
                with mock.patch.object(db, "_apply_schema", apply_wrapper), \
                     mock.patch.object(db, "sqlite3", _Shim(sqlite3, make)):
                    holder.start()
                    second.start()
                    holder.join(15)
                    second.join(15)
            finally:
                gates["holder_locked"].set()
                gates["second_begin_entry"].set()
                gates["second_begin_issued"].set()
            self.assertFalse(holder.is_alive(), f"holder worker still running: {events}")
            self.assertFalse(second.is_alive(), f"second worker still running: {events}")

            def indices(label, name):
                return [i for i, event in enumerate(events) if event == (label, name)]

            # PX8 Task 1 (dr-5 F1/F2): the holder's bounded wait for the second connector's migration entry is
            # asserted before any result inspection, so the expired-wait path cannot be green.
            self.assertIn(("holder", "second-at-migration-entry"), events,
                          f"holder never observed the second connector at the migration lock: {events}")
            # SO2a §3.4: `connect` first ensures the served sibling config store, which runs its own BEGIN
            # IMMEDIATE/COMMIT cycles on the same connection. The PX8 lock under test is the migration
            # transaction around `_apply_schema`: each label's window runs from its migration-acquired event
            # to the first commit after its apply-schema event.
            def window(label):
                apply_at = indices(label, "apply-schema")
                self.assertTrue(apply_at, f"{label} never applied the schema: {events}")
                acquired = [i for i in indices(label, "migration-acquired") if i < apply_at[0]]
                self.assertTrue(acquired, f"{label} never acquired the migration lock: {events}")
                ends = [i for i in indices(label, "commit") if i > apply_at[0]]
                self.assertTrue(ends, f"connector {label} never executed COMMIT under the lock: {events}")
                return acquired[-1], ends[0]

            # The gates fix the roles: the holder takes the migration lock first and the second's migration
            # BEGIN is queued behind it, so the second's window opens only after the holder committed.
            windows = {label: window(label) for label in ("holder", "second")}
            entered = indices("second", "migration-begin-entry")
            self.assertTrue(entered, f"second never reached the migration lock: {events}")
            self.assertLess(entered[-1], windows["second"][0], f"second acquired without queueing: {events}")
            issued = indices("second", "migration-begin-issued")
            self.assertEqual(len(issued), 1, f"second's migration BEGIN IMMEDIATE not issued once: {events}")
            # Contention: the second's BEGIN IMMEDIATE was issued while the holder still held the lock, so it
            # returned only after the holder's commit.
            self.assertGreater(issued[0], windows["holder"][0], f"second issued before the holder's lock: {events}")
            self.assertLess(issued[0], windows["holder"][1], f"second issued after the holder's commit: {events}")
            self.assertLess(windows["holder"][0], windows["second"][0], f"roles reversed: {events}")
            self.assertGreater(windows["second"][0], windows["holder"][1],
                               f"second acquired before holder committed: {events}")
            for label, begin in (("holder", windows["holder"][0]), ("second", windows["second"][0])):
                end = window(label)[1]
                self.assertLess(begin, end, f"{label} committed before acquiring: {events}")
                reads = [i for i in indices(label, "read-version") if begin < i < end]
                self.assertTrue(reads, f"{label} never re-read user_version under the lock: {events}")
                applies = [i for i in indices(label, "apply-schema") if begin < i < end]
                self.assertTrue(applies, f"{label} applied the schema outside its lock window: {events}")
            self.assertEqual(errors, {}, f"connector errors: {errors}")
            for label in ("holder", "second"):
                self.assertIn(label, results, f"connector {label} did not return")
                self.assertEqual(len(results[label]["cols"]), 41)
                # COMPETENCE: `stack`/`tier` come from the checked column migration, PF's four from the PF stage,
                # so their relative order depends on the starting schema: compare the sixteen in order, rest as a set.
                self.assertEqual(tuple(results[label]["cols"][18:34]), NEW_COLUMNS)
                self.assertEqual(sorted(results[label]["cols"][34:]),
                                 sorted(PF_NEW_COLUMNS + COMPETENCE_NEW_COLUMNS + TASK_NEW_COLUMNS))
                self.assertIn("seat_write_reports", results[label]["tables"])
                self.assertIn("seat_recorder_cursors", results[label]["tables"])
                self.assertEqual(results[label]["row"][:18], OLD_ROW)
                self.assertEqual(results[label]["row"][18:], (None,) * 23)
                self.assertEqual(results[label]["version"], 2)

    # ---------- fresh / installed v2 / pre-seat v0,v1 ----------
    def _double_connect_matrix(self):
        cases = ("fresh", "installed-v2", "pre-seat-v0", "pre-seat-v1")
        for case in cases:
            with self.subTest(fixture=case):
                path = os.path.join(self.tmp.name, case + ".db")
                if case == "installed-v2":
                    old_ledger(path, 2)
                    assert_pre_px8(self, path)
                elif case == "pre-seat-v0":
                    pre_seat_ledger(path, 0)
                elif case == "pre-seat-v1":
                    pre_seat_ledger(path, 1)
                for attempt in (1, 2):
                    conn = db.connect(path)
                    try:
                        cols = seat_columns(conn)
                        self.assertEqual(len(cols), 41, f"{case} attempt {attempt}")
                        self.assertEqual(tuple(cols[18:34]), NEW_COLUMNS)  # COMPETENCE: tail order depends on start
                        self.assertEqual(sorted(cols[34:]),
                                         sorted(PF_NEW_COLUMNS + COMPETENCE_NEW_COLUMNS + TASK_NEW_COLUMNS))
                        names = tables(conn)
                        self.assertIn("seat_write_reports", names)
                        self.assertIn("seat_recorder_cursors", names)
                        version = conn.execute("PRAGMA user_version").fetchone()[0]
                        self.assertEqual(version, 2)
                        if case == "installed-v2":
                            row = tuple(conn.execute(
                                "SELECT * FROM seat_runs WHERE id='r-old'").fetchone())
                            self.assertEqual(row[:18], OLD_ROW)
                            self.assertEqual(row[18:], (None,) * 23)
                        if case == "pre-seat-v0":
                            self.assertEqual(conn.execute(
                                "SELECT name FROM sessions").fetchone()["name"], "s-old")
                    finally:
                        conn.close()

    # ---------- read-only, kind-less metrics ----------
    def _readonly_kindless_metrics(self):
        with self.subTest(case="readonly-kindless-metrics"):
            path = os.path.join(self.tmp.name, "readonly.db")
            old_ledger(path, 2, rows=(
                ("r-ro-recent", "px8", "develop", "dev", "m", "p", "claude", "/w", "/w/a.log",
                 NOW - 100, None, None, None, None, None, None, "dev@p", None),
                ("r-ro-old", "px8", "develop", "old", "old-model", "p", "claude", "/w", "/w/b.log",
                 NOW - 200000, None, None, None, None, None, None, "dev@p", None),
                ("r-ro-done", "px8", "qa", "qa", "q-model", "p", "claude", "/w", "/w/c.log",
                 NOW - 300, NOW - 200, 0, "ok", "OK", None, None, "qa@p", None),
            ))
            with open(path, "rb") as handle:
                before = handle.read()
            conn = db.connect(path, readonly=True)
            try:
                self.assertIs(seat_runs._has_kind(conn), False)
                self.assertEqual(len(seat_columns(conn)), 18)
                self.assertEqual(self._reader(seat_runs.guard_rules, conn, "px8", "first-pass", "x", "m", "p",
                                              label="guard_rules"),
                                 [seat_runs.Rule("model-separation",
                                                 "model m also ran develop (r-ro-recent)")])
                self.assertEqual(self._reader(seat_runs.open_run_counts, conn, "p", NOW, label="open_run_counts"),
                                 {"dev@p": 1})
                self.assertEqual([r["id"] for r in self._reader(seat_runs.stale_open_runs, conn, NOW,
                                                                label="stale_open_runs")], ["r-ro-old"])
                data = self._reader(seat_runs.report_data, conn, "px8", label="report_data")
                self.assertEqual([r["id"] for r in data["rows"]],
                                 ["r-ro-old", "r-ro-done", "r-ro-recent"])
                rc, text = self._reader(seat_runs.report_text, conn, "px8", label="report_text")
                self.assertEqual(rc, 0)
                self.assertIn("# Seat runs: px8", text)
            finally:
                conn.close()
            with open(path, "rb") as handle:
                self.assertEqual(handle.read(), before)
            raw = sqlite3.connect(path)
            try:
                self.assertEqual(raw.execute("PRAGMA user_version").fetchone()[0], 2)
                self.assertEqual(len(seat_columns(raw)), 18)
            finally:
                raw.close()

    # ---------- rollback inside the connect lock ----------
    def _connect_lock_rollback(self):
        with self.subTest(case="connect-lock-rollback"):
            path = os.path.join(self.tmp.name, "rollback.db")
            old_ledger(path, 2)
            events = []
            labels = {}
            real_apply = db._apply_schema

            class Boom(BaseException):
                pass

            error = Boom("injected inside the connect lock")

            def stub(conn):
                events.append((getattr(conn, "_label", None), "stub"))
                conn.execute("CREATE TABLE px8_probe_rollback(x)")
                raise error

            def make(real):
                return _Conn(real, labels[threading.get_ident()], events, {})

            labels[threading.get_ident()] = "connector"
            try:
                with mock.patch.object(db, "_apply_schema", stub), \
                     mock.patch.object(db, "sqlite3", _Shim(sqlite3, make)):
                    with self.assertRaises(Boom) as caught:
                        db.connect(path)
            finally:
                db._apply_schema = real_apply
            self.assertIs(caught.exception, error)
            names = [event[1] for event in events]
            self.assertIn("migration-acquired", names, f"no explicit BEGIN under the lock: {events}")
            self.assertIn("stub", names, f"_apply_schema stub never ran: {events}")
            self.assertIn("rollback", names, f"connect issued no explicit ROLLBACK: {events}")
            self.assertIn("close", names, f"connect did not close the failed connection: {events}")
            # SO2a §3.4: the config-store readiness cycles run before the migration lock; only the events from
            # the migration acquire (the same gating as the concurrent case) belong to the PX8 connect lock.
            lock_at = names.index("migration-acquired")
            locked = names[lock_at:]
            self.assertLess(locked.index("migration-acquired"), locked.index("stub"), f"stub outside lock: {events}")
            self.assertLess(locked.index("stub"), locked.index("rollback"), f"no rollback: {events}")
            self.assertLess(locked.index("rollback"), locked.index("close"), f"no close: {events}")
            self.assertNotIn("commit", locked, f"commit on failure: {events}")
            raw = sqlite3.connect(path)
            try:
                names = tables(raw)
                self.assertNotIn("px8_probe_rollback", names)
                self.assertNotIn("seat_write_reports", names)
                self.assertNotIn("seat_recorder_cursors", names)
                self.assertEqual(len(seat_columns(raw)), 18)
                self.assertEqual(tuple(raw.execute("SELECT * FROM seat_runs WHERE id='r-old'").fetchone()),
                                 OLD_ROW)
                self.assertEqual(raw.execute("PRAGMA user_version").fetchone()[0], 2)
                raw.execute("BEGIN IMMEDIATE")
                raw.execute("ROLLBACK")
            finally:
                raw.close()
            conn = db.connect(path)
            try:
                self.assertEqual(len(seat_columns(conn)), 41)
                self.assertIn("seat_write_reports", tables(conn))
                self.assertIn("seat_recorder_cursors", tables(conn))
            finally:
                conn.close()

    def test_kind_filtering(self):
        self._no_seat_runs_table()
        self._predicate_unit()
        self._reader_filtering()
        self._guard_refusal_slice()
        self._roster_open_counts()

    def _no_seat_runs_table(self):
        with self.subTest(case="no-seat-runs-table"):
            conn = sqlite3.connect(":memory:")
            try:
                self.assertIs(seat_runs._has_kind(conn), False)
                data = seat_runs.report_data(conn, "px8")
                self.assertEqual(data["rows"], [])
                self.assertEqual(data["groups"], [])
            finally:
                conn.close()
        with self.subTest(case="locked-pragma-propagates"):
            class Locked:
                def execute(self, *args, **kwargs):
                    raise sqlite3.OperationalError("database is locked")
            with self.assertRaises(sqlite3.OperationalError):
                seat_runs._has_kind(Locked())

    def _predicate_unit(self):
        with self.subTest(case="executed-predicate"):
            self.assertEqual(seat_runs.executed_predicate(), "(kind IS NULL OR kind='seat')")
            self.assertEqual(seat_runs.executed_predicate("r"), "(r.kind IS NULL OR r.kind='seat')")
        # PX8 Task 1 (dr-5 pm answer F6): the kind-absent fallback is the *named* private helper
        # `_executed(conn, alias='')`, not an inline conditional, so the caller search and the one permitted
        # mutation carry (`x__executed__mutmut_4`) stay reproducible.
        with self.subTest(case="executed-helper"):
            self.assertTrue(callable(getattr(seat_runs, "_executed", None)),
                            "seat_runs._executed must exist as the named fallback helper")
            self.assertEqual(seat_runs._executed(self.conn), "(kind IS NULL OR kind='seat')")
            self.assertEqual(seat_runs._executed(self.conn, "seat_runs"),
                             "(seat_runs.kind IS NULL OR seat_runs.kind='seat')")
            legacy = sqlite3.connect(":memory:")
            try:
                legacy.execute("CREATE TABLE seat_runs(id TEXT PRIMARY KEY, slice TEXT, phase TEXT, seat TEXT,"
                               " model TEXT, project_id TEXT, command TEXT, cwd TEXT, log TEXT,"
                               " started_at REAL, ended_at REAL, exit_code INTEGER, verdict TEXT,"
                               " verdict_line TEXT, override_reason TEXT, actor TEXT, seat_address TEXT,"
                               " harness_ref TEXT)")
                self.assertEqual(seat_runs._executed(legacy), "1")
                self.assertEqual(seat_runs._executed(legacy, "seat_runs"), "1")
            finally:
                legacy.close()

    def _seed(self, rid, kind, *, slice="px8", phase="develop", seat="dev", model="m", project="p",
              start=None, end=None, address="dev@p", log=None):
        self.conn.execute(
            "INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,"
            "seat_address,harness_ref,kind) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
            (rid, slice, phase, seat, model, project, "claude", "/w", log or f"/w/{rid}.log",
             NOW - 100 if start is None else start, end, address, None, kind))

    def _reader(self, function, *args, label, **kwargs):
        """A kind-less ledger must not raise: absence of `kind` falls back to the always-true predicate."""
        try:
            return function(*args, **kwargs)
        except Exception as error:  # noqa: BLE001 - a raised reader is the failure this asserts against
            self.fail(f"{label} on a kind-less read-only ledger raised {type(error).__name__}: {error} "
                      f"(the kind-absent fallback must keep the historical query)")

    def _report_data(self, conn, slice, label):
        """report_data must filter before PHASES.index; a raised error is reported as a named failure."""
        try:
            return seat_runs.report_data(conn, slice)
        except Exception as error:  # noqa: BLE001 - the property is "no PHASES.index/OperationalError"
            self.fail(f"report_data({slice!r}) raised {type(error).__name__}: {error} "
                      f"(PM/refusal rows must be filtered before PHASES.index) [{label}]")

    def _reader_filtering(self):
        with self.subTest(case="reader-filtering"):
            self._seed("r-ex-seat", "seat")
            self._seed("r-ex-legacy", None, seat="qa", address="qa@p")
            self._seed("r-ex-done", "seat", end=NOW - 50)
            self._seed("r-ex-old", "seat", start=NOW - 200000)
            self._seed("r-ref-kx", "refusal", address="ref@p")
            self._seed("r-ref-kx-old", "refusal", start=NOW - 200000, address=None)
            self._seed("r-pm", "pm-session", slice="", phase="", seat="pm", start=NOW - 100)
            self._seed("r-pm-old", "pm-session", slice="", phase="", seat="pm", start=NOW - 200000)
            self.assertEqual(seat_runs.open_run_counts(self.conn, "p", NOW), {"dev@p": 1, "qa@p": 1})
            self.assertEqual([r["id"] for r in seat_runs.stale_open_runs(self.conn, NOW)], ["r-ex-old"])
            data = self._report_data(self.conn, "px8", "kind-filtering")
            self.assertEqual(sorted(r["id"] for r in data["rows"]),
                             ["r-ex-done", "r-ex-legacy", "r-ex-old", "r-ex-seat"])
            self.assertEqual(sorted(key[1] for key in [k for k, _ in data["groups"]]), ["dev", "qa"])
            for phase, block in data["phases"]:
                self.assertEqual(block["runs"], sum(1 for r in data["rows"] if r["phase"] == phase), phase)
            self.assertEqual(sum(block["runs"] for _, block in data["phases"]), 4)
            empty = self._report_data(self.conn, "", "pm-shape")
            self.assertEqual(empty["rows"], [])
            self.assertEqual(empty["groups"], [])
            self.assertEqual([block["runs"] for _, block in empty["phases"]], [0] * len(seat_runs.PHASES))
            self.assertEqual(empty["total"]["runs"], 0)
            self.assertEqual(seat_runs.report_text(self.conn, ""), (2, "anjir: metrics: invalid slice "))
            rc, text = seat_runs.report_text(self.conn, "px8")
            self.assertEqual(rc, 0)
            for rid in ("r-ref-kx", "r-ref-kx-old", "r-pm", "r-pm-old"):
                self.assertNotIn(rid, text)

    def _guard_refusal_slice(self):
        with self.subTest(case="guard-refusal-slice"):
            self._seed("r-g-refusal", "refusal", slice="px8-guard", model="refusal-model",
                       phase="develop", address=None)
            self.assertEqual(seat_runs.guard_rules(self.conn, "px8-guard", "first-pass", "x",
                                                   "refusal-model", "p"), [])
        with self.subTest(case="guard-null-kind"):
            self._seed("r-g-legacy", None, slice="px8-guard", model="legacy-model", phase="develop")
            self.assertEqual(seat_runs.guard_rules(self.conn, "px8-guard", "first-pass", "x",
                                                   "legacy-model", "p"),
                             [seat_runs.Rule("model-separation",
                                             "model legacy-model also ran develop (r-g-legacy)")])

    def _roster_open_counts(self):
        # PX8 Task 1 (dr-5 pm answer F4): the sibling-roster *declaration* grammar is roster.py:22-23,61-128
        # (roster_path and _load_configuration); roster.py:193,202 is the wall-clock open_run_counts call and
        # the `runs` value, which is why this case seeds at time.time()-30 rather than the fixed NOW.
        with self.subTest(case="roster-open-counts"):
            with open(os.path.join(self.tmp.name, "roster.toml"), "w") as handle:
                handle.write('[seats.dev]\nnickname="Dev"\nposition="Developer"\n\n'
                             '[seats.qa]\nnickname="QA"\nposition="QA"\n')
            project = "proj-roster"
            self._seed("r-roster", "seat", project=project, start=time.time() - 30, address=f"dev@{project}")
            # PX8 Task 1 (dr-5 F5-adjacent, found on the imported diff): a refusal row must carry the seat's
            # own address to be able to inflate `runs`; with address=None it can never reach
            # `counts.get(f"{name}@{project_id}")`, so the filter under test would be invisible here.
            self._seed("r-roster-ref", "refusal", project=project, start=time.time() - 30,
                       address=f"dev@{project}")
            # SO2a §3.5: the seats come from the effective configuration (the ten shipped default seats), not
            # from the retired sibling file, so the open-run count is asserted per seat: the executed row
            # counts for `dev`, the refusal row for no seat, and every other seat stays at 0.
            counts = {s["name"]: s["runs"] for s in roster.roster_data(self.conn, project)["seats"]}
            self.assertEqual((counts["code-writer"], counts["behavior-verifier"]), (1, 0))
            self.assertEqual(sum(counts.values()), 1)



# =========================================================================================================
# PX8 Task 5 (R11, R12; AC8): VPS trace parsing into the four report classes only. In-process only: every
# trace line below is a literal text fixture; no strace, bwrap or sandbox-exec is invoked and no host tool is
# needed. The policy fixture is a hand-built expanded policy (the shape `seat_sandbox.expand_policy` returns).
# =========================================================================================================
import anjirlib.core.seat_reports as reports  # noqa: E402 - Task 5 module, imported here with its tests
import anjirlib.core.seat_sandbox as sandbox  # noqa: E402 - only for the §7 set and the real expanded policy

HOME = "/home/dev"
CWD = "/work/proj"
AREA = "/tmp/anjir/p/r-5"
CTL = "/tmp/anjir-ctl"


def fixture_policy():
    """An expanded policy of the §11/§5 shape: own cwd/area, shared grants and null (expected-denied) entries."""
    grants = [
        {"id": "cwd", "kind": "directory", "path": CWD, "shared": False, "vps_grant": "self"},
        {"id": "area", "kind": "directory", "path": AREA, "shared": False, "vps_grant": "self"},
        {"id": "dev", "kind": "directory", "path": "/dev", "shared": False, "vps_grant": "self"},
        {"id": "pi-agent", "kind": "directory", "path": HOME + "/.pi/agent", "shared": True,
         "vps_grant": "self"},
        {"id": "cache-npm", "kind": "directory", "path": HOME + "/.npm", "shared": True, "vps_grant": "self"},
        {"id": "claude-config", "kind": "file", "path": HOME + "/.claude.json", "shared": True,
         "vps_grant": None},
        {"id": "claude-config-tmp", "kind": "pattern", "path": HOME + "/.claude.json.tmp.*", "shared": True,
         "vps_grant": None},
        {"id": "claude-marketplaces-lock", "kind": "file",
         "path": HOME + "/.claude/plugins/known_marketplaces.json.lock", "shared": True, "vps_grant": None},
    ]
    return {"version": 1, "platform": "linux", "grants": sorted(grants, key=lambda g: g["id"]),
            "readonly": [{"id": "anjir-home", "kind": "subpath", "path": HOME + "/.anjir"}],
            "cwd": CWD, "area": AREA, "anjir_home": HOME + "/.anjir", "control_dir": CTL}


POLICY = fixture_policy()
RUN = {"run_id": "r-5", "project_id": "p-5", "cwd": CWD, "area": AREA, "leader_pid": 100,
       "policy": POLICY}


def traced(*lines):
    """(byte offset, text) pairs exactly as `ingest_trace` reads them from a trace file."""
    out, offset = [], 0
    for line in lines:
        out.append((offset, line))
        offset += len(line.encode("utf-8")) + 1
    return out


def parsed(*lines, run=None, policy=None):
    return reports.parse_trace(traced(*lines), run=run or RUN, policy=policy or POLICY)


def rows_of(*lines, run=None, policy=None):
    rows, warnings = parsed(*lines, run=run, policy=policy)
    return rows


def only_row(test, *lines, run=None, policy=None):
    rows = rows_of(*lines, run=run, policy=policy)
    test.assertEqual(len(rows), 1, f"expected exactly one report row, got {rows}")
    return rows[0]


class TraceTest(Base):
    """Task 5 carriers: the four new methods, each table-driven over the complete matrix the plan lists."""

    # ---------------- test_trace_syscalls ----------------
    def test_trace_syscalls(self):
        self._write_syscall_matrix()
        self._write_open_flag_matrix()
        self._readonly_open_matrix()
        self._metadata_family_matrix()
        self._report_row_shape()

    def _write_syscall_matrix(self):
        """Every write/metadata syscall of the spec §7 trace set is a candidate; a refusal is `denied`."""
        cases = (
            ('open("/outside/f", O_WRONLY|O_CREAT, 0644)', "open", "/outside/f"),
            ('openat(AT_FDCWD, "/outside/f", O_RDWR)', "openat", "/outside/f"),
            ('openat2(AT_FDCWD, "/outside/f", {flags=O_WRONLY|O_CREAT, mode=0644}, 24)', "openat2",
             "/outside/f"),
            ('creat("/outside/f", 0644)', "creat", "/outside/f"),
            ('mkdir("/outside/d", 0700)', "mkdir", "/outside/d"),
            ('mkdirat(AT_FDCWD, "/outside/d", 0700)', "mkdirat", "/outside/d"),
            ('mknodat(AT_FDCWD, "/outside/n", S_IFREG|0644, 0)', "mknodat", "/outside/n"),
            ('unlink("/outside/f")', "unlink", "/outside/f"),
            ('unlinkat(AT_FDCWD, "/outside/f", 0)', "unlinkat", "/outside/f"),
            ('rmdir("/outside/d")', "rmdir", "/outside/d"),
            ('rename("/outside/a", "/outside/b")', "rename", "/outside/a"),
            ('renameat(AT_FDCWD, "/outside/a", AT_FDCWD, "/outside/b")', "renameat", "/outside/a"),
            ('renameat2(AT_FDCWD, "/outside/a", AT_FDCWD, "/outside/b", RENAME_NOREPLACE)', "renameat2",
             "/outside/a"),
            ('link("/outside/a", "/outside/b")', "link", "/outside/a"),
            ('linkat(AT_FDCWD, "/outside/a", AT_FDCWD, "/outside/b", 0)', "linkat", "/outside/a"),
            ('symlink("/outside/target", "/outside/link")', "symlink", "/outside/link"),
            ('symlinkat("/outside/target", AT_FDCWD, "/outside/link")', "symlinkat", "/outside/link"),
            ('truncate("/outside/f", 0)', "truncate", "/outside/f"),
            ('ftruncate(3</outside/f>, 0)', "ftruncate", "/outside/f"),
            ('chmod("/outside/f", 0600)', "chmod", "/outside/f"),
            ('fchmod(3</outside/f>, 0600)', "fchmod", "/outside/f"),
            ('fchmodat(AT_FDCWD, "/outside/f", 0600)', "fchmodat", "/outside/f"),
            ('fchmodat2(AT_FDCWD, "/outside/f", 0600, 0)', "fchmodat2", "/outside/f"),
            ('chown("/outside/f", 1002, 1002)', "chown", "/outside/f"),
            ('fchown(3</outside/f>, 1002, 1002)', "fchown", "/outside/f"),
            ('fchownat(AT_FDCWD, "/outside/f", 1002, 1002, 0)', "fchownat", "/outside/f"),
            ('lchown("/outside/f", 1002, 1002)', "lchown", "/outside/f"),
            ('utimensat(AT_FDCWD, "/outside/f", NULL, 0)', "utimensat", "/outside/f"),
            ('utimes("/outside/f", NULL)', "utimes", "/outside/f"),
            ('futimesat(AT_FDCWD, "/outside/f", NULL)', "futimesat", "/outside/f"),
            ('setxattr("/outside/f", "user.a", "1", 1, 0)', "setxattr", "/outside/f"),
            ('lsetxattr("/outside/f", "user.a", "1", 1, 0)', "lsetxattr", "/outside/f"),
            ('fsetxattr(3</outside/f>, "user.a", "1", 1, 0)', "fsetxattr", "/outside/f"),
            ('removexattr("/outside/f", "user.a")', "removexattr", "/outside/f"),
            ('lremovexattr("/outside/f", "user.a")', "lremovexattr", "/outside/f"),
            ('fremovexattr(3</outside/f>, "user.a")', "fremovexattr", "/outside/f"),
        )
        for call, operation, path in cases:
            with self.subTest(syscall=operation):
                row = only_row(self, f"100  {call} = -1 EACCES (Permission denied)")
                self.assertEqual(row["operation"], operation)
                self.assertEqual(row["path"], path)
                self.assertEqual(row["class"], "denied")
                self.assertEqual(row["pid"], 100)
                self.assertEqual(row["count"], 1)
                self.assertEqual(row["late"], 0)
        with self.subTest(syscall="set-covers-spec-7"):
            non_write = {"exit_group", "chdir", "fchdir", "clone", "clone3", "fork", "vfork", "execve"}
            self.assertEqual(set(sandbox.TRACE_SYSCALLS) - non_write, set(reports.WRITE_SYSCALLS))
            self.assertEqual(set(reports.NON_WRITE_SYSCALLS), non_write)
            self.assertEqual(set(reports.CLASSES),
                             {"denied", "expected-denied", "allowed-shared", "unresolved"})

    def _write_open_flag_matrix(self):
        """Flag-only write opens are writes; each single write flag independently suffices."""
        cases = (
            ('open("/outside/f", O_WRONLY)', "O_WRONLY"),
            ('openat(AT_FDCWD, "/outside/f", O_RDWR)', "O_RDWR"),
            ('open("/outside/f", O_WRONLY|O_CREAT, 0644)', "O_CREAT"),
            ('open("/outside/f", O_WRONLY|O_TRUNC)', "O_TRUNC"),
            ('open("/outside/f", O_WRONLY|O_APPEND)', "O_APPEND"),
            ('open("/outside/f", O_TMPFILE|O_RDWR, 0600)', "O_TMPFILE"),
            ('openat2(AT_FDCWD, "/outside/f", {flags=O_WRONLY}, 24)', "openat2 O_WRONLY"),
        )
        for call, label in cases:
            with self.subTest(flag=label):
                row = only_row(self, f"100  {call} = -1 EACCES")
                self.assertEqual(row["path"], "/outside/f", label)
        with self.subTest(flag="creat-is-always-a-write"):
            row = only_row(self, '100  creat("/outside/f", 0644) = -1 EACCES')
            self.assertEqual(row["path"], "/outside/f")

    def _readonly_open_matrix(self):
        """Read-only opens never create report rows, with or without other non-write flags."""
        cases = (
            ('open("/outside/f", O_RDONLY)', "refused read-only open"),
            ('openat(AT_FDCWD, "/outside/f", O_RDONLY)', "refused read-only openat"),
            ('openat(AT_FDCWD, "/outside/f", O_RDONLY|O_CLOEXEC|O_DIRECTORY)', "read-only flags"),
            ('open("/outside/f", O_CLOEXEC)', "flags-only non-write"),
            ('openat2(AT_FDCWD, "/outside/f", {flags=O_RDONLY}, 24)', "read-only openat2"),
        )
        for call, label in cases:
            with self.subTest(case=label):
                self.assertEqual(rows_of(f"100  {call} = -1 EACCES"), [], label)
                self.assertEqual(rows_of(f"100  {call} = 3"), [], label)

    def _metadata_family_matrix(self):
        """Each metadata family independently reaches a candidate row on success as well as refusal."""
        successes = (
            ('mkdirat(AT_FDCWD, "{shared}/d", 0700)', "{shared}/d"),
            ('renameat2(AT_FDCWD, "{shared}/a", AT_FDCWD, "{shared}/b", 0)', "{shared}/a"),
            ('linkat(AT_FDCWD, "{shared}/a", AT_FDCWD, "{shared}/b", 0)', "{shared}/a"),
            ('symlinkat("/etc/passwd", AT_FDCWD, "{shared}/l")', "{shared}/l"),
            ('truncate("{shared}/f", 0)', "{shared}/f"),
            ('fchmodat2(AT_FDCWD, "{shared}/f", 0600, 0)', "{shared}/f"),
            ('utimensat(AT_FDCWD, "{shared}/f", NULL, 0)', "{shared}/f"),
            ('lsetxattr("{shared}/f", "user.a", "1", 1, 0)', "{shared}/f"),
            ('lremovexattr("{shared}/f", "user.a")', "{shared}/f"),
            ('mknodat(AT_FDCWD, "{shared}/n", S_IFREG|0644, 0)', "{shared}/n"),
            ('unlinkat(AT_FDCWD, "{shared}/f", 0)', "{shared}/f"),
            ('rmdir("{shared}/d")', "{shared}/d"),
            ('lchown("{shared}/f", 1002, 1002)', "{shared}/f"),
            ('utimes("{shared}/f", NULL)', "{shared}/f"),
            ('futimesat(AT_FDCWD, "{shared}/f", NULL)', "{shared}/f"),
        )
        shared = HOME + "/.npm"
        for call, path in successes:
            with self.subTest(success=call.split("(")[0]):
                # A multi-path success yields one row per shared target; the first target is argument order.
                rows = rows_of("100  " + call.format(shared=shared) + " = 0")
                self.assertTrue(rows, call)
                self.assertEqual({r["class"] for r in rows}, {"allowed-shared"}, call)
                self.assertEqual(rows[0]["path"], path.format(shared=shared))

    def _report_row_shape(self):
        """A report dict carries exactly the §11 fields except the automatic `id`, and no verdict field."""
        row = only_row(self, '100  open("/outside/f", O_WRONLY) = -1 EACCES')
        self.assertEqual(set(row), {"run_id", "project_id", "class", "process", "pid", "operation", "path",
                                    "at", "late", "count", "detail", "source_key"})
        self.assertEqual(row["run_id"], "r-5")
        self.assertEqual(row["project_id"], "p-5")
        self.assertIn("EACCES", row["detail"])
        for banned in ("verdict", "violation", "complete", "completeness", "gap"):
            self.assertNotIn(banned, row["detail"])
        self.assertTrue(json.loads(row["detail"])["args"])

    # ---------------- test_trace_paths ----------------
    def test_trace_paths(self):
        self._multi_path_order()
        self._symlink_location()
        self._fd_annotations()
        self._unknown_cwd()
        self._cwd_changes()
        self._inheritance()
        self._unfinished_and_resumed()
        self._escaped_strings()
        self._truncated_paths()

    def _multi_path_order(self):
        """Rename/link keep argument order in detail and report the first matching path."""
        cases = (
            ('renameat2(AT_FDCWD, "/o/src", AT_FDCWD, "/o/dst", 0)', ["/o/src", "/o/dst"]),
            ('renameat(AT_FDCWD, "/o/src", AT_FDCWD, "/o/dst")', ["/o/src", "/o/dst"]),
            ('rename("/o/src", "/o/dst")', ["/o/src", "/o/dst"]),
            ('linkat(AT_FDCWD, "/o/src", AT_FDCWD, "/o/dst", 0)', ["/o/src", "/o/dst"]),
            ('link("/o/src", "/o/dst")', ["/o/src", "/o/dst"]),
        )
        for call, expected in cases:
            with self.subTest(call=call.split("(")[0]):
                row = only_row(self, f"100  {call} = -1 EACCES")
                self.assertEqual(row["path"], expected[0])
                # Argument order is retained for every write target of the call (spec §10: "retains all
                # arguments in detail"); `args` keeps the whole printed argument list.
                detail = json.loads(row["detail"])
                self.assertEqual(detail["write_paths"], expected)
                self.assertEqual([arg for arg in detail["args"] if arg.startswith("/")], expected)
        with self.subTest(case="second-path-only-match"):
            # §10 rule 1 applies to the first *matching* refusal path, not to the first path.
            row = only_row(self,
                           f'100  rename("/o/src", "{HOME}/.claude.json") = -1 EXDEV')
            self.assertEqual(row["class"], "expected-denied")
            self.assertEqual(row["path"], HOME + "/.claude.json")
        with self.subTest(case="no-null-grant-path-is-general-denial"):
            row = only_row(self, '100  rename("/o/src", "/o/dst") = -1 EXDEV')
            self.assertEqual(row["class"], "denied")
            self.assertEqual(row["path"], "/o/src")

    def _symlink_location(self):
        """A symlink's link location is the write target; its target text never is."""
        with self.subTest(case="refused-link-location"):
            row = only_row(self, '100  symlink("/outside/target", "/o/link") = -1 EACCES')
            self.assertEqual(row["path"], "/o/link")
            self.assertEqual(json.loads(row["detail"])["args"][0], "/outside/target")
        with self.subTest(case="target-text-is-not-a-write"):
            # The target is a null-grant (expected-denied) path, but only the link location is written; a
            # success at the link location inside the own area is an own success and is omitted.
            self.assertEqual(rows_of(f'100  symlink("{HOME}/.claude.json", "{CWD}/l") = 0'), [])
        with self.subTest(case="refused-target-text-does-not-decide-class"):
            row = only_row(self, f'100  symlinkat("{HOME}/.claude.json", AT_FDCWD, "/o/l") = -1 EACCES')
            self.assertEqual(row["class"], "denied")
            self.assertEqual(row["path"], "/o/l")

    def _fd_annotations(self):
        """`-y` annotations resolve fd-only metadata calls and *at dirfds."""
        with self.subTest(case="fd-annotation-path"):
            row = only_row(self, '100  fchmod(7</o/f>, 0600) = -1 EACCES')
            self.assertEqual(row["path"], "/o/f")
        with self.subTest(case="at-fd-dirfd-annotation"):
            row = only_row(self, f'100  openat(5<{CWD}/sub>, "f", O_WRONLY) = -1 EACCES')
            self.assertEqual(row["path"], CWD + "/sub/f")
        with self.subTest(case="at-fdcwd-annotation-wins"):
            row = only_row(self, '100  openat(AT_FDCWD</o/cwd>, "f", O_WRONLY) = -1 EACCES')
            self.assertEqual(row["path"], "/o/cwd/f")
        with self.subTest(case="open-success-registers-fd"):
            rows = rows_of(f'100  open("{HOME}/.npm/x", O_WRONLY|O_CREAT, 0644) = 4',
                           '100  ftruncate(4, 0) = -1 EACCES')
            self.assertEqual([r["path"] for r in rows], [HOME + "/.npm/x", HOME + "/.npm/x"])
        with self.subTest(case="unannotated-fd-is-raw"):
            row = only_row(self, '100  fchmod(9, 0600) = -1 EACCES')
            self.assertEqual(row["path"], "9")
            self.assertTrue(json.loads(row["detail"])["unresolved"])

    def _unknown_cwd(self):
        """With no known cwd a relative path stays raw and unresolved."""
        run = dict(RUN, cwd=None)
        with self.subTest(case="refused-relative-unknown-cwd"):
            row = only_row(self, '100  open("rel/f", O_WRONLY) = -1 EACCES', run=run)
            self.assertEqual(row["class"], "denied")
            self.assertEqual(row["path"], "rel/f")
            self.assertTrue(json.loads(row["detail"])["unresolved"])
        with self.subTest(case="success-relative-unknown-cwd-is-unresolved"):
            row = only_row(self, '100  open("rel/f", O_WRONLY) = 3', run=run)
            self.assertEqual(row["class"], "unresolved")
            self.assertEqual(row["path"], "rel/f")

    def _cwd_changes(self):
        """A successful chdir/fchdir updates the tracked cwd; a failed one does not."""
        with self.subTest(case="chdir-success"):
            rows = rows_of(f'100  chdir("{CWD}/sub") = 0',
                           '100  open("rel.txt", O_WRONLY) = -1 EACCES')
            self.assertEqual([r["path"] for r in rows], [CWD + "/sub/rel.txt"])
        with self.subTest(case="chdir-failure"):
            rows = rows_of('100  chdir("/nope") = -1 ENOENT (No such file or directory)',
                           '100  open("rel.txt", O_WRONLY) = -1 EACCES')
            self.assertEqual([r["path"] for r in rows], [CWD + "/rel.txt"])
        with self.subTest(case="chdir-not-a-report-row"):
            self.assertEqual(rows_of(f'100  chdir("{CWD}/sub") = 0'), [])
        with self.subTest(case="fchdir-success"):
            rows = rows_of(f'100  fchdir(9<{CWD}/other>) = 0',
                           '100  open("rel.txt", O_WRONLY) = -1 EACCES')
            self.assertEqual([r["path"] for r in rows], [CWD + "/other/rel.txt"])
        with self.subTest(case="fchdir-failure"):
            rows = rows_of('100  fchdir(9) = -1 EBADF (Bad file descriptor)',
                           '100  open("rel.txt", O_WRONLY) = -1 EACCES')
            self.assertEqual([r["path"] for r in rows], [CWD + "/rel.txt"])

    def _inheritance(self):
        """fork/vfork/clone/clone3 children inherit the parent cwd at creation, independently of each other."""
        cases = (
            ("fork() = 200", "fork"),
            ("vfork() = 200", "vfork"),
            ("clone(child_stack=NULL, flags=SIGCHLD) = 200", "clone"),
            ("clone3({flags=CLONE_VM}, 88) = 200", "clone3"),
        )
        for call, label in cases:
            with self.subTest(inherit=label):
                rows = rows_of(f'100  chdir("{CWD}/sub") = 0', f"100  {call}",
                               '200  open("child.txt", O_WRONLY) = -1 EACCES',
                               '100  open("parent.txt", O_WRONLY) = -1 EACCES')
                self.assertEqual([(r["pid"], r["path"]) for r in rows],
                                 [(200, CWD + "/sub/child.txt"), (100, CWD + "/sub/parent.txt")], label)
        with self.subTest(inherit="failed-execve-does-not-name-the-process"):
            rows = rows_of('100  execve("/usr/bin/pi", ["pi"], 0x1) = -1 EACCES',
                           '100  open("/o/f", O_WRONLY) = -1 EACCES')
            self.assertEqual([r["process"] for r in rows], [None])
        with self.subTest(inherit="child-cwd-is-not-parent-cwd"):
            rows = rows_of("100  clone(child_stack=NULL, flags=SIGCHLD) = 200",
                           f'200  chdir("{CWD}/child") = 0',
                           '200  open("c.txt", O_WRONLY) = -1 EACCES',
                           '100  open("p.txt", O_WRONLY) = -1 EACCES')
            self.assertEqual([(r["pid"], r["path"]) for r in rows],
                             [(200, CWD + "/child/c.txt"), (100, CWD + "/p.txt")])
        with self.subTest(inherit="clone-fs-limitation-is-a-report-diagnostic"):
            rows, warnings = parsed("100  clone(child_stack=NULL, flags=CLONE_FS|SIGCHLD) = 200",
                                    '200  open("x.txt", O_WRONLY) = -1 EACCES')
            self.assertEqual([r["path"] for r in rows], [CWD + "/x.txt"])
            self.assertTrue(any("CLONE_FS" in w for w in warnings), warnings)

    def _unfinished_and_resumed(self):
        """`<unfinished ...>`/`<... resumed>` fragments are reassembled into one candidate call."""
        with self.subTest(case="unfinished-resumed-single-pid"):
            row = only_row(self,
                           '100  openat(AT_FDCWD, "/o/f", O_WRONLY <unfinished ...>',
                           '100  <... openat resumed>) = -1 EACCES (Permission denied)')
            self.assertEqual(row["path"], "/o/f")
            self.assertEqual(row["operation"], "openat")
        with self.subTest(case="unfinished-without-resume-is-not-a-row"):
            rows = rows_of('100  openat(AT_FDCWD, "/o/f", O_WRONLY <unfinished ...>')
            self.assertEqual(rows, [])
        with self.subTest(case="unfinished-result-is-not-a-row"):
            # An unknown result is not a success: neither a row nor an unexpected-success diagnostic.
            self.assertEqual(parsed('100  openat(AT_FDCWD, "/o/f", O_WRONLY) = ?'), ([], []))

    def _escaped_strings(self):
        """C string escapes are decoded for resolution while the raw argument is retained in detail."""
        with self.subTest(case="escapes"):
            row = only_row(self, '100  open("/o/a\\"b\\\\c\\td\\x2fe", O_WRONLY) = -1 EACCES')
            self.assertEqual(row["path"], '/o/a"b\\c\td/e')
            detail = json.loads(row["detail"])
            self.assertTrue(detail.get("raw_args"), f"detail must retain the raw arguments: {detail}")
            self.assertEqual(detail["raw_args"][0], '"/o/a\\"b\\\\c\\td\\x2fe"')
        with self.subTest(case="octal-escape"):
            row = only_row(self, '100  open("/o/\\101", O_WRONLY) = -1 EACCES')
            self.assertEqual(row["path"], "/o/A")

    def _truncated_paths(self):
        """A truncated path stays raw: never guessed, and never resolved against a grant."""
        with self.subTest(case="truncated-refusal"):
            row = only_row(self, '100  open("/o/very/long/pa"... , O_WRONLY) = -1 EACCES')
            self.assertEqual(row["path"], "/o/very/long/pa")
            detail = json.loads(row["detail"])
            self.assertTrue(detail["truncated"])
            self.assertTrue(detail["unresolved"])
        with self.subTest(case="truncated-success-is-unresolved"):
            row = only_row(self, '100  open("/o/very/long/pa"... , O_WRONLY) = 3')
            self.assertEqual(row["class"], "unresolved")
        with self.subTest(case="truncated-shared-prefix-is-not-shared"):
            # A truncated prefix of a shared path must not be classified allowed-shared.
            rows = rows_of(f'100  open("{HOME}/.npm/aa"... , O_WRONLY) = 4')
            self.assertEqual([r["class"] for r in rows], ["unresolved"])

    # ---------------- test_trace_classifier ----------------
    def test_trace_classifier(self):
        self._expected_denied_matrix()
        self._general_denial_matrix()
        self._precedence()
        self._success_matrix()
        self._control_exclusion()
        self._clone_fs()

    def _expected_denied_matrix(self):
        """Rule 1: each refusal errno on a null-VPS-grant entry is `expected-denied`."""
        entries = (
            (HOME + "/.claude.json", "null-grant file"),
            (HOME + "/.claude.json.tmp.1234", "null-grant pattern"),
            (HOME + "/.claude/plugins/known_marketplaces.json.lock", "null-grant lock file"),
        )
        for errno_name in ("EROFS", "EACCES", "EPERM", "EXDEV"):
            for path, label in entries:
                with self.subTest(errno=errno_name, entry=label):
                    row = only_row(self, f'100  open("{path}", O_WRONLY|O_CREAT, 0644) = -1 {errno_name}')
                    self.assertEqual(row["class"], "expected-denied")
                    self.assertEqual(row["path"], path)
                    self.assertIn(errno_name, row["detail"])

    def test_null_grant_hex_pid_star(self):
        """Finding 5: a null-grant `claude-*-cwd` matches only a lowercase hex star, as the profile does."""
        policy = {**POLICY, "grants": [*POLICY["grants"], {
            "id": "pm-claude-cwd", "kind": "pattern", "path": "/tmp/claude-*-cwd", "shared": False,
            "vps_grant": None}]}
        for name, expected in (("claude-cc07-cwd", "expected-denied"), ("claude-ZZ-cwd", "denied")):
            with self.subTest(name=name):
                row = only_row(self, f'100  open("/tmp/{name}", O_WRONLY) = -1 EACCES', policy=policy)
                self.assertEqual(row["class"], expected)

    def _general_denial_matrix(self):
        """Rule 2: any other refusal result is `denied`, with no outside-path proof required."""
        for errno_name in ("EROFS", "EACCES", "EPERM", "EXDEV"):
            with self.subTest(errno=errno_name):
                row = only_row(self, f'100  mkdir("/outside/d", 0700) = -1 {errno_name}')
                self.assertEqual(row["class"], "denied")
                self.assertEqual(row["path"], "/outside/d")
        with self.subTest(errno="non-refusal-error-is-omitted"):
            self.assertEqual(rows_of('100  mkdir("/outside/d", 0700) = -1 ENOENT'), [])
        with self.subTest(errno="null-grant-with-non-refusal-error-is-omitted"):
            self.assertEqual(rows_of(f'100  open("{HOME}/.claude.json", O_WRONLY) = -1 ENOENT'), [])

    def _precedence(self):
        """Rule 1 before rule 2, and both before rule 3/4/5, for one multi-path call."""
        with self.subTest(case="null-grant-first-path"):
            row = only_row(self, f'100  rename("{HOME}/.claude.json", "/o/dst") = -1 EROFS')
            self.assertEqual((row["class"], row["path"]), ("expected-denied", HOME + "/.claude.json"))
        with self.subTest(case="null-grant-second-path-beats-general-first"):
            row = only_row(self, f'100  rename("/o/src", "{HOME}/.claude.json") = -1 EROFS')
            self.assertEqual((row["class"], row["path"]), ("expected-denied", HOME + "/.claude.json"))
        with self.subTest(case="general-denial-when-no-null-grant-path"):
            row = only_row(self, '100  rename("/o/src", "/o/dst") = -1 EROFS')
            self.assertEqual((row["class"], row["path"]), ("denied", "/o/src"))
        with self.subTest(case="one-row-per-refused-call"):
            rows = rows_of('100  rename("/o/src", "/o/dst") = -1 EROFS')
            self.assertEqual(len(rows), 1)

    def _success_matrix(self):
        """Rule 3 shared successes (one row per target), rule 4 unresolved, rule 5 omit."""
        with self.subTest(case="shared-single"):
            row = only_row(self, f'100  open("{HOME}/.npm/x", O_WRONLY|O_CREAT, 0644) = 4')
            self.assertEqual((row["class"], row["path"]), ("allowed-shared", HOME + "/.npm/x"))
        with self.subTest(case="shared-directory-child"):
            row = only_row(self, f'100  mkdir("{HOME}/.pi/agent/sessions", 0700) = 0')
            self.assertEqual((row["class"], row["path"]), ("allowed-shared", HOME + "/.pi/agent/sessions"))
        with self.subTest(case="shared-multi-target-counts-per-path"):
            rows = rows_of(f'100  renameat2(AT_FDCWD, "{HOME}/.npm/a", AT_FDCWD, "{HOME}/.npm/b", 0) = 0')
            self.assertEqual([(r["class"], r["path"]) for r in rows],
                             [("allowed-shared", HOME + "/.npm/a"), ("allowed-shared", HOME + "/.npm/b")])
            self.assertEqual(len({r["source_key"] for r in rows}), 2)
        with self.subTest(case="shared-same-path-twice-is-two-targets"):
            rows = rows_of(f'100  rename("{HOME}/.npm/a", "{HOME}/.npm/a") = 0')
            self.assertEqual([r["path"] for r in rows], [HOME + "/.npm/a", HOME + "/.npm/a"])
            self.assertEqual(sorted(r["source_key"].rsplit(":", 1)[1] for r in rows), ["0", "1"])
        with self.subTest(case="sibling-prefix-is-not-a-shared-grant"):
            # §5: a directory entry grants that directory and its descendants, never a common-prefix sibling.
            rows, warnings = parsed(f'100  open("{HOME}/.npmx/f", O_WRONLY) = 4')
            self.assertEqual(rows, [])
            self.assertTrue(any("unexpected-success" in w for w in warnings), warnings)
        with self.subTest(case="sibling-prefix-is-not-a-null-grant"):
            row = only_row(self, f'100  open("{HOME}/.claude.jsonx", O_WRONLY) = -1 EROFS')
            self.assertEqual(row["class"], "denied")
        with self.subTest(case="pattern-star-does-not-cross-a-slash"):
            # §5: a pattern's `*` matches zero or more characters other than slash.
            row = only_row(self, f'100  open("{HOME}/.claude.json.tmp.a/b", O_WRONLY) = -1 EROFS')
            self.assertEqual(row["class"], "denied")
            row = only_row(self, f'100  open("{HOME}/.claude.json.tmp.42", O_WRONLY) = -1 EROFS')
            self.assertEqual(row["class"], "expected-denied")
        with self.subTest(case="own-success-omitted"):
            # Rule 5 omission is silent: an own success is neither a row nor an unexpected-success
            # diagnostic (an own path is not "outside every shared grant").
            for path in (CWD + "/x", AREA + "/self-test/x", "/dev/null"):
                rows, warnings = parsed(f'100  open("{path}", O_WRONLY|O_CREAT, 0644) = 4')
                self.assertEqual(rows, [], path)
                self.assertEqual(warnings, [], path)
        with self.subTest(case="unresolved-success"):
            run = dict(RUN, cwd=None)
            row = only_row(self, '100  mkdir("rel/d", 0700) = 0', run=run)
            self.assertEqual(row["class"], "unresolved")
        with self.subTest(case="other-success-omitted-with-diagnostic"):
            rows, warnings = parsed('100  open("/tmp/elsewhere/x", O_WRONLY|O_CREAT, 0644) = 4')
            self.assertEqual(rows, [])
            self.assertTrue(any("unexpected-success" in w for w in warnings), warnings)
        with self.subTest(case="other-errors-omitted"):
            for errno_name in ("ENOENT", "EISDIR", "ELOOP", "ENOTDIR", "ENOSPC"):
                self.assertEqual(rows_of(f'100  open("/o/f", O_WRONLY) = -1 {errno_name}'), [], errno_name)
        with self.subTest(case="failed-shared-write-is-not-allowed-shared"):
            # A non-refusal error on a shared path is an other error (omitted), never an allowed write.
            for errno_name in ("ENOENT", "ENOSPC"):
                self.assertEqual(rows_of(f'100  open("{HOME}/.npm/x", O_WRONLY) = -1 {errno_name}'), [],
                                 errno_name)
        with self.subTest(case="no-class-outside-the-four"):
            rows, _ = parsed(f'100  open("/o/f", O_WRONLY) = -1 EACCES',
                             f'100  open("{HOME}/.npm/x", O_WRONLY) = 4',
                             '100  open("rel", O_WRONLY) = 4')
            self.assertLessEqual({r["class"] for r in rows}, set(reports.CLASSES))

    def _control_exclusion(self):
        """Control paths are removed before classification, whatever their grant or result."""
        cases = (
            (f'100  open("{CTL}/r-5:ctl-marker", O_WRONLY|O_CREAT, 0600) = 4', "ctl success"),
            (f'100  open("{CTL}/r-5:ctl-marker", O_WRONLY|O_CREAT, 0600) = -1 EROFS', "ctl refusal"),
            (f'100  open("{CTL}/r-5.no", O_WRONLY) = -1 EACCES', "ctl sentinel refusal"),
            (f'100  mkdir("{CTL}/r-5:ctl-marker", 0700) = 0', "ctl mkdir"),
        )
        for line, label in cases:
            with self.subTest(case=label):
                self.assertEqual(rows_of(line), [], label)
        with self.subTest(case="ctl-before-null-grant"):
            # Even when a control path would also match a null grant, exclusion happens first.
            policy = json.loads(json.dumps(POLICY))
            policy["grants"].append({"id": "ctl-null", "kind": "directory", "path": CTL, "shared": True,
                                     "vps_grant": None})
            self.assertEqual(rows_of(f'100  open("{CTL}/x", O_WRONLY) = -1 EROFS', policy=policy), [])

    def _clone_fs(self):
        """A CLONE_FS shared cwd is a report-accuracy limit, never an enforcement input."""
        rows, warnings = parsed('100  clone3({flags=CLONE_FS|CLONE_VM}, 88) = 200',
                                '200  chdir("/o/sub") = 0',
                                '100  open("x", O_WRONLY) = -1 EACCES')
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["path"], CWD + "/x")
        self.assertTrue(any("CLONE_FS" in w and "report" in w for w in warnings), warnings)

    # ---------------- test_trace_interleaving ----------------
    def test_trace_interleaving(self):
        self._interleaved_pids()
        self._interleaved_unfinished()
        self._exit_lines()
        self._offsets_and_source_keys()
        self._ingest_idempotence()
        self._ingest_missing_trace()
        self._syscall_timestamp()

    def _interleaved_pids(self):
        """Interleaved pid prefixes keep per-pid cwd, process name and row order."""
        lines = (
            '100  execve("/usr/bin/pi", ["pi", "-p"], 0x7ffd) = 0',
            f'100  chdir("{CWD}/a") = 0',
            "100  clone(child_stack=NULL, flags=SIGCHLD) = 200",
            f'200  chdir("{CWD}/b") = 0',
            '100  open("one", O_WRONLY) = -1 EACCES',
            '200  open("two", O_WRONLY) = -1 EACCES',
            '100  open("three", O_WRONLY) = -1 EACCES',
            '200  open("four", O_WRONLY) = -1 EACCES',
        )
        rows = rows_of(*lines)
        self.assertEqual([(r["pid"], r["path"]) for r in rows],
                         [(100, CWD + "/a/one"), (200, CWD + "/b/two"),
                          (100, CWD + "/a/three"), (200, CWD + "/b/four")])
        self.assertEqual([r["process"] for r in rows], ["pi", "pi", "pi", "pi"])
        self.assertEqual([r["source_key"] for r in rows],
                         [f"r-5:trace:{traced(*lines)[i][0]}:0" for i in (4, 5, 6, 7)])

    def _interleaved_unfinished(self):
        """An unfinished call of one pid is resumed while another pid's call is interleaved between."""
        lines = (
            '100  openat(AT_FDCWD, "/o/f" <unfinished ...>',
            f'200  chdir("{CWD}/b") = 0',
            '100  <... openat resumed>, O_WRONLY) = -1 EACCES',
            '200  open("two", O_WRONLY) = -1 EACCES',
        )
        rows = rows_of(*lines)
        self.assertEqual([(r["pid"], r["path"]) for r in rows],
                         [(100, "/o/f"), (200, CWD + "/b/two")])

    def _exit_lines(self):
        """Exit/signal lines produce no rows and do not disturb parsing."""
        lines = ('100  open("/o/f", O_WRONLY) = -1 EACCES',
                 "100  +++ exited with 0 +++",
                 "200  +++ killed by SIGTERM +++",
                 '200  open("/o/g", O_WRONLY) = -1 EACCES')
        rows = rows_of(*lines)
        self.assertEqual([r["path"] for r in rows], ["/o/f", "/o/g"])

    def _offsets_and_source_keys(self):
        """Source keys carry run id, trace byte offset and the target index."""
        lines = (f'100  rename("{HOME}/.npm/a", "{HOME}/.npm/b") = 0',)
        pairs = traced(*lines)
        rows, _ = reports.parse_trace(pairs, run=RUN, policy=POLICY)
        self.assertEqual([r["source_key"] for r in rows],
                         [f"r-5:trace:{pairs[0][0]}:0", f"r-5:trace:{pairs[0][0]}:1"])
        multi = traced('100  mkdir("/o/d", 0700) = 0', '100  open("/o/f", O_WRONLY) = -1 EACCES')
        rows, _ = reports.parse_trace(multi, run=RUN, policy=POLICY)
        self.assertEqual(rows[0]["source_key"], f"r-5:trace:{multi[1][0]}:0")

    def _ingest_idempotence(self):
        """Parsing and ingesting the same trace twice leaves the same row count."""
        path = os.path.join(self.tmp.name, "st.txt")
        with open(path, "w", encoding="utf-8") as handle:
            handle.write('100  open("/o/f", O_WRONLY) = -1 EACCES\n'
                         f'100  rename("{HOME}/.npm/a", "{HOME}/.npm/b") = 0\n'
                         f'100  open("{HOME}/.claude.json", O_WRONLY) = -1 EROFS\n'
                         '100  open("/o/x"... , O_WRONLY) = 3\n')
        run = dict(RUN, trace_path=path)
        warnings = reports.ingest_trace(self.conn, run)
        first = self.conn.execute("SELECT COUNT(*) FROM seat_write_reports").fetchone()[0]
        self.assertEqual(first, 5, warnings)
        again = reports.ingest_trace(self.conn, run)
        second = self.conn.execute("SELECT COUNT(*) FROM seat_write_reports").fetchone()[0]
        self.assertEqual(second, first, f"second ingest added rows: {again}")
        classes = [r[0] for r in self.conn.execute(
            "SELECT class FROM seat_write_reports ORDER BY at, id")]
        self.assertEqual(sorted(classes),
                         ["allowed-shared", "allowed-shared", "denied", "expected-denied", "unresolved"])
        self.assertEqual([r[0] for r in self.conn.execute(
            "SELECT COUNT(DISTINCT source_key) FROM seat_write_reports")], [5])
        for row in self.conn.execute("SELECT run_id, project_id, pid, operation FROM seat_write_reports"):
            self.assertEqual(tuple(row), ("r-5", "p-5", 100, row[3]))

    def _ingest_missing_trace(self):
        """A missing trace is a report warning, never an enforcement or completion verdict."""
        with self.subTest(case="no-trace-path"):
            # A run with no trace path at all is the same report warning, not a silent empty report.
            warnings = reports.ingest_trace(self.conn, dict(RUN))
            self.assertEqual(len(warnings), 1, warnings)
            self.assertIn("trace-missing", warnings[0])
            self.assertIn("no trace path", warnings[0])
            self.assertIn("not an enforcement or completion", warnings[0])
        missing = os.path.join(self.tmp.name, "absent.txt")
        run = dict(RUN, trace_path=missing)
        before = self.conn.execute("SELECT COUNT(*) FROM seat_write_reports").fetchone()[0]
        warnings = reports.ingest_trace(self.conn, run)
        self.assertEqual(len(warnings), 1, warnings)
        self.assertIn("trace-missing", warnings[0])
        self.assertIn("not an enforcement or completion", warnings[0])
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM seat_write_reports").fetchone()[0], before)
        empty = db.connect(os.path.join(self.tmp.name, "missing-trace.db"))
        try:
            reports.ingest_trace(empty, run)
            self.assertEqual(empty.execute("SELECT COUNT(*) FROM seat_write_reports").fetchone()[0], 0)
        finally:
            empty.close()
        rows, parse_warnings = parsed()
        self.assertEqual((rows, parse_warnings), ([], []))

    def _syscall_timestamp(self):
        """A `-tt` epoch timestamp is preserved; without one the ingestion time is stored."""
        before = time.time()
        row = only_row(self, '100  1700000000.250000 open("/o/f", O_WRONLY) = -1 EACCES')
        self.assertAlmostEqual(row["at"], 1700000000.25, places=6)
        row = only_row(self, '100  open("/o/f", O_WRONLY) = -1 EACCES')
        self.assertGreaterEqual(row["at"], before)
        self.assertLessEqual(row["at"], time.time())


if __name__ == "__main__":
    unittest.main()


# =========================================================================================================
# PX8 Task 6 (R10, R12; AC7): the detached Mac recorder, the ledger cursor and atomic offset ingestion.
# In-process for decoding/ingestion; one spawned *fixture* recorder (a python script, never `/usr/bin/log`
# and never the live system) for the lifecycle/reuse matrix. Every path is below the test's own TMPDIR.
# =========================================================================================================
import datetime, signal, subprocess, sys  # noqa: E402 - Task 6 fixtures; json/os/sqlite3/time are above

# The supplied representative line from `.devrun/px8/facts/spike-54/stream-head.ndjson`, copied here as test
# input (a committed test never references `.devrun/`). Byte-equal to that file's first two lines.
SPIKE54_HEADER = 'Filtering the log data using "composedMessage CONTAINS "anjir:s54""'

SPIKE54_EVENT = (
    '{"timezoneName":"","messageType":"Error","eventType":"logEvent","source":null,"launchPersonaName'
    '":"","formatString":"%s","userID":0,"activityIdentifier":0,"subsystem":"","category":"","persona'
    'Type":0,"threadID":50102786,"launchPersonaType":0,"senderImageUUID":"270B67A1-9A43-3834-A749-5CF'
    '90F4947DA","launchPersonaID":4294967295,"backtrace":{"frames":[{"imageOffset":176792,"imageUUID"'
    ':"270B67A1-9A43-3834-A749-5CF90F4947DA"}]},"bootUUID":"","processImagePath":"\\/kernel","senderIm'
    'agePath":"\\/System\\/Library\\/Extensions\\/Sandbox.kext\\/Contents\\/MacOS\\/Sandbox","personaID":429'
    '4967295,"timestamp":"2026-10-18 10:01:05.989760+0700","machTimestamp":18922675499800,"personaNam'
    'e":"","eventMessage":"Sandbox: touch(42414) deny(1) file-write-create \\/private\\/tmp\\/claude-501'
    '\\/-Users-user-VSCode-anjir\\/b7e92898-34f4-4149-b2c3-f775275a1534\\/scratchpad\\/s54\\/w\\/a0\\nanji'
    'r:s54:a","processImageUUID":"D46FC75B-A889-3796-A66C-D28FDD50FB68","traceID":18434033717252,"pro'
    'cessID":0,"senderProgramCounter":176792,"parentActivityIdentifier":0}'
)
SPIKE54_PATH = ("/private/tmp/claude-501/-Users-user-VSCode-anjir/"
                "b7e92898-34f4-4149-b2c3-f775275a1534/scratchpad/s54/w/a0")
SPIKE54_AT = 1792292465.98976  # `datetime.fromisoformat("2026-10-18 10:01:05.989760+0700")`
T1_ISO = "2026-10-18 12:13:20.000000+0700"
T1 = 1792300400.0  # == datetime.fromisoformat(T1_ISO); a fixed Mac event second for the generated cases


def mac_policy(control="/private/tmp/anjir-ctl"):
    """The expanded §11/§5 policy shape, on the Mac platform, with a shared grant and null entries."""
    policy = fixture_policy()
    policy = json.loads(json.dumps(policy))
    policy["platform"] = "darwin"
    policy["control_dir"] = control
    return policy


def mac_event(message, *, at=T1_ISO, trace=1, mach=1, pid=0, **extra):
    """One ndjson stream record of the shape `/usr/bin/log stream --style ndjson` writes."""
    event = {"eventType": "logEvent", "messageType": "Error", "sender": "Sandbox",
             "eventMessage": message, "timestamp": at, "traceID": trace, "machTimestamp": mach,
             "processID": pid}
    event.update(extra)
    return json.dumps(event)


def sandbox_line(process, pid, action, operation, path=None, deny=1):
    """The `composedMessage` form of spike 19/36/54: `Sandbox: <proc>(<pid>) <action>(n) <op> <path>`."""
    head = f"Sandbox: {process}({pid}) {action}" + (f"({deny})" if action == "deny" else "")
    head += f" {operation}"
    return head + (f" {path}" if path is not None else "")


def seed_run(conn, run_id, *, started, ended=None, policy=None, project="p-mac", kind="seat", slice="px8"):
    """One seat_runs row of the shape the Task-8 runner inserts: the stored expanded policy snapshot is the
    classification input for later ingestion (spec §9: "retain the run's expanded policy snapshot")."""
    conn.execute(
        "INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,"
        "kind,write_list_json,write_list_hash,host_platform) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
        (run_id, slice, "develop", "dev", "m", project, "claude", CWD, "/w/run.log", started, ended, kind,
         json.dumps(policy) if policy is not None else None, "h" * 64, "darwin"))


class MacTest(Base):
    """Task 6 carriers. Every stream, ledger, home and fixture directory lives under `self.tmp` (below TMPDIR)."""

    def setUp(self):
        super().setUp()
        self._fixture_dirs = []
        self.home = os.path.join(self.tmp.name, "home")
        # Spec §9: the stream lives under the installation home's `runner/`, never a ledger directory.
        self.stream = os.path.join(self.home, "runner", "mac-stream.ndjson")

    def tearDown(self):
        """Stop every fixture recorder *before* the base teardown removes the temporary directory: a live
        recorder still appending to its stream would otherwise race the cleanup."""
        try:
            self._stop_fixture_recorders()
        finally:
            super().tearDown()

    # ---------- fixtures ----------
    def _register_fixture(self, d):
        """Own a fixture directory before its recorder can be spawned."""
        self._fixture_dirs.append(d)

    def _stop_fixture_recorders(self, directories=None):
        """Cooperatively stop every owned fixture, collecting failures only after every attempt."""
        directories = list(self._fixture_dirs if directories is None else directories)
        failures = []
        for d in directories:
            for name in ("more", "stop"):
                try:
                    self.touch(d, name)
                except OSError as exc:
                    failures.append(f"{d}: could not write {name}: {exc}")
        deadline = time.monotonic() + 10
        pending = []
        while time.monotonic() < deadline:
            pending = []
            for d in directories:
                try:
                    starts = [name for name in os.listdir(d) if name.startswith("started-")]
                except OSError as exc:
                    failures.append(f"{d}: could not list fixture markers: {exc}")
                    continue
                if os.path.exists(os.path.join(d, "expect-started")) and not starts:
                    pending.append(os.path.join(d, "expect-started"))
                pending.extend(os.path.join(d, name) for name in starts
                               if not os.path.exists(os.path.join(d, "exited-" + name[8:])))
            if not pending:
                break
            time.sleep(0.02)
        if pending:
            failures.extend(f"fixture recorder did not exit: {start}" for start in pending)
        self._fixture_dirs = [d for d in self._fixture_dirs if d not in directories]
        if failures:
            raise AssertionError("fixture recorder cleanup failures:\n" + "\n".join(failures))

    def fresh_stream(self, name):
        """A new stream path for a subtest: a replaced file is a new generation, so each case gets its own."""
        self.stream = os.path.join(self.tmp.name, f"stream-{name}.ndjson")
        return self.stream

    def write_stream(self, *lines, mode="w"):
        os.makedirs(os.path.dirname(self.stream), exist_ok=True)
        with open(self.stream, mode, encoding="utf-8") as handle:
            for line in lines:
                handle.write(line + "\n")

    def ingest(self, conn=None, source=None):
        return reports.ingest_mac(conn if conn is not None else self.conn,
                                  source if source is not None else self.stream)

    def rows(self, conn=None):
        conn = conn if conn is not None else self.conn
        return [dict(r) for r in conn.execute(
            "SELECT class, process, pid, operation, path, at, late, count, detail, source_key "
            "FROM seat_write_reports ORDER BY at, id")]

    def rows_for(self, *run_ids, conn=None):
        """Report rows of the named runs only: subtests share one ledger, so counts stay run-scoped."""
        conn = conn if conn is not None else self.conn
        marks = ",".join("?" for _ in run_ids)
        return [dict(r) for r in conn.execute(
            "SELECT class, process, pid, operation, path, at, late, count, detail, source_key "
            f"FROM seat_write_reports WHERE run_id IN ({marks}) ORDER BY at, id", run_ids)]

    def cursor(self, conn=None, source=None):
        conn = conn if conn is not None else self.conn
        row = conn.execute("SELECT source, device, inode, generation, byte_offset, updated_at "
                           "FROM seat_recorder_cursors WHERE source=?",
                           (source if source is not None else self.stream,)).fetchone()
        return dict(row) if row is not None else None

    def fixture_recorder(self, lines, *, gap=0.03):
        """A *fixture* recorder: a spawned python script that runs the real `recorder_main` with a fixture
        stream argv (never `/usr/bin/log`, never the live system). It writes `lines` to its stdout, then waits
        for `<dir>/more` to print `more_lines`, then waits for `<dir>/stop` and exits."""
        # A unique directory per fixture: an earlier subtest's `stop`/`more` files must not reach this one.
        d = os.path.join(self.tmp.name, f"fixture-{len(self._fixture_dirs)}-{time.monotonic_ns()}")
        os.makedirs(d, exist_ok=True)
        self._register_fixture(d)
        open(os.path.join(d, "expect-started"), "w").close()
        lines_path = os.path.join(d, "lines.json")
        more_path = os.path.join(d, "more.json")
        with open(lines_path, "w", encoding="utf-8") as handle:
            json.dump(list(lines), handle)
        with open(more_path, "w", encoding="utf-8") as handle:
            json.dump(list(lines), handle)
        script = os.path.join(d, "stream.py")
        with open(script, "w", encoding="utf-8") as handle:
            handle.write(
                "import json, os, sys, time\n"
                f"d = {d!r}\n"
                "started = time.monotonic()\n"
                "pid = os.getpid()\n"
                "open(os.path.join(d, f'started-{pid}'), 'w').close()\n"
                "try:\n"
                "    status = {'pid': pid, 'sid': os.getsid(0), 'isatty': os.isatty(0),\n"
                "              'stdin_eof': os.read(0, 1) == b'', 'stdout_is_file': not os.isatty(1)}\n"
                "    with open(os.path.join(d, 'status.json'), 'w', encoding='utf-8') as h:\n"
                "        json.dump(status, h)\n"
                "    def emit(name):\n"
                "        for line in json.load(open(os.path.join(d, name), encoding='utf-8')):\n"
                "            sys.stdout.write(line + '\\n')\n"
                "            sys.stdout.flush()\n"
                f"            time.sleep({gap!r})\n"
                "    emit('lines.json')\n"
                "    while (not os.path.exists(os.path.join(d, 'more')) and\n"
                "           not os.path.exists(os.path.join(d, 'stop')) and time.monotonic() - started < 120):\n"
                "        time.sleep(0.01)\n"
                "    if not os.path.exists(os.path.join(d, 'stop')):\n"
                "        emit('more.json')\n"
                "    while not os.path.exists(os.path.join(d, 'stop')) and time.monotonic() - started < 120:\n"
                "        time.sleep(0.01)\n"
                "finally:\n"
                "    open(os.path.join(d, f'exited-{pid}'), 'w').close()\n")
        bootstrap = os.path.join(d, "recorder.py")
        root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        with open(bootstrap, "w", encoding="utf-8") as handle:
            handle.write(
                "import sys\n"
                f"sys.path.insert(0, {root!r})\n"
                "from anjirlib.core import seat_reports\n"
                f"stream = [sys.executable, '-B', {script!r}]\n"
                f"sys.exit(seat_reports.recorder_main(sys.argv[1], argv=stream))\n")
        return d, [sys.executable, "-B", bootstrap, self.home]

    def ensure(self, argv, **kwargs):
        return reports.ensure_mac_recorder(self.home, recorder_argv=argv, **kwargs)

    def wait_lines(self, count, path=None, timeout=10.0):
        path = path or self.stream
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            try:
                with open(path, "rb") as handle:
                    got = handle.read().count(b"\n")
            except OSError:
                got = 0
            if got >= count:
                return got
            time.sleep(0.02)
        self.fail(f"stream never reached {count} lines ({got})")

    def touch(self, d, name):
        with open(os.path.join(d, name), "w", encoding="utf-8") as handle:
            handle.write("1")

    # ---------------- test_mac_decode ----------------
    def test_mac_decode(self):
        self._decode_supplied_line()
        self._decode_operations()
        self._decode_classes()
        self._decode_diagnostics()

    def _decode_supplied_line(self):
        """The supplied spike-54 line decodes to process/pid/operation/path/time exactly (spec §9)."""
        with self.subTest(case="supplied-spike-54"):
            # The supplied line's tag is `anjir:s54:a`, so the joined run id is `s54:a` (spec §9: join from
            # the tag, never from a reused process pid).
            seed_run(self.conn, "s54:a", started=SPIKE54_AT - 5, ended=SPIKE54_AT + 60, policy=mac_policy())
            self.write_stream(SPIKE54_HEADER, SPIKE54_EVENT)
            warnings = self.ingest()
            rows = self.rows()
            self.assertEqual(len(rows), 1, warnings)
            row = rows[0]
            self.assertEqual(row["class"], "denied")
            self.assertEqual(row["process"], "touch")
            self.assertEqual(row["pid"], 42414)
            self.assertEqual(row["operation"], "file-write-create")
            self.assertEqual(row["path"], SPIKE54_PATH)
            self.assertAlmostEqual(row["at"], SPIKE54_AT, places=5)
            # The supplied row is closed, so ingestion now retains the event late with its class (spec §9).
            self.assertEqual(row["late"], 1)
            self.assertEqual(row["count"], 1)
            with open(self.stream, "rb") as handle:
                self.assertIn(SPIKE54_EVENT.encode(), handle.read())
            detail = json.loads(row["detail"])
            self.assertEqual(detail["tag"], "s54:a")
            self.assertEqual(detail["action"], "deny")
            self.assertEqual(detail["syscall"], "file-write-create")
            self.assertEqual(detail["run_id"], "s54:a")
            # The header line is a diagnostic counter, never a report row or a class.
            self.assertTrue(any(w.startswith("malformed-event:") for w in warnings), warnings)

    def _decode_operations(self):
        """Every generic `file-write*` operation is kept verbatim, with process, pid and time (spec §9)."""
        cases = ("file-write*", "file-write-create", "file-write-data", "file-write-unlink",
                 "file-write-mode", "file-write-owner", "file-write-xattr", "file-write-times")
        for index, operation in enumerate(cases):
            with self.subTest(operation=operation):
                self.fresh_stream(f"op{index}")
                run = f"r-op{index}"
                seed_run(self.conn, run, started=T1 - 5, ended=T1 + 60, policy=mac_policy())
                self.write_stream(mac_event(
                    sandbox_line("Python", 96382, "deny", operation, "/outside/f") + f"\nanjir:{run}",
                    trace=index + 1))
                warnings = self.ingest()
                rows = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == run]
                self.assertEqual(len(rows), 1, warnings)
                self.assertEqual(rows[0]["operation"], operation)
                self.assertEqual(rows[0]["process"], "Python")
                self.assertEqual(rows[0]["pid"], 96382)
                self.assertEqual(rows[0]["class"], "denied")

    def _decode_classes(self):
        """null grant -> expected-denied; shared allow -> allowed-shared; unknown path -> unresolved."""
        cases = (
            ("expected-denied", sandbox_line("bash", 1, "deny", "file-write-create",
                                             HOME + "/.claude.json"), "expected-denied"),
            ("allowed-shared", sandbox_line("bash", 2, "allow", "file-write-create",
                                            HOME + "/.pi/agent/auth.json"), "allowed-shared"),
            ("denied-other", sandbox_line("bash", 3, "deny", "file-write-create", "/outside/f"),
             "denied"),
            ("denied-generic", sandbox_line("touch", 4, "deny", "file-write*", "/outside/f"),
             "denied"),
            ("unresolved-allow", sandbox_line("bash", 5, "allow", "file-write-create"), "unresolved"),
        )
        for index, (case, message, expected) in enumerate(cases):
            with self.subTest(case=case):
                self.fresh_stream(f"cls{index}")
                run = f"r-cls{index}"
                seed_run(self.conn, run, started=T1 - 5, ended=T1 + 60, policy=mac_policy())
                self.write_stream(mac_event(message + f"\nanjir:{run}", trace=100 + index))
                warnings = self.ingest()
                rows = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == run]
                self.assertEqual(len(rows), 1, warnings)
                self.assertEqual(rows[0]["class"], expected)
                if expected == "expected-denied":
                    self.assertEqual(rows[0]["path"], HOME + "/.claude.json")
                if expected == "allowed-shared":
                    self.assertEqual(rows[0]["path"], HOME + "/.pi/agent/auth.json")
                if expected == "unresolved":
                    self.assertIsNone(rows[0]["path"])
                    self.assertTrue(json.loads(rows[0]["detail"])["unresolved"])
        with self.subTest(case="deny-without-path"):
            self.fresh_stream("nopath")
            seed_run(self.conn, "r-nopath", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            self.write_stream(mac_event(sandbox_line("bash", 6, "deny", "file-write-unlink")
                                        + "\nanjir:r-nopath", trace=200))
            self.ingest()
            rows = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-nopath"]
            self.assertEqual([r["class"] for r in rows], ["denied"])
            self.assertIsNone(rows[0]["path"])
        with self.subTest(case="own-success-omitted"):
            self.fresh_stream("own")
            seed_run(self.conn, "r-own", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            self.write_stream(mac_event(sandbox_line("bash", 7, "allow", "file-write-create",
                                                     CWD + "/note.txt") + "\nanjir:r-own", trace=201))
            warnings = self.ingest()
            rows = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-own"]
            self.assertEqual(rows, [], warnings)
            self.assertTrue(any(w.startswith("own-success:") for w in warnings), warnings)

    def _decode_diagnostics(self):
        """Non-JSON, malformed and untagged lines are diagnostics; a missing timestamp is never guessed."""
        with self.subTest(case="malformed-and-untagged"):
            self.fresh_stream("bad")
            seed_run(self.conn, "r-bad", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            self.write_stream(
                SPIKE54_HEADER,
                "{not json",
                json.dumps({"eventMessage": "Sandbox: bash(9) deny(1) file-write-create /x"}),
                mac_event(sandbox_line("bash", 9, "deny", "file-write-create", "/outside/f")),
                mac_event(sandbox_line("bash", 9, "deny", "file-write-create", "/outside/f")
                          + "\nanjir:r-bad", trace=301))
            warnings = self.ingest()
            rows = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-bad"]
            self.assertEqual(len(rows), 1, warnings)
            joined = "\n".join(warnings)
            self.assertIn("malformed-event:", joined)
            self.assertIn("untagged-event:", joined)
        with self.subTest(case="missing-timestamp"):
            self.fresh_stream("ts")
            seed_run(self.conn, "r-ts", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            event = json.loads(mac_event(sandbox_line("bash", 10, "deny", "file-write-create",
                                                      "/outside/f") + "\nanjir:r-ts", trace=302))
            del event["timestamp"]
            self.write_stream(json.dumps(event))
            warnings = self.ingest()
            self.assertTrue(any(w.startswith("missing-timestamp:") for w in warnings), warnings)
            self.assertEqual([r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-ts"], [])
        with self.subTest(case="unknown-run"):
            self.fresh_stream("absent")
            self.write_stream(mac_event(sandbox_line("bash", 11, "deny", "file-write-create",
                                                     "/outside/f") + "\nanjir:r-absent", trace=303))
            warnings = self.ingest()
            self.assertTrue(any("unknown-run: r-absent" in w for w in warnings), warnings)
            self.assertEqual([r for r in self.rows() if "r-absent" in r["source_key"]], [])

    # ---------------- test_mac_duplicates ----------------
    def test_mac_duplicates(self):
        self._retry_is_idempotent()
        self.fresh_stream("duplicates")
        self._duplicates_expand_count()
        self._distinct_offsets_stay_distinct()

    def _duplicates_expand_count(self):
        """N identical stream records (same machTimestamp/traceID/processID) expand the row's count."""
        seed_run(self.conn, "r-dup", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
        line = mac_event(sandbox_line("touch", 12, "deny", "file-write-create", "/outside/f")
                         + "\nanjir:r-dup", trace=400, mach=999)
        self.write_stream(line, line, line)
        warnings = self.ingest()
        rows = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-dup"]
        self.assertEqual(len(rows), 1, warnings)
        self.assertEqual(rows[0]["count"], 3)
        self.assertEqual(rows[0]["class"], "denied")
        self.assertEqual(json.loads(rows[0]["detail"])["duplicates"], 3)
        with self.subTest(case="duplicate-shared-allow"):
            self.fresh_stream("dup2")
            seed_run(self.conn, "r-dup2", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            line = mac_event(sandbox_line("bash", 13, "allow", "file-write-create",
                                          HOME + "/.npm/a") + "\nanjir:r-dup2", trace=401, mach=1000)
            self.write_stream(line, line)
            self.ingest()
            rows = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-dup2"]
            self.assertEqual([(r["class"], r["count"]) for r in rows], [("allowed-shared", 2)])

    def _distinct_offsets_stay_distinct(self):
        """The same write at a different offset (a different traceID) is a distinct event, not a duplicate."""
        self.fresh_stream("dist")
        seed_run(self.conn, "r-dist", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
        message = sandbox_line("touch", 14, "deny", "file-write-create", "/outside/f") + "\nanjir:r-dist"
        events = (mac_event(message, trace=500, mach=1), mac_event(message, trace=501, mach=2))
        self.write_stream(*events)
        warnings = self.ingest()
        rows = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-dist"]
        self.assertEqual(len(rows), 2, warnings)
        self.assertEqual([r["count"] for r in rows], [1, 1])
        generation = self.cursor()["generation"]
        offsets, offset = [], 0
        for event in events:
            offsets.append(offset)
            offset += len(event.encode()) + 1
        self.assertEqual({r["source_key"] for r in rows},
                         {f"r-dist:mac:{generation}:{offset}" for offset in offsets})

    def _retry_is_idempotent(self):
        """The only supported retry is a failed transaction; a rewound committed cursor is refused."""
        with self.subTest(case="failed-transaction-retry"):
            # Decision F16d (3): a failure after the rows are inserted but before the commit rolls the rows
            # and the cursor back together, so the retry is a clean single pass, not a re-read of old bytes.
            self.fresh_stream("retry")
            seed_run(self.conn, "r-retry", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            line = mac_event(sandbox_line("touch", 15, "deny", "file-write-create", "/outside/f")
                             + "\nanjir:r-retry", trace=600, mach=1)
            other = mac_event(sandbox_line("touch", 15, "deny", "file-write-create", "/outside/f")
                              + "\nanjir:r-retry", trace=601, mach=2)
            self.write_stream(line, other, line)
            real = reports.insert_reports

            def failing(conn, rows):
                real(conn, rows)
                raise RuntimeError("ledger write failed after the rows")

            with mock.patch.object(reports, "insert_reports", failing):
                with self.assertRaises(RuntimeError):
                    self.ingest()
            self.assertEqual(self.rows_for("r-retry"), [], "a failed transaction must leave no rows")
            self.assertIsNone(self.cursor(), "a failed transaction must leave no cursor")
            warnings = self.ingest()
            retried = self.rows_for("r-retry")
            retried_cursor = self.cursor()
            self.assertEqual([row["count"] for row in retried], [2, 1], warnings)
            self.assertEqual(sum(row["count"] for row in retried), 3, warnings)
            # The comparison is a clean single pass over the same bytes: identical row set and counts.
            self.conn.execute("DELETE FROM seat_write_reports")
            self.conn.execute("DELETE FROM seat_recorder_cursors")
            self.ingest()
            self.assertEqual(self.rows_for("r-retry"), retried)
            self.assertEqual([row["count"] for row in self.rows_for("r-retry")], [2, 1])
            self.assertEqual({k: v for k, v in self.cursor().items() if k != "updated_at"},
                             {k: v for k, v in retried_cursor.items() if k != "updated_at"})
        with self.subTest(case="cursor-rewound-to-byte-zero-behind"):
            # Decision F16d (1), CR-16c finding 1: a committed cursor rewound to byte zero is behind its
            # own stored rows, so an appended identical record cannot be merged into an ignored aggregate.
            self.fresh_stream("behind-zero")
            seed_run(self.conn, "r-behind-zero", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            line = mac_event(sandbox_line("touch", 16, "deny", "file-write-create", "/outside/f")
                             + "\nanjir:r-behind-zero", trace=610, mach=1)
            self.write_stream(line)
            self.ingest()
            before = self.rows()
            self.write_stream(line, mode="a")
            self.conn.execute("UPDATE seat_recorder_cursors SET byte_offset=0 WHERE source=?", (self.stream,))
            rewound = self.cursor()
            warnings = self.ingest()
            self.assertEqual(warnings, [f"cursor-behind: {self.stream} cursor {rewound['generation']}@0 is "
                                        "behind 1 stored report rows; no rows ingested. Restore the cursor or "
                                        "remove this source's rows. This is a report warning, not an "
                                        "enforcement or completion verdict."])
            self.assertEqual(self.rows(), before, "a refused pass must not change the ledger")
            self.assertEqual(self.cursor(), rewound, "a refused pass must not change the cursor")
        with self.subTest(case="cursor-rewound-to-committed-offset-behind"):
            # The same refusal at an actual nonzero committed boundary (CR-16c finding 1, second form).
            self.fresh_stream("behind-offset")
            seed_run(self.conn, "r-behind-offset", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            first = mac_event(sandbox_line("touch", 17, "deny", "file-write-create", "/outside/a")
                              + "\nanjir:r-behind-offset", trace=620, mach=1)
            second = mac_event(sandbox_line("touch", 17, "deny", "file-write-create", "/outside/b")
                               + "\nanjir:r-behind-offset", trace=621, mach=2)
            self.write_stream(first)
            self.ingest()
            saved = self.cursor()
            self.write_stream(second, mode="a")
            self.ingest()
            before = self.rows()
            self.write_stream(second, mode="a")
            self.conn.execute("UPDATE seat_recorder_cursors SET byte_offset=? WHERE source=?",
                              (saved["byte_offset"], self.stream))
            rewound = self.cursor()
            warnings = self.ingest()
            self.assertEqual(warnings, [f"cursor-behind: {self.stream} cursor {rewound['generation']}@"
                                        f"{saved['byte_offset']} is behind 1 stored report rows; no rows "
                                        "ingested. Restore the cursor or remove this source's rows. This is a "
                                        "report warning, not an enforcement or completion verdict."])
            self.assertEqual(self.rows(), before, "a refused pass must not change the ledger")
            self.assertEqual(self.cursor(), rewound, "a refused pass must not change the cursor")
        with self.subTest(case="cursor-deleted-unchanged-bytes"):
            self.fresh_stream("retry-deleted")
            seed_run(self.conn, "r-retry-deleted", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            line = mac_event(sandbox_line("touch", 18, "deny", "file-write-create", "/outside/f")
                             + "\nanjir:r-retry-deleted", trace=630, mach=1)
            self.write_stream(line, line)
            self.ingest()
            before = self.rows_for("r-retry-deleted")
            self.conn.execute("DELETE FROM seat_recorder_cursors WHERE source=?", (self.stream,))
            device, inode = os.stat(self.stream).st_dev, os.stat(self.stream).st_ino
            warnings = self.ingest()
            self.assertEqual(warnings, [f"cursor-missing: {self.stream} has {len(before)} stored report rows for "
                                        f"{device}:{inode} but no cursor; no rows ingested. Restore the cursor or "
                                        "remove this source's rows. This is a report warning, not an enforcement "
                                        "or completion verdict."])
            self.assertEqual(self.rows_for("r-retry-deleted"), before)
            self.assertIsNone(self.cursor())
        with self.subTest(case="cursor-missing-empty-ledger-ingests"):
            self.conn.execute("DELETE FROM seat_write_reports")
            self.conn.execute("DELETE FROM seat_recorder_cursors")
            self.fresh_stream("other-cursor")
            seed_run(self.conn, "r-other-cursor", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            other = mac_event(sandbox_line("touch", 16, "deny", "file-write-create", "/outside/other")
                              + "\nanjir:r-other-cursor", trace=601, mach=1)
            self.write_stream(other)
            self.ingest()
            self.fresh_stream("empty-cursor")
            seed_run(self.conn, "r-empty-cursor", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            line = mac_event(sandbox_line("touch", 17, "deny", "file-write-create", "/outside/empty")
                             + "\nanjir:r-empty-cursor", trace=602, mach=1)
            self.write_stream(line)
            warnings = self.ingest()
            self.assertFalse(any(warning.startswith("cursor-missing:") for warning in warnings), warnings)
            self.assertEqual([row["path"] for row in self.rows_for("r-empty-cursor")], ["/outside/empty"])
            self.assertIsNotNone(self.cursor(), warnings)

    # ---------------- test_cursor_atomicity ----------------
    def test_cursor_atomicity(self):
        self._cursor_advances_once()
        self._partial_final_line()
        self._rollback_keeps_cursor()
        self._transaction_held()
        self._late_incremental_rollback_is_idempotent()
        self._late_duplicate_incremental_rollback_is_idempotent()
        self._repeated_writes_at_distinct_offsets_remain_distinct()
        self._cursor_deleted_after_truncation_stores_new_event()

    def _late_incremental_rollback_is_idempotent(self):
        """A rewound committed cursor before a late row is refused; the stored rows and flags stay."""
        with self.subTest(case="late-incremental-rewound-cursor-refused"):
            self.fresh_stream("late-retry")
            seed_run(self.conn, "r-late-retry", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            first = mac_event(sandbox_line("touch", 23, "deny", "file-write-create", "/o/first")
                              + "\nanjir:r-late-retry", trace=960, mach=1)
            late = mac_event(sandbox_line("touch", 24, "deny", "file-write-create", "/o/late")
                             + "\nanjir:r-late-retry", trace=961, mach=2)
            self.write_stream(first)
            self.ingest()
            self.write_stream(late, mode="a")
            self.ingest()
            before = [(r["source_key"], r["count"], r["late"])
                      for r in self.rows_for("r-late-retry")]
            self.conn.execute("UPDATE seat_recorder_cursors SET byte_offset=0 WHERE source=?", (self.stream,))
            warnings = self.ingest()
            self.assertTrue(any(w.startswith("cursor-behind:") for w in warnings), warnings)
            self.assertEqual([(r["source_key"], r["count"], r["late"])
                              for r in self.rows_for("r-late-retry")], before)

    def _late_duplicate_incremental_rollback_is_idempotent(self):
        """A rewound committed cursor before a late duplicate is refused; its expanded count stays."""
        with self.subTest(case="late-duplicate-rewound-cursor-refused"):
            self.fresh_stream("late-duplicate-retry")
            seed_run(self.conn, "r-late-duplicate", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            first = mac_event(sandbox_line("touch", 25, "deny", "file-write-create", "/o/first")
                              + "\nanjir:r-late-duplicate", trace=970, mach=1)
            duplicate = mac_event(sandbox_line("touch", 26, "deny", "file-write-create", "/o/late")
                                  + "\nanjir:r-late-duplicate", trace=971, mach=2)
            self.write_stream(first)
            self.ingest()
            self.write_stream(duplicate, duplicate, mode="a")
            self.ingest()
            before = [(r["source_key"], r["count"], r["late"])
                      for r in self.rows_for("r-late-duplicate")]
            self.conn.execute("UPDATE seat_recorder_cursors SET byte_offset=0 WHERE source=?", (self.stream,))
            warnings = self.ingest()
            self.assertTrue(any(w.startswith("cursor-behind:") for w in warnings), warnings)
            self.assertEqual([(r["source_key"], r["count"], r["late"])
                              for r in self.rows_for("r-late-duplicate")], before)

    def _cursor_deleted_after_truncation_stores_new_event(self):
        """A lost cursor after in-place truncation is refused without changing its stored rows."""
        with self.subTest(case="cursor-deleted-after-truncation"):
            self.fresh_stream("lost-cursor-truncation")
            seed_run(self.conn, "r-lost-cursor", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            first = mac_event(sandbox_line("touch", 28, "deny", "file-write-create", "/o/one")
                              + "\nanjir:r-lost-cursor", trace=990, mach=1)
            second = mac_event(sandbox_line("touch", 29, "deny", "file-write-create", "/o/two")
                               + "\nanjir:r-lost-cursor", trace=991, mach=2)
            replacement = mac_event(sandbox_line("touch", 30, "deny", "file-write-create", "/o/three")
                                    + "\nanjir:r-lost-cursor", trace=992, mach=3)
            self.write_stream(first, second)
            self.ingest()
            before = self.rows_for("r-lost-cursor")
            self.write_stream(replacement)  # in-place truncation retains this stream's inode
            self.conn.execute("DELETE FROM seat_recorder_cursors WHERE source=?", (self.stream,))
            device, inode = os.stat(self.stream).st_dev, os.stat(self.stream).st_ino
            warnings = self.ingest()
            self.assertEqual(warnings, [f"cursor-missing: {self.stream} has {len(before)} stored report rows for "
                                        f"{device}:{inode} but no cursor; no rows ingested. Restore the cursor or "
                                        "remove this source's rows. This is a report warning, not an enforcement "
                                        "or completion verdict."])
            self.assertEqual(self.rows_for("r-lost-cursor"), before)
            self.assertIsNone(self.cursor())

    def _repeated_writes_at_distinct_offsets_remain_distinct(self):
        """Identical writes at different stream offsets are separate source events."""
        with self.subTest(case="repeated-writes-distinct-offsets"):
            self.fresh_stream("repeated-offsets")
            seed_run(self.conn, "r-repeated-offsets", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            repeated = sandbox_line("touch", 27, "deny", "file-write-create", "/o/repeated") \
                + "\nanjir:r-repeated-offsets"
            self.write_stream(mac_event(repeated, trace=980, mach=1), mac_event(repeated, trace=981, mach=2))
            self.ingest()
            rows = self.rows_for("r-repeated-offsets")
            self.assertEqual([(r["count"], r["late"]) for r in rows], [(1, 1), (1, 1)])
            self.assertEqual(len({r["source_key"] for r in rows}), 2)
            generation = self.cursor()["generation"]
            self.assertTrue(all(f":mac:{generation}:" in r["source_key"] for r in rows))

    def _cursor_advances_once(self):
        """Rows and the ending byte offset commit together; a second ingest reads nothing new."""
        self.fresh_stream("cur")
        seed_run(self.conn, "r-cur", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
        self.write_stream(SPIKE54_HEADER, mac_event(sandbox_line("touch", 16, "deny", "file-write-create", "/o/f")
                                    + "\nanjir:r-cur", trace=700, mach=1),
                          mac_event(sandbox_line("touch", 17, "deny", "file-write-create", "/o/g")
                                    + "\nanjir:r-cur", trace=701, mach=2))
        warnings = self.ingest()
        self.assertTrue(any(w.startswith("malformed-event:") for w in warnings), warnings)
        self.assertEqual(len(self.rows_for("r-cur")), 2, warnings)
        size = os.path.getsize(self.stream)
        st = os.stat(self.stream)
        cursor = self.cursor()
        self.assertIsNotNone(cursor, "ingestion must store a cursor for the stream")
        self.assertEqual(cursor["device"], st.st_dev)
        self.assertEqual(cursor["inode"], st.st_ino)
        self.assertEqual(cursor["byte_offset"], size)
        self.assertGreater(cursor["updated_at"], 0)
        self.assertRegex(cursor["generation"], r"^\d+:\d+")
        again = self.ingest()
        self.assertEqual(len(self.rows_for("r-cur")), 2, again)
        # A normal restart resumes at the stored offset: an unchanged stream is not re-read, so a
        # diagnostic produced by the first pass does not repeat (the cursor, not the row keys, is what
        # keeps the resume cheap and the diagnostics stable).
        self.assertFalse(any(w.startswith("malformed-event") for w in again), again)
        after = self.cursor()
        self.assertEqual({k: v for k, v in after.items() if k != "updated_at"},
                         {k: v for k, v in cursor.items() if k != "updated_at"})
        self.assertGreaterEqual(after["updated_at"], cursor["updated_at"])

    def _partial_final_line(self):
        """An incomplete final line is never consumed: the cursor stays at its first byte."""
        self.fresh_stream("part")
        seed_run(self.conn, "r-part", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
        complete = mac_event(sandbox_line("touch", 18, "deny", "file-write-create", "/o/a")
                             + "\nanjir:r-part", trace=800, mach=1)
        partial = mac_event(sandbox_line("touch", 19, "deny", "file-write-create", "/o/b")
                            + "\nanjir:r-part", trace=801, mach=2)
        cut = len(partial) // 2
        with open(self.stream, "wb") as handle:
            handle.write(complete.encode() + b"\n" + partial[:cut].encode())
        warnings = self.ingest()
        rows = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-part"]
        self.assertEqual(len(rows), 1, warnings)
        offset = len(complete.encode()) + 1
        self.assertEqual(self.cursor()["byte_offset"], offset)
        with open(self.stream, "ab") as handle:
            handle.write(partial[cut:].encode() + b"\n")
        self.ingest()
        rows = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-part"]
        self.assertEqual(len(rows), 2)
        self.assertEqual(self.cursor()["byte_offset"], os.path.getsize(self.stream))

    def _rollback_keeps_cursor(self):
        """A failure inside the ingestion transaction rolls back both the rows and the cursor."""
        self.fresh_stream("roll")
        seed_run(self.conn, "r-roll", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
        self.write_stream(mac_event(sandbox_line("touch", 20, "deny", "file-write-create", "/o/a")
                                    + "\nanjir:r-roll", trace=900, mach=1),
                          mac_event(sandbox_line("touch", 21, "deny", "file-write-create", "/o/b")
                                    + "\nanjir:r-roll", trace=901, mach=2))
        real = reports.insert_reports
        real_peak = reports._update_peak
        calls = []

        def failing(conn, rows):
            calls.append(list(rows))
            real(conn, rows)
            raise RuntimeError("ledger write failed after the rows")

        def failing_peak(conn, runs):
            raise RuntimeError("ledger write failed after the cursor")

        # Two explicit patch targets: a variable patch target would be an unresolved receiver to the
        # frozen whole-suite F9 scanner (tests/test_outbox.py).
        for case, patch_target, patched in (("insert", mock.patch.object(reports, "insert_reports", failing),
                                             failing),
                                            ("peak", mock.patch.object(reports, "_update_peak", failing_peak),
                                             failing_peak)):
            with self.subTest(case=case):
                with patch_target:
                    with self.assertRaises(RuntimeError):
                        self.ingest()
                self.assertEqual(self.rows_for("r-roll"), [],
                                 "a failed ingestion transaction must leave no report rows")
                self.assertIsNone(self.cursor(),
                                  "a failed ingestion transaction must not advance the cursor")
                self.assertFalse(self.conn.in_transaction)
                self.assertEqual(self.cursor(), None)
        self.assertTrue(calls and calls[0], "the fixture must insert rows before failing")
        warnings = self.ingest()
        self.assertEqual(len(self.rows_for("r-roll")), 2, warnings)
        self.assertEqual(self.cursor()["byte_offset"], os.path.getsize(self.stream))
        self.assertTrue(real_peak is not None)

    def _transaction_held(self):
        """The rows and the cursor are written under one IMMEDIATE transaction: a second writer is locked
        out for the whole insert, so no reader can see rows without the matching offset."""
        self.fresh_stream("held")
        seed_run(self.conn, "r-held", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
        self.write_stream(mac_event(sandbox_line("touch", 22, "deny", "file-write-create", "/o/a")
                                    + "\nanjir:r-held", trace=950, mach=1))
        real = reports.insert_reports
        observed = {}

        def probing(conn, rows):
            observed["in_transaction"] = conn.in_transaction
            other = sqlite3.connect(self.db, timeout=0, isolation_level=None)
            try:
                with self.assertRaises(sqlite3.OperationalError):
                    other.execute("BEGIN IMMEDIATE")
            finally:
                other.close()
            real(conn, rows)

        with mock.patch.object(reports, "insert_reports", probing):
            self.ingest()
        self.assertTrue(observed["in_transaction"], "rows must be inserted inside the ledger transaction")
        self.assertEqual(len(self.rows_for("r-held")), 1)
        self.assertEqual(self.cursor()["byte_offset"], os.path.getsize(self.stream))

    # ---------------- test_recorder_restart ----------------
    def test_recorder_restart(self):
        self._post_spawn_failure_is_owned()
        self._spawned_recorder_lifecycle()
        self._generation_replacement()
        self._two_ledgers()
        self._reuse_validation()

    def _post_spawn_failure_is_owned(self):
        """A record-write failure after spawn is still torn down through the spawn-boundary ownership entry."""
        _d, argv = self.fixture_recorder(["fault fixture"])
        with mock.patch.object(reports, "_atomic_json", side_effect=OSError("fault after spawn")):
            with self.assertRaises(OSError):
                self.ensure(argv)
        self._stop_fixture_recorders()
        self.assertTrue(any(name.startswith("exited-") for name in os.listdir(_d)),
                        "a post-spawn failure orphaned its fixture recorder")

    def _spawned_recorder_lifecycle(self):
        """A spawned fixture recorder survives a runner restart (a second `ensure`), and its fd is append 0600."""
        if os.path.exists(self.stream):
            os.unlink(self.stream)
        lines = [mac_event(sandbox_line("touch", 30 + i, "deny", "file-write-create", f"/o/{i}")
                           + "\nanjir:r-life", trace=1000 + i, mach=i) for i in range(3)]
        more = [mac_event(sandbox_line("touch", 40 + i, "deny", "file-write-create", f"/o/m{i}")
                          + "\nanjir:r-life", trace=1100 + i, mach=10 + i) for i in range(2)]
        seed_run(self.conn, "r-life", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
        d, argv = self.fixture_recorder(lines)
        with open(os.path.join(d, "more.json"), "w", encoding="utf-8") as handle:
            json.dump(more, handle)
        first = self.ensure(argv)
        self.assertEqual(first["status"], "started", first)
        self.assertEqual(first["start"], reports._process_start(first["pid"]),
                         "the start identity must be read from the live recorder")
        self.assertEqual(first["predicate"], reports.MAC_STREAM_PREDICATE)
        self.assertEqual(first["argv"], argv)
        self.assertEqual(first["stream"], self.stream)
        self.assertEqual(os.stat(self.stream).st_mode & 0o777, 0o600)
        self.assertEqual((first["device"], first["inode"]),
                         (os.stat(self.stream).st_dev, os.stat(self.stream).st_ino))
        self.assertTrue(_alive(first["pid"]))
        self.wait_lines(3)
        # A "runner restart": the launcher calls ensure again; the detached recorder is reused, not restarted.
        second = self.ensure(argv)
        self.assertEqual(second["status"], "reused", second)
        self.assertEqual(second["pid"], first["pid"])
        self.assertEqual(second["start"], first["start"])
        self.touch(d, "more")
        self.wait_lines(5)
        self.assertTrue(_alive(first["pid"]), "the recorder must survive the runner restart")
        warnings = self.ingest()
        rows = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-life"]
        self.assertEqual(len(rows), 5, warnings)
        self.touch(d, "stop")
        deadline = time.monotonic() + 10
        while time.monotonic() < deadline and _alive(first["pid"]):
            time.sleep(0.02)
        self.assertFalse(_alive(first["pid"]), "the fixture recorder must exit on its stop file")
        self._stop_fixture_recorders([d])
        with self.subTest(case="record-fields"):
            with open(os.path.join(self.home, "runner", "mac-recorder.json"), encoding="utf-8") as handle:
                record = json.load(handle)
            self.assertEqual(record["pid"], first["pid"])
            self.assertEqual(record["predicate"], reports.MAC_STREAM_PREDICATE)
            self.assertEqual(record["argv"], argv)
            self.assertEqual(record["stream"], self.stream)
            self.assertEqual(record["home"], self.home)
            # Start identity was read from the live process when it was started (spec §9: reuse is
            # validated by that identity, never by pid existence alone).
            self.assertTrue(record["start"])
            self.assertEqual(record["start"], first["start"])
            self.assertTrue(os.path.isfile(os.path.join(self.home, "runner", "mac-recorder.lock")))
            # One lock/pid record at the installation home, never in a served ledger directory.
            self.assertFalse(os.path.exists(os.path.join(self.tmp.name, "runner")),
                             "recorder state must not be created next to the ledger")
        with self.subTest(case="own-session-and-devnull-stdin"):
            with open(os.path.join(d, "status.json"), encoding="utf-8") as handle:
                status = json.load(handle)
            self.assertEqual(status["pid"], first["pid"])
            self.assertEqual(status["sid"], status["pid"], "the recorder must run in its own session")
            self.assertTrue(status["stdin_eof"], "the recorder's stdin must be /dev/null")
            self.assertFalse(status["isatty"])
            self.assertTrue(status["stdout_is_file"])
        with self.subTest(case="entrypoint"):
            # The private detached entrypoint is `--mac-recorder --anjir-home HOME`; the argv is parsed
            # in-process (never exec'ing the live `/usr/bin/log`) and a bad argv refuses without exec.
            seen = []
            with mock.patch.object(reports, "recorder_main", lambda home: seen.append(home) or 0):
                self.assertEqual(reports.main(["--mac-recorder", "--anjir-home", self.home]), 0)
                self.assertEqual(reports.main(["--mac-recorder", f"--anjir-home={self.home}"]), 0)
            self.assertEqual(seen, [self.home, self.home])
            self.assertEqual(reports.main(["--mac-recorder"]), 2)
            self.assertEqual(reports.main(["--other"]), 2)
            self.assertEqual(reports.main(["--anjir-home", self.home]), 2)
            proc = subprocess.run([sys.executable, "-B", "-m", "anjirlib.core.seat_reports", "--nope"],
                                  cwd=os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
                                  capture_output=True, text=True)
            self.assertEqual(proc.returncode, 2, proc.stderr)
            self.assertIn("--mac-recorder", proc.stderr)
        with self.subTest(case="spawn-stdin-devnull"):
            # A launcher whose *own* stdin is a data pipe must still give the recorder /dev/null: the
            # recorder never reads the runner's input (spec §9).
            d3 = os.path.join(self.tmp.name, "spawnstdin")
            os.makedirs(d3, exist_ok=True)
            script = os.path.join(d3, "stream.py")
            self._register_fixture(d3)
            open(os.path.join(d3, "expect-started"), "w").close()
            with open(script, "w", encoding="utf-8") as handle:
                handle.write(
                    "import json, os, time\n"
                    f"d = {d3!r}\n"
                    "started = time.monotonic(); pid = os.getpid()\n"
                    "open(os.path.join(d, f'started-{pid}'), 'w').close()\n"
                    "try:\n"
                    "    status_path = os.path.join(d, 'status.json')\n"
                    "    status_tmp = status_path + '.tmp'\n"
                    "    with open(status_tmp, 'w', encoding='utf-8') as status_file:\n"
                    "        status_file.write(json.dumps({'stdin_eof': os.read(0, 1) == b''}))\n"
                    "    os.replace(status_tmp, status_path)\n"
                    "    while not os.path.exists(os.path.join(d, 'stop')) and time.monotonic() - started < 120:\n"
                    "        time.sleep(0.01)\n"
                    "finally:\n"
                    "    open(os.path.join(d, f'exited-{pid}'), 'w').close()\n")
            home3 = os.path.join(self.tmp.name, "home3")
            root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
            runner = os.path.join(d3, "run.py")
            with open(runner, "w", encoding="utf-8") as handle:
                handle.write(
                    "import sys\n"
                    f"sys.path.insert(0, {root!r})\n"
                    "from anjirlib.core import seat_reports\n"
                    f"result = seat_reports.ensure_mac_recorder({home3!r}, "
                    f"recorder_argv=[sys.executable, '-B', {script!r}])\n"
                    "print(result['pid'])\n")
            proc = subprocess.run([sys.executable, "-B", runner], input="runner-stdin-data",
                                  capture_output=True, text=True)
            self.assertEqual(proc.returncode, 0, proc.stderr)
            pid = int(proc.stdout.strip())
            for _ in range(300):
                if os.path.exists(os.path.join(d3, "status.json")):
                    break
                time.sleep(0.01)
            with open(os.path.join(d3, "status.json"), encoding="utf-8") as handle:
                self.assertTrue(json.load(handle)["stdin_eof"],
                                "the recorder's stdin must be /dev/null, not the launcher's input")

        with self.subTest(case="recorder-main-redirects"):
            # `recorder_main` itself (not the launcher) must move its stdout to the stream, its stdin to
            # /dev/null and exec the stream argv: the child's captured stdout stays empty.
            d2 = os.path.join(self.tmp.name, "redirect")
            os.makedirs(d2, exist_ok=True)
            script = os.path.join(d2, "stream.py")
            self._register_fixture(d2)
            open(os.path.join(d2, "expect-started"), "w").close()
            with open(script, "w", encoding="utf-8") as handle:
                handle.write(
                    "import json, os, sys, time\n"
                    f"d = {d2!r}\n"
                    "started = time.monotonic(); pid = os.getpid()\n"
                    "open(os.path.join(d, f'started-{pid}'), 'w').close()\n"
                    "try:\n"
                    "    status = {'stdin_eof': os.read(0, 1) == b'', 'isatty': os.isatty(0)}\n"
                    "    open(os.path.join(d, 'status.json'), 'w').write(json.dumps(status))\n"
                    "    sys.stdout.write('recorder-line\\n')\n"
                    "finally:\n"
                    "    open(os.path.join(d, f'exited-{pid}'), 'w').close()\n")
            home2 = os.path.join(self.tmp.name, "home2")
            root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
            runner = os.path.join(d2, "run.py")
            with open(runner, "w", encoding="utf-8") as handle:
                handle.write(
                    "import sys\n"
                    f"sys.path.insert(0, {root!r})\n"
                    "from anjirlib.core import seat_reports\n"
                    f"sys.exit(seat_reports.recorder_main({home2!r}, argv=[sys.executable, '-B', {script!r}]))\n")
            proc = subprocess.run([sys.executable, "-B", runner], input="stale-stdin",
                                  capture_output=True, text=True)
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertEqual(proc.stdout, "", "recorder_main must not leak the stream to its own stdout")
            stream2 = os.path.join(home2, "runner", "mac-stream.ndjson")
            with open(stream2, encoding="utf-8") as handle:
                self.assertEqual(handle.read(), "recorder-line\n")
            self.assertEqual(os.stat(stream2).st_mode & 0o777, 0o600)
            with open(os.path.join(d2, "status.json"), encoding="utf-8") as handle:
                status = json.load(handle)
            self.assertTrue(status["stdin_eof"], "recorder_main must replace its stdin with /dev/null")
            self.assertFalse(status["isatty"])

        with self.subTest(case="database-registry"):
            # `runner/databases.json` holds absolute ledger paths only, atomically replaced (spec §9).
            db_a = os.path.join(self.tmp.name, "ledger-a.db")
            db_b = os.path.join(self.tmp.name, "ledger-b.db")
            reports.register_database(self.home, db_a)
            reports.register_database(self.home, db_b)
            path = os.path.join(self.home, "runner", "databases.json")
            self.assertTrue(os.path.isfile(path), "register_database must persist runner/databases.json")
            with open(path, encoding="utf-8") as handle:
                stored = json.load(handle)
            self.assertEqual(stored["databases"], sorted([db_a, db_b]))
            self.assertEqual(sorted(os.listdir(os.path.join(self.home, "runner"))),
                             ["databases.json", "mac-recorder.json", "mac-recorder.lock",
                              "mac-stream.ndjson"])
            with self.assertRaises(ValueError):
                reports.register_database(self.home, "relative/ledger.db")

    def _generation_replacement(self):
        """Inode replacement and truncation start a new generation at offset zero; old rows stay."""
        self.fresh_stream("gen")
        seed_run(self.conn, "r-gen", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
        self.write_stream(mac_event(sandbox_line("touch", 50, "deny", "file-write-create", "/o/old")
                                    + "\nanjir:r-gen", trace=1200, mach=1))
        self.ingest()
        old_cursor = self.cursor()
        replacement = os.path.join(self.tmp.name, "replacement.ndjson")
        with open(replacement, "w", encoding="utf-8") as handle:
            handle.write(mac_event(sandbox_line("touch", 51, "deny", "file-write-create", "/o/new")
                                   + "\nanjir:r-gen", trace=1201, mach=2) + "\n")
        os.replace(replacement, self.stream)
        warnings = self.ingest()
        self.assertTrue(any(w.startswith("recorder-restart:") for w in warnings), warnings)
        new_cursor = self.cursor()
        self.assertNotEqual(new_cursor["generation"], old_cursor["generation"])
        self.assertEqual(new_cursor["byte_offset"], os.path.getsize(self.stream))
        self.assertEqual(len(self.rows_for("r-gen")), 2)
        with self.subTest(case="truncation"):
            before = self.cursor()
            with open(self.stream, "w", encoding="utf-8") as handle:
                handle.write(mac_event(sandbox_line("touch", 52, "deny", "file-write-create", "/o/tr")
                                       + "\nanjir:r-gen", trace=1202, mach=3) + "\n")
            warnings = self.ingest()
            self.assertTrue(any(w.startswith("recorder-restart:") for w in warnings), warnings)
            self.assertNotEqual(self.cursor()["generation"], before["generation"])
            self.assertEqual(len(self.rows_for("r-gen")), 3)
        with self.subTest(case="replacement-then-cursor-deleted"):
            # CR-16c finding 2 / decision F16d (2): a replacement generation carries the *current*
            # device:inode, so deleting the cursor afterwards still finds the rows and refuses.
            prior = self.cursor()
            self.fresh_stream("gen-lost")
            # A new source's identity need not be globally novel: keep this generation's ledger separate
            # from preceding restart cases, exactly as independent recorder installations would be.
            lost_conn = db.connect(os.path.join(self.tmp.name, "gen-lost.db"))
            self.addCleanup(lost_conn.close)
            seed_run(lost_conn, "r-gen-lost", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
            line = mac_event(sandbox_line("touch", 53, "deny", "file-write-create", "/o/replaced")
                             + "\nanjir:r-gen-lost", trace=1203, mach=1)
            self.write_stream(line)
            # Reproduce ext4 reuse on APFS: this fresh path reports an inode already represented by a
            # previous subtest's rows.  Before this test's ledger isolation, F16c correctly refuses it.
            actual = os.stat(self.stream)
            first_inode = actual.st_ino
            pinned = list(actual)
            pinned[1] = prior["inode"]
            with mock.patch.object(reports.os, "stat", return_value=os.stat_result(pinned)):
                self.ingest(lost_conn)
            first_generation = self.cursor(lost_conn)["generation"]
            self.assertTrue(first_generation.endswith(":1"), first_generation)
            replacement = os.path.join(self.tmp.name, "replacement-lost.ndjson")
            with open(replacement, "w", encoding="utf-8") as handle:
                handle.write(line + "\n")
            os.replace(replacement, self.stream)
            stat_now = os.stat(self.stream)
            self.assertNotEqual(stat_now.st_ino, first_inode, "the replacement must have a new inode")
            warnings = self.ingest(lost_conn)
            self.assertTrue(any(w.startswith("recorder-restart:") for w in warnings), warnings)
            self.assertEqual(self.cursor(lost_conn)["generation"], f"{stat_now.st_dev}:{stat_now.st_ino}:2")
            replacement_rows = [row for row in self.rows_for("r-gen-lost", conn=lost_conn)
                                if f":mac:{stat_now.st_dev}:{stat_now.st_ino}:" in row["source_key"]]
            self.assertEqual(len(replacement_rows), 1, warnings)
            self.assertTrue(replacement_rows[0]["source_key"].startswith(
                f"r-gen-lost:mac:{stat_now.st_dev}:{stat_now.st_ino}:2:"), replacement_rows[0])
            before = self.rows(lost_conn)
            lost_conn.execute("DELETE FROM seat_recorder_cursors WHERE source=?", (self.stream,))
            warnings = self.ingest(lost_conn)
            self.assertEqual(warnings, [f"cursor-missing: {self.stream} has {len(replacement_rows)} stored "
                                        f"report rows for {stat_now.st_dev}:{stat_now.st_ino} but no cursor; no "
                                        "rows ingested. Restore the cursor or remove this source's rows. This "
                                        "is a report warning, not an enforcement or completion verdict."])
            self.assertEqual(self.rows(lost_conn), before, "a refused pass must not change the ledger")
            self.assertIsNone(self.cursor(lost_conn))

    def _two_ledgers(self):
        """Two ledgers keep their own cursor for the shared stream, so a runner restart loses nothing."""
        self.fresh_stream("two")
        seed_run(self.conn, "r-two", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
        other_path = os.path.join(self.tmp.name, "other.db")
        other = db.connect(other_path)
        self.addCleanup(other.close)
        seed_run(other, "r-two", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
        self.write_stream(mac_event(sandbox_line("touch", 60, "deny", "file-write-create", "/o/two")
                                    + "\nanjir:r-two", trace=1300, mach=1))
        self.ingest(self.conn)
        self.assertEqual(len(self.rows_for("r-two", conn=self.conn)), 1)
        self.assertEqual(len(self.rows_for("r-two", conn=other)), 0)
        self.ingest(other)
        self.assertEqual(len(self.rows_for("r-two", conn=other)), 1)
        self.assertEqual(self.cursor(self.conn)["byte_offset"], self.cursor(other)["byte_offset"])

    def _reuse_validation(self):
        """Reuse is validated by exact command/predicate/start identity: a changed argv starts a new recorder."""
        lines = [mac_event(sandbox_line("touch", 70, "deny", "file-write-create", "/o/rv")
                           + "\nanjir:r-reuse", trace=1400, mach=1)]
        d, argv = self.fixture_recorder(lines)
        first = self.ensure(argv)
        self.wait_lines(1)
        record_path = os.path.join(self.home, "runner", "mac-recorder.json")
        with open(record_path, encoding="utf-8") as handle:
            record = json.load(handle)
        with self.subTest(case="changed-argv"):
            tampered = dict(record, argv=["/usr/bin/log", "stream", "--style", "ndjson",
                                          "--predicate", "old predicate"])
            with open(record_path, "w", encoding="utf-8") as handle:
                json.dump(tampered, handle)
            second = self.ensure(argv)
            self.assertEqual(second["status"], "started", second)
            self.assertEqual(second["reason"], "argv-mismatch")
            self.assertEqual(second["previous_pid"], first["pid"])
            self.assertNotEqual(second["pid"], first["pid"])
            self.assertTrue(_alive(first["pid"]), "an upgrade must not kill the existing recorder")
            with open(record_path, encoding="utf-8") as handle:
                self.assertEqual(json.load(handle)["argv"], argv)
        with self.subTest(case="start-mismatch"):
            with open(record_path, encoding="utf-8") as handle:
                live = json.load(handle)
            with open(record_path, "w", encoding="utf-8") as handle:
                json.dump(dict(live, start="Mon Jan  1 00:00:00 2001"), handle)
            replaced = self.ensure(argv)
            self.assertEqual(replaced["status"], "started", replaced)
            self.assertEqual(replaced["reason"], "start-mismatch")
            self.assertNotEqual(replaced["pid"], live["pid"])
            self.assertTrue(_alive(live["pid"]), "a pid-reuse mismatch must not kill the running recorder")
        with self.subTest(case="dead-pid"):
            self._stop_fixture_recorders([d])
            self.assertTrue(any(name.startswith("exited-") for name in os.listdir(d)))
            with open(record_path, encoding="utf-8") as handle:
                stopped_pid = json.load(handle)["pid"]
            deadline = time.monotonic() + 10
            while True:
                try:
                    os.kill(stopped_pid, 0)
                except ProcessLookupError:
                    break
                if time.monotonic() >= deadline:
                    self.fail(f"stopped recorder pid {stopped_pid} still answers os.kill(pid, 0) after 10 seconds")
                time.sleep(0.01)
            for name in os.listdir(d):
                if name.startswith("started-"):
                    os.unlink(os.path.join(d, name))
            self._register_fixture(d)
            third = self.ensure(argv)
            self.assertEqual(third["status"], "started", third)
            self.assertEqual(third["reason"], "pid-dead")

    # ---------------- test_mac_marker_rate ----------------
    def test_mac_marker_rate(self):
        self._ctl_suppression()
        self._peak_is_stream_wide()
        self._warnings_are_not_a_verdict()

    def _ctl_suppression(self):
        """Control-path events are suppressed from report rows and kept as marker/self-test diagnostics."""
        policy = mac_policy()
        self.fresh_stream("ctl")
        seed_run(self.conn, "r-ctl", started=T1 - 5, ended=T1 + 60, policy=policy)
        marker = "/private/tmp/anjir-ctl/r-ctl:ctl-marker"
        self.write_stream(
            mac_event(sandbox_line("bash", 80, "deny", "file-write-create", marker)
                      + "\nanjir:r-ctl:ctl", trace=1500, mach=1),
            mac_event(sandbox_line("bash", 80, "deny", "file-write-create", "/private/tmp/anjir-ctl/"
                                   "r-ctl:ctl-sentinel") + "\nanjir:r-ctl:ctl", trace=1501, mach=2))
        warnings = self.ingest()
        self.assertEqual([r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-ctl"], [])
        joined = "\n".join(warnings)
        self.assertIn("ctl-suppressed: 2", joined)
        self.assertIn("marker-seen: r-ctl", joined)
        with self.subTest(case="ctl-tag-outside-control-dir"):
            # A control-profile event (`anjir:<run>:ctl`) whose path lies outside the control directory
            # is still a control diagnostic: suppression is by tag as well as by path (spec §6/§9).
            self.fresh_stream("ctltag")
            seed_run(self.conn, "r-ctltag", started=T1 - 5, ended=T1 + 60, policy=policy)
            self.write_stream(mac_event(sandbox_line("bash", 83, "deny", "file-write-create", "/outside/ctl")
                                        + "\nanjir:r-ctltag:ctl", trace=1504, mach=5))
            warnings = self.ingest()
            self.assertEqual(self.rows_for("r-ctltag"), [], warnings)
            self.assertTrue(any(w.startswith("ctl-suppressed: 1") for w in warnings), warnings)
        with self.subTest(case="ctl-path-without-tag-suffix"):
            # A control path is suppressed even when its tag lacks the `:ctl` suffix: the path itself is
            # outside every grant, so it can never become an ordinary denial row (spec §9/§10).
            self.fresh_stream("ctlpath")
            seed_run(self.conn, "r-ctlpath", started=T1 - 5, ended=T1 + 60, policy=policy)
            self.write_stream(mac_event(sandbox_line("bash", 82, "deny", "file-write-create",
                                                     "/private/tmp/anjir-ctl/r-ctlpath")
                                        + "\nanjir:r-ctlpath", trace=1503, mach=4))
            warnings = self.ingest()
            self.assertEqual(self.rows_for("r-ctlpath"), [], warnings)
            self.assertTrue(any(w.startswith("ctl-suppressed: 1") for w in warnings), warnings)
        with self.subTest(case="marker-missing"):
            self.fresh_stream("nomarker")
            seed_run(self.conn, "r-nomarker", started=T1 - 5, ended=T1 + 60, policy=policy)
            self.write_stream(mac_event(sandbox_line("bash", 81, "deny", "file-write-create", "/o/x")
                                        + "\nanjir:r-nomarker", trace=1502, mach=3))
            try:
                warnings = self.ingest()
            except BaseException as error:  # noqa: BLE001 - the assertion below names the property
                self.fail(f"ingestion raised {error!r}; a missing marker is a diagnostic, never a failure")
            self.assertFalse(any("marker-seen: r-nomarker" in w for w in warnings), warnings)
            # A missing marker is a diagnostic, never a fabricated report row or a new class.
            self.assertEqual([r["class"] for r in self.rows_for("r-nomarker")], ["denied"])
            self.assertTrue(any(w.startswith("stream-size:") for w in warnings), warnings)

    def _peak_is_stream_wide(self):
        """The peak is the busiest same-second count of all runs' matched events, duplicates included."""
        a = mac_policy()
        seed_run(self.conn, "r-a", started=T1 - 5, ended=T1 + 60, policy=a)
        seed_run(self.conn, "r-b", started=T1 - 5, ended=T1 + 60, policy=a)
        second = "2026-10-18 12:13:21.000000+0700"
        lines = []
        for index in range(5):
            lines.append(mac_event(sandbox_line("touch", 90, "deny", "file-write-create", f"/o/a{index}")
                                   + "\nanjir:r-a", at=second, trace=1600 + index, mach=index))
        for index in range(3):
            lines.append(mac_event(sandbox_line("touch", 91, "deny", "file-write-create", f"/o/b{index}")
                                   + "\nanjir:r-b", at=second, trace=1700 + index, mach=100 + index))
        # One duplicate copy of a run-b event: the duplicate count contributes to the peak.
        lines.append(lines[-1])
        self.fresh_stream("peak")
        self.write_stream(*lines)
        warnings = self.ingest()
        self.assertEqual(len(self.rows_for("r-a", "r-b")), 8, warnings)
        peaks = {row[0]: row[1] for row in self.conn.execute(
            "SELECT id, recorder_peak_rate FROM seat_runs WHERE id IN ('r-a','r-b')")}
        self.assertEqual(peaks, {"r-a": 9, "r-b": 9})
        self.assertEqual(sorted(r["count"] for r in self.rows_for("r-a", "r-b")),
                         [1, 1, 1, 1, 1, 1, 1, 2])
        with self.subTest(case="own-second-does-not-reset"):
            # A quieter later second never lowers a stored maximum.
            later = "2026-10-18 12:13:30.000000+0700"
            self.write_stream(mac_event(sandbox_line("touch", 92, "deny", "file-write-create", "/o/late")
                                        + "\nanjir:r-a", at=later, trace=1800, mach=200), mode="a")
            self.ingest()
            peaks = {row[0]: row[1] for row in self.conn.execute(
                "SELECT id, recorder_peak_rate FROM seat_runs WHERE id IN ('r-a','r-b')")}
            self.assertEqual(peaks, {"r-a": 9, "r-b": 9})

    def _warnings_are_not_a_verdict(self):
        """No report condition (marker, rate, loss, late) returns or changes an exit: warnings only."""
        self.fresh_stream("warn")
        seed_run(self.conn, "r-warn", started=T1 - 5, ended=T1 + 60, policy=mac_policy())
        self.write_stream(SPIKE54_HEADER)
        warnings = self.ingest()
        self.assertIsInstance(warnings, list)
        for warning in warnings:
            self.assertIsInstance(warning, str)
            self.assertNotIn("verdict", warning.lower())
            self.assertNotIn("exit", warning.lower())
        self.assertTrue(any(w.startswith("stream-size:") for w in warnings), warnings)

    # ---------------- test_late_reports ----------------
    def test_late_reports(self):
        self._closed_run_keeps_class_with_late()
        self._late_events_of_other_runs_raise_the_peak()
        self._containment_exit_ignores_report_conditions()

    def _containment_exit_ignores_report_conditions(self):
        """Spec §12: late rows, a missing marker and a high rate are reports; the query of an ended protected
        seat stays 0 and prints the late denial as a denial of its original run."""
        policy = mac_policy()
        self.fresh_stream("containment")
        seed_run(self.conn, "r-prot", started=T1 + 30, ended=T1 + 60, policy=policy, project="p-cont")
        self.conn.execute("UPDATE seat_runs SET sandbox_backend='mac-seatbelt', self_test='pass', "
                          "recorder_marker='marker-missing', recorder_peak_rate=99 WHERE id='r-prot'")
        second = "2026-10-18 12:14:00.000000+0700"
        lines = []
        for index, message in enumerate((
                sandbox_line("bash", 120, "deny", "file-write-create", "/o/p1"),
                sandbox_line("bash", 121, "deny", "file-write-create", HOME + "/.claude.json"),
                sandbox_line("bash", 122, "allow", "file-write-create", HOME + "/.npm/y"),
                sandbox_line("bash", 123, "allow", "file-write-create"))):
            lines.append(mac_event(message + "\nanjir:r-prot", at=second, trace=2200 + index, mach=index))
        self.write_stream(*lines)
        self.ingest()
        late = self.rows_for("r-prot")
        self.assertEqual([r["late"] for r in late], [1, 1, 1, 1], late)
        # The fixture is explicitly a Mac recorder row. Pin the query's documented platform seam instead
        # of relying on the unittest interpreter host.
        with mock.patch.object(reports, "_containment_platform", lambda: "darwin"):
            rc, text = reports.containment(self.conn, project_id="p-cont", slice="px8", since=T1)
        self.assertEqual(rc, 0, text)
        first = text.splitlines()[0]
        self.assertIn("seats=1 result=pass", first, text)
        self.assertIn("marker=marker-missing peak-events-per-second=99", text)
        self.assertIn("  denied count=1\n", text)
        self.assertIn("late=1 count=1", text)
        self.assertIn("  expected-denied count=1", text)
        self.assertIn("  allowed-shared count=1", text)
        self.assertIn("  unresolved count=1", text)

    def _closed_run_keeps_class_with_late(self):
        """An event ingested after the run row closed keeps its class and is marked late=1."""
        policy = mac_policy()
        seed_run(self.conn, "r-closed", started=T1 - 60, ended=T1 - 1, policy=policy)
        seed_run(self.conn, "r-open", started=T1 - 5, ended=None, policy=policy)
        cases = (
            ("denied", sandbox_line("bash", 100, "deny", "file-write-create", "/o/c1")),
            ("expected-denied", sandbox_line("bash", 101, "deny", "file-write-create",
                                             HOME + "/.claude.json")),
            ("allowed-shared", sandbox_line("bash", 102, "allow", "file-write-create",
                                            HOME + "/.npm/x")),
            ("unresolved", sandbox_line("bash", 103, "allow", "file-write-create")),
        )
        self.fresh_stream("late")
        lines = []
        for index, (cls, message) in enumerate(cases):
            lines.append(mac_event(message + "\nanjir:r-closed", trace=1900 + index, mach=index))
            lines.append(mac_event(message + "\nanjir:r-open", trace=1950 + index, mach=50 + index))
        self.write_stream(*lines)
        warnings = self.ingest()
        closed = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-closed"]
        opened = [r for r in self.rows() if json.loads(r["detail"])["run_id"] == "r-open"]
        self.assertEqual(sorted(r["class"] for r in closed), sorted(c[0] for c in cases), warnings)
        self.assertEqual(sorted(r["class"] for r in opened), sorted(c[0] for c in cases))
        self.assertEqual([r["late"] for r in closed], [1, 1, 1, 1])
        self.assertEqual([r["late"] for r in opened], [0, 0, 0, 0])
        self.assertEqual(sum(r["late"] for r in closed + opened), 4)

    def _late_events_of_other_runs_raise_the_peak(self):
        """A late event of another run in an overlapping second raises a closed run's stored peak."""
        policy = mac_policy()
        self.fresh_stream("otherpeak")
        seed_run(self.conn, "r-early", started=T1 + 30, ended=T1 + 60, policy=policy)
        seed_run(self.conn, "r-late", started=T1 + 30, ended=T1 + 60, policy=policy)
        second = "2026-10-18 12:14:00.000000+0700"  # T1 + 40: inside both intervals, no other subtest
        self.write_stream(mac_event(sandbox_line("bash", 110, "deny", "file-write-create", "/o/e1")
                                    + "\nanjir:r-early", at=second, trace=2000, mach=1))
        self.ingest()
        peak = self.conn.execute(
            "SELECT recorder_peak_rate FROM seat_runs WHERE id='r-early'").fetchone()[0]
        self.assertEqual(peak, 1)
        # Close both rows, then ingest two more events of the *other* run in the same second.
        self.conn.execute("UPDATE seat_runs SET ended_at=? WHERE id IN ('r-early','r-late')", (T1 + 60,))
        for index in range(2):
            self.write_stream(mac_event(sandbox_line("bash", 111, "deny", "file-write-create",
                                                     f"/o/l{index}") + "\nanjir:r-late", at=second,
                                        trace=2100 + index, mach=10 + index), mode="a")
        warnings = self.ingest()
        peaks = {row[0]: row[1] for row in self.conn.execute(
            "SELECT id, recorder_peak_rate FROM seat_runs WHERE id IN ('r-early','r-late')")}
        self.assertEqual(peaks, {"r-early": 3, "r-late": 3}, warnings)
        late = self.rows_for("r-late")
        self.assertEqual([r["late"] for r in late], [1, 1])
        self.assertEqual([r["class"] for r in late], ["denied", "denied"])


def _alive(pid):
    """Whether a pid is still a live process (never a signal-0-only guess: a zombie counts as gone)."""
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    if sys.platform == "darwin":
        try:
            info = process_identity.process_info(pid)
        except (OSError, ValueError):
            return False
        return info is not None and not info["zombie"]
    proc = subprocess.run(["/bin/ps", "-o", "stat=", "-p", str(pid)], capture_output=True, text=True)
    out = proc.stdout.strip()
    return bool(out) and not out.startswith("Z")
