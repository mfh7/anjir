"""PF Task 5 (spec R8, R9, AC14): the named `seat-run-check` containment result matrix.

The adapter fixture below stands in for the future PX8 query: it returns the evidence object PF's own
contract defines (`preflight.ContainmentEvidence`), never a caller-supplied pass. No PX8 code exists in this
copy, so the production adapter must refuse as unavailable; the tests patch the query at its owner
(`preflight.query_px8_containment`) and never synthesize a pass from report text, a tag or an owner.
"""
import contextlib, inspect, io, os, sqlite3
from unittest import mock

import support  # noqa: F401  shared test isolation and the facade guard
import anjir
import anjirlib.cli.main as cli_main
import anjirlib.core.db as db
import anjirlib.core.preflight as preflight
import anjirlib.core.seat_runs as seat_runs
from support import Base

T0 = 1699999200.0
CUTOFF = 1000.0
INACTIVE = "anjir: seat-run-check: PX8 containment is inactive\n"


def row(conn, rid="r-000000000001", *, project="proj", slice="pf", start=T0, end=T0 + 60, kind="seat",
        state=None, checked_at=None, detail=None, seat="developer", model="m1"):
    conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                 "ended_at,exit_code,verdict,verdict_line,kind,containment,containment_checked_at,"
                 "containment_detail) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                 (rid, slice, "develop", seat, model, project, "claude", "/w", f"/w/{rid}.log", start,
                  end, 0 if end is not None else None, "ok" if end is not None else None,
                  "ok" if end is not None else None, kind, state, checked_at, detail))
    return rid


