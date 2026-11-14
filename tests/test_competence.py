"""COMPETENCE: ledger schema (Task 2), labels from the CLI to the executed row (Task 3), events at run close
(Task 4). Later tasks add standing, admission and the commands to this file."""
import dataclasses
import hashlib
import io
import itertools
import json
import os
import random
import re
import sqlite3
import stat
import types
import unittest
from contextlib import closing, redirect_stderr
from unittest import mock

import support  # noqa: F401  shared test isolation and the facade guard
import anjirlib.core.competence as competence
import anjirlib.core.config as config
import anjirlib.core.db as db
import anjirlib.core.paths as paths
import anjirlib.core.seat_recorder as seat_recorder
import anjirlib.core.seat_runner as seat_runner
import anjirlib.core.sync as sync
import test_seat_runner as tsr  # attribute use only: importing its classes would rediscover their tests
from anjirlib.cli import main as cli
from anjirlib.core.errors import AnjirError
from support import Base

from test_seat_runs_process import FIXTURE_LABELS  # noqa: E402

FIXTURES = os.path.join(os.path.dirname(os.path.abspath(__file__)), "fixtures")


def fixture_text(name):
    with open(os.path.join(FIXTURES, name), encoding="utf-8") as handle:
        return handle.read()


def read_text(path):
    with open(path, encoding="utf-8") as handle:
        return handle.read()


def file_digest(path):
    with open(path, "rb") as handle:
        return hashlib.sha256(handle.read()).hexdigest()


PRE_SCHEMA = fixture_text("pre_competence_ledger.sql")
PRE_MIGRATIONS = json.loads(fixture_text("pre_competence_migrations.json"))
_OBJECT = re.compile(r"CREATE\s+(?:UNIQUE\s+)?(?:TABLE|INDEX)\s+IF NOT EXISTS\s+(\w+)")


def pre_slice_complete(conn):
    """A frozen copy of the pre-slice `db._schema_complete` (master 0.28.0), over the frozen schema text."""
    if str(conn.execute("PRAGMA journal_mode").fetchone()[0]).lower() != "wal":
        return False
    names = {row[0] for row in conn.execute("SELECT name FROM sqlite_master WHERE type IN ('table','index')")}
    if not (set(_OBJECT.findall(PRE_SCHEMA)) | {"messages_verdict", "messages_pair"}) <= names:
        return False
    for table, column in PRE_MIGRATIONS:
        if column not in {row[1] for row in conn.execute(f"PRAGMA table_info({table})")}:
            return False
    return True


def add_run(conn, run_id, phase, seat, *, slice="s1", project="p1", model="m1", actor="a1", stack="py",
            tier="mid", started=100.0, ended=None, verdict=None, kind=None):
    conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,"
                 "verdict,actor,stack,tier,kind) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                 (run_id, slice, phase, seat, model, project, "claude", "/w", f"/w/{run_id}.log", started, ended,
                  verdict, actor, stack, tier, kind))


def events(conn, **where):
    clause = " AND ".join(f'"{key}"=?' for key in where) or "1"
    return [dict(row) for row in conn.execute(
        f"SELECT * FROM competence_events WHERE {clause} ORDER BY at, id", tuple(where.values()))]


class LedgerCase(Base):
    def count(self, table="competence_events"):
        return self.conn.execute(f"SELECT COUNT(*) FROM {table}").fetchone()[0]

    def sample_event(self, **over):
        fields = dict(machine="m" * 32, at=1000.0, kind="calibration", actor="a1", model="mod", stack="py",
                      tier="mid", source="calibration", result="ok", by="user")
        fields.update(over)
        return competence.new_event(**fields)


# ---------------------------------------------------------------------------------------------------------
# Task 2: additive schema (AC3)
# ---------------------------------------------------------------------------------------------------------

class SchemaTest(LedgerCase):
    def assert_migrated(self, conn):
        columns = {row[1] for row in conn.execute("PRAGMA table_info(seat_runs)")}
        self.assertTrue({"stack", "tier"} <= columns)
        names = {row[0] for row in conn.execute("SELECT name FROM sqlite_master WHERE type IN ('table','index')")}
        self.assertTrue({"competence_events", "competence_events_auto"} <= names, names)
        triggers = {row[0] for row in conn.execute("SELECT name FROM sqlite_master WHERE type='trigger'")}
        self.assertEqual(len([t for t in triggers if t.startswith("competence_events")]), 2, triggers)
        self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
        self.assertEqual([row[1] for row in conn.execute("PRAGMA table_info(competence_events)")],
                         list(competence.EVENT_FIELDS))

    def test_fresh_ledger_has_columns_table_indexes_triggers(self):
        self.assert_migrated(self.conn)

    def old_ledger(self, name="old.db"):
        path = os.path.join(self.tmp.name, name)
        raw = sqlite3.connect(path, isolation_level=None)
        raw.executescript(PRE_SCHEMA)
        raw.execute("PRAGMA user_version=2")
        raw.execute("INSERT INTO projects(project_id, file, seen_at) VALUES('p1', NULL, 1.0)")
        raw.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                    "ended_at,exit_code,verdict,actor) VALUES('r-old','s','develop','dev','m1','p1','c','/w','/l',"
                    "1.0,2.0,0,'ok','a1')")
        raw.close()
        return path

    def dump(self, path, table):
        raw = sqlite3.connect(path)
        try:
            return raw.execute(f"SELECT * FROM {table} ORDER BY 1").fetchall()
        finally:
            raw.close()

    def test_pre_slice_ledger_migrates_additively(self):
        path = self.old_ledger()
        before = {"seat_runs": self.dump(path, "seat_runs"), "projects": self.dump(path, "projects")}
        with closing(sqlite3.connect(path)) as probe:
            self.assertTrue(probe.execute("PRAGMA table_info(seat_runs)").fetchall())
        conn = db.connect(path)
        self.addCleanup(conn.close)
        self.assert_migrated(conn)
        # existing rows byte-equal on every old column; the new columns hold NULL
        with closing(sqlite3.connect(path)) as probe:
            old_columns = [row[1] for row in probe.execute("PRAGMA table_info(seat_runs)")
                           if row[1] not in ("stack", "tier", "task")]
        after = conn.execute(f"SELECT {', '.join(old_columns)} FROM seat_runs ORDER BY 1").fetchall()
        self.assertEqual([tuple(row) for row in after], before["seat_runs"])
        self.assertEqual(self.dump(path, "projects"), before["projects"])
        row = conn.execute("SELECT stack, tier FROM seat_runs").fetchone()
        self.assertEqual((row["stack"], row["tier"]), (None, None))
        self.assertTrue(pre_slice_complete(conn), "the pre-slice completeness probe must pass on the new ledger")
        self.assertEqual(competence.read_events(conn), [])

    def test_config_db_unchanged_by_competence_operations(self):
        config_path = os.path.join(self.tmp.name, "config.db")
        self.assertTrue(os.path.exists(config_path))
        with db.tx(self.conn):
            competence.insert_event(self.conn, self.sample_event())
        self.conn.execute("PRAGMA wal_checkpoint(TRUNCATE)")
        digest = file_digest(config_path)
        with closing(sqlite3.connect(config_path)) as probe:
            version = probe.execute("PRAGMA user_version").fetchone()[0]
        with db.tx(self.conn):
            competence.insert_event(self.conn, self.sample_event())
        competence.read_events(self.conn)
        competence.machine_id(self.conn)
        again = db.connect(self.db)
        again.close()
        self.assertEqual(file_digest(config_path), digest)
        with closing(sqlite3.connect(config_path)) as probe:
            self.assertEqual(probe.execute("PRAGMA user_version").fetchone()[0], version)

    def test_old_reader_still_works_on_migrated_ledger(self):
        """The migration step only, on a detached copy: a pre-slice reader and writer keep working."""
        path = self.old_ledger("detached.db")
        db.connect(path).close()
        raw = sqlite3.connect(path)
        self.addCleanup(raw.close)
        self.assertEqual(raw.execute("SELECT id, verdict FROM seat_runs").fetchall(), [("r-old", "ok")])
        raw.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at) "
                    "VALUES('r-new','s','plan','pm','m','p1','c','/w','/l2',3.0)")
        raw.commit()
        self.assertEqual(raw.execute("SELECT COUNT(*) FROM seat_runs").fetchone()[0], 2)

    def test_user_version_stays_two_on_every_path(self):
        self.assertEqual(self.conn.execute("PRAGMA user_version").fetchone()[0], 2)
        for version in (0, 1, 2):
            path = os.path.join(self.tmp.name, f"v{version}.db")
            raw = sqlite3.connect(path, isolation_level=None)
            raw.executescript(PRE_SCHEMA)
            if version == 0:
                raw.executescript("DROP TABLE occupancies; DROP TABLE lineages;")
            raw.execute(f"PRAGMA user_version={version}")
            raw.close()
            conn = db.connect(path)
            self.addCleanup(conn.close)
            self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2, version)
            self.assert_migrated(conn)

    def test_update_and_delete_abort(self):
        with db.tx(self.conn):
            competence.insert_event(self.conn, self.sample_event(id="e" * 32))
        for sql in ("UPDATE competence_events SET result='fail'", "DELETE FROM competence_events"):
            with self.subTest(sql=sql):
                with self.assertRaises(sqlite3.DatabaseError) as raised:
                    self.conn.execute(sql)
                self.assertIn("append-only", str(raised.exception))
        self.assertEqual(self.count(), 1)

    def test_duplicate_id_and_duplicate_automatic_key_add_nothing(self):
        first = self.sample_event(id="a" * 32, kind="run", source="real-task", seat_run="r-1")
        with db.tx(self.conn):
            self.assertTrue(competence.insert_event(self.conn, first))
            self.assertFalse(competence.insert_event(self.conn, dict(first)))  # same id
            again = self.sample_event(id="b" * 32, kind="run", source="real-task", seat_run="r-1")
            self.assertFalse(competence.insert_event(self.conn, again))  # new id, same (kind, seat_run, subject)
            other = self.sample_event(id="c" * 32, kind="review", source="review", seat_run="r-1",
                                      subject_run="r-0")
            self.assertTrue(competence.insert_event(self.conn, other))
            self.assertFalse(competence.insert_event(self.conn, self.sample_event(
                id="d" * 32, kind="review", source="review", seat_run="r-1", subject_run="r-0")))
        self.assertEqual(self.count(), 2)

    def test_unique_index_does_not_touch_manual_events(self):
        with db.tx(self.conn):
            for index in range(3):
                self.assertTrue(competence.insert_event(self.conn, self.sample_event(id=f"{index}" * 32)))
        self.assertEqual(self.count(), 3)

    def test_unique_index_without_ignore_raises(self):
        with db.tx(self.conn):
            competence.insert_event(self.conn, self.sample_event(kind="run", seat_run="r-1"))
        with self.assertRaises(sqlite3.IntegrityError):
            with db.tx(self.conn):
                competence.insert_event(self.conn, self.sample_event(kind="run", seat_run="r-1"), ignore=False)

    def test_readonly_connect_to_unmigrated_ledger_yields_no_events(self):
        path = self.old_ledger("ro.db")
        migrated = db.connect(path)  # a ledger with a settled config sibling, then rebuilt without the table
        migrated.close()
        raw = sqlite3.connect(path, isolation_level=None)
        raw.executescript("DROP TRIGGER competence_events_no_update; DROP TRIGGER competence_events_no_delete;"
                          " DROP TABLE competence_events;")
        raw.execute("PRAGMA journal_mode=DELETE")
        raw.close()
        ro = db.connect(path, readonly=True)
        self.addCleanup(ro.close)
        self.assertEqual(competence.read_events(ro), [])
        self.assertIsNone(ro.execute("SELECT name FROM sqlite_master WHERE name='competence_events'").fetchone())

    def test_reader_returns_events_ordered_by_time_then_id(self):
        with db.tx(self.conn):
            for event_id, at in (("b" * 32, 5.0), ("a" * 32, 5.0), ("c" * 32, 1.0)):
                competence.insert_event(self.conn, self.sample_event(id=event_id, at=at))
        self.assertEqual([(e["at"], e["id"][0]) for e in competence.read_events(self.conn)],
                         [(1.0, "c"), (5.0, "a"), (5.0, "b")])

    def test_schema_statements_split_the_triggers_whole(self):
        statements = list(db._schema_statements())
        triggers = [s for s in statements if s.startswith("CREATE TRIGGER")]
        self.assertEqual(len(triggers), 2)
        self.assertTrue(all(t.endswith("END;") for t in triggers), triggers)


# ---------------------------------------------------------------------------------------------------------
# Task 3: labels from the CLI to the executed row (AC1, AC2)
# ---------------------------------------------------------------------------------------------------------

# The payload keys of an executable request before COMPETENCE (frozen), and the pre-slice runner's check.
FROZEN_KEYS = frozenset({"kind", "mode", "slice", "phase", "seat", "model", "argv", "cwd", "project_id", "db_path",
                         "log", "brief_path", "brief_sha256", "env", "env_names", "override", "harness_ref",
                         "resume_run", "guard_rules", "actor", "seat_address", "gap_line", "pf_inputs"})


def frozen_pre_slice_check(payload):
    """Copy of the pre-slice key rule: any key outside the frozen set refuses with the exact old text."""
    unknown = set(payload) - FROZEN_KEYS
    if unknown:
        raise AnjirError(f"unknown run payload fields: {', '.join(sorted(map(str, unknown)))}", 2)


class LabelTest(unittest.TestCase):
    def test_labels_from_args(self):
        self.assertEqual(competence.labels_from_args([], []), (None, None))
        self.assertEqual(competence.labels_from_args(["py"], ["mid"]), ({"stack": "py", "tier": "mid"}, None))
        for stacks, tiers in ((["py"], []), ([], ["mid"]), (["a", "b"], ["mid"]), (["a"], ["low", "mid"]),
                              (["Py"], ["mid"]), (["1py"], ["mid"]), (["a" * 21], ["mid"]), ([""], ["mid"]),
                              (["py"], ["medium"]), (["py"], ["MID"]), (["py"], [""])):
            with self.subTest(stacks=stacks, tiers=tiers):
                labels, error = competence.labels_from_args(stacks, tiers)
                self.assertIsNone(labels)
                self.assertTrue(error and "\n" not in error, error)
        self.assertEqual(competence.labels_from_args(["a" * 20], ["high"])[0], {"stack": "a" * 20, "tier": "high"})
        self.assertEqual(competence.labels_from_args(["abap-oo"], ["low"])[0]["stack"], "abap-oo")

    def test_label_problem(self):
        self.assertIsNone(competence.label_problem({"stack": "py", "tier": "mid"}))
        for bad in (None, "py", [], {}, {"stack": "py"}, {"tier": "mid"}, {"stack": "py", "tier": "x"},
                    {"stack": "Py", "tier": "mid"}, {"stack": 1, "tier": "mid"},
                    {"stack": "py", "tier": "mid", "extra": 1}, {"stack": None, "tier": "mid"}):
            with self.subTest(bad=bad):
                self.assertIsNotNone(competence.label_problem(bad))


class PayloadValidationTest(unittest.TestCase):
    def payload(self, **over):
        payload = tsr.seat_payload(mode="execute", pf_inputs={"head": [], "estimate": [], "basis": []})
        payload.update(over)
        return payload

    def test_unlabelled_and_labelled_payloads_validate(self):
        seat_runner.validate_payload("run", self.payload())
        seat_runner.validate_payload("run", self.payload(competence={"stack": "py", "tier": "mid"}))
        refuse = tsr.seat_payload(competence={"stack": "py", "tier": "low"})
        seat_runner.validate_payload("run", refuse)

    def test_malformed_competence_is_refused(self):
        for bad in (None, "py", {}, {"stack": "py"}, {"stack": "py", "tier": "x"}, {"stack": "Py", "tier": "mid"},
                    {"stack": "py", "tier": "mid", "x": 1}, ["py", "mid"]):
            with self.subTest(bad=bad):
                with self.assertRaises(AnjirError) as raised:
                    seat_runner.validate_payload("run", self.payload(competence=bad))
                self.assertEqual(raised.exception.code, 2)
                self.assertIn("competence", str(raised.exception))

    def test_frozen_pre_slice_check_refuses_labelled_and_accepts_unlabelled(self):
        frozen_pre_slice_check(self.payload())
        with self.assertRaises(AnjirError) as raised:
            frozen_pre_slice_check(self.payload(competence={"stack": "py", "tier": "mid"}))
        self.assertEqual(str(raised.exception), "unknown run payload fields: competence")

    def test_protocol_version_and_seat_keys_unchanged(self):
        self.assertEqual(seat_runner.PROTOCOL_VERSION, 1)
        self.assertNotIn("competence", seat_runner.SEAT_KEYS)
        self.assertEqual(seat_runner.SEAT_KEYS | {"pf_inputs"}, FROZEN_KEYS | {"refusal_reason"})


