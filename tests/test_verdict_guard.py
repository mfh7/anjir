"""VERDICT-GUARD: the task-scoped Claude review guards (C1, C2), the additive `seat_runs.task` column, and the
report-file verdict for runs that are not Pi JSON (C3).

The replay of the recorded R3.1 slice is the fixture: eight tasked `code-review` rows of one seat, seven of them
on a Claude model. Replayed launch by launch it refuses five of them per slice (today's behaviour) and none of
them per task. The Pi JSON path (C4) is pinned unchanged by `tests/test_pi_json_verdict.py`.

Every end-to-end case drives the real `anjir seat-run` CLI against the fixture runner of
`tests/test_seat_runs_process.py`, so the transport, launch validation, guard transaction and row writes are the
production ones; only the sandbox backend, completion, marker, ingestion and spawn edges are doubles.
"""
import os
import sqlite3
import subprocess
import unittest

import support  # noqa: F401  the whole-suite import rule: repo root plus the per-test environment wrapper
import anjirlib.core.db as db
import anjirlib.core.seat_runs as seat_runs
from support import Base
from test_seat_runs_process import MODEL, make_harness

SLICE = "r3-1"
PHASE = "code-review"
SEAT = "code-reviewer"
PROJECT = "p1"
CLAUDE = "claude-opus-5-5"
OTHER = "openai/gpt-6.1-sol"

# The replay of the recorded slice (docs/evidence/verdict-guard/ticket.md): true verdicts from each report's
# first line, in launch order. T6 r1 ran on a model that is not Claude.
REPLAY = (
    ("r-t6-1", "T6", OTHER, "blocking"),
    ("r-t6-2", "T6", CLAUDE, "blocking"),
    ("r-t6-3", "T6", CLAUDE, "blocking"),
    ("r-t7-1", "T7", CLAUDE, "blocking"),
    ("r-t7-2", "T7", CLAUDE, "blocking"),
    ("r-t8-1", "T8", CLAUDE, "blocking"),
    ("r-t8-2", "T8", CLAUDE, "ok"),
    ("r-t9-1", "T9", CLAUDE, "blocking"),
)
# The launches a per-slice count refuses today (ticket table): five, of which the process requires none.
PER_SLICE_REFUSED = {"r-t7-1", "r-t7-2", "r-t8-1", "r-t8-2", "r-t9-1"}


def memory_ledger(with_task=True):
    """An in-memory ledger of the declaration `db.SCHEMA`, with the additive `task` column unless asked not to."""
    conn = sqlite3.connect(":memory:")
    conn.row_factory = sqlite3.Row
    conn.executescript(db.SCHEMA)
    if with_task and "task" not in [row[1] for row in conn.execute("PRAGMA table_info(seat_runs)")]:
        conn.execute("ALTER TABLE seat_runs ADD COLUMN task TEXT")
    return conn


def insert_run(conn, rid, task, model, verdict, *, started, seat=SEAT, phase=PHASE, slice=SLICE,
               project=PROJECT):
    conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                 "ended_at,verdict,task) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)",
                 (rid, slice, phase, seat, model, project, "c", "/w", f"/w/{rid}.log", started, started,
                  verdict, task))


