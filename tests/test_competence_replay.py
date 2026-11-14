"""COMPETENCE R9 / AC10: the read-only replay over a ledger copy."""
import contextlib
import hashlib
import io
import os
import sqlite3
import tempfile
import unittest

from scripts import competence_replay

BASE_COLUMNS = ("id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL, seat TEXT NOT NULL, "
                "model TEXT NOT NULL, project_id TEXT, command TEXT NOT NULL DEFAULT '', "
                "cwd TEXT NOT NULL DEFAULT '', log TEXT NOT NULL DEFAULT '', started_at REAL NOT NULL, "
                "ended_at REAL, exit_code INTEGER, verdict TEXT, kind TEXT")
DAY = 86400.0

# (id, project, slice, phase, model, started, ended, verdict, kind)
ROWS = (
    ("d1", "p", "s", "develop", "m1", 1 * DAY, 1 * DAY + 10, "ok", None),
    ("d2", "p", "s", "develop", "m2", 2 * DAY, 2 * DAY + 10, "none", "seat"),
    ("r1", "p", "s", "code-review", "mr", 3 * DAY, 3 * DAY + 10, "blocking", None),
    ("r2", "p", "s", "code-review", "mr", 4 * DAY, 4 * DAY + 10, "ok", None),
    ("q1", "p", "s", "qa", "mr", 6 * DAY, 6 * DAY + 10, "ok", "seat"),
    ("f1", "p", "s", "first-pass", "mr", 2.5 * DAY, 2.5 * DAY + 10, "none", None),
    ("x1", "p", "s", "develop", "m1", 5 * DAY, 5 * DAY + 10, "error", "refusal"),
    ("o1", "p", "other", "code-review", "mr", 9 * DAY, 9 * DAY + 10, "ok", None),
    ("o2", "q", "s", "qa", "mr", 9 * DAY, 9 * DAY + 10, "ok", None),
)


def build(path, columns=BASE_COLUMNS, rows=ROWS):
    conn = sqlite3.connect(path)
    conn.execute(f"CREATE TABLE seat_runs({columns})")
    conn.executemany("INSERT INTO seat_runs(id, project_id, slice, phase, model, seat, started_at, ended_at,"
                     " verdict, kind) VALUES(?,?,?,?,?,'seat',?,?,?,?)",
                     [(r[0], r[1], r[2], r[3], r[4], r[5], r[6], r[7], r[8]) for r in rows])
    conn.commit()
    conn.close()


def digest(path):
    with open(path, "rb") as f:
        return hashlib.sha256(f.read()).hexdigest(), os.stat(path).st_mtime_ns