class RecorderPayloadTest(Base):
    """AC1: the recorder sends exactly the pre-slice keys, plus `competence` only when both labels are given."""

    def setUp(self):
        super().setUp()
        self.work = os.path.join(self.tmp.name, "work")
        os.makedirs(self.work)
        self.brief = os.path.join(self.work, "brief.md")
        with open(self.brief, "w", encoding="utf-8") as handle:
            handle.write("writable-root: /x\n")
        self.sent = []

        def fake_request(payload, stdin, stdout, stderr):
            self.sent.append(payload)
            return 0

        for patcher in (mock.patch.object(seat_recorder, "request_run", fake_request),
                        mock.patch.object(seat_recorder, "_project_of", lambda cwd: "proj"),
                        mock.patch.object(seat_recorder, "_announce_build", lambda stderr: None)):
            patcher.start()
            self.addCleanup(patcher.stop)

    def run_seat(self, **kwargs):
        log = os.path.join(self.work, f"run{len(self.sent)}.log")
        out = io.StringIO()
        with redirect_stderr(out):
            code = seat_recorder.run_seat(["claude", "-p"], "s1", "develop", "code-writer", "m1", log,
                                          brief=self.brief, stderr=out, stdout=io.StringIO(), stdin=io.StringIO(),
                                          **kwargs)
        return code

    def test_unlabelled_payload_is_the_pre_slice_key_set(self):
        self.assertEqual(self.run_seat(), 0)
        self.assertEqual(set(self.sent[-1]), FROZEN_KEYS)

    def test_labelled_payload_adds_exactly_competence(self):
        self.assertEqual(self.run_seat(competence={"stack": "py", "tier": "mid"}), 0)
        self.assertEqual(set(self.sent[-1]), FROZEN_KEYS | {"competence"})
        self.assertEqual(self.sent[-1]["competence"], {"stack": "py", "tier": "mid"})

    def test_labelled_refuse_mode_payload_carries_competence_too(self):
        log = os.path.join(self.work, "refuse.log")
        with redirect_stderr(io.StringIO()):
            seat_recorder.run_seat(["claude", "-p"], "s1", "develop", "code-writer", "m1", log, brief=None,
                                   competence={"stack": "py", "tier": "low"}, stderr=io.StringIO(),
                                   stdout=io.StringIO(), stdin=io.StringIO())
        self.assertEqual(self.sent[-1]["mode"], "refuse")
        self.assertEqual(self.sent[-1]["competence"], {"stack": "py", "tier": "low"})


class CliLabelTest(Base):
    """AC1: one flag alone, repeats, a bad tier and a bad stack exit 2 before any runner contact."""

    def run_cli(self, *labels):
        argv = ["seat-run", "--slice", "s1", "--phase", "develop", "--seat", "code-writer", "--model", "m1",
                "--log", os.path.join(self.tmp.name, "x.log"), *labels, "--", "true"]
        with mock.patch.object(seat_recorder, "run_seat", return_value=0) as run_seat, \
                mock.patch.object(seat_recorder, "request_run") as request, \
                redirect_stderr(io.StringIO()) as err:
            code = cli.main(argv)
        return code, run_seat, request, err.getvalue()

    def test_both_flags_reach_the_recorder(self):
        code, run_seat, request, _ = self.run_cli("--stack", "py", "--tier", "mid")
        self.assertEqual(code, 0)
        self.assertEqual(run_seat.call_args.kwargs["competence"], {"stack": "py", "tier": "mid"})
        request.assert_not_called()

    def test_neither_flag_passes_none(self):
        code, run_seat, _, _ = self.run_cli()
        self.assertEqual(code, 0)
        self.assertIsNone(run_seat.call_args.kwargs["competence"])

    def test_the_five_exit_two_cases_make_no_runner_contact(self):
        cases = {
            "stack alone": ("--stack", "py"),
            "tier alone": ("--tier", "mid"),
            "repeat": ("--stack", "py", "--stack", "go", "--tier", "mid"),
            "repeat tier": ("--stack", "py", "--tier", "mid", "--tier", "low"),
            "bad tier": ("--stack", "py", "--tier", "medium"),
            "bad stack": ("--stack", "Py", "--tier", "mid"),
        }
        for name, labels in cases.items():
            with self.subTest(name):
                code, run_seat, request, err = self.run_cli(*labels)
                self.assertEqual(code, 2, err)
                run_seat.assert_not_called()
                request.assert_not_called()
                self.assertIn("anjir: seat-run:", err)


class ExecutedRowLabelTest(tsr.OrchestrationFixture):
    """The runner stores the pair on the executed row; a refusal row does not."""

    def test_executed_row_stores_stack_and_tier(self):
        conn = self.call(self.payload(competence=dict(FIXTURE_LABELS)))
        self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
        row = self.ledger_row(conn.frames[-1][1]["run_id"])
        self.assertEqual((row["stack"], row["tier"], row["kind"]), ("fixture", "mid", "seat"))

    def test_unlabelled_executed_row_has_null_pair(self):
        # R6: an unlabelled `develop` is refused, so the unlabelled executed row is a review-phase one
        conn = self.call(self.payload(phase="first-pass"))
        self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
        row = self.ledger_row(conn.frames[-1][1]["run_id"])
        self.assertEqual((row["stack"], row["tier"]), (None, None))

    def test_refusal_row_does_not_store_the_pair(self):
        payload = self.payload(competence=dict(FIXTURE_LABELS), brief_sha256="0" * 64)
        conn = self.call(payload)
        self.assertEqual(conn.frames[0][0], "refused", conn.frames)
        row = self.ledger_row(conn.frames[0][1]["run_id"])
        self.assertEqual((row["kind"], row["stack"], row["tier"]), ("refusal", None, None))

    def test_transport_refuses_malformed_competence_before_any_row(self):
        frame = seat_runner.request_frame("run", self.payload(competence={"stack": "py"}))
        with self.assertRaises(AnjirError):
            seat_runner.validate_frame(frame, "request")
        self.assertEqual(self.rows(), [])


# ---------------------------------------------------------------------------------------------------------
# Task 4: events written at run close (AC4)
# ---------------------------------------------------------------------------------------------------------

class CloseTest(LedgerCase):
    def close(self, run_id, verdict="ok", ended=500.0, exit_code=0):
        return seat_runner._close_run(self.conn, run_id, ended, exit_code, verdict, verdict, None)

    def develop(self, run_id, *, actor="a1", tier="mid", stack="py", started=100.0, ended=200.0,
                verdict="ok", model="m1", slice="s1", seat="code-writer"):
        add_run(self.conn, run_id, "develop", seat, actor=actor, tier=tier, stack=stack, started=started,
                ended=ended, verdict=verdict, model=model, slice=slice)

    def review(self, run_id, *, phase="code-review", seat="code-reviewer", started=300.0, stack="py",
               tier="mid", slice="s1", actor="r1", model="rm"):
        add_run(self.conn, run_id, phase, seat, actor=actor, tier=tier, stack=stack, started=started,
                model=model, slice=slice)

    # -- run events -------------------------------------------------------------------------------------
    def test_run_event_carries_every_field(self):
        add_run(self.conn, "r-dev", "develop", "dev", started=100.0)
        self.assertIsNone(self.close("r-dev", "ok", ended=220.0))
        [event] = events(self.conn)
        machine = read_text(os.path.join(self.tmp.name, "machine-id")).strip()
        self.assertRegex(event["id"], r"^[0-9a-f]{32}$")
        self.assertEqual(event["machine"], machine)
        expected = dict(at=220.0, kind="run", actor="a1", model="m1", stack="py", tier="mid", project_id="p1",
                        source="real-task", result="ok", slice="s1", phase="develop", seat="code-writer",
                        seat_run="r-dev", subject_run=None, by="runner")
        for key, value in expected.items():
            self.assertEqual(event[key], value, key)
        self.assertEqual(json.loads(event["detail"]), {"minutes": 2.0})

    def test_verdict_to_result_map(self):
        for verdict, result in (("ok", "ok"), ("blocked", "fail"), ("blocking", "fail"), ("error", "neutral"),
                                ("none", "neutral")):
            with self.subTest(verdict=verdict):
                run_id = f"r-{verdict}"
                add_run(self.conn, run_id, "develop", "code-writer")
                self.close(run_id, verdict)
                self.assertEqual(events(self.conn, seat_run=run_id)[0]["result"], result)

    def test_no_run_event_for_other_phases_refusals_or_unlabelled_runs(self):
        for phase in ("spec", "plan"):
            add_run(self.conn, f"r-{phase}", phase, "code-writer")
        add_run(self.conn, "r-refusal", "develop", "code-writer", kind="refusal")
        add_run(self.conn, "r-nolabel", "develop", "code-writer", stack=None, tier=None)
        add_run(self.conn, "r-noactor", "develop", "code-writer", actor=None)
        for run_id in ("r-spec", "r-plan", "r-refusal", "r-nolabel", "r-noactor"):
            self.close(run_id, "ok")
        self.assertEqual(self.count(), 0)
        self.assertFalse(os.path.exists(os.path.join(self.tmp.name, "machine-id")),
                         "a run that cannot write an event must not create the machine id")

    def test_old_spelling_seat_is_stored_canonical(self):
        add_run(self.conn, "r-dev", "develop", "dev")
        self.close("r-dev")
        self.assertEqual(events(self.conn)[0]["seat"], "code-writer")

    # -- review events ----------------------------------------------------------------------------------
    def test_review_event_per_distinct_actor_and_tier(self):
        self.develop("d1", actor="a1", tier="mid", ended=200.0, model="m1")
        self.develop("d2", actor="a1", tier="mid", ended=210.0, model="m1")
        self.develop("d3", actor="a2", tier="mid", ended=220.0, model="m2")
        self.develop("d4", actor="a1", tier="low", ended=230.0, model="m1")
        self.review("rv1")
        self.close("rv1", "blocking", ended=400.0)
        got = {(e["actor"], e["tier"]): e for e in events(self.conn, kind="review")}
        self.assertEqual(set(got), {("a1", "mid"), ("a2", "mid"), ("a1", "low")})
        self.assertEqual(got[("a1", "mid")]["subject_run"], "d2")
        self.assertEqual(got[("a2", "mid")]["subject_run"], "d3")
        self.assertEqual(got[("a2", "mid")]["model"], "m2")
        for event in got.values():
            self.assertEqual((event["source"], event["result"], event["seat_run"], event["seat"], event["phase"],
                              event["stack"], event["by"], event["at"]),
                             ("review", "fail", "rv1", "code-reviewer", "code-review", "py", "runner", 400.0))
        self.assertEqual(events(self.conn, kind="run"), [])

    def test_review_ok_maps_to_ok_and_behavior_verifier_counts(self):
        self.develop("d1")
        self.review("rv1", phase="qa", seat="behavior-verifier")
        self.close("rv1", "ok")
        [event] = events(self.conn, kind="review")
        self.assertEqual((event["result"], event["seat"], event["phase"]), ("ok", "behavior-verifier", "qa"))

    def test_review_old_spelling_seat_counts(self):
        self.develop("d1")
        self.review("rv1", seat="code-review")
        self.close("rv1", "ok")
        self.assertEqual(len(events(self.conn, kind="review")), 1)

    def test_no_review_event_when_it_should_not_be_written(self):
        self.develop("d1")
        cases = {
            "unlabelled": dict(stack=None, tier=None),
            "other stack": dict(stack="go"),
            "fix run by code-writer": dict(seat="code-writer"),
            "senior-advisor": dict(seat="senior-advisor"),
            "spec phase": dict(phase="spec"),
            "empty window": dict(slice="s-other"),
        }
        for name, over in cases.items():
            with self.subTest(name):
                run_id = "rv-" + name.replace(" ", "-")
                self.review(run_id, **over)
                self.close(run_id, "ok")
        for verdict in ("none", "error", "blocked"):
            with self.subTest(verdict=verdict):
                self.review(f"rv-{verdict}")
                self.close(f"rv-{verdict}", verdict)
        self.assertEqual(events(self.conn, kind="review"), [])

    def test_window_starts_after_the_previous_review_of_the_same_stack(self):
        self.develop("d1", ended=200.0)
        self.review("rv1", started=300.0)
        self.close("rv1", "ok", ended=310.0)
        self.conn.execute("UPDATE seat_runs SET ended_at=310.0, verdict='ok' WHERE id='rv1'")
        self.develop("d2", started=320.0, ended=330.0)
        self.review("rv2", started=340.0)
        self.close("rv2", "blocking", ended=350.0)
        first, second = (events(self.conn, seat_run=r)[0] for r in ("rv1", "rv2"))
        self.assertEqual((first["subject_run"], second["subject_run"]), ("d1", "d2"))
        self.assertEqual(len(events(self.conn, kind="review")), 2)

    def test_two_stack_slice_with_one_review_covers_one_stack(self):
        self.develop("dpy", stack="py", actor="a1")
        self.develop("dgo", stack="go", actor="a2")
        self.review("rv1", stack="py")
        self.close("rv1", "ok")
        self.assertEqual([(e["stack"], e["actor"]) for e in events(self.conn, kind="review")], [("py", "a1")])
        self.review("rv2", stack="go", started=310.0)
        self.close("rv2", "blocking")
        self.assertEqual(sorted((e["stack"], e["actor"], e["result"]) for e in events(self.conn, kind="review")),
                         [("go", "a2", "fail"), ("py", "a1", "ok")])

    def test_unfinished_develop_runs_and_later_develop_runs_are_not_in_the_window(self):
        self.develop("d-open", ended=None)
        self.develop("d-late", started=350.0, ended=360.0)
        self.develop("d-refusal", ended=200.0)
        self.conn.execute("UPDATE seat_runs SET kind='refusal' WHERE id='d-refusal'")
        self.review("rv1", started=300.0)
        self.close("rv1", "ok")
        self.assertEqual(events(self.conn, kind="review"), [])

    # -- idempotence ------------------------------------------------------------------------------------
    def test_repeated_close_writes_nothing_more(self):
        self.develop("d1")
        self.review("rv1")
        add_run(self.conn, "r-dev", "develop", "code-writer")
        self.close("r-dev", "ok", ended=500.0)
        self.close("rv1", "ok", ended=510.0)
        before = events(self.conn)
        self.assertEqual(len(before), 2)
        self.close("r-dev", "ok", ended=600.0)
        self.close("rv1", "ok", ended=610.0)
        self.assertEqual(events(self.conn), before)

    def test_direct_duplicate_under_a_new_id_writes_nothing(self):
        add_run(self.conn, "r-dev", "develop", "code-writer")
        self.close("r-dev")
        [existing] = events(self.conn)
        again = dict(existing, id="f" * 32)
        with db.tx(self.conn):
            self.assertFalse(competence.insert_event(self.conn, again))
        self.assertEqual(self.count(), 1)

    # -- failure isolation ------------------------------------------------------------------------------
    def test_failing_append_leaves_the_row_closed_with_one_diagnostic(self):
        add_run(self.conn, "r-dev", "develop", "code-writer")
        real = competence.insert_event

        def insert_then_fail(conn, event, **kwargs):
            real(conn, event, **kwargs)
            raise sqlite3.OperationalError("forced append error")

        with mock.patch.object(competence, "insert_event", insert_then_fail):
            line = self.close("r-dev", "blocking", ended=500.0, exit_code=3)
        self.assertEqual(len(str(line).splitlines()), 1)
        self.assertIn("forced append error", line)
        self.assertIn("r-dev", line)
        row = self.conn.execute("SELECT ended_at, exit_code, verdict, verdict_line FROM seat_runs WHERE id='r-dev'"
                                ).fetchone()
        self.assertEqual(tuple(row), (500.0, 3, "blocking", "blocking"))
        self.assertEqual(self.count(), 0, "the savepoint must roll the partial event back")
        self.assertFalse(self.conn.in_transaction, "the surrounding transaction must have committed")
        # The closed row is not closed twice; the ledger itself is still usable for another run.
        add_run(self.conn, "r-dev2", "develop", "code-writer")
        self.close("r-dev2", "blocking", ended=501.0, exit_code=3)
        self.assertEqual(self.count(), 1)

    def test_failing_review_append_rolls_back_all_its_events(self):
        self.develop("d1", actor="a1")
        self.develop("d2", actor="a2")
        self.review("rv1")
        real = competence.insert_event
        calls = []

        def fail_second(conn, event, **kwargs):
            calls.append(event["actor"])
            if len(calls) == 2:
                raise RuntimeError("second insert fails")
            return real(conn, event, **kwargs)

        with mock.patch.object(competence, "insert_event", fail_second):
            line = self.close("rv1", "ok")
        self.assertIn("second insert fails", line)
        self.assertEqual(self.count(), 0)
        self.assertEqual(self.conn.execute("SELECT verdict FROM seat_runs WHERE id='rv1'").fetchone()[0], "ok")

    def test_unreadable_machine_id_writes_no_event_and_keeps_the_close(self):
        with open(os.path.join(self.tmp.name, "machine-id"), "w", encoding="utf-8") as handle:
            handle.write("not a machine id\n")
        add_run(self.conn, "r-dev", "develop", "code-writer")
        line = self.close("r-dev", "ok", ended=500.0)
        self.assertEqual(len(str(line).splitlines()), 1)
        self.assertIn("machine", line)
        self.assertEqual(self.count(), 0)
        self.assertEqual(self.conn.execute("SELECT ended_at FROM seat_runs WHERE id='r-dev'").fetchone()[0], 500.0)

    def test_missing_events_table_is_a_diagnostic_not_a_failed_close(self):
        raw = sqlite3.connect(self.db, isolation_level=None)
        raw.executescript("DROP TRIGGER competence_events_no_update; DROP TRIGGER competence_events_no_delete;"
                          " DROP TABLE competence_events;")
        raw.close()
        add_run(self.conn, "r-dev", "develop", "code-writer")
        line = self.close("r-dev", "ok", ended=500.0)
        self.assertIn("competence_events", line)
        self.assertEqual(self.conn.execute("SELECT ended_at FROM seat_runs WHERE id='r-dev'").fetchone()[0], 500.0)

    # -- machine id -------------------------------------------------------------------------------------
    def test_machine_id_is_created_once_stable_and_private(self):
        first = competence.machine_id(self.conn)
        path = os.path.join(self.tmp.name, "machine-id")
        self.assertEqual(competence.machine_path(self.conn), path)
        self.assertRegex(first, r"^[0-9a-f]{32}$")
        self.assertEqual(stat.S_IMODE(os.stat(path).st_mode), 0o600)
        self.assertEqual(competence.machine_id(self.conn), first)
        with closing(db.connect(self.db)) as fresh:
            self.assertEqual(competence.machine_id(fresh), first)
        self.assertEqual([n for n in os.listdir(self.tmp.name) if n.startswith("machine-id")], ["machine-id"])

    def test_machine_id_shared_helper_resolves_beside_the_conn_ledger(self):
        other = os.path.join(self.tmp.name, "elsewhere")
        os.makedirs(other)
        conn = db.connect(os.path.join(other, "state.db"))
        self.addCleanup(conn.close)
        self.assertEqual(competence.machine_path(conn), os.path.join(other, "machine-id"))
        self.assertNotEqual(competence.machine_id(conn), competence.machine_id(self.conn))

    def test_machine_id_rejects_garbage_and_in_memory_ledger(self):
        with open(os.path.join(self.tmp.name, "machine-id"), "w", encoding="utf-8") as handle:
            handle.write("short")
        with self.assertRaises(competence.MachineIdError):
            competence.machine_id(self.conn)
        memory = sqlite3.connect(":memory:")
        self.addCleanup(memory.close)
        with self.assertRaises(competence.MachineIdError):
            competence.machine_path(memory)