class TaskColumnTest(Base):
    """C1: a ledger without `seat_runs.task` gains the column additively; every existing row reads NULL."""

    def legacy_ledger(self):
        """A settled ledger whose `seat_runs` declaration predates the additive `task` column C1 adds.

        `db.SCHEMA` does not declare the column (the additive migration adds it), so `db.SCHEMA` itself is the
        genuine pre-slice declaration once `user_version` is 2 and no migration has run yet.
        """
        path = os.path.join(self.tmp.name, "legacy.db")
        self.assertNotIn("task TEXT", db.SCHEMA, "the base declaration must not carry the additive column")
        raw = sqlite3.connect(path, isolation_level=None)
        raw.executescript(db.SCHEMA)
        raw.execute("PRAGMA user_version=2")
        raw.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                    "ended_at,exit_code,verdict,verdict_line,actor) VALUES('r-old','r3-1','code-review',"
                    "'code-reviewer','claude-opus-5-5','p1','claude','/w','/w/old.log',10.0,20.0,0,'blocking',"
                    "'blocking: x','a-1')")
        raw.commit()
        raw.close()
        return path

    def test_old_ledger_gains_the_column_and_keeps_every_row(self):
        path = self.legacy_ledger()
        with sqlite3.connect(path) as probe:
            fixture_columns = [row[1] for row in probe.execute("PRAGMA table_info(seat_runs)")]
            self.assertNotIn("task", fixture_columns, "the fixture must not already carry the column")
            before = probe.execute(
                f"SELECT {', '.join(fixture_columns)} FROM seat_runs ORDER BY id").fetchall()
        conn = db.connect(path)
        self.addCleanup(conn.close)
        self.assertIn("task", [row[1] for row in conn.execute("PRAGMA table_info(seat_runs)")])
        row = conn.execute("SELECT * FROM seat_runs WHERE id='r-old'").fetchone()
        self.assertIsNone(row["task"])
        # no row is rewritten: every pre-existing column is byte-equal
        after = conn.execute(
            f"SELECT {', '.join(fixture_columns)} FROM seat_runs ORDER BY id").fetchall()
        self.assertEqual([tuple(item) for item in after], before)
        self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)

    def test_a_second_connect_leaves_the_column_alone(self):
        path = self.legacy_ledger()
        first = db.connect(path)
        first.close()
        conn = db.connect(path)
        self.addCleanup(conn.close)
        columns = [row[1] for row in conn.execute("PRAGMA table_info(seat_runs)")]
        self.assertEqual(columns.count("task"), 1)


