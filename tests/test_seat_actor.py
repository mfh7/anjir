"""SO Task 9: headless run actors, context pointers and the recorder contract (AC15-AC21).

PX8 Task 9 migration: process cases run the real CLI in a subprocess against one explicitly started **fixture
runner** below this test's TMPDIR (`test_seat_runs_process.RunnerHarness`: production `serve`/`handle_request`,
doubled backend/self-test/completion/marker/ingestion/spawn seams, a recognized-basename harness double, a
fixture git-root cwd and an operator log/brief store). In-process cases drive `seat_recorder.run_seat` (now the
runner client) against the in-process `LocalRunner`, or the pure `seat_runs` helpers. Method identities and
count are unchanged. Every disposable file lives below TMPDIR; Git fixtures supply identity/config explicitly
and never read the user's global Git configuration.

PF Task 6 (merged onto PX8): a successful launch carries the four mandatory PF inputs (the harness's `cli_argv`
adds them), a model that resolves a PF quota lane, PF's closed headless argv form and the fixture capacity
reader; the actor/env/signal/error/guard assertions are unchanged except for the PF inactive-P4 notice line.
"""
import contextlib
import io
import os
import re
import sqlite3
import subprocess
import sys
import time
import unittest
import uuid
from unittest import mock

import support  # noqa: F401  shared test isolation and the facade guard
import anjir
import anjirlib.core.db as db
import anjirlib.core.preflight as preflight
import anjirlib.core.seat_recorder as seat_recorder
import anjirlib.core.seat_runner as seat_runner
import anjirlib.core.seat_runs as seat_runs
import anjirlib.core.sessions as sessions
import anjirlib.core.views as views
from support import Base, seed_config
from test_seat_runs_process import LocalRunner, RunnerHarness, FIXTURE_LABELS, clean_env, seed_fixture_competence

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ANJIR = os.path.join(ROOT, "anjir.py")

GIT_ENV = {
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_SYSTEM": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_AUTHOR_NAME": "t",
    "GIT_AUTHOR_EMAIL": "t@t",
    "GIT_COMMITTER_NAME": "t",
    "GIT_COMMITTER_EMAIL": "t@t",
}

# PF R5: a model must resolve a quota lane; a non-`claude-` one keeps the PX7 `claude-after-ok` rule's scope.
MODEL = "openai/gpt-6.1-sol"
OTHER_MODEL = "openai/gpt-6.1-other"
ROSTER = ('[actors.ana]\nname = "Ana Analyst"\nmodel = "openai/gpt-6.1-sol"\n\n'
          '[seats.builder]\nnickname = "Builder"\nposition = "Developer"\nactors = ["ana"]\n')

SUGGESTED_RE = re.compile(r"\[actors\.(a-[0-9a-f]{12})\]")
OLD_SEAT_RUNS = ", override_reason TEXT,\n  actor TEXT, seat_address TEXT, harness_ref TEXT"
# F9 (docs/evidence/pf/pr-1-pm-answers.md): the pre-PF fixture must also lack the four PF columns the schema ends with.
PF_SEAT_RUNS = ",\n  pf_json TEXT, containment TEXT, containment_checked_at REAL,\n  containment_detail TEXT"