class RunnerCloseTest(tsr.OrchestrationFixture):
    """The whole chain: a labelled develop through the fixture runner leaves one run event in the ledger."""

    def ledger_events(self):
        conn = sqlite3.connect(f"file:{self.ledger}?mode=ro", uri=True)
        conn.row_factory = sqlite3.Row
        try:
            # the automatic events only (they name their run): the fixture's seeded events are not what the
            # close wrote
            return [dict(row) for row in conn.execute(
                "SELECT * FROM competence_events WHERE seat_run IS NOT NULL ORDER BY at, id")]
        finally:
            conn.close()

    def test_labelled_develop_leaves_one_run_event(self):
        conn = self.call(self.payload(competence=dict(FIXTURE_LABELS)))
        self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
        run_id = conn.frames[-1][1]["run_id"]
        row = self.ledger_row(run_id)
        [event] = self.ledger_events()
        self.assertEqual((event["kind"], event["seat_run"], event["stack"], event["tier"], event["actor"]),
                         ("run", run_id, "fixture", "mid", row["actor"]))
        self.assertEqual(event["result"], "neutral" if row["verdict"] == "none" else event["result"])
        self.assertEqual(event["machine"], read_text(os.path.join(self.ledger_dir, "machine-id")).strip())

    def test_unlabelled_run_leaves_no_event_and_no_machine_id(self):
        conn = self.call(self.payload(phase="first-pass"))  # R6: an unlabelled `develop` is refused
        self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
        self.assertEqual(self.ledger_events(), [])
        self.assertFalse(os.path.exists(os.path.join(self.ledger_dir, "machine-id")))


# ---------------------------------------------------------------------------------------------------------
# Task 5: ceilings, standing, thresholds (AC5 ceiling part, AC6, AC9) -- pure functions over event dicts
# ---------------------------------------------------------------------------------------------------------

NOW = 200 * 86400.0
DAY = 86400.0
_SEQUENCE = itertools.count(1)
TH = competence.THRESHOLDS


def ev(kind, actor="a1", *, stack="py", tier="mid", result=None, days=1.0, model="m1", source=None, id=None):
    """One event DAYS old at NOW. `result` defaults per kind (declare/retire/reinstate carry none)."""
    if result is None and kind in ("run", "review", "calibration"):
        result = "ok"
    source = source or {"run": "real-task", "review": "review", "calibration": "calibration",
                        "defect": "production-defect"}.get(kind, "decision")
    return {"id": id or f"e{next(_SEQUENCE):06d}", "at": NOW - days * DAY, "kind": kind, "actor": actor,
            "model": model, "stack": stack, "tier": tier, "source": source, "result": result}


def many(count, kind="run", **fields):
    days = fields.pop("days", 1.0)
    return [ev(kind, days=days + index / 100.0, **fields) for index in range(count)]


def status_of(events, *, actor="a1", model="m1", stack="py", tier="mid", thresholds=TH):
    return competence.standing(events, actor, model, stack, tier, NOW, thresholds)


class CeilingTest(unittest.TestCase):
    def test_baseline_has_the_ten_rows_and_none_above_mid(self):
        self.assertEqual(dict(competence.BASELINE), {
            "code-writer-high": "mid", "code-writer-cloud": "mid", "code-writer-mid": "mid",
            "code-writer-budget": "mid", "code-writer-low": "low", "opus": "mid", "sol": "mid", "terra": "mid",
            "glm": "mid", "glm-kenari": "mid"})
        self.assertNotIn("high", competence.BASELINE.values())
        for actor, tier in competence.BASELINE.items():
            self.assertEqual(competence.ceiling([], actor, "py"), tier)
        self.assertIsNone(competence.ceiling([], "stranger", "py"))

    def test_stack_declare_overrides_the_wildcard_and_the_baseline_and_may_lower(self):
        wild = ev("declare", "sol", stack="*", tier="low", days=5)
        self.assertEqual(competence.ceiling([wild], "sol", "py"), "low")
        own = ev("declare", "sol", stack="abap", tier="low", days=2)
        self.assertEqual(competence.ceiling([own], "sol", "abap"), "low")
        self.assertEqual(competence.ceiling([own], "sol", "py"), "mid", "another stack keeps the baseline")
        higher = ev("declare", "sol", stack="py", tier="high", days=2)
        self.assertEqual(competence.ceiling([wild, higher], "sol", "py"), "high")

    def test_latest_declare_wins_by_at_then_id(self):
        old, new = ev("declare", tier="high", days=3), ev("declare", tier="low", days=1)
        for events in ([old, new], [new, old]):
            self.assertEqual(competence.ceiling(events, "a1", "py"), "low")
        first = ev("declare", tier="low", days=1, id="aaa")
        second = ev("declare", tier="high", days=1, id="bbb")
        second["at"] = first["at"]
        for events in ([first, second], [second, first]):
            self.assertEqual(competence.ceiling(events, "a1", "py"), "high", "equal `at` ties break on `id`")

    def test_a_wildcard_declare_is_capped_at_mid_even_if_stored_as_high(self):
        self.assertEqual(competence.ceiling([ev("declare", stack="*", tier="high")], "a1", "py"), "mid")
        self.assertEqual(competence.ceiling([ev("declare", stack="*", tier="low")], "a1", "py"), "low")

    def test_the_pure_check_refuses_wildcard_high_and_bad_input(self):
        self.assertIsNotNone(competence.declare_problem("*", "high"))
        self.assertIsNone(competence.declare_problem("*", "mid"))
        self.assertIsNone(competence.declare_problem("*", "low"))
        self.assertIsNone(competence.declare_problem("py", "high"))
        self.assertIsNotNone(competence.declare_problem("py", "top"))
        self.assertIsNotNone(competence.declare_problem("Py", "mid"))
        self.assertIsNotNone(competence.declare_problem("", "mid"))

    def test_high_needs_a_stack_declare_of_high_or_a_proven_record(self):
        proven = many(15, "run", actor="sol", tier="high")
        self.assertEqual(competence.standing(proven, "sol", "m1", "py", "high", NOW).status, "proven")
        # no stack declare + proven: high
        self.assertEqual(competence.ceiling(proven, "sol", "py", "m1", NOW), "high")
        # without the model and time the proven path is skipped
        self.assertEqual(competence.ceiling(proven, "sol", "py"), "mid")
        # unproven: not high
        self.assertEqual(competence.ceiling(many(14, "run", actor="sol", tier="high"), "sol", "py", "m1", NOW),
                         "mid")
        # proven elsewhere does not carry over to another stack
        self.assertEqual(competence.ceiling(proven, "sol", "rust", "m1", NOW), "mid")
        # a stack declare of high needs no record
        self.assertEqual(competence.ceiling([ev("declare", "sol", tier="high")], "sol", "py", "m1", NOW), "high")

    def test_a_stack_lowering_withdraws_the_high_that_proven_would_allow(self):
        proven = many(15, "run", actor="sol", tier="high")
        lowered = proven + [ev("declare", "sol", tier="mid")]
        self.assertEqual(competence.ceiling(lowered, "sol", "py", "m1", NOW), "mid")
        self.assertEqual(competence.ceiling(proven + [ev("declare", "sol", tier="low")], "sol", "py", "m1", NOW),
                         "low")

    def test_a_declared_ceiling_is_a_claim_not_a_result(self):
        self.assertEqual(competence.declared_ceiling([ev("declare", tier="high")], "a1", "py"), "high")
        self.assertEqual(competence.declared_ceiling(many(15, "run", actor="sol", tier="high"), "sol", "py"),
                         "mid", "the proven path is not part of the declared ceiling")


class ThresholdsTest(unittest.TestCase):
    def test_source_weights_are_strictly_increasing_in_the_stated_order(self):
        self.assertEqual(competence.SOURCES, ("calibration", "review", "real-task", "production-defect"))
        weights = [TH.weights[source] for source in competence.SOURCES]
        self.assertEqual(sorted(set(weights)), weights)
        self.assertEqual(set(TH.weights), set(competence.SOURCES))

    def test_basis_names_the_replay_file_and_every_field_is_set(self):
        self.assertEqual(TH.basis, ".devrun/competence/replay.txt")
        for name in ("half_life_days", "proven_n", "proven_fail", "window", "probation_fail", "probation_min",
                     "defect_days", "unused_days", "retest_n"):
            self.assertGreater(getattr(TH, name), 0, name)
        self.assertGreater(TH.probation_fail, 0.0)
        self.assertLessEqual(TH.probation_fail, 1.0)
        self.assertLess(TH.proven_fail, TH.probation_fail)

    def test_the_conservative_values_stay_above_the_replay_evidence(self):
        # the replay's review fail fractions for the two largest models (kenari/deepseek 0.333, openai/terra
        # 0.490): probation must sit above both, and `proven` must demand a fail fraction below the lower one.
        self.assertGreater(TH.probation_fail, 0.490)
        self.assertLess(TH.proven_fail, 0.333)
        self.assertGreaterEqual(TH.proven_n, 15)