class TaskGuardTest(unittest.TestCase):
    """C2: a tasked run's Claude history is its own task's rows; an untasked run keeps today's whole-slice read."""

    def setUp(self):
        self.conn = memory_ledger()
        self.addCleanup(self.conn.close)

    def guard(self, task, *, model=CLAUDE):
        return seat_runs.guard_rules(self.conn, SLICE, PHASE, SEAT, model, PROJECT, task)

    def replay(self, tasked):
        """Replay the slice launch by launch, returning {row id: rules} for each launch's own guard read."""
        conn = memory_ledger()
        self.addCleanup(conn.close)
        seen = {}
        for started, (rid, task, model, verdict) in enumerate(REPLAY):
            seen[rid] = list(seat_runs.guard_rules(conn, SLICE, PHASE, SEAT, CLAUDE, PROJECT,
                                                   task if tasked else None))
            insert_run(conn, rid, task, model, verdict, started=float(started))
        return seen

    def test_the_replay_is_allowed_per_task(self):
        seen = self.replay(tasked=True)
        self.assertEqual({rid: rules for rid, rules in seen.items() if rules}, {},
                         "no launch of the replay is refused when each launch names its task")

    def test_the_replay_keeps_todays_refusals_when_untasked(self):
        seen = self.replay(tasked=False)
        refused = {rid for rid, rules in seen.items() if rules}
        self.assertEqual(refused, PER_SLICE_REFUSED)
        self.assertEqual([rule.name for rule in seen["r-t9-1"]], ["claude-after-ok"])
        self.assertEqual([rule.name for rule in seen["r-t8-2"]], ["claude-two-blocks"])

    def test_a_third_claude_round_of_a_task_is_refused_naming_the_task(self):
        for started, (rid, task, model, verdict) in enumerate(REPLAY):
            insert_run(self.conn, rid, task, model, verdict, started=float(started))
        (rule,) = self.guard("T7")
        self.assertEqual(rule.name, "claude-two-blocks")
        self.assertIn("r-t7-1", rule.explanation)
        self.assertIn("r-t7-2", rule.explanation)
        self.assertIn("T7", rule.explanation, "the refusal names the task")

    def test_a_first_round_of_a_later_task_is_allowed(self):
        for started, (rid, task, model, verdict) in enumerate(REPLAY):
            insert_run(self.conn, rid, task, model, verdict, started=float(started))
        self.assertEqual(self.guard("T9"), [], "the T8 ok never counts for T9")
        self.assertEqual(self.guard("T10"), [])

    def test_an_untasked_run_over_the_same_rows_keeps_todays_answer(self):
        for started, (rid, task, model, verdict) in enumerate(REPLAY):
            insert_run(self.conn, rid, task, model, verdict, started=float(started))
        # Replayed launch by launch without a task, the count is today's per-slice one: five refusals.
        seen = self.replay(tasked=False)
        self.assertEqual({rid for rid, rules in seen.items() if rules}, PER_SLICE_REFUSED)
        self.assertEqual(seen["r-t9-1"][0].name, "claude-after-ok")
        self.assertNotIn("task", seen["r-t9-1"][0].explanation)
        self.assertNotIn("task", seen["r-t8-2"][0].explanation)

    def test_an_untasked_legacy_row_is_not_in_a_tasked_history(self):
        insert_run(self.conn, "r-legacy-ok", None, CLAUDE, "ok", started=1.0)
        insert_run(self.conn, "r-legacy-block", None, CLAUDE, "blocking", started=2.0)
        insert_run(self.conn, "r-legacy-block2", None, CLAUDE, "blocking", started=3.0)
        self.assertEqual(self.guard("T7"), [], "no untasked row is part of a tasked history")
        self.assertEqual(self.guard(None)[0].name, "claude-two-blocks", "an untasked run still reads them")

    def test_another_task_and_the_other_rules_are_unchanged(self):
        insert_run(self.conn, "r-other-task", "T8", CLAUDE, "ok", started=1.0)
        self.assertEqual(self.guard("T7"), [])
        self.assertEqual(self.guard(None)[0].name, "claude-after-ok")
        # model-separation and no-first-pass read the whole slice whatever the task is
        insert_run(self.conn, "r-first-pass", "T7", OTHER, "ok", started=3.0, phase="first-pass")
        qa = seat_runs.guard_rules(self.conn, SLICE, "qa", "behavior-verifier", OTHER, PROJECT, "T7")
        self.assertEqual([rule.name for rule in qa], ["model-separation"])
        empty = sqlite3.connect(":memory:")
        self.addCleanup(empty.close)
        empty.row_factory = sqlite3.Row
        empty.executescript(db.SCHEMA)
        self.assertEqual(seat_runs.guard_rules(empty, SLICE, "qa", "behavior-verifier", OTHER, PROJECT, "T7"),
                         [seat_runs.Rule("no-first-pass", f"slice {SLICE} has no first-pass run")])

    def test_a_ledger_without_the_column_has_no_tasked_history(self):
        legacy = memory_ledger(with_task=False)
        self.addCleanup(legacy.close)
        legacy.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                       "ended_at,verdict) VALUES('r-x',?,?,?,?,?,'c','/w','/l',1.0,1.0,'blocking')",
                       (SLICE, PHASE, SEAT, CLAUDE, PROJECT))
        legacy.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                       "ended_at,verdict) VALUES('r-y',?,?,?,?,?,'c','/w','/l',2.0,2.0,'blocked')",
                       (SLICE, PHASE, SEAT, CLAUDE, PROJECT))
        self.assertEqual(seat_runs.guard_rules(legacy, SLICE, PHASE, SEAT, CLAUDE, PROJECT, "T7"), [])
        self.assertEqual(len(seat_runs.guard_rules(legacy, SLICE, PHASE, SEAT, CLAUDE, PROJECT, None)), 1)

    def test_task_problem(self):
        self.assertIsNone(seat_runs.task_problem(None))
        for good in ("T7", "a", "A-Z.a_z-9", "x" * 64):
            with self.subTest(good=good):
                self.assertIsNone(seat_runs.task_problem(good))
        for bad in ("", "x" * 65, "a b", "a/b", "a:b", "T7\n", "tá7", 7):
            with self.subTest(bad=bad):
                self.assertTrue(seat_runs.task_problem(bad), bad)