class TestReplay(unittest.TestCase):
    def setUp(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        self.dir = d.name
        self.copy = os.path.join(self.dir, "copy.db")

    def run_main(self, *args):
        out, err = io.StringIO(), io.StringIO()
        rc = competence_replay.main(list(args), stdout=out, stderr=err)
        return rc, out.getvalue(), err.getvalue()

    def test_exact_table_for_known_pairs(self):
        build(self.copy)
        rc, out, err = self.run_main(self.copy)
        self.assertEqual((rc, err), (0, ""))
        # d1 (m1) pairs with r1 (blocking -> fail) for code-review and q1 (ok) for qa; first-pass f1 has
        # verdict none so it pairs nothing. d2 (m2) pairs with r1 and q1 the same way. r2 is never first.
        want = "\n".join([
            "competence replay: copy.db",
            "executed runs read: 8",
            "pair: a develop run with the first later run of each phase first-pass, code-review, qa "
            "(same project and slice, verdict ok or blocking); blocking counts as fail",
            "",
            "model | pairs | ok | fail | fail_fraction | spacing_days min median max",
            "m1 | 2 | 1 | 1 | 0.500 | 3.00 3.00 3.00",
            "m2 | 2 | 1 | 1 | 0.500 | 3.00 3.00 3.00",
            "",
            "model | phase | runs | none | none_fraction",
            "m1 | develop | 1 | 0 | 0.000",
            "m2 | develop | 1 | 1 | 1.000",
            "mr | first-pass | 1 | 1 | 1.000",
            "mr | code-review | 3 | 0 | 0.000",
            "mr | qa | 2 | 0 | 0.000",
            ""])
        self.assertEqual(out, want)

    def test_deterministic_and_out_file_equals_stdout(self):
        build(self.copy)
        target = os.path.join(self.dir, "out.txt")
        first = self.run_main(self.copy, "--out", target)
        second = self.run_main(self.copy)
        self.assertEqual(first[1], second[1])
        with open(target, encoding="utf-8") as f:
            self.assertEqual(f.read(), first[1])

    def test_ledger_bytes_and_mtime_unchanged(self):
        build(self.copy)
        before = digest(self.copy)
        self.run_main(self.copy)
        self.assertEqual(digest(self.copy), before)
        self.assertEqual(sorted(os.listdir(self.dir)), ["copy.db"])

    def test_missing_path_exits_2_and_creates_nothing(self):
        missing = os.path.join(self.dir, "nope.db")
        rc, out, err = self.run_main(missing)
        self.assertEqual((rc, out), (2, ""))
        self.assertEqual(len(err.splitlines()), 1)
        self.assertEqual(os.listdir(self.dir), [])

    def test_non_sqlite_file_exits_2_and_is_untouched(self):
        with open(self.copy, "wb") as f:
            f.write(b"this is not a database at all, just text " * 10)
        before = digest(self.copy)
        rc, out, err = self.run_main(self.copy)
        self.assertEqual((rc, out), (2, ""))
        self.assertEqual(len(err.splitlines()), 1)
        self.assertEqual(digest(self.copy), before)

    def test_empty_sqlite_file_exits_2_without_creating_tables(self):
        sqlite3.connect(self.copy).close()
        before = digest(self.copy)
        rc, _, err = self.run_main(self.copy)
        self.assertEqual(rc, 2)
        self.assertEqual(len(err.splitlines()), 1)
        self.assertEqual(digest(self.copy), before)

    def test_pre_slice_shaped_ledger_without_kind_and_project(self):
        columns = ("id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL, seat TEXT NOT NULL, "
                   "model TEXT NOT NULL, started_at REAL NOT NULL, ended_at REAL, verdict TEXT")
        conn = sqlite3.connect(self.copy)
        conn.execute(f"CREATE TABLE seat_runs({columns})")
        conn.execute("INSERT INTO seat_runs VALUES('a','s','develop','seat','m1',1,2,'ok')")
        conn.execute("INSERT INTO seat_runs VALUES('b','s','qa','seat','mr',3,4,'blocking')")
        conn.commit()
        conn.close()
        rc, out, err = self.run_main(self.copy)
        self.assertEqual((rc, err), (0, ""))
        self.assertIn("m1 | 1 | 0 | 1 | 1.000 | -\n", out)
        self.assertIn("mr | qa | 1 | 0 | 0.000\n", out)

    def test_ledger_with_new_columns_and_events_table_replays(self):
        build(self.copy)
        conn = sqlite3.connect(self.copy)
        conn.execute("ALTER TABLE seat_runs ADD COLUMN stack TEXT")
        conn.execute("ALTER TABLE seat_runs ADD COLUMN tier TEXT")
        conn.execute("CREATE TABLE competence_events(id TEXT PRIMARY KEY)")
        conn.commit()
        conn.close()
        rc, out, _ = self.run_main(self.copy)
        self.assertEqual(rc, 0)
        self.assertIn("m1 | 2 | 1 | 1 | 0.500 | 3.00 3.00 3.00\n", out)

    def test_no_pairs_prints_marker(self):
        build(self.copy, rows=(("a", "p", "s", "develop", "m1", 1.0, 2.0, "ok", None),))
        rc, out, _ = self.run_main(self.copy)
        self.assertEqual(rc, 0)
        self.assertIn("(no pairs)\n", out)
        self.assertIn("m1 | develop | 1 | 0 | 0.000\n", out)

    def test_usage_error_exits_2(self):
        with contextlib.redirect_stderr(io.StringIO()):
            rc, out, _ = self.run_main()
        self.assertEqual((rc, out), (2, ""))


if __name__ == "__main__":
    unittest.main()