class StandingTest(unittest.TestCase):
    def test_a_cell_without_events_is_unproven_with_no_score(self):
        result = status_of([])
        self.assertEqual((result.status, result.score, result.events, result.neutral, result.latest_at),
                         ("unproven", None, 0, 0, None))

    def test_score_is_the_weighted_fail_fraction_with_decay(self):
        # a fail run (weight 2) and an ok review (weight 1), both fresh: 2/3
        mixed = [ev("run", result="fail", days=0), ev("review", result="ok", days=0)]
        self.assertAlmostEqual(status_of(mixed).score, 2 / 3)
        # the fail one half-life old counts half: 1 / (1 + 1)
        aged = [ev("run", result="fail", days=TH.half_life_days), ev("review", result="ok", days=0)]
        self.assertAlmostEqual(status_of(aged).score, 0.5)

    def test_neutral_events_are_counted_apart_and_never_scored(self):
        result = status_of([ev("run", result="neutral"), ev("run", result="ok"), ev("run", result="neutral")])
        self.assertEqual((result.events, result.neutral, result.score), (1, 2, 0.0))

    def test_each_status_is_reachable(self):
        cases = {
            "unproven": many(3, "run"),
            "proven": many(15, "run"),
            "stale": many(3, "run", model="m0"),
            "probation": many(4, "run", result="fail") + many(1, "run"),
            "retired": many(15, "run") + [ev("retire", tier=None, stack=None)],
        }
        for status, events in cases.items():
            with self.subTest(status=status):
                self.assertEqual(status_of(events).status, status)

    def test_precedence_retired_probation_stale_proven_unproven(self):
        bad = many(4, "run", result="fail") + many(2, "run")
        self.assertEqual(status_of(bad).status, "probation")
        self.assertEqual(status_of(bad + [ev("retire", stack=None, tier=None)]).status, "retired",
                         "retired beats probation")
        self.assertEqual(status_of(bad, model="m2").status, "probation",
                         "probation beats stale: a model change never erases it")
        old_good = many(20, "run", model="m0")
        self.assertEqual(status_of(old_good, model="m0").status, "proven")
        self.assertEqual(status_of(old_good, model="m1").status, "stale", "stale beats proven")
        self.assertEqual(status_of(many(2, "run")).status, "unproven")

    def test_retire_and_reinstate_order_by_at_then_id(self):
        retire = ev("retire", stack=None, tier=None, days=3)
        reinstate = ev("reinstate", stack=None, tier=None, days=2)
        for events in ([retire, reinstate], [reinstate, retire]):
            self.assertNotEqual(status_of(events).status, "retired")
        later_retire = ev("retire", stack=None, tier=None, days=1)
        self.assertEqual(status_of([retire, reinstate, later_retire]).status, "retired")
        other = ev("retire", "someone-else", stack=None, tier=None)
        self.assertNotEqual(status_of([other]).status, "retired", "retire is per actor")
        self.assertEqual(status_of([retire], tier="high", stack="rust").status, "retired", "retire hits all cells")

    def test_calibration_alone_never_gives_proven(self):
        self.assertEqual(status_of(many(60, "calibration")).status, "unproven")
        mixed = many(60, "calibration") + many(TH.proven_n - 1, "run")
        self.assertEqual(status_of(mixed).status, "unproven")
        self.assertEqual(status_of(mixed + many(1, "run")).status, "proven")

    def test_neutral_events_do_not_count_toward_proven(self):
        self.assertEqual(status_of(many(TH.proven_n - 1, "run") + many(40, "run", result="neutral")).status,
                         "unproven")

    def test_proven_needs_a_fail_fraction_below_the_threshold(self):
        ok = many(15, "run")
        self.assertEqual(status_of(ok + many(2, "review", result="fail")).status, "proven")
        many_fails = ok + many(10, "review", result="fail")  # 10 / (30 + 10) = 0.25, not below 0.25
        self.assertEqual(status_of(many_fails).status, "unproven")

    def test_a_model_change_goes_stale_and_retest_ok_events_of_the_new_model_clear_it(self):
        old = many(3, "run", model="m0", days=5)
        self.assertEqual(status_of(old, model="m1").status, "stale")
        newer = lambda n, **kw: many(n, "run", model="m1", days=1, **kw)  # noqa: E731
        self.assertEqual(status_of(old + newer(TH.retest_n - 1)).status, "stale")
        self.assertEqual(status_of(old + newer(TH.retest_n)).status, "unproven")
        # neutral, fail and old-model events do not count as retests
        self.assertEqual(status_of(old + newer(TH.retest_n, result="neutral")).status, "stale")
        self.assertEqual(status_of(old + newer(TH.retest_n - 1) + newer(1, result="fail")).status, "stale")
        self.assertEqual(status_of(old + many(10, "run", model="m0", days=1)).status, "stale")
        # a retest that is itself a calibration `ok` counts
        self.assertEqual(status_of(old + many(TH.retest_n, "calibration", model="m1")).status, "unproven")

    def test_an_event_older_than_unused_days_goes_stale(self):
        for days, expected in ((TH.unused_days - 1, "unproven"), (TH.unused_days + 1, "stale")):
            with self.subTest(days=days):
                self.assertEqual(status_of(many(3, "run", days=days)).status, expected)
        fresh = many(3, "run", days=TH.unused_days + 5) + [ev("run", days=1)]
        self.assertEqual(status_of(fresh).status, "unproven", "the latest event decides")

    def test_failures_reach_probation_by_the_weighted_window_fraction(self):
        self.assertEqual(status_of(many(1, "run", result="fail") + many(3, "run")).status, "unproven")
        self.assertEqual(status_of(many(3, "run", result="fail") + many(3, "run")).status, "probation")
        # only the last `window` events count
        old_failures = many(6, "run", result="fail", days=20)
        recent_good = many(TH.window, "run", days=2)
        self.assertEqual(status_of(old_failures + recent_good).status, "unproven")

    def test_probation_from_the_fail_fraction_needs_probation_min_non_neutral_events(self):
        # PM decision 2026-11-02: a lone failure is not a verdict. Fewer than `probation_min` non-neutral events
        # in the window never enter probation by fraction, however high the fraction is.
        self.assertEqual(TH.probation_min, 3)
        for kind in ("run", "review"):
            with self.subTest(kind=kind):
                self.assertEqual(status_of([ev(kind, result="fail")]).status, "unproven")
                self.assertEqual(status_of(many(2, kind, result="fail")).status, "unproven")
                self.assertEqual(status_of(many(3, kind, result="fail")).status, "probation")
        # neutral events do not count toward the minimum
        self.assertEqual(status_of(many(2, "run", result="fail") + many(5, "run", result="neutral")).status,
                         "unproven")
        # the minimum is on the window's events: two fails and one ok make three
        self.assertEqual(status_of(many(2, "run", result="fail", days=3) + many(1, "run", days=2)).status,
                         "probation")
        # a `defect` still enters at once, with no other event at all
        self.assertEqual(status_of([ev("defect")]).status, "probation")
        # the threshold is the field, not a literal
        lenient = dataclasses.replace(TH, probation_min=1)
        self.assertEqual(status_of([ev("run", result="fail")], thresholds=lenient).status, "probation")
        strict = dataclasses.replace(TH, probation_min=5)
        self.assertEqual(status_of(many(4, "run", result="fail"), thresholds=strict).status, "unproven")

    def test_a_defect_gives_probation_until_defect_days(self):
        # the defect is the newest event, so no ok event is newer than it and the exit cannot apply
        good = many(14, "run", days=TH.defect_days + 20)
        self.assertEqual(status_of(good + [ev("defect", days=TH.defect_days - 5)]).status, "probation")
        self.assertNotEqual(status_of(good + [ev("defect", days=TH.defect_days + 5)]).status, "probation")
        recent = many(14, "run", days=TH.defect_days - 20)
        other_cell = [ev("defect", days=TH.defect_days - 25, tier="low")]
        self.assertEqual(status_of(recent + other_cell).status, "unproven", "a defect hits its own cell")

    def test_exit_from_probation_needs_retest_n_current_model_ok_events_newer_than_the_latest_fail(self):
        failures = many(4, "run", result="fail", days=10)
        self.assertEqual(status_of(failures).status, "probation")
        retests = lambda n, **kw: many(n, "calibration", days=1, **kw)  # noqa: E731
        self.assertEqual(status_of(failures + retests(TH.retest_n - 1)).status, "probation")
        # the window fraction still says entry (4 fails of weight 2 against 3 calibrations of 0.5), exit wins
        self.assertEqual(status_of(failures + retests(TH.retest_n)).status, "unproven")
        # neutral, fail and other-model events do not count
        self.assertEqual(status_of(failures + retests(TH.retest_n, result="neutral")).status, "probation")
        self.assertEqual(status_of(failures + retests(TH.retest_n, model="m0")).status, "probation")
        self.assertEqual(status_of(failures + retests(TH.retest_n - 1) + retests(2, result="fail")).status,
                         "probation")
        # `ok` events older than the latest fail do not count
        before = many(TH.retest_n, "calibration", days=20)
        self.assertEqual(status_of(before + failures).status, "probation")

    def test_a_defect_ends_only_by_newer_current_model_ok_events(self):
        defect = [ev("defect", days=3)]
        self.assertEqual(status_of(defect).status, "probation")
        retests = many(TH.retest_n, "calibration", days=1)
        self.assertEqual(status_of(defect + retests).status, "unproven", "exit wins although the defect is young")
        self.assertEqual(status_of(defect + retests[:-1]).status, "probation")

    def test_a_model_change_on_a_cell_in_probation_stays_in_probation(self):
        failures = many(4, "run", result="fail", days=10, model="m0")
        self.assertEqual(status_of(failures, model="m1").status, "probation")
        self.assertEqual(status_of(failures + many(TH.retest_n - 1, "calibration", model="m0"), model="m1").status,
                         "probation", "ok events of the old model never exit")
        self.assertEqual(status_of(failures + many(TH.retest_n - 1, "calibration", model="m1"), model="m1").status,
                         "probation")
        self.assertEqual(status_of(failures + many(TH.retest_n, "calibration", model="m1"), model="m1").status,
                         "unproven", "after exit the cell takes the next matching status (here, no longer stale)")

    def test_input_order_and_duplicate_ids_do_not_change_the_result(self):
        events = (many(6, "run") + many(2, "review", result="fail") + many(2, "calibration", model="m0")
                  + [ev("defect", days=40)])
        base = status_of(events)
        rng = random.Random(7)
        for _ in range(20):
            shuffled = events + rng.sample(events, 5)
            rng.shuffle(shuffled)
            self.assertEqual(status_of(shuffled), base)
        self.assertEqual(competence.ceiling(shuffled, "a1", "py", "m1", NOW),
                         competence.ceiling(events, "a1", "py", "m1", NOW))

    def test_events_of_another_actor_stack_or_tier_are_not_evidence(self):
        noise = (many(20, "run", actor="b1") + many(20, "run", stack="rust") + many(20, "run", tier="low")
                 + many(20, "run", result="fail", actor="b1"))
        self.assertEqual(status_of(noise), status_of([]))

    def test_lowest_probation_tier_per_stack(self):
        bad_mid = many(4, "run", result="fail", tier="mid", days=10)
        bad_low = many(4, "run", result="fail", tier="low", days=10)
        self.assertIsNone(competence.lowest_probation_tier([], "a1", "m1", "py", NOW))
        self.assertEqual(competence.lowest_probation_tier(bad_mid, "a1", "m1", "py", NOW), "mid")
        self.assertEqual(competence.lowest_probation_tier(bad_mid + bad_low, "a1", "m1", "py", NOW), "low")
        self.assertIsNone(competence.lowest_probation_tier(bad_mid, "a1", "m1", "rust", NOW))


class SeparationAndMergeTest(LedgerCase):
    """R8 / AC9."""

    @staticmethod
    def stored(event):
        """EVENT as a full ledger row (the columns the table requires), keeping its id."""
        return competence.new_event(**{**{k: v for k, v in event.items() if k != "id"}, "machine": "m" * 32,
                                       "by": "user"}) | {"id": event["id"]}

    def test_writing_events_leaves_the_effective_configuration_hash_alone(self):
        before = config.effective(self.conn, None)["hash"]
        for event in many(5, "run") + [ev("declare", tier="high"), ev("retire", stack=None, tier=None)]:
            self.assertTrue(competence.insert_event(self.conn, self.stored(event)))
        self.assertEqual(self.count(), 7)
        self.assertEqual(config.effective(self.conn, None)["hash"], before)

    def test_editing_allowed_models_changes_no_status(self):
        events = many(15, "run") + many(4, "run", result="fail", tier="low", days=10)
        statuses = {tier: status_of(events, tier=tier) for tier in competence.TIERS}
        for allowed in (["m1"], ["m1", "m2"], []):
            effective = {"seats": {"code-writer": {"actors": ["a1"], "allowed_models": allowed}},
                         "actors": {"a1": {"model": "m1"}}}
            actors, listed = competence.seat_view(effective, "dev")  # an old spelling resolves to the seat
            self.assertEqual((actors, listed), ([("a1", "m1")], allowed))
            self.assertEqual({tier: status_of(events, tier=tier) for tier in competence.TIERS}, statuses)

    def test_two_ledgers_with_disjoint_halves_merge_to_the_single_ledger_standing(self):
        everything = (many(15, "run") + many(4, "run", result="fail", tier="low", days=10)
                      + [ev("declare", tier="high"), ev("retire", "a2", stack=None, tier=None)])
        whole = [self.stored(e) for e in everything]
        other = db.connect(os.path.join(self.tmp.name, "second.db"))
        self.addCleanup(other.close)
        for index, event in enumerate(whole):
            self.assertTrue(competence.insert_event(self.conn if index % 2 else other, event))
        self.assertEqual(self.count() + other.execute("SELECT COUNT(*) FROM competence_events").fetchone()[0],
                         len(whole))
        competence.merge_events(self.conn, competence.read_events(other))
        competence.merge_events(other, competence.read_events(self.conn))
        for conn in (self.conn, other):
            merged = competence.read_events(conn)
            self.assertEqual(len(merged), len(whole))
            for tier in competence.TIERS:
                self.assertEqual(competence.standing(merged, "a1", "m1", "py", tier, NOW),
                                 competence.standing(whole, "a1", "m1", "py", tier, NOW))
            self.assertEqual(competence.ceiling(merged, "a1", "py", "m1", NOW),
                             competence.ceiling(whole, "a1", "py", "m1", NOW))
            self.assertEqual(competence.standing(merged, "a2", "m1", "py", "mid", NOW).status, "retired")

    def test_a_repeated_merge_changes_nothing(self):
        batch = [competence.new_event(machine="x" * 32, at=10.0, kind="calibration", actor="a1", model="m1",
                                      stack="py", tier="mid", source="calibration", result="ok", by="u")]
        self.assertEqual(competence.merge_events(self.conn, batch), 1)
        before = competence.read_events(self.conn)
        self.assertEqual(competence.merge_events(self.conn, batch), 0)
        self.assertEqual(competence.read_events(self.conn), before)

    def test_merge_dedupes_an_automatic_event_arriving_under_another_id(self):
        first = competence.new_event(machine="a" * 32, at=10.0, kind="run", actor="a1", model="m1", stack="py",
                                     tier="mid", source="real-task", result="ok", seat_run="r-1", by="runner")
        twin = dict(first, id="f" * 32, machine="b" * 32)
        self.assertEqual(competence.merge_events(self.conn, [first]), 1)
        self.assertEqual(competence.merge_events(self.conn, [twin]), 0)
        self.assertEqual(self.count(), 1)


# ---------------------------------------------------------------------------------------------------------
# Task 6: the admission decision (AC7 decision part)
# ---------------------------------------------------------------------------------------------------------

ACTORS = [("a1", "m1"), ("a2", "m1"), ("b1", "m2"), ("c1", "m3")]
ALLOWED = ["m1", "m2"]


def decide(events, model="m1", stack="py", tier="mid", actors=ACTORS, allowed=ALLOWED):
    return competence.decide(events, actors, model, stack, tier, NOW, TH, allowed)


def declare_all(tier="high", actors=("a1", "a2", "b1", "c1"), stack="py"):
    return [ev("declare", actor, stack=stack, tier=tier, days=100) for actor in actors]


class DecideTest(unittest.TestCase):
    def test_no_ceiling_refuses(self):
        decision = decide([], model="m1")  # a1 is not a baseline actor and has no declare
        self.assertFalse(decision.admitted)
        self.assertEqual({c.cause for c in decision.candidates}, {"no ceiling"})

    def test_a_tier_above_the_ceiling_refuses(self):
        decision = decide([ev("declare", "a1", tier="mid", days=100), ev("declare", "a2", tier="low", days=100)],
                          tier="high")
        self.assertFalse(decision.admitted)
        self.assertTrue(all(c.cause.startswith("withdrawn high") for c in decision.candidates))
        low = decide([ev("declare", "a1", tier="low", days=100), ev("declare", "a2", tier="low", days=100)],
                     tier="mid")
        self.assertEqual({c.cause for c in low.candidates}, {"above the ceiling low"})

    def test_stale_at_high_refuses_and_stale_at_low_or_mid_admits_with_a_notice(self):
        stale = [ev("declare", "a1", tier="high", days=100)] + many(3, "run", actor="a1", tier="high", model="m0")
        refused = decide(stale, tier="high")
        self.assertFalse(refused.admitted)
        self.assertEqual(refused.candidates[0].status, "stale")
        self.assertIn("stale at high", refused.candidates[0].cause)
        for tier in ("low", "mid"):
            with self.subTest(tier=tier):
                events = [ev("declare", "a1", tier="high", days=100)] + many(3, "run", actor="a1", tier=tier,
                                                                              model="m0")
                admitted = decide(events, tier=tier)
                self.assertEqual(admitted.actor, "a1")
                self.assertEqual(len(admitted.notices), 1)
                self.assertIn("retest due", admitted.notices[0])

    def test_unproven_admits_with_a_notice_and_proven_admits_without(self):
        unproven = decide(declare_all("mid"), tier="mid")
        self.assertEqual((unproven.actor, len(unproven.notices)), ("a1", 1))
        self.assertIn("no proven record", unproven.notices[0])
        proven = decide(declare_all("mid") + many(15, "run", actor="a1", tier="mid"), tier="mid")
        self.assertEqual((proven.actor, proven.notices), ("a1", ()))
        self.assertEqual(proven.candidates[0].status, "proven")

    def test_unproven_at_high_is_refused_without_a_stack_declare_of_high(self):
        decision = decide(declare_all("mid"), tier="high")
        self.assertFalse(decision.admitted)
        with_declare = decide(declare_all("high"), tier="high")
        self.assertEqual(with_declare.actor, "a1")
        self.assertIn("no proven record", with_declare.notices[0], "high by declare alone stays unproven")

    def test_proven_at_high_without_a_stack_declare_is_admitted(self):
        events = [ev("declare", "a1", stack="*", tier="mid", days=100)] + many(15, "run", actor="a1", tier="high")
        decision = decide(events, tier="high")
        self.assertEqual((decision.actor, decision.notices), ("a1", ()))
        self.assertEqual((decision.candidates[0].declared, decision.candidates[0].ceiling), ("mid", "high"))
        lowered = decide(events + [ev("declare", "a1", tier="mid", days=50)], tier="high")
        self.assertFalse(lowered.admitted, "a stack lowering withdraws the proven high")

    def test_probation_at_mid_admits_low_and_refuses_mid_and_high(self):
        events = declare_all("high") + many(4, "run", actor="a1", tier="mid", result="fail", days=10)
        self.assertEqual(competence.lowest_probation_tier(events, "a1", "m1", "py", NOW), "mid")
        self.assertEqual(decide(events, tier="low").actor, "a1")
        for tier in ("mid", "high"):
            with self.subTest(tier=tier):
                decision = decide(events, tier=tier)
                self.assertFalse(decision.admitted)
                self.assertIn("probation at mid", decision.candidates[0].cause)
        low = decide(events, tier="low").candidates[0]
        self.assertEqual((low.ceiling, low.effective), ("high", "low"))

    def test_probation_at_high_lowers_the_ceiling_to_mid(self):
        events = declare_all("high") + many(4, "run", actor="a1", tier="high", result="fail", days=10)
        self.assertEqual(decide(events, tier="mid").actor, "a1")
        self.assertFalse(decide(events, tier="high").admitted)
        self.assertEqual(decide(events, tier="mid").candidates[0].effective, "mid")

    def test_probation_at_low_refuses_the_whole_stack(self):
        events = declare_all("high") + many(4, "run", actor="a1", tier="low", result="fail", days=10)
        for tier in competence.TIERS:
            with self.subTest(tier=tier):
                self.assertFalse(decide(events, tier=tier).admitted)
        self.assertIsNone(decide(events, tier="low").candidates[0].effective, "nothing is left under low")

    def test_probation_in_one_stack_leaves_another_stack_alone(self):
        events = (declare_all("high") + declare_all("high", stack="rust")
                  + many(4, "run", actor="a1", tier="mid", result="fail", days=10))
        self.assertFalse(decide(events, stack="py", tier="mid").admitted)
        self.assertEqual(decide(events, stack="rust", tier="mid").actor, "a1")

    def test_a_retired_or_probation_actor_refuses_every_actor_on_the_same_model(self):
        retired = declare_all("high") + [ev("retire", "a1", stack=None, tier=None)]
        decision = decide(retired)
        self.assertFalse(decision.admitted)
        by_actor = {c.actor: c.cause for c in decision.candidates}
        self.assertEqual(by_actor["a1"], "retired")
        self.assertIn("a1", by_actor["a2"])
        self.assertIn("retired", by_actor["a2"])
        probation = declare_all("high") + many(4, "run", actor="a2", tier="mid", result="fail", days=10)
        self.assertFalse(decide(probation).admitted)
        self.assertIn("probation at mid", decide(probation).candidates[0].cause)
        # the other-model actor is not affected
        self.assertEqual(decide(retired, model="m2").actor, "b1")
        # probation below the requested tier does not block: probation at high, request mid
        high_only = declare_all("high") + many(4, "run", actor="a2", tier="high", result="fail", days=10)
        self.assertEqual(decide(high_only, tier="mid").actor, "a1")

    def test_a_healthy_pair_picks_the_first_admitted(self):
        events = [ev("declare", "a2", tier="mid", days=100)]  # a1 has no ceiling
        decision = decide(events)
        self.assertEqual(decision.actor, "a2")
        both = decide(declare_all("mid"))
        self.assertEqual(both.actor, "a1")
        self.assertEqual([c.actor for c in both.candidates], ["a1", "a2"])

    def test_candidates_are_the_exact_model_only(self):
        decision = decide(declare_all("mid"), model="m2")
        self.assertEqual([c.actor for c in decision.candidates], ["b1"])
        none = decide(declare_all("mid"), model="m1-ish")
        self.assertEqual((none.actor, none.candidates), (None, ()))
        self.assertIn("no effective actor", none.refusal("code-writer"))

    def test_fitting_lists_admitted_actors_of_allowed_models_in_seat_order(self):
        events = declare_all("mid") + [ev("retire", "b1", stack=None, tier=None)]
        decision = decide(events, model="m1")
        self.assertEqual(decision.fitting, ("a1", "a2"), "b1 is retired; c1 is on a model the seat does not allow")
        everyone = decide(declare_all("mid"), model="m1")
        self.assertEqual(everyone.fitting, ("a1", "a2", "b1"), "c1 declared but m3 is not allowed")
        self.assertEqual(decide(declare_all("mid"), model="m1", allowed=["m2"]).fitting, ("b1",))

    def test_fitting_applies_the_same_model_rule_to_replacements(self):
        events = declare_all("mid") + [ev("retire", "a1", stack=None, tier=None)]
        decision = decide(events, model="m2")
        self.assertEqual(decision.actor, "b1")
        self.assertEqual(decision.fitting, ("b1",), "a1 is retired and refuses its model mate a2")

    def test_refusal_text_names_everything_and_hints_at_no_bypass(self):
        events = [ev("declare", "a1", tier="low", days=100), ev("declare", "a2", tier="mid", days=100),
                  ev("declare", "b1", tier="high", days=100)]
        decision = decide(events, tier="high")
        text = decision.refusal("code-writer")
        for needle in ("code-writer", "m1", "py", "high", "a1", "a2", "declared low", "declared mid",
                       "effective low", "effective mid", "status unproven", "withdrawn high", "actors that fit: b1"):
            self.assertIn(needle, text)
        self.assertNotIn("override", text.lower())
        self.assertNotIn("\n", text)

    def test_the_decision_equals_one_call_per_candidate_set(self):
        events = declare_all("high") + many(15, "run", actor="a2", tier="mid")
        first = decide(events)
        self.assertEqual(first, decide(list(reversed(events)) + events[:3]))

    def test_missing_labels_text_names_both_flags(self):
        text = competence.missing_labels_reason("code-writer", "m1")
        self.assertIn("--stack", text)
        self.assertIn("--tier", text)
        self.assertNotIn("override", text.lower())