class _FixtureCase(Base):
    """One fixture runner plus the helpers the CLI and report-file cases share."""

    n = 0

    def setUp(self):
        super().setUp()
        self.harness = make_harness(self, ledger=self.db)
        self.results = os.path.join(self.harness.repo, "results")
        os.makedirs(self.results, exist_ok=True)

    def argv_for(self, cmd, flags=(), *, log=None, **over):
        _FixtureCase.n += 1
        over.setdefault("phase", PHASE)
        over.setdefault("seat", "developer")
        argv, log = self.harness.cli_argv(cmd, log, serial=_FixtureCase.n, **over)
        if flags:
            at = argv.index("--")
            argv = argv[:at] + list(flags) + argv[at:]
        return argv, log

    def run_cli(self, cmd, flags=(), **over):
        argv, log = self.argv_for(cmd, flags, **over)
        proc = subprocess.run(argv, capture_output=True, text=True, cwd=self.harness.repo,
                              env=self.harness.cli_env(), timeout=120)
        return proc, log

    def row_for(self, log):
        found = [row for row in self.harness.rows() if row["log"] == log]
        self.assertEqual(len(found), 1, found)
        return found[0]

    def child(self, code):
        return self.harness.command(code)


class TaskCliTest(_FixtureCase):
    """C1: the flag is optional and single; a repeat, an empty value and a bad character refuse before any child."""

    def test_the_value_is_stored(self):
        proc, log = self.run_cli(self.child("print('OK')"), ["--task=T7"])
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(self.row_for(log)["task"], "T7")
        self.assertEqual(self.harness.spawns(), ["spawn"])

    def test_without_the_flag_the_row_has_no_task(self):
        proc, log = self.run_cli(self.child("print('OK')"))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIsNone(self.row_for(log)["task"])

    def test_bad_values_are_refused_before_any_child(self):
        """A repeat is the CLI's own argument error; an empty or malformed value is a recorded refusal.

        Both refuse before any child starts; `--task` mirrors `--brief`, whose repeat is an argument error and
        whose unusable value is recorded as one ended `kind=refusal` row.
        """
        sentinel = os.path.join(self.harness.root, "sentinel")
        code = f"open({sentinel!r}, 'w').close()"
        cases = (
            ("a repeat", ["--task=T7", "--task=T8"], "--task given twice", None),
            ("an empty value", ["--task="], "--task is empty", "--task is empty"),
            ("a bad character", ["--task=T 7"], "invalid task T 7", "invalid task T 7"),
            ("a path character", ["--task=a/b"], "invalid task a/b", "invalid task a/b"),
            ("too long", ["--task=" + "x" * 65], "invalid task " + "x" * 65,
             "invalid task " + "x" * 65),
        )
        for name, flags, message, recorded in cases:
            with self.subTest(case=name):
                rows, spawns = len(self.harness.rows()), len(self.harness.spawns())
                proc, log = self.run_cli(self.child(code), flags)
                self.assertEqual(proc.returncode, 2, proc.stderr)
                self.assertIn(message, proc.stderr)
                self.assertTrue(proc.stderr.startswith("anjir: seat-run: "), proc.stderr)
                self.assertEqual(len(self.harness.rows()), rows + int(recorded is not None),
                                 "a repeated flag writes no row")
                if recorded is not None:
                    refusal = self.harness.refusals()[-1]
                    self.assertEqual((refusal["kind"], refusal["refusal_reason"]),
                                     ("refusal", recorded))
                    self.assertIsNone(refusal["task"], "a refused task is never stored")
                    self.assertIsNotNone(refusal["ended_at"])
                self.assertEqual(len(self.harness.spawns()), spawns, "no child is ever started")
                self.assertFalse(os.path.exists(log))
                self.assertFalse(os.path.exists(sentinel))


def _write(path, data):
    """Fixture-owned Python that creates the report file with `data`."""
    return (f"p = {path!r}\n"
            "os.makedirs(os.path.dirname(p), exist_ok=True)\n"
            f"open(p, 'wb').write({data!r})\n")