class PFContainmentTest(Base):
    """AC14: one named ended run, one computed result, one atomic mark."""

    def setUp(self):
        super().setUp()
        self.conn = self.conn
        self.rid = row(self.conn)
        # The capability is enabled in-process only: tests patch the code constant, never a runtime switch.
        capability = mock.patch.object(preflight, "PX8_PF_CONTAINMENT_V1", True)
        capability.start()
        self.addCleanup(capability.stop)

    def check(self, run_id=None, *, project="proj", evidence=None, error=None):
        """Run one `check_named_run` with the adapter fixture; return (exit, stdout, stderr)."""
        out, err = io.StringIO(), io.StringIO()
        if error is not None:
            query = mock.Mock(side_effect=error)
        else:
            query = mock.Mock(return_value=evidence)
        with mock.patch.object(preflight, "query_px8_containment", query):
            code = preflight.check_named_run(run_id or self.rid, conn=self.conn, project_id=project,
                                             stdout=out, stderr=err)
        self.query = query
        return code, out.getvalue(), err.getvalue()

    def stored(self, run_id=None):
        found = self.conn.execute("SELECT containment, containment_checked_at, containment_detail FROM seat_runs"
                                  " WHERE id=?", (run_id or self.rid,)).fetchone()
        return (found["containment"], found["containment_checked_at"], found["containment_detail"])

    def evidence(self, enforcement=True, self_test=True, detail="enforcement ok", *, project="proj",
                 slice="pf", run_id=None):
        return preflight.ContainmentEvidence(project or "proj", slice, run_id or self.rid, enforcement,
                                             self_test, detail)

    # ---------- AC14 ----------
    def test_named_run_check_result_matrix(self):
        """AC14: inactive, eligible pass/fail/error, identity, replacement, target rejection and persistence."""
        with self.subTest(case="inactive returns 2 with the exact diagnostic and writes nothing"):
            with mock.patch.object(preflight, "PX8_PF_CONTAINMENT_V1", False):
                code, out, err = self.check(evidence=self.evidence())
            self.assertEqual(code, 2)
            self.assertEqual(err, INACTIVE)
            self.assertEqual(out, "", "inactive prints no result line and no pass")
            self.assertEqual(self.stored(), (None, None, None))
            self.assertEqual(self.query.call_count, 0, "inactive code never queries or marks")

        with self.subTest(case="true enforcement and self-test pass, exit 0 and one atomic mark"):
            code, out, err = self.check(evidence=self.evidence(detail="enforcement ok; self-test ok"))
            self.assertEqual((code, err), (0, ""))
            self.assertEqual(out, f"seat-run-check {self.rid} containment=pass: enforcement ok; self-test ok\n")
            state, checked_at, detail = self.stored()
            self.assertEqual(state, "pass")
            self.assertEqual(detail, "enforcement ok; self-test ok")
            self.assertIsInstance(checked_at, float)
            self.assertGreater(checked_at, 0)
            self.assertEqual(self.query.call_args_list, [mock.call(self.query.call_args[0][0])])
            target = self.query.call_args[0][0]
            self.assertEqual((target["id"], target["project_id"], target["slice"]), (self.rid, "proj", "pf"))

        with self.subTest(case="false or missing required evidence is fail, exit 1"):
            for name, kwargs in (("failed enforcement", dict(enforcement=False)),
                                 ("failed self-test", dict(self_test=False)),
                                 ("explicitly missing self-test", dict(self_test=None)),
                                 ("explicitly missing enforcement", dict(enforcement=None))):
                with self.subTest(case=name):
                    self.conn.execute("UPDATE seat_runs SET containment=NULL, containment_checked_at=NULL,"
                                      " containment_detail=NULL")
                    code, out, err = self.check(evidence=self.evidence(detail=name, **kwargs))
                    self.assertEqual((code, err), (1, ""), out)
                    self.assertTrue(out.startswith(f"seat-run-check {self.rid} containment=fail: "), out)
                    self.assertEqual(self.stored()[0], "fail")

        with self.subTest(case="an unrecognized or incomplete response is error, exit 2"):
            for name, evidence in (("no recognizable field", self.evidence(enforcement=None, self_test=None)),
                                   ("empty response", None)):
                with self.subTest(case=name):
                    self.conn.execute("UPDATE seat_runs SET containment=NULL, containment_checked_at=NULL,"
                                      " containment_detail=NULL")
                    code, out, err = self.check(evidence=evidence)
                    self.assertEqual((code, err), (2, ""), out)
                    self.assertTrue(out.startswith(f"seat-run-check {self.rid} containment=error: "), out)
                    self.assertEqual(self.stored()[0], "error")

        with self.subTest(case="a wrong evidence identity is error and never pass"):
            for name, kwargs in (("wrong project", dict(project="other")),
                                 ("wrong slice", dict(slice="alt")),
                                 ("wrong run", dict(run_id="r-000000000002"))):
                with self.subTest(case=name):
                    self.conn.execute("UPDATE seat_runs SET containment=NULL, containment_checked_at=NULL,"
                                      " containment_detail=NULL")
                    code, out, _err = self.check(evidence=self.evidence(**kwargs))
                    self.assertEqual(code, 2, out)
                    self.assertIn("containment=error", out)
                    self.assertEqual(self.stored()[0], "error")

        with self.subTest(case="a transport/query error is error, exit 2, and replaces an earlier pass"):
            self.assertEqual(self.check(evidence=self.evidence())[0], 0)
            self.assertEqual(self.stored()[0], "pass")
            code, out, err = self.check(error=RuntimeError("transport closed"))
            self.assertEqual((code, err), (2, ""), out)
            self.assertIn("containment=error", out)
            self.assertIn("transport closed", out)
            self.assertEqual(self.stored()[0], "error", "a new error must replace the old pass")

        with self.subTest(case="a later failure replaces a pass too"):
            self.assertEqual(self.check(evidence=self.evidence())[0], 0)
            code, out, _err = self.check(evidence=self.evidence(enforcement=False, detail="sandbox missing"))
            self.assertEqual((code, out.split(": ", 1)[1].strip()), (1, "sandbox missing"))
            self.assertEqual(self.stored()[0], "fail")

        with self.subTest(case="report text, denial or tag words cannot turn fail into pass"):
            for detail in ("report: pass", "denial: pass", "tag=pass", "owner approved: pass"):
                with self.subTest(detail=detail):
                    self.conn.execute("UPDATE seat_runs SET containment=NULL, containment_checked_at=NULL,"
                                      " containment_detail=NULL")
                    code, out, _err = self.check(evidence=self.evidence(enforcement=False, detail=detail))
                    self.assertEqual(code, 1, out)
                    self.assertEqual(self.stored()[0], "fail")

        with self.subTest(case="a later parallel active row does not contaminate the named ended run"):
            row(self.conn, "r-0000000000ac", start=T0 + 500, end=None, state=None)
            code, out, _err = self.check(evidence=self.evidence(detail="named run"))
            self.assertEqual(code, 0, out)
            self.assertIn(self.rid, out)
            self.assertNotIn("r-0000000000ac", out)
            self.assertEqual(self.stored()[0], "pass")
            self.assertEqual(self.stored("r-0000000000ac"), (None, None, None),
                             "the active row is never marked")

        with self.subTest(case="zero-match, unknown, active, foreign, refusal and pm targets cannot be marked"):
            targets = [
                ("unknown id", dict(run_id="r-0000000000ff")),
                ("active row", dict(run_id="r-0000000000ac")),
                ("foreign project", dict(run_id="r-0000000000fr")),
                ("refusal row", dict(run_id="r-0000000000re")),
                ("pm row", dict(run_id="r-0000000000pm")),
            ]
            row(self.conn, "r-0000000000fr", project="other")
            row(self.conn, "r-0000000000re", kind="refusal")
            row(self.conn, "r-0000000000pm", kind="pm-session")
            for name, kwargs in targets:
                with self.subTest(case=name):
                    run_id = kwargs["run_id"]
                    before = self.conn.execute("SELECT containment, containment_checked_at, containment_detail"
                                               " FROM seat_runs WHERE id=?", (run_id,)).fetchone()
                    before = tuple(before) if before is not None else None
                    code, out, err = self.check(run_id, evidence=self.evidence(run_id=run_id))
                    self.assertEqual(code, 2, f"{name}: {out}{err}")
                    self.assertNotIn("containment=pass", out)
                    after = self.conn.execute("SELECT containment, containment_checked_at, containment_detail"
                                              " FROM seat_runs WHERE id=?", (run_id,)).fetchone()
                    self.assertEqual(tuple(after) if after is not None else None, before,
                                     f"{name} must not be mutated")
                    self.assertEqual(self.query.call_count, 0, f"{name} must not be queried")

        with self.subTest(case="a foreign-project row is never a target even with the right id"):
            row(self.conn, "r-0000000000fg", project="other")
            with self.assertRaises(ValueError):
                seat_runs.pf_check_target(self.conn, "proj", "r-0000000000fg")
            with self.assertRaises(ValueError):
                seat_runs.pf_check_target(self.conn, "proj", "r-0000000000ff")

        with self.subTest(case="the production adapter is unavailable and never synthesizes a pass"):
            target = seat_runs.pf_check_target(self.conn, "proj", self.rid)
            with self.assertRaises(preflight.ContainmentUnavailable) as caught:
                preflight.query_px8_containment(target)
            self.assertIn("unavailable", str(caught.exception).lower())
            # and the whole check therefore ends as a stored error, never a pass
            self.conn.execute("UPDATE seat_runs SET containment=NULL, containment_checked_at=NULL,"
                              " containment_detail=NULL")
            out, err = io.StringIO(), io.StringIO()
            code = preflight.check_named_run(self.rid, conn=self.conn, project_id="proj", stdout=out, stderr=err)
            self.assertEqual(code, 2)
            self.assertIn("containment=error", out.getvalue())
            self.assertEqual(self.stored()[0], "error")

        with self.subTest(case="a persistence failure returns 2 and never claims an updated mark"):
            self.assertEqual(self.check(evidence=self.evidence())[0], 0)
            broken = mock.patch.object(seat_runs, "store_containment",
                                       side_effect=sqlite3.OperationalError("database is locked"))
            out, err = io.StringIO(), io.StringIO()
            with broken, mock.patch.object(preflight, "query_px8_containment",
                                           return_value=self.evidence(detail="newer")):
                code = preflight.check_named_run(self.rid, conn=self.conn, project_id="proj",
                                                 stdout=out, stderr=err)
            self.assertEqual(code, 2)
            self.assertIn("record error", err.getvalue())
            self.assertNotIn("containment=pass: newer", out.getvalue())
            self.assertEqual(self.stored(), ("pass", self.stored()[1], "enforcement ok"),
                             "the old mark is unchanged and no new mark is claimed")

        with self.subTest(case="the stored detail is bounded and escaped to one physical line"):
            self.conn.execute("UPDATE seat_runs SET containment=NULL, containment_checked_at=NULL,"
                              " containment_detail=NULL")
            code, out, _err = self.check(evidence=self.evidence(detail="line one\nline two\r\x00 tab\there"))
            self.assertEqual(code, 0)
            _state, _checked, detail = self.stored()
            self.assertEqual(detail, "line one\\nline two\\r\\x00 tab\\there")
            self.assertEqual(out, f"seat-run-check {self.rid} containment=pass: {detail}\n")
            self.assertEqual(out.count("\n"), 1, "the result line is one physical line")
            # bound: 2000 escaped characters, applied after escaping
            self.conn.execute("UPDATE seat_runs SET containment=NULL, containment_checked_at=NULL,"
                              " containment_detail=NULL")
            code, out, _err = self.check(evidence=self.evidence(detail="x" * 5000))
            self.assertEqual(code, 0)
            self.assertEqual(self.stored()[2], "x" * 2000)

        with self.subTest(case="store_containment replaces the mark atomically and bounds the detail"):
            seat_runs.store_containment(self.conn, self.rid, "pass", T0, "first")
            self.assertEqual(self.stored(), ("pass", T0, "first"))
            seat_runs.store_containment(self.conn, self.rid, "fail", T0 + 1, "second")
            self.assertEqual(self.stored(), ("fail", T0 + 1, "second"))
            seat_runs.store_containment(self.conn, self.rid, "error", T0 + 2, "y" * 3000)
            self.assertEqual(len(self.stored()[2]), 2000)
            with self.assertRaises(ValueError):
                seat_runs.store_containment(self.conn, self.rid, "manual", T0 + 3, "owner says pass")
            self.assertEqual(self.stored()[0], "error", "an unknown state is refused without a write")

        with self.subTest(case="there is no manual-pass, owner, force or override input"):
            signature = inspect.signature(preflight.check_named_run)
            self.assertEqual(list(signature.parameters),
                             ["run_id", "conn", "project_id", "stdout", "stderr"])
            self.assertEqual(inspect.signature(preflight.containment_result).parameters.keys(),
                             {"target", "evidence"})
            for name in ("verdict", "owner", "force", "override", "pass_", "mark"):
                self.assertNotIn(name, signature.parameters)

        with self.subTest(case="the stored evidence reference is bounded and never the raw response"):
            self.conn.execute("UPDATE seat_runs SET containment=NULL, containment_checked_at=NULL,"
                              " containment_detail=NULL")
            raw = "RAW " + "z" * 4000
            code, out, _err = self.check(evidence=self.evidence(detail=raw))
            self.assertEqual(code, 0, out)
            _state, _checked, detail = self.stored()
            self.assertLessEqual(len(detail or ""), 2000)
            self.assertEqual(detail, raw[:2000])

        with self.subTest(case="every refusal and result diagnostic has fixed bytes"):
            # R9 fixes the diagnostic shapes; pin them literally so a drifted message cannot pass review.
            self.conn.execute("UPDATE seat_runs SET containment=NULL, containment_checked_at=NULL,"
                              " containment_detail=NULL")
            self.assertEqual(preflight.containment_result({"project_id": "proj", "slice": "pf",
                                                           "id": self.rid}, None),
                             ("error", "no containment response"))
            self.assertEqual(preflight.containment_result({"project_id": "proj", "slice": "pf",
                                                           "id": self.rid}, {"not": "evidence"}),
                             ("error", "unrecognized containment response"))
            wrong = preflight.ContainmentEvidence("other", "alt", "r-000000000009", True, True, "d")
            self.assertEqual(preflight.containment_result({"project_id": "proj", "slice": "pf", "id": self.rid},
                                                          wrong),
                             ("error", "containment response identity other/alt/r-000000000009 does not match "
                                       f"proj/pf/{self.rid}"))
            silent = preflight.ContainmentEvidence("proj", "pf", self.rid, None, None, "")
            self.assertEqual(preflight.containment_result({"project_id": "proj", "slice": "pf", "id": self.rid},
                                                          silent),
                             ("error", "unrecognized containment response: no required field"))
            missing = preflight.ContainmentEvidence("proj", "pf", self.rid, True, None, "")
            self.assertEqual(preflight.containment_result({"project_id": "proj", "slice": "pf", "id": self.rid},
                                                          missing),
                             ("fail", "missing required enforcement/self-test evidence"))
            failed = preflight.ContainmentEvidence("proj", "pf", self.rid, True, False, "")
            self.assertEqual(preflight.containment_result({"project_id": "proj", "slice": "pf", "id": self.rid},
                                                          failed),
                             ("fail", "failed enforcement/self-test evidence"))
            passed = preflight.ContainmentEvidence("proj", "pf", self.rid, True, True, "")
            self.assertEqual(preflight.containment_result({"project_id": "proj", "slice": "pf", "id": self.rid},
                                                          passed),
                             ("pass", "enforcement and self-test passed"))
            # one flag missing while the other is positively false is still `fail`, not `error`
            half = preflight.ContainmentEvidence("proj", "pf", self.rid, False, None, "")
            self.assertEqual(preflight.containment_result({"project_id": "proj", "slice": "pf", "id": self.rid},
                                                          half),
                             ("fail", "missing required enforcement/self-test evidence"))

        with self.subTest(case="the inactive diagnostic and the unavailable adapter message are fixed bytes"):
            with mock.patch.object(preflight, "PX8_PF_CONTAINMENT_V1", False):
                code, out, err = self.check(evidence=self.evidence())
            self.assertEqual((code, out, err), (2, "", INACTIVE))
            self.assertEqual(preflight.P4_INACTIVE_NOTICE,
                             "anjir: seat-run: pf: P4 inactive; manual containment check required")
            with self.assertRaises(preflight.ContainmentUnavailable) as caught:
                preflight.query_px8_containment({"id": self.rid})
            self.assertEqual(str(caught.exception),
                             "PX8 containment query is unavailable in this build "
                             "(capability stays false until AC15)")

        with self.subTest(case="a target-resolution error and a ledger read error each name the run"):
            out, err = io.StringIO(), io.StringIO()
            code = preflight.check_named_run("r-0000000000ff", conn=self.conn, project_id="proj",
                                             stdout=out, stderr=err)
            self.assertEqual((code, out.getvalue()), (2, ""))
            self.assertEqual(err.getvalue(),
                             "anjir: seat-run-check: run r-0000000000ff is not a recorded seat run of this "
                             "project\n")

            class Broken:
                in_transaction = False

                def execute(self, *a, **k):
                    raise sqlite3.OperationalError("database is locked")
            out, err = io.StringIO(), io.StringIO()
            code = preflight.check_named_run(self.rid, conn=Broken(), project_id="proj", stdout=out, stderr=err)
            self.assertEqual((code, out.getvalue()), (2, ""))
            self.assertEqual(err.getvalue(),
                             f"anjir: seat-run-check: cannot read run {self.rid}: database is locked\n")

        with self.subTest(case="a failed mark write names the record error and prints no result line"):
            broken = mock.patch.object(seat_runs, "store_containment",
                                       side_effect=sqlite3.OperationalError("database is locked"))
            out, err = io.StringIO(), io.StringIO()
            with broken, mock.patch.object(preflight, "query_px8_containment",
                                           return_value=self.evidence(detail="fresh")):
                code = preflight.check_named_run(self.rid, conn=self.conn, project_id="proj",
                                                 stdout=out, stderr=err)
            self.assertEqual((code, out.getvalue()), (2, ""))
            self.assertEqual(err.getvalue(),
                             "anjir: seat-run-check: record error: database is locked\n")

        with self.subTest(case="the computed result detail is itself bounded before it reaches the store"):
            target = {"project_id": "proj", "slice": "pf", "id": self.rid}
            long = "d" * 4000
            state, detail = preflight.containment_result(
                target, preflight.ContainmentEvidence("proj", "pf", self.rid, True, True, long))
            self.assertEqual(state, "pass")
            self.assertEqual(len(detail), 2000, "the result detail is bounded to exactly 2000 characters")
            self.assertEqual(detail, long[:2000])
            _state, detail = preflight.containment_result(
                target, preflight.ContainmentEvidence("proj", "pf", self.rid, False, True, long))
            self.assertEqual((_state, len(detail), detail), ("fail", 2000, long[:2000]))

        with self.subTest(case="the caller's own transaction is used and its rollback wins"):
            # store_containment joins an open caller transaction instead of opening a nested one.
            self.assertFalse(self.conn.in_transaction)
            seat_runs.store_containment(self.conn, self.rid, "error", T0, "x" * 2000)
            before = self.stored()
            self.assertEqual(before, ("error", T0, "x" * 2000))
            with self.assertRaises(RuntimeError):
                with db.tx(self.conn):
                    seat_runs.store_containment(self.conn, self.rid, "pass", T0, "inside a caller transaction")
                    self.assertTrue(self.conn.in_transaction)
                    raise RuntimeError("caller rollback")
            self.assertEqual(self.stored(), before, "the caller's rollback discarded the mark")
            with db.tx(self.conn):
                seat_runs.store_containment(self.conn, self.rid, "pass", T0 + 5, "committed by the caller")
            self.assertEqual(self.stored(), ("pass", T0 + 5, "committed by the caller"))

        with self.subTest(case="target rejection messages name the run and the reason"):
            with self.assertRaises(ValueError) as caught:
                seat_runs.pf_check_target(self.conn, "proj", "r-0000000000ff")
            self.assertEqual(str(caught.exception), "run r-0000000000ff is not a recorded seat run of this project")
            with self.assertRaises(ValueError) as caught:
                seat_runs.pf_check_target(self.conn, "proj", "r-0000000000re")
            self.assertEqual(str(caught.exception), "run r-0000000000re is not an executed seat run")
            with self.assertRaises(ValueError) as caught:
                seat_runs.pf_check_target(self.conn, "proj", "r-0000000000ac")
            self.assertEqual(str(caught.exception), "run r-0000000000ac has not ended")
            with self.assertRaises(ValueError) as caught:
                seat_runs.store_containment(self.conn, self.rid, "manual", T0, "owner says pass")
            self.assertEqual(str(caught.exception), "unknown containment state manual")
            # the target is the row itself, with the identity fields the result contract needs
            target = seat_runs.pf_check_target(self.conn, "proj", self.rid)
            self.assertEqual((target["id"], target["project_id"], target["slice"]), (self.rid, "proj", "pf"))

        with self.subTest(case="a legacy read-only executed row is still an eligible target"):
            # F2 vocabulary: a pre-PF ledger has no `kind`; its row is an executed run, not an unknown kind.
            path = os.path.join(self.tmp.name, "legacy-ro.db")
            raw = sqlite3.connect(path, isolation_level=None)
            raw.executescript("""CREATE TABLE seat_runs(
  id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL, seat TEXT NOT NULL, model TEXT NOT NULL,
  project_id TEXT, command TEXT NOT NULL, cwd TEXT NOT NULL, log TEXT NOT NULL,
  started_at REAL NOT NULL, ended_at REAL, exit_code INTEGER, verdict TEXT, verdict_line TEXT,
  override_reason TEXT, actor TEXT, seat_address TEXT, harness_ref TEXT);
CREATE TABLE sessions(name TEXT PRIMARY KEY, harness TEXT NOT NULL, native_id TEXT NOT NULL, socket TEXT,
  cwd TEXT, project_id TEXT, last_model TEXT, model_source TEXT, tier TEXT, last_seen REAL,
  UNIQUE(harness, native_id));""")
            raw.execute("PRAGMA user_version=2")
            raw.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                        "ended_at,exit_code,verdict) VALUES('r-0000000000lg','pf','develop','developer','m1','proj',"
                        "'claude','/w','/w/lg.log',?,?,0,'ok')", (T0, T0 + 60))
            raw.commit()
            raw.close()
            legacy = db.connect(path, readonly=True)
            self.addCleanup(legacy.close)
            self.assertNotIn("kind", [r["name"] for r in legacy.execute("PRAGMA table_info(seat_runs)")])
            target = seat_runs.pf_check_target(legacy, "proj", "r-0000000000lg")
            self.assertEqual((target["id"], target["ended_at"]), ("r-0000000000lg", T0 + 60))

        # ---------- Task 6: the real CLI dispatch and the final history seam ----------
        with self.subTest(case="the CLI dispatches seat-run-check through the served connection"):
            # The production arm: `anjir seat-run-check RUN_ID` resolves the served database and the current
            # project, keeps the specified exit codes and prints the exact inactive diagnostic. No generic
            # remapping happens: exit 2 is the check's own code.
            self.conn.execute("UPDATE seat_runs SET containment=NULL, containment_checked_at=NULL,"
                              " containment_detail=NULL")
            self.conn.commit()
            # The CLI opens and closes its own served connection, so give it a fresh one on this database. The
            # real `connect` is captured first: `cli_main.db` and this module's `db` are the same module object.
            real_connect = db.connect
            with mock.patch.object(preflight, "PX8_PF_CONTAINMENT_V1", False), \
                    mock.patch.object(cli_main.db, "connect", side_effect=lambda: real_connect(self.db)), \
                    mock.patch.object(cli_main.sessions, "project_id", return_value="proj"), \
                    mock.patch("os.getcwd", return_value=self.tmp.name), \
                    contextlib.redirect_stderr(io.StringIO()) as cli_err:
                code = anjir.main(["seat-run-check", self.rid])
            self.assertEqual(code, 2)
            self.assertEqual(cli_err.getvalue(), INACTIVE)
            self.assertEqual(self.stored(), (None, None, None), "inactive code never marks")
            self.assertNotIn("containment=", cli_err.getvalue(), "inactive prints no result line")

        with self.subTest(case="the CLI rejects every manual-pass, owner, force or override flag"):
            for extra in (["--force"], ["--owner=pm"], ["--override=why"], ["--mark=pass"],
                          ["--verdict=pass"], ["--manual-pass"]):
                with self.subTest(extra=extra):
                    before = self.stored()
                    with self.assertRaises(SystemExit) as caught, \
                            contextlib.redirect_stderr(io.StringIO()):
                        anjir.main(["seat-run-check", self.rid, *extra])
                    self.assertEqual(caught.exception.code, 2, extra)
                    self.assertEqual(self.stored(), before, "argparse never reaches the row")

        with self.subTest(case="the CLI accepts exactly one positional run id"):
            with self.assertRaises(SystemExit) as caught, contextlib.redirect_stderr(io.StringIO()):
                anjir.main(["seat-run-check"])
            self.assertEqual(caught.exception.code, 2)
            with self.assertRaises(SystemExit) as caught, contextlib.redirect_stderr(io.StringIO()):
                anjir.main(["seat-run-check", self.rid, "r-000000000002"])
            self.assertEqual(caught.exception.code, 2)
            with self.assertRaises(SystemExit) as caught, contextlib.redirect_stderr(io.StringIO()):
                anjir.main(["seat-run-check", "--force", self.rid])
            self.assertEqual(caught.exception.code, 2)

        with self.subTest(case="an active CLI check persists the result through the same connection"):
            self.conn.execute("UPDATE seat_runs SET containment=NULL, containment_checked_at=NULL,"
                              " containment_detail=NULL")
            self.conn.commit()
            real_connect = db.connect
            with mock.patch.object(cli_main.db, "connect", side_effect=lambda: real_connect(self.db)), \
                    mock.patch.object(cli_main.sessions, "project_id", return_value="proj"), \
                    mock.patch("os.getcwd", return_value=self.tmp.name), \
                    mock.patch.object(preflight, "query_px8_containment",
                                      return_value=self.evidence(detail="cli pass")), \
                    contextlib.redirect_stdout(out := io.StringIO()), \
                    contextlib.redirect_stderr(err := io.StringIO()):
                code = anjir.main(["seat-run-check", self.rid])
            self.assertEqual(code, 0, err.getvalue())
            self.assertEqual(out.getvalue(),
                             f"seat-run-check {self.rid} containment=pass: cli pass\n")
            self.assertEqual(self.stored()[0], "pass")