# ---------------------------------------------------------------------------------------------------------
# Task 7: the `anjir competence` commands (AC5 authority part, AC8)
# ---------------------------------------------------------------------------------------------------------

import contextlib  # noqa: E402
import time  # noqa: E402

import anjirlib.core.protocol as protocol  # noqa: E402

SEAT_ACTORS = ["code-writer-high", "code-writer-cloud", "code-writer-mid", "code-writer-budget", "code-writer-low"]


class CliCase(Base):
    """A real ledger and the shipped default roster (seat `code-writer`: two Sonnet actors, a GLM, a DeepSeek,
    a Haiku). The caller is the user's terminal unless a test says otherwise."""

    def setUp(self):
        super().setUp()
        self.fake = support.Fake()
        self.adapters = {"claude": self.fake, "codex": self.fake}

    def competence(self, *argv, terminal=True, env=None):
        out, err = io.StringIO(), io.StringIO()
        patched = {"CLAUDE_CODE_SESSION_ID": "", "CODEX_THREAD_ID": "", "PI_SESSION_ID": ""}
        patched.update(env or {})
        with mock.patch.object(protocol, "by_user_allowed", return_value=terminal), \
                mock.patch.dict(os.environ, patched), \
                contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = cli.main(["competence", *argv])
        return code, out.getvalue(), err.getvalue()

    def stored(self):
        return competence.read_events(self.conn)

    def add_event(self, kind="run", actor="code-writer-mid", *, days=1.0, stack="py", tier="mid", result="ok",
                  model=None, **fields):
        models = {a: b["model"] for a, b in config.effective(self.conn, None)["actors"].items()}
        source = {"run": "real-task", "review": "review", "calibration": "calibration",
                  "defect": "production-defect"}.get(kind, "decision")
        event = competence.new_event(machine="m" * 32, at=time.time() - days * DAY, kind=kind, actor=actor,
                                     model=model or models[actor], stack=stack, tier=tier, source=source,
                                     result=result, by="test", **fields)
        competence.insert_event(self.conn, event, ignore=False)
        return event

    def register_caller(self, name, native_id, seat):
        anjir_module = support.anjir
        anjir_module.upsert_session(self.conn, name, "claude", native_id, None, "/w", None, "t",
                                    adapters=self.adapters)
        self.conn.execute("UPDATE sessions SET project_id='p1' WHERE name=?", (name,))
        view = anjir_module.get_session(self.conn, name)
        self.conn.execute("INSERT INTO occupancies(id, seat, project_id, actor, harness, native_id, model, state,"
                          " started_at, started_by) VALUES(?,?,?,NULL,?,?,NULL,'active',1.0,'test')",
                          ("o-" + native_id, seat, "p1", view["harness"], native_id))
        return {"CLAUDE_CODE_SESSION_ID": native_id}


class CompetenceWriteTest(CliCase):
    def test_terminal_writes_every_event_kind_with_the_actor_model_and_by(self):
        commands = [
            (("declare", "code-writer-mid", "--stack", "py", "--tier", "high"), "declare", "py", "high", None),
            (("declare", "code-writer-mid", "--stack", "*", "--tier", "low"), "declare", "*", "low", None),
            (("calibration", "code-writer-mid", "--stack", "py", "--tier", "mid", "--result", "ok"),
             "calibration", "py", "mid", "ok"),
            (("defect", "code-writer-mid", "--stack", "py", "--tier", "mid"), "defect", "py", "mid", "fail"),
            (("retire", "code-writer-mid"), "retire", None, None, None),
            (("reinstate", "code-writer-mid"), "reinstate", None, None, None),
        ]
        for argv, kind, stack, tier, result in commands:
            with self.subTest(argv=argv):
                code, out, err = self.competence(*argv)
                self.assertEqual((code, err), (0, ""), out)
                event = self.stored()[-1]
                self.assertEqual((event["kind"], event["actor"], event["model"], event["stack"], event["tier"],
                                  event["result"], event["by"]),
                                 (kind, "code-writer-mid", "zai/glm-5.3", stack, tier, result, "user"))
                self.assertEqual(event["source"], {"calibration": "calibration", "defect": "production-defect"}
                                 .get(kind, "decision"))
                self.assertEqual(event["machine"], read_text(os.path.join(self.tmp.name, "machine-id")).strip())
                self.assertIn(event["id"], out)
        self.assertEqual(self.count_events(), 6)

    def count_events(self):
        return self.conn.execute("SELECT COUNT(*) FROM competence_events").fetchone()[0]

    def test_a_project_manager_caller_may_declare_calibrate_and_record_a_defect_but_not_retire(self):
        env = self.register_caller("pm1", "sid-pm", "project-manager")
        for argv in (("declare", "sol", "--stack", "py", "--tier", "high"),
                     ("calibration", "sol", "--stack", "py", "--tier", "mid", "--result", "fail"),
                     ("defect", "sol", "--stack", "py", "--tier", "mid")):
            with self.subTest(argv=argv):
                code, _, err = self.competence(*argv, terminal=False, env=env)
                self.assertEqual((code, err), (0, ""))
                self.assertEqual(self.stored()[-1]["by"], "project-manager@p1")
        for argv in (("retire", "sol"), ("reinstate", "sol")):
            with self.subTest(argv=argv):
                before = self.count_events()
                code, out, err = self.competence(*argv, terminal=False, env=env)
                self.assertEqual((code, out), (2, ""))
                self.assertIn("terminal", err)
                self.assertEqual(self.count_events(), before)

    def test_other_callers_exit_two_with_nothing_written(self):
        other = self.register_caller("dev1", "sid-dev", "code-writer")
        cases = {"another seat": other, "unregistered session": {"CLAUDE_CODE_SESSION_ID": "ghost"},
                 "no session at all": {}}
        for name, env in cases.items():
            for argv in (("declare", "sol", "--stack", "py", "--tier", "mid"),
                         ("calibration", "sol", "--stack", "py", "--tier", "mid", "--result", "ok"),
                         ("defect", "sol", "--stack", "py", "--tier", "mid"),
                         ("retire", "sol"), ("reinstate", "sol")):
                with self.subTest(name=name, argv=argv):
                    code, out, err = self.competence(*argv, terminal=False, env=env)
                    self.assertEqual((code, out), (2, ""), err)
                    self.assertEqual(self.count_events(), 0)

    def test_unknown_actor_and_bad_arguments_exit_two_with_nothing_written(self):
        bad = [
            ("declare", "no-such-actor", "--stack", "py", "--tier", "mid"),
            ("declare", "sol", "--stack", "*", "--tier", "high"),
            ("declare", "sol", "--stack", "Py!", "--tier", "mid"),
            ("declare", "sol", "--stack", "py", "--tier", "top"),
            ("calibration", "sol", "--stack", "*", "--tier", "mid", "--result", "ok"),
            ("calibration", "sol", "--stack", "py", "--tier", "mid", "--result", "maybe"),
            ("calibration", "sol", "--stack", "py", "--tier", "mid"),
            ("defect", "no-such-actor", "--stack", "py", "--tier", "mid"),
            ("retire", "no-such-actor"),
            ("reinstate", "no-such-actor"),
            ("frobnicate",),
            (),
        ]
        for argv in bad:
            with self.subTest(argv=argv):
                code, out, err = self.competence(*argv)
                self.assertEqual((code, out), (2, ""), err)
                self.assertEqual(err.count("\n"), 1, "one diagnostic line")
                self.assertEqual(self.count_events(), 0)

    def test_wildcard_high_names_the_cap(self):
        code, _, err = self.competence("declare", "sol", "--stack", "*", "--tier", "high")
        self.assertEqual(code, 2)
        self.assertIn("mid", err)

    def test_defect_run_must_exist_and_belong_to_the_actor(self):
        add_run(self.conn, "r-sol", "develop", "code-writer", actor="sol", model="openai/gpt-6.1-sol")
        base = ("defect", "terra", "--stack", "py", "--tier", "mid", "--run")
        for run_id, why in (("r-sol", "foreign"), ("r-missing", "missing")):
            with self.subTest(why):
                code, out, err = self.competence(*base, run_id)
                self.assertEqual((code, out), (2, ""), err)
                self.assertEqual(self.count_events(), 0)
        code, _, err = self.competence("defect", "sol", "--stack", "py", "--tier", "mid", "--run", "r-sol")
        self.assertEqual((code, err), (0, ""))
        event = self.stored()[-1]
        self.assertEqual((event["kind"], event["subject_run"], event["seat_run"]), ("defect", "r-sol", None))

    def test_writes_leave_config_db_and_the_effective_hash_alone(self):
        config_file = paths.config_file(self.conn)
        self.assertTrue(os.path.exists(config_file))
        before, digest = config.effective(self.conn, None)["hash"], file_digest(config_file)
        self.assertEqual(self.competence("declare", "sol", "--stack", "py", "--tier", "high")[0], 0)
        self.assertEqual(self.competence("retire", "sol")[0], 0)
        self.assertEqual(config.effective(self.conn, None)["hash"], before)
        self.assertEqual(file_digest(config_file), digest)

    def test_an_unreadable_machine_id_is_one_diagnostic_and_no_event(self):
        with open(os.path.join(self.tmp.name, "machine-id"), "w", encoding="utf-8") as handle:
            handle.write("not a machine id\n")
        code, out, err = self.competence("declare", "sol", "--stack", "py", "--tier", "mid")
        self.assertEqual((code, out), (2, ""))
        self.assertIn("machine id", err)
        self.assertEqual(self.count_events(), 0)


class LaneTest(unittest.TestCase):
    def test_one_fixture_per_prefix_and_an_unknown_prefix(self):
        for model, lane in (("claude-sonnet-5-5", "claude"), ("openai/gpt-6.1-sol", "codex"),
                            ("kenari/glm-5-3", "kenari"), ("zai/glm-5.3", "zai"), ("mystery/model", "?"),
                            ("gpt-5.6-terra", "?")):
            with self.subTest(model=model):
                self.assertEqual(competence.lane(model), lane)