class ReportVerdictTest(_FixtureCase):
    """C3: with `--result-root`/`--result-file` and no `--pi-json`, the fresh report file is the only evidence."""

    def seat(self, code, name, *, root=None, flags=None, **over):
        root = self.results if root is None else root
        flags = ([f"--result-root={root}", f"--result-file={name}"] if flags is None else flags)
        return self.run_cli(self.child(code), flags, **over)

    def verdict(self, log):
        row = self.row_for(log)
        self.assertEqual(row["kind"], "seat")
        return row["verdict"], row["verdict_line"]

    def test_a_fresh_file_first_line_is_the_verdict(self):
        path = os.path.join(self.results, "fresh/result.txt")
        proc, log = self.seat("import os\n" + _write(path, b"OK\n\nblocking: a later line\n")
                              + "print('still working')", "fresh/result.txt")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(self.verdict(log), ("ok", "OK"), "only the first nonempty line counts")

    def test_a_blocking_first_line_is_recorded(self):
        path = os.path.join(self.results, "blocking/result.txt")
        proc, log = self.seat("import os\n" + _write(path, b"blocking: the change is not safe\n")
                              + "print('OK')", "blocking/result.txt")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(self.verdict(log), ("blocking", "blocking: the change is not safe"),
                         "the log's OK is never read")

    def test_a_missing_file_records_none_with_one_diagnostic(self):
        proc, log = self.seat("print('OK')", "missing/result.txt")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(self.verdict(log), ("none", None))
        self.assertEqual(len([line for line in proc.stderr.splitlines()
                              if "result file evidence unavailable" in line]), 1, proc.stderr)
        self.assertIn("was not created", proc.stderr)

    def test_a_stale_file_records_none_with_one_diagnostic(self):
        path = os.path.join(self.results, "stale/result.txt")
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "wb") as handle:
            handle.write(b"OK\n")
        proc, log = self.seat("print('OK')", "stale/result.txt")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(self.verdict(log), ("none", None), "the log's OK never rescues a stale file")
        self.assertEqual(len([line for line in proc.stderr.splitlines()
                              if "result file evidence unavailable" in line]), 1, proc.stderr)

    def test_a_file_outside_the_root_records_none(self):
        outside = os.path.join(self.harness.repo, "escape.txt")
        proc, log = self.seat("import os\n" + _write(outside, b"OK\n") + "print('OK')", "../escape.txt")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(self.verdict(log), ("none", None))
        self.assertIn("resolves outside", proc.stderr)

    def test_a_first_line_without_a_verdict_records_none(self):
        path = os.path.join(self.results, "prose/result.txt")
        proc, log = self.seat("import os\n" + _write(path, b"still working on the cleanup\n")
                              + "print('OK')", "prose/result.txt")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(self.verdict(log), ("none", None))
        self.assertIn("no verdict", proc.stderr)

    def test_a_nonzero_exit_still_records_error(self):
        path = os.path.join(self.results, "exit/result.txt")
        proc, log = self.seat("import os, sys\n" + _write(path, b"OK\n") + "sys.exit(3)", "exit/result.txt")
        self.assertEqual(proc.returncode, 3, proc.stderr)
        self.assertEqual(self.verdict(log), ("error", "OK"))
        # a nonzero exit is the raw status rule: it records `error` and prints no evidence diagnostic
        self.assertNotIn("result file evidence unavailable", proc.stderr)
        # even with no usable file at all: the status rule wins before the diagnostic is decided
        proc, log = self.seat("import sys\nsys.exit(3)", "exit/missing.txt")
        self.assertEqual(proc.returncode, 3, proc.stderr)
        self.assertEqual(self.verdict(log), ("error", None))
        self.assertNotIn("result file evidence unavailable", proc.stderr)

    def test_without_the_pair_the_whole_log_is_read(self):
        proc, log = self.run_cli(self.child("print('working'); print('blocking: logged')"))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(self.verdict(log), ("blocking", "blocking: logged"))
        proc, log = self.run_cli(self.child("print('OK')"))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(self.verdict(log), ("ok", "OK"))

    def test_the_request_carries_the_pair_without_the_pi_flag(self):
        path = os.path.join(self.results, "payload/result.txt")
        proc, log = self.seat("import os\n" + _write(path, b"OK\n"), "payload/result.txt")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        payload = self.harness.seen_payloads()[-1]
        self.assertEqual((payload["result_root"], payload["result_file"]),
                         (self.results, "payload/result.txt"))
        self.assertIs(payload["pi_json"], False)