class RunBase(Base):
    """A served ledger plus a disposable Git project `pp`; the user layer is seeded into config.db."""

    PROJECT = "pp"

    def setUp(self):
        super().setUp()
        self.roster = os.path.join(self.tmp.name, "roster.toml")
        self.repo = os.path.join(self.tmp.name, "repo")
        os.makedirs(self.repo)
        self.git_env = dict(os.environ)
        self.git_env.update(GIT_ENV)
        self.git_env["GIT_CEILING_DIRECTORIES"] = self.tmp.name
        self.git("init", "-q")
        self.write(os.path.join(self.repo, ".anjir", "project.toml"),
                   f'schema=1\nid="{self.PROJECT}"\n')
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "root")

    def seed(self, text):
        """SO2a Task 5: write the retired file (parser input) and seed the served store's user layer."""
        self.write(self.roster, text)
        seed_config(self.conn, text)
        # COMPETENCE R6: a labelled `develop` launch needs each actor to have a ceiling; the seed gives every
        # seeded actor the fixture stack's `declare`.
        actors = dict(re.findall(r'\[actors\.([\w-]+)\][^\[]*?model\s*=\s*"([^"]+)"', text))
        seed_fixture_competence(self.conn, actors=actors)

    def git(self, *args):
        subprocess.run(["git", "-C", self.repo, *args], check=True, capture_output=True, text=True,
                       timeout=10, env=self.git_env)

    @staticmethod
    def write(path, text):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w") as handle:
            handle.write(text)

    def selection(self, project, text):
        """A project selection pointer for the recorder's `config.effective` read."""
        path = os.path.join(self.tmp.name, f"{project}.toml")
        self.write(path, text)
        self.conn.execute("INSERT OR REPLACE INTO projects(project_id, file, seen_at, origin)"
                          " VALUES(?,?,?,NULL)", (project, path, time.time()))
        return path

    def rows(self):
        return [dict(row) for row in self.conn.execute("SELECT * FROM seat_runs ORDER BY started_at, id")]

    def insert_run(self, rid, started_at, ended_at=None, project="pp", seat_address="builder@pp",
                   slice="so9", phase="develop", seat="builder", model=MODEL, harness_ref=None,
                   kind=None, verdict=None, refusal_reason=None):
        self.conn.execute(
            "INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
            "ended_at,actor,seat_address,harness_ref,kind,verdict,refusal_reason)"
            " VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
            (rid, slice, phase, seat, model, project, "claude", "/w", f"/w/{rid}.log", started_at,
             ended_at, None, seat_address, harness_ref, kind, verdict, refusal_reason))


class ProcBase(RunBase):
    """The real CLI as a subprocess against the fixture project, served ledger and fixture runner."""

    n = 0

    def setUp(self):
        super().setUp()
        self.harness = RunnerHarness(self, self.tmp.name, slice="so9", ledger=self.db, project=self.PROJECT,
                                     repo=self.repo).start()

    def child(self, code, **over):
        return self.harness.command(code, **over)

    def argv(self, cmd, log=None, **over):
        ProcBase.n += 1
        o = dict(slice="so9", phase="develop", seat="builder", model=MODEL)
        o.update(over)
        return self.harness.cli_argv(cmd, log, serial=ProcBase.n, **o)

    def seat(self, cmd, log=None, cwd=None, child_env=None, **over):
        argv, log = self.argv(cmd, log, **over)
        env = clean_env()
        env.update(child_env or {})
        return subprocess.run(argv, capture_output=True, text=True, cwd=cwd or self.repo, env=env,
                              timeout=60), log

    def in_process_run(self, ledger, log, basis="first-of-kind"):
        """One in-process `run_seat` against the in-process fixture runner; returns `(rc, stdout, stderr)`.

        Spec §3 sends the caller's three descriptors, so the streams are real files below TMPDIR, not
        `io.StringIO` (which has no `fileno`).
        """
        stdout_path = os.path.join(self.tmp.name, f"out-{uuid.uuid4().hex[:8]}.txt")
        stderr_path = os.path.join(self.tmp.name, f"err-{uuid.uuid4().hex[:8]}.txt")
        with open(stdout_path, "wb") as out, open(stderr_path, "wb") as err, \
             mock.patch.dict(os.environ, {**clean_env(), "ANJIR_DB": ledger}, clear=True), \
             mock.patch("os.getcwd", return_value=self.repo), \
             LocalRunner(self, self.harness):
            rc = seat_recorder.run_seat(self.child("print('OK')", model=MODEL), "so9", "develop", "builder",
                                        MODEL, log, stdout=out, stderr=err, brief=self.harness.brief,
                                        pf_inputs=seat_recorder.PFInput(
                                            (self.harness.brief,), (self.harness.head(),), ("0pct",), (basis,)),
                                        competence=dict(FIXTURE_LABELS))
        return rc, self.read(stdout_path), self.read(stderr_path)

    def ops_log(self, name):
        """A log path inside the operator tree of this slice (the only place a launch log may live)."""
        return os.path.join(self.repo, ".devrun", "so9", name)

    @staticmethod
    def read(path):
        with open(path, encoding="utf-8", errors="replace") as handle:
            return handle.read()

    def executed(self):
        """Executed seats only: refusal rows are recorded now and must never be mistaken for a seat."""
        return [row for row in self.rows() if row["kind"] in (None, "seat")]

    def refusals(self):
        return [row for row in self.rows() if row["kind"] == "refusal"]