class CompetenceReadTest(CliCase):
    def fit(self, tier="mid", stack="py", seat="code-writer", **kwargs):
        return self.competence("fit", "--seat", seat, "--stack", stack, "--tier", tier, **kwargs)

    def rows(self, out):
        lines = out.splitlines()
        self.assertEqual(lines[-1], "events: local only (no hub)")  # SYNC R7: the age line ends the output
        lines = lines[:-1]
        parsed = {}
        for line in lines[1:-1]:
            actor, *fields = line.split(" ")
            parsed[actor] = dict(field.split("=", 1) for field in fields if "=" in field)
        return lines[0], parsed, lines[-1]

    def effective(self):
        return config.effective(self.conn, support.sessions_module.project_id(os.getcwd()))

    def test_fit_lists_every_actor_with_lane_ceilings_status_and_decision(self):
        code, out, err = self.fit()
        self.assertEqual((code, err), (0, ""), out)
        header, rows, footer = self.rows(out)
        self.assertTrue(header.startswith("fit seat=code-writer stack=py tier=mid"))
        self.assertEqual(list(rows), SEAT_ACTORS)
        self.assertEqual({a: r["lane"] for a, r in rows.items()},
                         {"code-writer-high": "claude", "code-writer-cloud": "claude", "code-writer-mid": "zai",
                          "code-writer-budget": "kenari", "code-writer-low": "claude"})
        self.assertEqual(rows["code-writer-high"]["declared"], "mid")
        self.assertEqual(rows["code-writer-low"]["declared"], "low")
        self.assertEqual(rows["code-writer-low"]["decision"], "refuse")
        self.assertEqual(rows["code-writer-mid"]["decision"], "admit")
        self.assertEqual(rows["code-writer-mid"]["allowed"], "yes")
        self.assertEqual(rows["code-writer-mid"]["age"], "-")
        self.assertTrue(footer.startswith("actors that fit: "))

    def test_fit_shows_event_age_and_the_declared_and_effective_ceiling(self):
        self.add_event("declare", "code-writer-mid", tier="high", result=None, days=30)
        for _ in range(4):
            self.add_event("run", "code-writer-mid", tier="mid", result="fail", days=2)
        self.add_event("run", "code-writer-budget", tier="mid", result="ok", days=3)
        _, rows, footer = self.rows(self.fit(tier="mid")[1])
        mid = rows["code-writer-mid"]
        self.assertEqual((mid["declared"], mid["effective"], mid["status"], mid["age"]),
                         ("high", "low", "probation", "2.0d"))
        self.assertEqual(mid["decision"], "refuse")
        self.assertIn("reason=probation at mid", self.fit(tier="mid")[1])  # the row parser keeps one word
        self.assertEqual(rows["code-writer-budget"]["age"], "3.0d")
        self.assertNotIn("code-writer-mid", footer)

    def test_fit_decisions_equal_decide_for_every_actor_of_the_seat(self):
        scenarios = {
            "empty": [],
            "retired": [dict(kind="retire", actor="code-writer-high", stack=None, tier=None, result=None)],
            "probation": [dict(kind="run", actor="code-writer-cloud", result="fail")] * 4,
            "declared": [dict(kind="declare", actor="code-writer-low", tier="mid", result=None)],
        }
        for name, spec in scenarios.items():
            for tier in competence.TIERS:
                with self.subTest(scenario=name, tier=tier):
                    self.reset_events()
                    for fields in spec:
                        self.add_event(days=2, **fields)
                    events = self.stored()
                    actors, allowed = competence.seat_view(self.effective(), "code-writer")
                    _, rows, footer = self.rows(self.fit(tier=tier)[1])
                    for actor_id, model in actors:
                        decision = competence.decide(events, actors, model, "py", tier, time.time(), TH, allowed)
                        candidate = next(c for c in decision.candidates if c.actor == actor_id)
                        expected = "admit" if candidate.outcome == "admit" and decision.admitted else "refuse"
                        self.assertEqual(rows[actor_id]["decision"], expected, (actor_id, rows[actor_id]))
                        self.assertEqual(rows[actor_id]["status"], candidate.status)
                    self.assertEqual(footer, "actors that fit: " + (", ".join(decision.fitting) or "none"))

    def reset_events(self):
        """The ledger is append-only (the triggers refuse DELETE), so a scenario starts from a fresh file."""
        self.conn.close()
        for suffix in ("", "-wal", "-shm"):
            if os.path.exists(self.db + suffix):
                os.unlink(self.db + suffix)
        self.conn = support.anjir.connect(self.db)

    def test_fit_and_the_host_refusal_name_the_same_fitting_actors(self):
        self.add_event("retire", "code-writer-high", result=None, tier=None, stack=None, days=1)
        actors, allowed = competence.seat_view(self.effective(), "code-writer")
        model = dict(actors)["code-writer-high"]
        decision = competence.decide(self.stored(), actors, model, "py", "mid", time.time(), TH, allowed)
        self.assertFalse(decision.admitted)
        _, _, footer = self.rows(self.fit(tier="mid")[1])
        self.assertEqual(footer, "actors that fit: " + ", ".join(decision.fitting))
        self.assertIn("actors that fit: " + ", ".join(decision.fitting), decision.refusal("code-writer"))

    def test_fit_reports_a_model_outside_allowed_models(self):
        effective = self.effective()
        narrowed = {**effective, "seats": {**effective["seats"], "code-writer": {
            **effective["seats"]["code-writer"], "allowed_models": ["claude-sonnet-5-5"]}}}
        rows, fitting = competence.fit_report([], narrowed, "code-writer", "py", "mid", time.time())
        by_actor = {row["actor"]: row for row in rows}
        self.assertTrue(by_actor["code-writer-high"]["allowed"])
        self.assertFalse(by_actor["code-writer-mid"]["allowed"])
        self.assertNotIn("code-writer-mid", fitting)

    def test_fit_for_a_seat_that_is_not_effective_exits_two(self):
        code, out, err = self.fit(seat="no-such-seat")
        self.assertEqual((code, out), (2, ""))
        self.assertIn("no-such-seat", err)

    def test_fit_needs_valid_labels_and_a_seat(self):
        for argv in (("fit", "--seat", "code-writer", "--stack", "py"),
                     ("fit", "--stack", "py", "--tier", "mid"),
                     ("fit", "--seat", "code-writer", "--stack", "Py", "--tier", "mid"),
                     ("fit", "--seat", "code-writer", "--stack", "py", "--tier", "top")):
            with self.subTest(argv=argv):
                code, out, _ = self.competence(*argv)
                self.assertEqual((code, out), (2, ""))

    def test_show_prints_every_cell_with_the_neutral_count(self):
        self.add_event("run", "sol", tier="mid", result="ok", days=2)
        self.add_event("run", "sol", tier="mid", result="neutral", days=2)
        self.add_event("run", "sol", tier="mid", result="neutral", days=3)
        self.add_event("review", "sol", tier="high", result="ok", days=4)
        self.add_event("calibration", "terra", stack="rust", tier="low", result="ok", days=5)
        self.add_event("declare", "sol", tier="high", result=None, days=6)
        code, out, err = self.competence("show")
        self.assertEqual((code, err), (0, ""))
        cells = {tuple(line.split(" ")[:3]): dict(f.split("=", 1) for f in line.split(" ")[3:])
                 for line in out.splitlines()[:-1]}
        self.assertEqual(out.splitlines()[-1], "events: local only (no hub)")  # SYNC R7
        self.assertEqual(len(cells), 3, out)
        sol_mid = cells[("sol", "stack=py", "tier=mid")]
        self.assertEqual((sol_mid["events"], sol_mid["neutral"], sol_mid["age"], sol_mid["declared"]),
                         ("1", "2", "2.0d", "high"))
        self.assertEqual(cells[("sol", "stack=py", "tier=high")]["status"], "unproven")
        self.assertEqual(cells[("terra", "stack=rust", "tier=low")]["model"], "openai/gpt-5.6-terra")

    def test_show_one_actor_and_no_events(self):
        self.assertEqual(self.competence("show"), (0, "no competence events\nevents: local only (no hub)\n", ""))
        self.add_event("run", "sol", days=2)
        self.add_event("run", "terra", days=2)
        out = self.competence("show", "sol")[1]
        self.assertEqual([line.split(" ")[0] for line in out.splitlines()[:-1]], ["sol"])
        code, _, err = self.competence("show", "no-such-actor")
        self.assertEqual(code, 2)
        self.assertIn("no-such-actor", err)

    def test_fit_and_show_run_against_a_read_only_ledger(self):
        self.add_event("run", "code-writer-mid", days=2)
        real_connect = db.connect

        def read_only_only(path=None, readonly=False, timeout=10):
            if not readonly:
                raise OSError("read-only sandbox")
            return real_connect(path, readonly=True, timeout=timeout)

        with mock.patch.object(db, "connect", side_effect=read_only_only):
            code, out, err = self.fit()
            self.assertEqual((code, err), (0, ""), out)
            self.assertIn("code-writer-mid", out)
            code, out, err = self.competence("show")
            self.assertEqual((code, err), (0, ""))
            self.assertIn("code-writer-mid", out)
            # a write cannot happen there: one diagnostic, exit 2, nothing written
            code, out, err = self.competence("declare", "sol", "--stack", "py", "--tier", "mid")
            self.assertEqual((code, out), (2, ""))
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM competence_events").fetchone()[0], 1)

    def test_fit_and_show_on_an_unmigrated_ledger_report_no_events(self):
        path = os.path.join(self.tmp.name, "old.db")
        raw = sqlite3.connect(path, isolation_level=None)
        raw.executescript(PRE_SCHEMA)
        raw.execute("PRAGMA user_version=2")
        raw.close()
        settled = db.connect(path)  # settle the config sibling, then rebuild the ledger without the table
        settled.close()
        raw = sqlite3.connect(path, isolation_level=None)
        raw.executescript("DROP TRIGGER competence_events_no_update; DROP TRIGGER competence_events_no_delete;"
                          " DROP TABLE competence_events;")
        raw.execute("PRAGMA journal_mode=DELETE")
        raw.close()
        real_connect = db.connect

        def read_only_only(path_=None, readonly=False, timeout=10):
            if not readonly:
                raise OSError("read-only sandbox")
            return real_connect(path, readonly=True, timeout=timeout)

        with mock.patch.object(db, "connect", side_effect=read_only_only):
            self.assertEqual(self.competence("show"),
                             (0, "no competence events\nevents: local only (no hub)\n", ""))
            code, out, err = self.fit()
        self.assertEqual((code, err), (0, ""), out)
        self.assertIn("code-writer-mid", out)
        with closing(sqlite3.connect(path)) as probe:
            self.assertIsNone(probe.execute(
                "SELECT name FROM sqlite_master WHERE name='competence_events'").fetchone())


# ---------------------------------------------------------------------------------------------------------
# Task 8: admission at the host runner (AC7, AC1 host part)
# ---------------------------------------------------------------------------------------------------------

from test_seat_runner import PF_MODEL  # noqa: E402
from test_seat_runs_process import FIXTURE_MODELS, FIXTURE_SEAT, fixture_policy_text  # noqa: E402

CLOCK = 1000.0  # the fixture runner's `_now`
SOURCES_OF = {"run": "real-task", "review": "review", "calibration": "calibration", "defect": "production-defect"}


class HostAdmissionTest(tsr.OrchestrationFixture):
    """The refusal runs at the trusted boundary: the fixture runner is the production `handle_request`."""

    def put(self, kind, actor="fx0", *, stack="fixture", tier="mid", result="ok", days=1.0, model=PF_MODEL):
        """One event in the fixture ledger, `days` before the fixture clock."""
        conn = db.connect(self.ledger)
        try:
            with db.tx(conn):
                competence.insert_event(conn, competence.new_event(
                    machine="e" * 32, at=CLOCK - days * DAY, kind=kind, actor=actor, model=model, stack=stack,
                    tier=tier, source=SOURCES_OF.get(kind, "decision"), result=result, by="test"), ignore=False)
        finally:
            conn.close()

    def put_many(self, count, kind="run", **fields):
        days = fields.pop("days", 1.0)
        for index in range(count):
            self.put(kind, days=days + index / 100.0, **fields)

    def launch(self, stack="fixture", tier="mid", **over):
        return self.call(self.payload(competence={"stack": stack, "tier": tier}, **over))

    @staticmethod
    def reason(conn):
        return conn.frames[-1][1]["reason"]

    @staticmethod
    def notices(conn):
        return [frame[1]["text"] for frame in conn.frames if frame[0] == "diagnostic"
                and frame[1]["text"].startswith("competence:")]

    def refusal_rows(self):
        return [row for row in self.rows() if row["kind"] == "refusal"]

    def executed_rows(self):
        return [row for row in self.rows() if row["kind"] in (None, "seat")]

    def assert_refused(self, conn, *needles, rows_before=0, executed_before=0):
        self.assertEqual((conn.frames[-1][0], conn.frames[-1][1]["status"]), ("refused", 2), conn.frames)
        self.assertEqual(self.spawns, [], "a refused launch spawns no model child")
        rows = self.refusal_rows()
        self.assertEqual(len(rows), rows_before + 1, rows)
        row = self.ledger_row(conn.frames[-1][1]["run_id"])  # rows share the fixture clock: find it by id
        self.assertEqual((row["kind"], row["phase"]), ("refusal", "develop"))
        self.assertIsNotNone(row["ended_at"])
        self.assertEqual(row["refusal_reason"], self.reason(conn))
        self.assertEqual(len(self.executed_rows()), executed_before, "a refusal adds no executed row")
        self.assertNotIn("override", self.reason(conn).lower())
        for needle in needles:
            self.assertIn(needle, self.reason(conn))

    # -- step 1: the labels ----------------------------------------------------------------------------
    def test_a_develop_request_without_labels_is_refused_naming_both_flags(self):
        conn = self.call(self.payload(unlabelled=True))
        self.assert_refused(conn, "--stack", "--tier")

    def test_override_does_not_bypass_the_missing_label_refusal(self):
        conn = self.call(self.payload(unlabelled=True, override="because"))
        self.assert_refused(conn, "--stack", "--tier")
        self.assertEqual(self.notices(conn), [])

    def test_a_non_develop_request_without_labels_runs_unchecked_and_reads_no_event(self):
        with mock.patch.object(competence, "read_events", side_effect=AssertionError("read an event")), \
                mock.patch.object(competence, "decide", side_effect=AssertionError("decided")):
            conn = self.call(self.payload(phase="first-pass"))
        self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
        self.assertEqual(self.notices(conn), [])
        [row] = self.rows()
        self.assertEqual((row["stack"], row["tier"], row["actor"]), (None, None, "fx0"))

    def test_labels_on_a_non_develop_phase_are_never_refused_by_decide(self):
        # PM decision 2026-11-02: competence admission is for `develop` only. A labelled review-phase request
        # runs even where `decide` would refuse (no ceiling, a retired actor); the labels only reach the row
        # and the events written at close.
        for phase in ("first-pass", "code-review", "qa"):
            with self.subTest(phase=phase):
                self.reset()
                self.put("retire", "fx0", stack=None, tier=None, result=None, days=1)
                with mock.patch.object(competence, "read_events", side_effect=AssertionError("read an event")), \
                        mock.patch.object(competence, "decide", side_effect=AssertionError("decided")):
                    # `qa` has the history guard `no-first-pass`; its own `--override` is the guard rules' business
                    conn = self.launch("nocap", "high", phase=phase,
                                       override="fixture has no first-pass run" if phase == "qa" else None)
                self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
                self.assertEqual(self.notices(conn), [])
                row = self.ledger_row(conn.frames[-1][1]["run_id"])
                self.assertEqual((row["phase"], row["stack"], row["tier"], row["actor"], row["kind"]),
                                 (phase, "nocap", "high", "fx0", "seat"))
        # the same request in `develop` is refused: the retired actor and the missing ceiling
        self.reset()
        self.put("retire", "fx0", stack=None, tier=None, result=None, days=1)
        self.assert_refused(self.launch("nocap", "high"), "retired")

    def test_the_seat_policy_text_is_unchanged_and_comes_first(self):
        conn = self.call(self.payload(model="zz/not-permitted", unlabelled=True))
        self.assertEqual(conn.frames[-1][0], "refused", conn.frames)
        self.assertTrue(self.reason(conn).startswith(
            f"seat-policy: seat {FIXTURE_SEAT} requested model zz/not-permitted is not permitted; permitted models: "),
            self.reason(conn))
        self.assertNotIn("competence", self.reason(conn))

    # -- the R6 matrix at the precheck -----------------------------------------------------------------
    MATRIX = (
        # stack, events, tier, expected (None = refused), notice fragment, refusal fragments
        ("nocap", [], "mid", False, None, ("no ceiling",)),
        ("above", [("declare", dict(tier="mid"))], "high", False, None, ("withdrawn high", "declared mid")),
        ("unproven", [("declare", dict(tier="mid"))], "mid", True, "no proven record", ()),
        ("proven", [("declare", dict(tier="mid")), ("many", 15, "run", dict(tier="mid"))], "mid", True, None, ()),
        ("hidecl", [("declare", dict(tier="high"))], "high", True, "no proven record", ()),
        ("stalehigh", [("declare", dict(tier="high")), ("many", 3, "run", dict(tier="high", model="old/model"))],
         "high", False, None, ("stale at high",)),
        ("stalemid", [("declare", dict(tier="high")), ("many", 3, "run", dict(tier="mid", model="old/model"))],
         "mid", True, "retest due", ()),
        ("stalelow", [("declare", dict(tier="high")), ("many", 3, "run", dict(tier="low", model="old/model"))],
         "low", True, "retest due", ()),
        ("probmid-low", [("declare", dict(tier="high")), ("many", 4, "run", dict(tier="mid", result="fail", days=10))],
         "low", True, "no proven record", ()),
        ("probmid-mid", [("declare", dict(tier="high")), ("many", 4, "run", dict(tier="mid", result="fail", days=10))],
         "mid", False, None, ("probation at mid",)),
        ("probmid-high", [("declare", dict(tier="high")), ("many", 4, "run", dict(tier="mid", result="fail", days=10))],
         "high", False, None, ("probation at mid",)),
        ("problow", [("declare", dict(tier="high")), ("many", 4, "run", dict(tier="low", result="fail", days=10))],
         "mid", False, None, ("probation at low",)),
        ("retired", [("declare", dict(tier="high")), ("retire", dict(stack=None, tier=None, result=None))],
         "mid", False, None, ("retired",)),
    )

    def seed(self, stack, spec):
        for item in spec:
            if item[0] == "declare":
                self.put("declare", stack=stack, result=None, days=100, **item[1])
            elif item[0] == "many":
                self.put_many(item[1], item[2], stack=stack, **item[3])
            else:
                self.put(item[0], **{"stack": stack, **item[1]})

    def test_the_r6_matrix_at_the_precheck(self):
        for stack, spec, tier, admitted, notice, fragments in self.MATRIX:
            with self.subTest(stack=stack, tier=tier):
                self.seed(stack, spec)
                before = len(self.refusal_rows())
                executed = len(self.executed_rows())
                self.spawns.clear()
                conn = self.launch(stack, tier)
                if admitted:
                    self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
                    notices = self.notices(conn)
                    self.assertEqual(len(notices), 0 if notice is None else 1, notices)
                    if notice:
                        self.assertIn(notice, notices[0])
                    row = self.ledger_row(conn.frames[-1][1]["run_id"])
                    self.assertEqual((row["actor"], row["stack"], row["tier"]), ("fx0", stack, tier))
                    self.assertEqual(len(self.spawns), 1)
                else:
                    self.assert_refused(conn, *fragments, rows_before=before, executed_before=executed)
                    self.assertEqual(self.notices(conn), [])
                    self.assertIn(f"stack {stack} tier {tier}", self.reason(conn))
                    self.assertIn(f"model {PF_MODEL}", self.reason(conn))
                    self.assertIn(f"seat {FIXTURE_SEAT}", self.reason(conn))
                    for needle in ("declared", "effective", "status"):
                        self.assertIn(needle, self.reason(conn))
                    self.assertIn("actors that fit:", self.reason(conn))

    def test_proven_at_high_without_a_stack_declare_is_admitted(self):
        self.put_many(15, "run", stack="phigh", tier="high")
        self.put("declare", stack="*", tier="mid", result=None, days=100)
        conn = self.launch("phigh", "high")
        self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
        self.assertEqual(self.notices(conn), [])

    def test_unproven_at_high_is_refused_without_a_stack_declare(self):
        self.put("declare", stack="*", tier="mid", result=None, days=100)
        conn = self.launch("nohigh", "high")
        self.assert_refused(conn, "withdrawn high")

    def test_override_does_not_bypass_a_competence_refusal_and_is_not_suggested(self):
        conn = self.launch("nocap", "mid", override="because")
        self.assert_refused(conn, "no ceiling")
        again = self.launch("nocap", "mid")
        self.assert_refused(again, "no ceiling", rows_before=1)

    def test_a_refusal_is_recorded_without_the_pair_and_a_run_with_it(self):
        self.assert_refused(self.launch("nocap", "mid"), "no ceiling")
        row = self.refusal_rows()[-1]
        self.assertEqual((row["stack"], row["tier"], row["kind"]), (None, None, "refusal"))

    def test_the_admit_notice_is_printed_once_although_the_check_runs_twice(self):
        self.put("declare", stack="once", tier="mid", result=None, days=100)
        calls = []
        real = seat_runner._admit

        def counting(*args, **kwargs):
            result = real(*args, **kwargs)
            calls.append(result)
            return result

        with mock.patch.object(seat_runner, "_admit", counting):
            conn = self.launch("once", "mid")
        self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
        self.assertEqual(len(calls), 2, "the precheck and the recheck under the insertion lock")
        self.assertEqual(len(self.notices(conn)), 1)
        self.assertEqual([frame[0] for frame in conn.frames][:2], ["diagnostic", "accepted"],
                         "printed at the precheck, before the run is accepted")

    def test_events_changed_between_the_precheck_and_the_insertion_refuse(self):
        self.put("declare", stack="race", tier="high", result=None, days=100)
        real = seat_runner._precheck_admission

        def retire_after_the_precheck(*args, **kwargs):
            result = real(*args, **kwargs)
            self.assertIsNone(result[0], "the precheck admitted")
            self.put("retire", stack=None, tier=None, result=None, days=0)
            return result

        with mock.patch.object(seat_runner, "_precheck_admission", retire_after_the_precheck):
            conn = self.launch("race", "mid")
        self.assert_refused(conn, "retired")
        self.assertEqual(len(self.notices(conn)), 1, "the one notice was printed at the admitting precheck")

    def test_a_ceiling_declared_lower_between_the_two_checks_refuses(self):
        self.put("declare", stack="lower", tier="high", result=None, days=100)
        real = seat_runner._precheck_admission

        def lower_after_the_precheck(*args, **kwargs):
            result = real(*args, **kwargs)
            self.put("declare", stack="lower", tier="low", result=None, days=0)
            return result

        with mock.patch.object(seat_runner, "_precheck_admission", lower_after_the_precheck):
            conn = self.launch("lower", "mid")
        self.assert_refused(conn, "above the ceiling low")

    def test_unreadable_events_refuse(self):
        self.put("declare", stack="broken", tier="high", result=None, days=100)
        with mock.patch.object(competence, "read_events", side_effect=sqlite3.OperationalError("disk I/O error")):
            conn = self.launch("broken", "mid")
        self.assert_refused(conn, "cannot be read")

    def test_the_refusal_and_fit_list_the_same_fitting_actors(self):
        self.put("declare", stack="same", tier="high", result=None, days=100, actor="fx1", model=FIXTURE_MODELS[1])
        self.put("declare", stack="same", tier="high", result=None, days=100, actor="fx2", model=FIXTURE_MODELS[2])
        self.put("declare", stack="same", tier="low", result=None, days=100, actor="fx0")
        conn = self.launch("same", "mid")
        self.assert_refused(conn, "above the ceiling low")
        reader = db.connect(self.ledger)
        try:
            effective = config.effective(reader, self.project)
            events = competence.read_events(reader)
        finally:
            reader.close()
        rows, fitting = competence.fit_report(events, effective, FIXTURE_SEAT, "same", "mid", CLOCK)
        self.assertEqual(fitting, ("fx1", "fx2"))
        self.assertTrue(self.reason(conn).endswith("actors that fit: fx1, fx2"), self.reason(conn))
        by_actor = {row["actor"]: row for row in rows}
        self.assertEqual(by_actor["fx0"]["decision"], "refuse")
        self.assertEqual(by_actor["fx1"]["decision"], "admit")

    # -- SYNC R7: the stale-events notice (Task 10) ----------------------------------------------------
    @staticmethod
    def sync_notices(conn):
        return [frame[1]["text"] for frame in conn.frames if frame[0] == "diagnostic"
                and frame[1]["text"].startswith("events:")]

    def set_hub(self, spec="vps:hub", state_hours=None, state_text=None):
        """`sync-hub` (and, if asked, `sync-state` written `state_hours` before the fixture clock, or raw
        text) beside the fixture ledger."""
        conn = db.connect(self.ledger)
        try:
            sync.write_spec(conn, spec)
            if state_hours is not None:
                sync.write_state(conn, spec, CLOCK - state_hours * 3600.0, 0.0)
            if state_text is not None:
                with open(os.path.join(os.path.dirname(self.ledger), "sync-state"), "w") as handle:
                    handle.write(state_text)
        finally:
            conn.close()

    def launch_without_network(self, *args, **kwargs):
        with mock.patch.object(sync, "default_run", side_effect=AssertionError("transport used")) as transport:
            conn = self.launch(*args, **kwargs)
        transport.assert_not_called()
        return conn

    def seed_proven(self, stack):
        self.put("declare", stack=stack, result=None, days=100, tier="mid")
        self.put_many(15, "run", stack=stack, tier="mid")

    def test_a_develop_run_with_no_state_or_a_25_hour_state_gets_the_notice_once(self):
        for label, kwargs, expected in (("no state", {}, "events: never synced with vps:hub"),
                                        ("25 h", {"state_hours": 25}, "events: synced 1 d ago with vps:hub")):
            with self.subTest(state=label):
                self.reset()
                self.seed_proven("stale")
                self.set_hub(**kwargs)
                conn = self.launch_without_network("stale", "mid")
                self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
                self.assertEqual(self.sync_notices(conn), [expected])
                self.assertEqual(self.notices(conn), [], "the competence admit notice is not this one")

    def test_a_labelled_run_of_another_phase_gets_the_notice_once(self):
        self.seed_proven("lab")
        self.set_hub()
        conn = self.launch_without_network("lab", "mid", phase="first-pass")
        self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
        self.assertEqual(self.sync_notices(conn), ["events: never synced with vps:hub"])

    def test_the_notice_follows_the_competence_notice_and_is_printed_once_for_two_checks(self):
        self.put("declare", stack="both", tier="mid", result=None, days=100)  # unproven: a competence notice
        self.set_hub()
        conn = self.launch_without_network("both", "mid")
        self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
        texts = [frame[1]["text"] for frame in conn.frames if frame[0] == "diagnostic"
                 and frame[1]["text"].startswith(("competence:", "events:"))]
        self.assertEqual(len(texts), 2, texts)
        self.assertTrue(texts[0].startswith("competence:") and texts[1].startswith("events:"), texts)

    def test_no_notice_with_no_hub_at_23_hours_or_for_an_unlabelled_non_develop_run(self):
        cases = (("no hub", None, "develop", True),
                 ("23 h", {"state_hours": 23}, "develop", True),
                 ("unlabelled non-develop, no state", {}, "first-pass", False),
                 ("unlabelled non-develop, 25 h", {"state_hours": 25}, "first-pass", False))
        for label, hub, phase, labelled in cases:
            with self.subTest(case=label):
                self.reset()
                self.seed_proven("quiet")
                if hub is not None:
                    self.set_hub(**hub)
                if labelled:
                    conn = self.launch_without_network("quiet", "mid")
                else:
                    conn = self.call(self.payload(phase=phase))
                self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
                self.assertEqual(self.sync_notices(conn), [])

    def test_a_corrupt_state_counts_as_never_synced(self):
        self.seed_proven("corrupt")
        self.set_hub(state_text="{not json")
        conn = self.launch_without_network("corrupt", "mid")
        self.assertEqual(self.sync_notices(conn), ["events: never synced with vps:hub"])

    def test_a_state_for_another_hub_counts_as_never_synced(self):
        self.seed_proven("other")
        self.set_hub()
        conn = db.connect(self.ledger)
        try:
            sync.write_state(conn, "elsewhere:hub", CLOCK - 3600.0, 0.0)
        finally:
            conn.close()
        self.assertEqual(self.sync_notices(self.launch_without_network("other", "mid")),
                         ["events: never synced with vps:hub"])

    def test_a_failure_to_read_the_hub_files_prints_nothing_and_changes_nothing(self):
        for broken in ("read_spec", "read_state"):
            with self.subTest(broken=broken):
                self.reset()
                self.seed_proven("unread")
                self.set_hub()
                with mock.patch.object(sync, broken, side_effect=OSError("denied")):
                    conn = self.launch_without_network("unread", "mid")
                self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
                self.assertEqual(self.sync_notices(conn), [])

    def test_the_notice_changes_no_outcome_over_the_r6_matrix(self):
        def outcome(conn):
            kind, body = conn.frames[-1]
            reason = body.get("reason") if kind == "refused" else None
            return (kind, body.get("status"), reason, self.notices(conn))

        for stack, spec, tier, admitted, notice, fragments in self.MATRIX:
            with self.subTest(stack=stack, tier=tier):
                results = []
                for hub in (None, {}, {"state_hours": 25}):
                    self.reset()
                    self.seed(stack, spec)
                    if hub is not None:
                        self.set_hub(**hub)
                    conn = self.launch_without_network(stack, tier)
                    results.append((outcome(conn), self.sync_notices(conn)))
                    self.assertEqual(conn.frames[-1][0], "finished" if admitted else "refused", conn.frames)
                self.assertEqual(results[0][0], results[1][0])
                self.assertEqual(results[0][0], results[2][0])
                self.assertEqual(results[0][1], [])
                # a refused run prints no notice at all; an admitted one prints the single age line
                expected = 1 if admitted else 0
                self.assertEqual([len(results[1][1]), len(results[2][1])], [expected, expected])

    def test_the_notice_never_writes_the_ledger_or_the_hub_files(self):
        self.seed_proven("pure")
        self.set_hub(state_hours=25)
        home = os.path.dirname(self.ledger)
        files = {}
        for name in ("sync-hub", "sync-state"):
            with open(os.path.join(home, name), "rb") as handle:
                files[name] = handle.read()
        self.launch_without_network("pure", "mid")
        for name, data in files.items():
            with open(os.path.join(home, name), "rb") as handle:
                self.assertEqual(handle.read(), data, name)

    # -- two actors on one model -----------------------------------------------------------------------
    def seed_twins(self):
        conn = db.connect(self.ledger)
        try:
            support.seed_config(conn, f'[actors.t1]\nname = "T1"\nmodel = "{PF_MODEL}"\n\n'
                                      f'[actors.t2]\nname = "T2"\nmodel = "{PF_MODEL}"\n\n'
                                      '[seats.twin]\nnickname = "Twin"\nposition = "Developer"\n'
                                      'actors = ["t1", "t2"]\n', replace=False)
        finally:
            conn.close()

    def twin(self, stack, tier="mid"):
        return self.call(self.payload(seat="twin", competence={"stack": stack, "tier": tier}))

    def test_two_same_model_actors_a_healthy_pair_picks_the_first_admitted(self):
        self.seed_twins()
        self.put("declare", "t2", stack="pair", tier="mid", result=None, days=100)
        conn = self.twin("pair")
        self.assertEqual(conn.frames[-1][0], "finished", conn.frames)
        row = self.ledger_row(conn.frames[-1][1]["run_id"])
        self.assertEqual((row["actor"], row["seat"]), ("t2", "twin"), "t1 has no ceiling, t2 is the first admitted")
        self.put("declare", "t1", stack="both", tier="mid", result=None, days=100)
        self.put("declare", "t2", stack="both", tier="mid", result=None, days=100)
        again = self.twin("both")
        self.assertEqual(self.ledger_row(again.frames[-1][1]["run_id"])["actor"], "t1")

    def test_two_same_model_actors_one_retired_refuses_both(self):
        self.seed_twins()
        for actor in ("t1", "t2"):
            self.put("declare", actor, stack="ret", tier="mid", result=None, days=100)
        self.put("retire", "t1", stack=None, tier=None, result=None)
        conn = self.twin("ret")
        self.assert_refused(conn, "t1 (", "t2 (", "retired", "same-model actor t1 is retired")

    def test_two_same_model_actors_one_on_probation_refuses_both(self):
        self.seed_twins()
        for actor in ("t1", "t2"):
            self.put("declare", actor, stack="prob", tier="high", result=None, days=100)
        self.put_many(4, "run", actor="t2", stack="prob", tier="mid", result="fail", days=10)
        conn = self.twin("prob")
        self.assert_refused(conn, "probation at mid", "same-model actor t2")
        low = self.twin("prob", "low")
        self.assertEqual(low.frames[-1][0], "finished", low.frames)
        self.assertEqual(self.ledger_row(low.frames[-1][1]["run_id"])["actor"], "t1")


# ---------------------------------------------------------------------------------------------------------
# Mutation-testing additions (mutmut 3.8.0 survivors of anjirlib/core/competence.py)
# ---------------------------------------------------------------------------------------------------------

M32 = "m" * 32


def long_ago(kind, actor, ident, *, result=None, days=1.0, tier="mid", model="m1", stack="py"):
    event = ev(kind, actor, tier=tier, result=result, days=days, model=model, stack=stack)
    event["id"] = ident
    return event