class TestRunActor(ProcBase):
    def test_r01_refusal_override(self):
        # AC15/R4: an effective seat with no matching actor refuses before any child spawn.
        self.seed(ROSTER)
        sentinel = os.path.join(self.tmp.name, "sentinel")
        child = self.child(f"open({sentinel!r}, 'w').close()")
        r, log = self.seat(child, model=OTHER_MODEL, log=self.ops_log("r01-refused.log"))
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertFalse(os.path.exists(sentinel))
        self.assertFalse(os.path.exists(log))
        self.assertEqual(self.executed(), [])
        (refusal,) = self.refusals()
        self.assertEqual(refusal["kind"], "refusal")
        # ROSTER R7: the host policy refusal names seat, requested model, permitted models and actor choices,
        # is recorded as a routable refusal, and offers no `--override`.
        self.assertTrue(refusal["refusal_reason"].startswith(
            f"seat-policy: seat builder requested model {OTHER_MODEL} is not permitted; permitted models: "
            f"{MODEL}; available actors: ana ({MODEL})"), refusal["refusal_reason"])
        self.assertIsNotNone(refusal["ended_at"], "a routable refusal row ends immediately")
        self.assertEqual(r.stderr.splitlines()[0], f"anjir: seat-run: {refusal['refusal_reason']}")
        self.assertNotIn("override", r.stderr)
        self.assertNotIn("roster.toml", r.stderr)

        # --override cannot bypass the policy: same refusal, no child, no executed row.
        r, log = self.seat(child, model=OTHER_MODEL, override=["--override=why"],
                           log=self.ops_log("r01-override.log"))
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertFalse(os.path.exists(sentinel))
        self.assertEqual(self.executed(), [])
        self.assertEqual(len(self.refusals()), 2)
        self.assertIn("seat-policy: seat builder requested model", r.stderr)
        self.assertNotIn("--override REASON starts it", r.stderr)

        # a bad override reason is refused before the child and writes no row.
        before = len(self.executed())
        sentinel2 = os.path.join(self.tmp.name, "sentinel2")
        r, log = self.seat(self.child(f"open({sentinel2!r}, 'w').close()"), model=OTHER_MODEL,
                           override=["--override= "], log=self.ops_log("r01-bad.log"))
        self.assertEqual(r.returncode, 2)
        self.assertFalse(os.path.exists(sentinel2))
        self.assertEqual(len(self.executed()), before)

        # PX8 M3b: the runner re-evaluates actor and history selection inside its insertion transaction, and a
        # seeded refusal row must not influence either. Two seeds make the property observable: an ended
        # `ok`-looking refusal of the same seat/phase (it would fire `claude-after-ok`) and a refusal with the
        # model that has no actor (it would change the selected actor).
        self.conn.execute("DELETE FROM seat_runs")
        self.insert_run("r-seeded-refusal-ok", time.time() - 30, ended_at=time.time() - 20, model=MODEL,
                        kind="refusal", verdict="ok", refusal_reason="model separation")
        payload = {"kind": "seat", "mode": "execute", "slice": "so9", "phase": "develop", "seat": "builder",
                   "model": MODEL, "argv": [sys.executable, "-c", "pass"], "cwd": self.repo,
                   "project_id": self.PROJECT, "db_path": self.db, "log": os.path.join(self.tmp.name, "g.log"),
                   "brief_path": "/w/BRIEF.md", "brief_sha256": "0" * 64, "env": {}, "env_names": [],
                   "override": None, "harness_ref": None, "resume_run": None, "guard_rules": [],
                   "actor": None, "seat_address": None, "gap_line": None, "competence": dict(FIXTURE_LABELS)}
        launch ={"cwd": self.repo, "project": self.PROJECT, "log": payload["log"]}
        with mock.patch.object(seat_runner, "_now", lambda: time.time()):
            inserted = seat_runner._guard_and_insert(self.conn, payload, "r-new-run", launch,
                                                     {"kind": "seat"}, pf_evaluated=True)
        self.assertEqual(inserted["kind"], "seat",
                         "a seeded refusal row must not refuse a new run through guard/history selection")
        self.assertEqual((inserted["actor"], inserted["address"]), ("ana", "builder@pp"))
        self.assertEqual(inserted["rules"], [])

    def test_r02_exemptions(self):
        # ROSTER R7: a non-effective seat is no longer exempt: a seat that is neither shipped nor a user row is
        # refused by the host policy (exit 2, one routable refusal row, no child), whatever `--override` says.
        sentinel = os.path.join(self.tmp.name, "sentinel")
        child = self.child(f"open({sentinel!r}, 'w').close()")
        r, log = self.seat(child, seat="ghost", log=self.ops_log("r02-1.log"))
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertFalse(os.path.exists(sentinel))
        self.assertIn("seat-policy: seat ghost is not a selected seat of this project", r.stderr)
        self.assertNotIn("override", r.stderr)
        self.assertEqual(self.executed(), [])
        r, log = self.seat(child, seat="ghost", override=["--override=why"], log=self.ops_log("r02-1b.log"))
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertFalse(os.path.exists(sentinel))
        self.assertEqual(self.executed(), [])
        self.assertEqual(len(self.refusals()), 2)

        # SO2a §3.4: an invalid retired file is not a runtime source, so the seeded user seat still runs.
        self.seed(ROSTER)
        self.write(self.roster, "this is not toml =")
        r, log = self.seat(child, log=self.ops_log("r02-2.log"))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertNotIn("roster.toml invalid", r.stderr)
        self.assertEqual(self.executed()[-1]["actor"], "ana")

        # outside the project selection -> refused as an excluded seat
        self.seed(ROSTER)
        self.selection("pp", f'schema=1\nid="pp"\nseats=[]\n')
        before = len(self.executed())
        r, log = self.seat(child, log=self.ops_log("r02-3.log"))
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertIn("seat-policy: seat builder is not a selected seat of this project", r.stderr)
        self.assertEqual(len(self.executed()), before)
        self.conn.execute("DELETE FROM projects WHERE project_id='pp'")

        # other guards retain effect: an invalid model still refuses with the existing message
        r, log = self.seat(child, model="a b", log=self.ops_log("r02-4.log"))
        self.assertEqual(r.returncode, 2)
        self.assertIn("invalid model a b", r.stderr)

        # Task 9: a projectless run is a hard refusal that --override cannot bypass (spec §4), and the obsolete
        # log-directory fallback is gone. The refusal is one ended refusal row with no trusted project.
        outside = os.path.join(self.tmp.name, "outside")
        os.makedirs(outside, exist_ok=True)
        no_repo = {"GIT_CEILING_DIRECTORIES": self.tmp.name}
        before = len(self.executed())
        r, log = self.seat(child, cwd=outside, child_env=no_repo,
                           log=os.path.join(self.harness.ops, "np.log"))
        self.assertEqual(r.returncode, 2)
        self.assertIn("no-project", r.stderr)
        self.assertNotIn("not started; --override REASON starts it", r.stderr)
        r, log = self.seat(child, cwd=outside, child_env=no_repo, override=["--override=why"],
                           log=os.path.join(self.harness.ops, "np.log"))
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertIn("no-project", r.stderr)
        self.assertEqual(len(self.executed()), before, "a hard refusal can never execute a seat")
        self.assertFalse(os.path.exists(os.path.join(self.harness.ops, "np.log")))
        self.assertTrue(all(row["kind"] == "refusal" and "no-project" in (row["refusal_reason"] or "")
                            for row in self.refusals()[-2:]))

    def test_r03_run_columns(self):
        # AC17/R5: migrate a fixture old ledger; its rows keep all three new columns null.
        path = os.path.join(self.tmp.name, "old.db")
        raw = sqlite3.connect(path)
        raw.executescript(db.SCHEMA.replace(OLD_SEAT_RUNS, "").replace(PF_SEAT_RUNS, ""))
        raw.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at)"
                    " VALUES('r-old','so9','develop','builder','openai/gpt-6.1-sol','pp','claude','/w','/w/old.log',1.0)")
        raw.commit()
        # F9 (docs/evidence/pf/pr-1-pm-answers.md): the fixture must still be a genuine pre-PF ledger, so the
        # strip has to remove the PF columns the schema ends with as well as the SO ones.
        before = [r[1] for r in raw.execute("PRAGMA table_info(seat_runs)")]
        for column in ("pf_json", "containment", "containment_checked_at", "containment_detail"):
            self.assertNotIn(column, before, f"{column} still in the legacy fixture; the strip is stale")
        raw.close()
        self.seed(ROSTER)
        conn = db.connect(path)
        self.addCleanup(conn.close)
        seed_fixture_competence(conn, actors={"ana": MODEL})  # COMPETENCE R6: this ledger is the one launched on
        old =conn.execute("SELECT * FROM seat_runs WHERE id='r-old'").fetchone()
        for column in ("actor", "seat_address", "harness_ref"):
            self.assertIsNone(old[column], column)
        # the migration added the PF columns without touching the old row (PX8's `kind` stays null: a legacy
        # row is an executed run)
        self.assertTrue({"kind", "pf_json", "containment", "containment_checked_at", "containment_detail"}
                        <= {r["name"] for r in conn.execute("PRAGMA table_info(seat_runs)")})
        self.assertIsNone(old["kind"])
        for column in ("pf_json", "containment", "containment_checked_at", "containment_detail"):
            self.assertIsNone(old[column], column)

        # a new effective-seat run stores the selected actor and the full address; no party is created.
        log = self.ops_log("r03-1.log")
        rc, out, err = self.in_process_run(path, log)
        self.assertEqual(rc, 0, err)
        row = conn.execute("SELECT * FROM seat_runs WHERE id!='r-old'").fetchone()
        self.assertEqual((row["actor"], row["seat_address"], row["harness_ref"]), ("ana", "builder@pp", None))
        self.assertEqual(conn.execute("SELECT COUNT(*) FROM occupancies").fetchone()[0], 0)
        self.assertEqual(conn.execute("SELECT COUNT(*) FROM sessions").fetchone()[0], 0)

        # repeated runs and a run while a session holds the seat are both allowed and unchecked.
        seat_runs.start(conn, "so9", "develop", "builder", MODEL, "pp", "claude", "/w", "/w/2.log",
                        2.0, actor="ana", seat_address="builder@pp")
        conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id, last_model,"
                     " model_source, last_seen) VALUES('claude-held','claude','held',NULL,'/w','pp',"
                     "'openai/gpt-6.1-sol','t',1)")
        conn.execute("INSERT INTO occupancies(id, seat, project_id, actor, harness, native_id, model, state,"
                     " started_at, started_by) VALUES('o-held','builder','pp','ana','claude','held',"
                     "'openai/gpt-6.1-sol','active',1,'test')")
        log2 = self.ops_log("r03-2.log")
        # The first in-process run already exists, so this launch names it as its basis.
        basis = conn.execute("SELECT id FROM seat_runs WHERE model=? AND ended_at IS NOT NULL"
                             " ORDER BY started_at, id LIMIT 1", (MODEL,)).fetchone()["id"]
        rc, out, err = self.in_process_run(path, log2, basis=basis)
        self.assertEqual(rc, 0, err)
        self.assertEqual(conn.execute("SELECT COUNT(*) FROM occupancies").fetchone()[0], 1)

    def test_r04_count_stale(self):
        # AC18/R5/R12/R16: the 24-hour window counts this project's open address rows and lists older ones.
        now = 1_000_000.0
        self.insert_run("r-counted", now - seat_runs.RUN_WINDOW)          # exactly at the edge: counted
        self.insert_run("r-stale", now - seat_runs.RUN_WINDOW - 1)        # older: excluded, stale
        self.insert_run("r-completed", now - 10, ended_at=now - 5)        # completed: excluded
        self.insert_run("r-foreign", now - 10, project="qq")             # other project: excluded
        counts = seat_runs.open_run_counts(self.conn, "pp", now)
        self.assertEqual(counts, {"builder@pp": 1})
        stale = seat_runs.stale_open_runs(self.conn, now)
        self.assertEqual([row["id"] for row in stale], ["r-stale"])
        findings = views.stale_open_run_findings(self.conn, now)
        self.assertEqual([f["kind"] for f in findings], ["stale-run"])
        self.assertEqual(findings[0]["seat_address"], "builder@pp")
        # PX8 §11 / M3b: refusal and PM rows never reach open/stale counts, so they cannot reach actor
        # selection either. Seed one of each inside and outside the window; the counts stay identical.
        self.insert_run("r-ref-open", now - 10, kind="refusal", refusal_reason="model separation",
                        seat_address="builder@pp")
        self.insert_run("r-ref-old", now - seat_runs.RUN_WINDOW - 5, kind="refusal",
                        refusal_reason="model separation", seat_address="builder@pp")
        self.insert_run("r-pm-open", now - 10, kind="pm-session", seat="pm", seat_address="pm@pp",
                        slice="", phase="")
        self.insert_run("r-pm-old", now - seat_runs.RUN_WINDOW - 5, kind="pm-session", seat="pm",
                        seat_address="pm@pp", slice="", phase="")
        self.assertEqual(seat_runs.open_run_counts(self.conn, "pp", now), counts)
        self.assertEqual([row["id"] for row in seat_runs.stale_open_runs(self.conn, now)], ["r-stale"])
        self.assertEqual([f["kind"] for f in views.stale_open_run_findings(self.conn, now)], ["stale-run"])
        # doctor ends nothing: every ended_at stays null
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM seat_runs WHERE ended_at IS NULL"
                                            " AND (kind IS NULL OR kind='seat')").fetchone()[0], 3,
                         "doctor ends nothing: every executed open row keeps its null ended_at")

    def test_r05_child_contract(self):
        # AC19/R5: the child's exit status is returned and the row records completion and error verdict.
        self.seed(ROSTER)
        r, log = self.seat(self.child("print('OK'); import sys; sys.exit(7)"), log=self.ops_log("r05.log"))
        self.assertEqual(r.returncode, 7, r.stderr)
        row = self.executed()[-1]
        self.assertEqual((row["exit_code"], row["verdict"], row["verdict_line"]), (7, "error", "OK"))
        self.assertIsNotNone(row["ended_at"])
        start, end = r.stdout.splitlines()
        self.assertIn("actor=ana seat_address=builder@pp", start)
        self.assertIn(f"seat-run {row['id']} start", start)
        self.assertRegex(end, r"^seat-run r-[0-9a-f]{12} end exit=7 verdict=error minutes=\d+\.\d$")

    def test_r06_harness_ref(self):
        # AC20/R10: the option is stored verbatim, absent is null, bad values refuse before the child.
        self.seed(ROSTER)
        ref = "harness-session-12345"
        r, log = self.seat(self.child("print('OK')"), harness_ref=[ref], log=self.ops_log("r06-1.log"))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertEqual(self.executed()[-1]["harness_ref"], ref)
        # an absolute path is stored verbatim even when it does not exist: it is never read or captured
        missing = os.path.join(self.tmp.name, "missing-transcript.jsonl")
        r, log = self.seat(self.child("print('OK')"), harness_ref=[missing],
                           log=self.ops_log("r06-2.log"))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertEqual(self.executed()[-1]["harness_ref"], missing)
        self.assertFalse(os.path.exists(missing))
        # absent -> null
        r, log = self.seat(self.child("print('OK')"), log=self.ops_log("r06-3.log"))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIsNone(self.executed()[-1]["harness_ref"])

        sentinel = os.path.join(self.tmp.name, "sentinel")
        child = self.child(f"open({sentinel!r}, 'w').close()")
        before = len(self.executed())
        for bad in ("", "   ", "a\nb", "a\rb", "x" * (seat_recorder.HARNESS_REF_MAX + 1)):
            with self.subTest(bad=bad[:12]):
                r, log = self.seat(child, harness_ref=[bad], log=self.ops_log("r06-bad.log"))
                self.assertEqual(r.returncode, 2, r.stderr)
                self.assertFalse(os.path.exists(sentinel))
                self.assertEqual(len(self.executed()), before)
        # duplicate flag refused
        r, log = self.seat(child, harness_ref=["a", "b"], log=self.ops_log("r06-dup.log"))
        self.assertEqual(r.returncode, 2)
        self.assertIn("--harness-ref", r.stderr)
        self.assertFalse(os.path.exists(sentinel))
        # NUL cannot travel through argv: exercise the in-process contract
        out, err = io.StringIO(), io.StringIO()
        with mock.patch("os.getcwd", return_value=self.repo):
            rc = seat_recorder.run_seat(self.child("pass", model=MODEL), "so9", "develop", "builder", MODEL,
                                        self.ops_log("r06-nul.log"), stdout=out, stderr=err,
                                        harness_ref="a\x00b", brief=self.harness.brief)
        self.assertEqual(rc, 2)
        self.assertIn("--harness-ref", err.getvalue())
        self.assertEqual(len(self.executed()), before)