class MutantTextTest(unittest.TestCase):
    """Exact messages and pure helpers."""

    def test_label_problem_text(self):
        self.assertEqual(competence.label_problem({"stack": "Py", "tier": "mid"}),
                         "run payload field competence must be an object with exactly stack "
                         "([a-z][a-z0-9-]{0,19}) and tier (low, mid or high)")
        self.assertIsNone(competence.label_problem({"stack": "py", "tier": "mid"}))

    def test_labels_from_args_texts(self):
        self.assertEqual(competence.labels_from_args(["a", "b"], []), (None, "--stack given twice"))
        self.assertEqual(competence.labels_from_args([], ["low", "mid"]), (None, "--tier given twice"))
        self.assertEqual(competence.labels_from_args(["py"], []),
                         (None, "--stack and --tier go together: give both or neither"))
        self.assertEqual(competence.labels_from_args([], ["low"]),
                         (None, "--stack and --tier go together: give both or neither"))
        self.assertEqual(competence.labels_from_args(["py"], ["x"]),
                         (None, "--tier needs one of low, mid, high (got 'x')"))

    def test_declare_problem_texts(self):
        self.assertEqual(competence.declare_problem("py", "x"), "--tier needs one of low, mid, high (got 'x')")
        self.assertEqual(competence.declare_problem("*", "high"),
                         "a wildcard declare is capped at mid: declare high per stack")
        self.assertIsNone(competence.declare_problem("*", "mid"))

    def test_new_event_rejects_unknown_fields_naming_them_sorted(self):
        with self.assertRaises(ValueError) as caught:
            competence.new_event(zeta=1, alpha=2, kind="run")
        self.assertEqual(str(caught.exception), "unknown event fields: alpha, zeta")

    def test_machine_path_without_a_file(self):
        with closing(sqlite3.connect(":memory:")) as conn:
            with self.assertRaises(competence.MachineIdError) as caught:
                competence.machine_path(conn)
        self.assertEqual(str(caught.exception), "the ledger has no file, so there is no machine-id beside it")

    def test_ordered_drops_events_missing_id_or_at(self):
        self.assertEqual(competence._ordered([{"id": "x", "at": None}, {"id": None, "at": 1.0}, {}]), [])
        kept = {"id": "x", "at": 1.0}
        self.assertEqual(competence._ordered([kept, dict(kept)]), [kept])

    def test_declared_ceiling_is_stack_specific(self):
        events = [ev("declare", "a1", stack="py", tier="high", days=10)]
        self.assertEqual(competence.declared_ceiling(events, "a1", "py"), "high")
        self.assertIsNone(competence.declared_ceiling(events, "a1", "go"))

    def test_source_and_result_derivation(self):
        self.assertEqual(competence._source({"source": "calibration", "kind": "run"}), "calibration")
        self.assertEqual(competence._source({"kind": "run"}), "real-task")
        self.assertEqual(competence._source({"kind": "review"}), "review")
        self.assertEqual(competence._source({"kind": "defect"}), "production-defect")
        self.assertIsNone(competence._source({"kind": "declare"}))
        self.assertIsNone(competence._source({}))
        self.assertEqual(competence._result({"kind": "run", "result": "bogus"}), "neutral")
        self.assertEqual(competence._result({"kind": "run", "result": None}), "neutral")
        self.assertEqual(competence._result({"kind": "run", "result": "fail"}), "fail")
        self.assertEqual(competence._result({"kind": "defect", "result": "ok"}), "fail")

    def test_age_days(self):
        self.assertEqual(competence._age_days(NOW - 0.5 * DAY, NOW), 0.5)
        self.assertEqual(competence._age_days(NOW + DAY, NOW), 0.0)
        self.assertIsNone(competence._age_days(None, NOW))

    def test_seat_view_tolerates_missing_tables(self):
        self.assertIsNone(competence.seat_view({}, "code-writer"))
        self.assertEqual(competence.seat_view({"seats": {"code-writer": {"actors": ["a"]}}}, "code-writer"),
                         ([], []))

    def test_boundaries_of_defect_unused_and_proven(self):
        exact_defect = [long_ago("defect", "a1", "d1", days=60.0)]
        self.assertNotEqual(status_of(exact_defect).status, "probation")
        self.assertEqual(status_of([long_ago("defect", "a1", "d2", days=59.0)]).status, "probation")
        self.assertEqual(status_of([long_ago("run", "a1", "u1", days=60.0)]).status, "unproven")
        self.assertEqual(status_of([long_ago("run", "a1", "u2", days=60.5)]).status, "stale")
        quarter = ([long_ago("run", "a1", f"a{i}", result="fail", days=0.0) for i in range(4)]
                   + [long_ago("run", "a1", f"b{i}", days=0.0) for i in range(12)])
        result = status_of(quarter)
        self.assertEqual(result.score, 0.25)
        self.assertEqual(result.status, "unproven")

    def test_lowest_probation_tier_honours_the_retest_exit_for_the_model(self):
        cell = ([long_ago("run", "a1", f"a{i}", result="fail") for i in range(4)]
                + [long_ago("run", "a1", f"b{i}") for i in range(3)])
        self.assertIsNone(competence.lowest_probation_tier(cell, "a1", "m1", "py", NOW, TH))
        self.assertEqual(competence.lowest_probation_tier(cell, "a1", "other", "py", NOW, TH), "mid")

    def test_describe_and_refusal_text(self):
        bare = competence.Candidate(actor="x", model="m", declared=None, ceiling=None, effective=None,
                                    status="unproven", score=None, latest_at=None, retired=False,
                                    probation_tier=None, outcome="admit", cause=None, notice=None)
        full = dataclasses.replace(bare, actor="y", declared="high", effective="mid", cause="retired")
        self.assertEqual(competence._describe(bare),
                         "x (declared none, effective none, status unproven, cause none)")
        self.assertEqual(competence._describe(full),
                         "y (declared high, effective mid, status unproven, cause retired)")
        decision = competence.Decision(actor=None, notices=(), candidates=(bare, full), fitting=(),
                                       model="m", stack="py", tier="mid")
        self.assertEqual(decision.refusal("seat"),
                         "competence: seat seat model m stack py tier mid refused; candidates: "
                         "x (declared none, effective none, status unproven, cause none); "
                         "y (declared high, effective mid, status unproven, cause retired); "
                         "actors that fit: none")
        empty = dataclasses.replace(decision, candidates=(), fitting=("f1", "f2"))
        self.assertEqual(empty.refusal("seat"),
                         "competence: seat seat model m stack py tier mid refused; candidates: "
                         "no effective actor has this model; actors that fit: f1, f2")

    def test_assess_fields_causes_and_notices(self):
        low_stale = [ev("declare", "a1", tier="high", days=100), ev("run", "a1", tier="high", model="old")]
        stale_high = competence._assess(competence._ordered(low_stale), "a1", "m1", "py", "high", NOW, TH)
        self.assertEqual((stale_high.outcome, stale_high.cause), ("refuse", "stale at high: retest due"))
        stale_mid = competence._assess(competence._ordered(
            [ev("declare", "a1", tier="mid", days=100), ev("run", "a1", model="old")]),
            "a1", "m1", "py", "mid", NOW, TH)
        self.assertEqual((stale_mid.outcome, stale_mid.cause, stale_mid.notice), ("admit", None, "retest due"))
        fresh = [ev("declare", "a1", tier="mid", days=100), ev("run", "a1"), ev("run", "a1"),
                 ev("run", "a1", result="fail")]
        got = competence._assess(competence._ordered(fresh), "a1", "m1", "py", "mid", NOW, TH)
        self.assertEqual((got.outcome, got.cause, got.notice), ("admit", None, "no proven record"))
        self.assertEqual(got.model, "m1")
        self.assertEqual(got.score, status_of(fresh).score)
        self.assertGreater(got.score, 0)
        plain = competence._assess(competence._ordered([ev("declare", "a1", tier="mid", days=100)]),
                                   "a1", "m1", "py", "mid", NOW, TH)
        self.assertIsNone(plain.score)
        refused = competence._assess([], "nobody", "m1", "py", "mid", NOW, TH)
        self.assertEqual((refused.outcome, refused.cause), ("refuse", "no ceiling"))

    def test_assess_passes_the_given_thresholds_through(self):
        proven = dataclasses.replace(TH, proven_n=2)
        events = [ev("run", "opus", tier="high"), ev("run", "opus", tier="high")]
        ordered = competence._ordered(events)
        got = competence._assess(ordered, "opus", "m1", "py", "high", NOW, proven)
        self.assertEqual((got.ceiling, got.outcome), ("high", "admit"))
        self.assertEqual(competence._assess(ordered, "opus", "m1", "py", "high", NOW, TH).outcome, "refuse")
        eager = dataclasses.replace(TH, probation_min=1)
        one_fail = competence._ordered([ev("declare", "a1", tier="mid", days=100),
                                        ev("run", "a1", result="fail")])
        got = competence._assess(one_fail, "a1", "m1", "py", "mid", NOW, eager)
        self.assertEqual((got.probation_tier, got.cause, got.outcome), ("mid", "probation at mid", "refuse"))
        self.assertIsNone(competence._assess(one_fail, "a1", "m1", "py", "mid", NOW, TH).probation_tier)
        retested = ([long_ago("run", "a1", f"a{i}", result="fail") for i in range(4)]
                    + [long_ago("run", "a1", f"b{i}") for i in range(3)]
                    + [ev("declare", "a1", tier="mid", days=100)])
        self.assertIsNone(competence._assess(competence._ordered(retested), "a1", "m1", "py", "mid", NOW,
                                             TH).probation_tier)

    def test_decide_marks_other_same_model_actors_refused_by_the_blocker(self):
        events = declare_all("mid") + [ev("retire", "a1", tier=None, stack=None)]
        decision = decide(events)
        self.assertIsNone(decision.actor)
        by_actor = {c.actor: c for c in decision.candidates}
        self.assertEqual(by_actor["a1"].cause, "retired")
        self.assertEqual((by_actor["a2"].outcome, by_actor["a2"].cause), ("refuse", "same-model actor a1 is retired"))

    def effective(self):
        return {"seats": {"code-writer": {"actors": ["a1", "a2", "x3", "b1"], "allowed_models": ["m1", "m2"]}},
                "actors": {"a1": {"model": "m1"}, "a2": {"model": "m1"}, "x3": {"model": "m1"},
                           "b1": {"model": "m2"}}}

    def test_fit_report_rows(self):
        events = declare_all("mid", actors=("a1", "a2", "b1")) + [ev("run", "a1")]
        rows, fitting = competence.fit_report(events, self.effective(), "code-writer", "py", "mid", NOW, TH)
        by = {row["actor"]: row for row in rows}
        self.assertEqual([row["actor"] for row in rows], ["a1", "a2", "x3", "b1"])
        a1 = by["a1"]
        self.assertEqual((a1["model"], a1["lane"], a1["allowed"], a1["declared"], a1["effective"], a1["status"],
                          a1["score"], a1["decision"], a1["reason"], a1["chosen"]),
                         ("m1", competence.lane("m1"), True, "mid", "mid", "unproven", 0.0, "admit",
                          "no proven record", True))
        self.assertEqual(a1["age_days"], 1.0)
        self.assertEqual((by["a2"]["decision"], by["a2"]["reason"], by["a2"]["chosen"]),
                         ("admit", "a1 is chosen first", False))
        self.assertEqual((by["x3"]["decision"], by["x3"]["reason"], by["x3"]["chosen"]),
                         ("refuse", "no ceiling", False))
        self.assertEqual(by["b1"]["model"], "m2")
        self.assertEqual(list(fitting), ["a1", "a2", "b1"])
        proven = dataclasses.replace(TH, proven_n=1)
        rows, _ = competence.fit_report(events, self.effective(), "code-writer", "py", "mid", NOW, proven)
        self.assertEqual(rows[0]["reason"], "proven")
        self.assertIsNone(competence.fit_report(events, self.effective(), "no-such-seat", "py", "mid", NOW, TH))

    def test_show_report_order_models_and_ceilings(self):
        events = [ev("run", "a2", stack="go", tier="mid", model="m9"),
                  ev("run", "a1", stack="py", tier="high", model="m1"),
                  ev("run", "a1", stack="py", tier="low", model="m1"),
                  ev("run", "a1", stack="py", tier="mid", model="m1"),
                  ev("run", "a1", stack="go", tier="mid", model="m1"),
                  ev("run", "a1", stack=None, tier="mid", model="m1"),
                  ev("run", "a1", stack="py", tier=None, model="m1"),
                  ev("declare", "a1", stack="py", tier="low", days=50)]
        rows = competence.show_report(events, {"a1": "mNew"}, NOW, TH)
        self.assertEqual([(r["actor"], r["stack"], r["tier"]) for r in rows],
                         [("a1", None, "mid"), ("a1", "go", "mid"), ("a1", "py", None), ("a1", "py", "low"),
                          ("a1", "py", "mid"), ("a1", "py", "high"), ("a2", "go", "mid")])
        self.assertEqual([r["model"] for r in rows[:1] + rows[-1:]], ["mNew", "m9"])
        only = competence.show_report(events, {}, NOW, TH, actor="a2")
        self.assertEqual([(r["actor"], r["model"], r["score"]) for r in only], [("a2", "m9", 0.0)])

    def test_show_report_declared_and_ceiling(self):
        proven = dataclasses.replace(TH, proven_n=2)
        events = [ev("run", "opus", stack="py", tier="high"), ev("run", "opus", stack="py", tier="high"),
                  ev("declare", "opus", stack="go", tier="low", days=50)]
        [row] = competence.show_report(events, {"opus": "m1"}, NOW, proven)
        self.assertEqual((row["declared"], row["ceiling"], row["status"], row["events"], row["neutral"]),
                         ("mid", "high", "proven", 2, 0))
        self.assertEqual(row["score"], 0.0)
        self.assertEqual(row["age_days"], 1.0)


class MutantLedgerTest(LedgerCase):
    def machine_file(self):
        return os.path.join(self.tmp.name, "machine-id")

    def test_machine_file_is_read_without_following_symlinks(self):
        target = os.path.join(self.tmp.name, "elsewhere")
        with open(target, "w", encoding="ascii") as handle:
            handle.write("a" * 32 + "\n")
        os.symlink(target, self.machine_file())
        with self.assertRaises(competence.MachineIdError):
            competence.machine_id(self.conn)

    def test_machine_file_with_non_ascii_bytes_is_not_a_machine_id(self):
        with open(self.machine_file(), "wb") as handle:
            handle.write(b"\xff\xfe" + b"a" * 32)
        with self.assertRaises(competence.MachineIdError) as caught:
            competence.machine_id(self.conn)
        self.assertEqual(str(caught.exception), f"{self.machine_file()} does not hold a machine id")

    def test_machine_file_is_read_only_up_to_256_bytes(self):
        with open(self.machine_file(), "wb") as handle:
            handle.write(b"c" * 32 + b" " * 224 + b"0")
        self.assertEqual(competence.machine_id(self.conn), "c" * 32)

    def test_unreadable_machine_file_error_names_the_path_and_the_reason(self):
        os.mkdir(self.machine_file())
        with self.assertRaises(competence.MachineIdError) as caught:
            competence.machine_id(self.conn)
        self.assertEqual(str(caught.exception), f"{self.machine_file()}: Is a directory")

    def test_machine_file_creation_failure_names_the_path_and_the_reason(self):
        real_open = os.open

        def refuse(path, *args, **kwargs):
            if str(path).endswith(".tmp"):
                raise PermissionError(13, "Permission denied")
            return real_open(path, *args, **kwargs)

        with mock.patch.object(os, "open", side_effect=refuse):
            with self.assertRaises(competence.MachineIdError) as caught:
                competence.machine_id(self.conn)
        self.assertEqual(str(caught.exception), f"{self.machine_file()}: Permission denied")

    def test_machine_file_temporary_name_has_an_eight_hex_suffix(self):
        real_link, seen = os.link, []

        def spy(source, destination, *args, **kwargs):
            seen.append(source)
            return real_link(source, destination, *args, **kwargs)

        with mock.patch.object(os, "link", side_effect=spy):
            competence.machine_id(self.conn)
        self.assertRegex(seen[0], r"machine-id\.\d+\.[0-9a-f]{8}\.tmp$")

    def test_close_wants_events_edges(self):
        with closing(sqlite3.connect(":memory:")) as bare:
            self.assertFalse(competence.close_wants_events(bare, "x", "ok"))
        add_run(self.conn, "no-tier", "develop", "code-writer", tier=None)
        add_run(self.conn, "no-stack", "develop", "code-writer", stack=None)
        add_run(self.conn, "plan-by-reviewer", "plan", "code-reviewer")
        add_run(self.conn, "review-by-writer", "code-review", "code-writer")
        add_run(self.conn, "review-by-reviewer", "code-review", "code-reviewer")
        for run_id in ("no-tier", "no-stack", "plan-by-reviewer", "review-by-writer"):
            with self.subTest(run_id):
                self.assertFalse(competence.close_wants_events(self.conn, run_id, "ok"))
        self.assertTrue(competence.close_wants_events(self.conn, "review-by-reviewer", "ok"))
        self.assertFalse(competence.close_wants_events(self.conn, "review-by-reviewer", "error"))
        self.assertFalse(competence.close_wants_events(self.conn, "missing", "ok"))

    def test_close_events_skip_unlabelled_unknown_and_non_review_rows(self):
        add_run(self.conn, "half", "develop", "code-writer", tier=None)
        self.assertEqual(competence.close_events(self.conn, "half", 200.0, M32), [])
        self.assertEqual(competence.close_events(self.conn, "missing", 200.0, M32), [])
        add_run(self.conn, "d0", "develop", "code-writer", started=10.0, ended=20.0, verdict="ok")
        for run_id, phase, seat, verdict in (("w", "code-review", "code-writer", "ok"),
                                             ("p", "plan", "code-reviewer", "ok"),
                                             ("e", "code-review", "code-reviewer", "error")):
            with self.subTest(run_id):
                add_run(self.conn, run_id, phase, seat, started=300.0, verdict=verdict)
                self.assertEqual(competence.close_events(self.conn, run_id, 400.0, M32), [])

    def test_run_event_result_and_detail_text(self):
        add_run(self.conn, "u", "develop", "code-writer", started=100.0, verdict=None)
        [event] = competence.close_events(self.conn, "u", 190.0, M32)
        self.assertEqual((event["result"], event["detail"]), ("neutral", '{"minutes": 1.5}'))
        add_run(self.conn, "w", "develop", "code-writer", started=100.0, verdict="weird")
        [event] = competence.close_events(self.conn, "w", 101.0, M32)
        self.assertEqual((event["result"], event["detail"]), ("neutral", '{"minutes": 0.017}'))
        self.assertIsInstance(json.loads(event["detail"])["minutes"], float)

    def test_review_event_detail_and_previous_review_boundary(self):
        add_run(self.conn, "d1", "develop", "code-writer", actor="a1", started=100.0, ended=150.0, verdict="ok")
        add_run(self.conn, "r1", "code-review", "code-reviewer", actor="r", started=250.0, ended=260.0,
                verdict="ok")
        add_run(self.conn, "d2", "develop", "code-writer", actor="a2", started=270.0, ended=280.0, verdict="ok")
        add_run(self.conn, "r2", "code-review", "code-reviewer", actor="r", started=300.0, verdict="blocking")
        got = competence.close_events(self.conn, "r2", 400.0, M32)
        self.assertEqual([(e["actor"], e["subject_run"], e["result"]) for e in got], [("a2", "d2", "fail")])
        self.assertEqual(got[0]["detail"], '{"minutes": 1.667, "review_phase": "code-review"}')
        first = competence.close_events(self.conn, "r1", 260.0, M32)
        self.assertEqual([(e["actor"], e["subject_run"]) for e in first], [("a1", "d1")])

    def test_append_close_events_reports_savepoint_and_release_failures(self):
        closed = sqlite3.connect(self.db)
        closed.close()
        with self.assertRaises(sqlite3.Error) as caught:
            closed.execute("SELECT 1")
        self.assertEqual(competence.append_close_events(closed, "x", 1.0, M32), str(caught.exception))

        class Releasing:
            def execute(self, sql, *args):
                if sql.startswith("RELEASE"):
                    raise sqlite3.OperationalError("release boom")

        with mock.patch.object(competence, "close_events", return_value=[]):
            self.assertEqual(competence.append_close_events(Releasing(), "x", 1.0, M32), "release boom")

    def test_append_close_events_twice_adds_one_event(self):
        add_run(self.conn, "dv", "develop", "code-writer", started=100.0, verdict="ok")
        self.assertIsNone(competence.append_close_events(self.conn, "dv", 200.0, M32))
        self.assertIsNone(competence.append_close_events(self.conn, "dv", 200.0, M32))
        self.assertEqual(self.count(), 1)

    def test_merge_events_counts_every_added_event(self):
        first, second = self.sample_event(), self.sample_event(at=1001.0)
        self.assertEqual(competence.merge_events(self.conn, [first, second]), 2)
        self.assertEqual(competence.merge_events(self.conn, [first, second]), 0)
        self.assertEqual(self.count(), 2)

    def test_write_event_stores_the_project_and_uses_a_plain_insert(self):
        event = competence.write_event(self.conn, M32, 5.0, "declare", "a1", "m1", stack="py", tier="mid",
                                       by="user", project_id="p9")
        [row] = events(self.conn)
        self.assertEqual((row["project_id"], event["project_id"], row["source"]), ("p9", "p9", "decision"))
        fixed = types.SimpleNamespace(hex="f" * 32)
        with mock.patch.object(competence.uuid, "uuid4", return_value=fixed):
            competence.write_event(self.conn, M32, 6.0, "retire", "a1", "m1", by="user")
            with self.assertRaises(sqlite3.IntegrityError):
                competence.write_event(self.conn, M32, 7.0, "reinstate", "a1", "m1", by="user")


if __name__ == "__main__":
    unittest.main()
