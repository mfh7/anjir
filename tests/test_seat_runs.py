"""PX3 (spec §4): seat-run verdicts, rows, report and `anjir metrics`. In-process only (R11)."""
import contextlib, io, os, sqlite3, time, unittest

import anjir
from anjirlib.core import db, seat_runs
from support import Base
# PX8 Task 2 step 0 (cr-1-pm-answers item 2): reuse the full historical v2 ledger fixture (the 18-column
# `seat_runs` plus the historical `projects`/`sessions` tables) from tests/test_seat_reports.py instead of a
# bare `seat_runs`-only shape, so this carrier and test_ledger_migration build the same pre-PX8 ledger.
from test_seat_reports import old_ledger

T0 = 1699999200  # 2023-11-14 22:00:00 UTC


class SchemaTest(Base):
    def test_s16_connect_adds_table(self):
        old = db.SCHEMA.split("CREATE TABLE IF NOT EXISTS seat_runs")[0]
        path = os.path.join(self.tmp.name, "old.db")
        raw = sqlite3.connect(path)
        raw.executescript(old)
        raw.execute("INSERT INTO sessions(name, harness, native_id) VALUES('s1', 'claude', 'n1')")
        raw.commit()
        raw.close()
        conn = db.connect(path)
        self.addCleanup(conn.close)
        kinds = {r["name"]: r["type"] for r in conn.execute("SELECT name, type FROM sqlite_master")}
        self.assertEqual(kinds.get("seat_runs"), "table")
        self.assertEqual(kinds.get("seat_runs_slice"), "index")
        self.assertEqual(conn.execute("SELECT name FROM sessions").fetchone()["name"], "s1")
        cols = [r["name"] for r in conn.execute("PRAGMA table_info(seat_runs)")]
        self.assertEqual(cols[:18], ["id", "slice", "phase", "seat", "model", "project_id", "command", "cwd", "log", "started_at", "ended_at", "exit_code", "verdict", "verdict_line", "override_reason", "actor", "seat_address", "harness_ref"])
        # PX8 Task 1: the 16 spec §11 columns follow the historical 18, in declaration order (34 total); the
        # PF Task 1 columns (`pf_json` and the three containment columns) follow them (38 total; PF adds no
        # `kind`, PX8's is the one).
        self.assertEqual(cols[18:], ["kind", "sandbox_backend", "write_list_hash", "write_list_json",
                                     "self_test", "self_test_detail", "recorder_marker",
                                     "recorder_peak_rate", "pi_session_dir", "run_area", "refusal_reason",
                                     "host_platform", "runner_pid", "leader_pid", "process_group",
                                     "leader_started_at", "pf_json", "containment",
                                     "containment_checked_at", "containment_detail", "stack", "tier",
                                     "task"])
        # COMPETENCE R2 + VERDICT-GUARD C1: the two nullable task labels and the optional task id follow.
        self.assertEqual(len(cols), 41)
        old_column = db.SCHEMA.replace(", override_reason TEXT,\n  actor TEXT, seat_address TEXT, harness_ref TEXT", "")
        old_column_path = os.path.join(self.tmp.name, "old-column.db")
        raw = sqlite3.connect(old_column_path)
        raw.executescript(old_column)
        raw.close()
        migrated = db.connect(old_column_path)
        self.addCleanup(migrated.close)
        self.assertIn("override_reason", [r["name"] for r in migrated.execute("PRAGMA table_info(seat_runs)")])
        for column in ("actor", "seat_address", "harness_ref"):
            self.assertIn(column, [r["name"] for r in migrated.execute("PRAGMA table_info(seat_runs)")])

        # PX8 Task 1: fresh/v0/v1/v2 schema and null-preservation matrix, each fixture connected twice.
        old_row = ("r-s16", "px8", "develop", "dev", "m", "p", "claude", "/w", "/w/old.log", 10.0,
                   20.0, 0, "ok", "OK", "why", "a-1", "dev@p", "href")
        for case in ("fresh", "installed-v2", "pre-seat-v0", "pre-seat-v1"):
            with self.subTest(px8_schema=case):
                path = os.path.join(self.tmp.name, "s16-" + case + ".db")
                if case == "installed-v2":
                    # PX8 Task 2 step 0: the full historical v2 shape from tests/test_seat_reports.py.
                    old_ledger(path, 2, rows=(old_row,))
                    check = sqlite3.connect(path)
                    try:
                        self.assertEqual(len([r for r in check.execute("PRAGMA table_info(seat_runs)")]), 18)
                        names = {r[0] for r in check.execute("SELECT name FROM sqlite_master WHERE type='table'")}
                        self.assertLessEqual({"projects", "sessions", "seat_runs"}, names)
                        self.assertNotIn("seat_write_reports", names)
                    finally:
                        check.close()
                elif case.startswith("pre-seat-"):
                    raw = sqlite3.connect(path, isolation_level=None)
                    raw.executescript(old.split("CREATE TABLE IF NOT EXISTS seat_runs")[0])
                    raw.execute("INSERT INTO sessions(name, harness, native_id) VALUES('s-old','claude','n-old')")
                    raw.execute("PRAGMA user_version=" + case[-1])
                    raw.close()
                for attempt in (1, 2):
                    conn = db.connect(path)
                    try:
                        cols = [r["name"] for r in conn.execute("PRAGMA table_info(seat_runs)")]
                        self.assertEqual(len(cols), 41, (case, attempt))
                        self.assertEqual(cols[18:34], ["kind", "sandbox_backend", "write_list_hash",
                                                       "write_list_json", "self_test", "self_test_detail",
                                                       "recorder_marker", "recorder_peak_rate",
                                                       "pi_session_dir", "run_area", "refusal_reason",
                                                       "host_platform", "runner_pid", "leader_pid",
                                                       "process_group", "leader_started_at"])
                        # COMPETENCE: `stack`/`tier` come from the column migration and PF's four from the PF
                        # stage, so their relative order depends on the starting schema.
                        self.assertEqual(sorted(cols[34:]), sorted(["pf_json", "containment",
                                                                    "containment_checked_at",
                                                                    "containment_detail", "stack", "tier",
                                                                    "task"]))
                        self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
                        if case == "installed-v2":
                            row = tuple(conn.execute("SELECT * FROM seat_runs WHERE id='r-s16'").fetchone())
                            self.assertEqual(row[:18], old_row)
                            self.assertEqual(row[18:], (None,) * 23)
                    finally:
                        conn.close()


class PureTest(unittest.TestCase):
    def test_s01_log_verdict(self):
        long_line = "blocking: " + "x" * 290
        cases = [
            ("OK", "ok", "OK"), ("OK with findings 1-2", "ok", "OK with findings 1-2"), ("**OK**", "ok", "OK"),
            ("Verdict: OK", "ok", "OK"), ("**Verdict:** OK", "ok", "OK"),
            ("blocking: x", "blocking", "blocking: x"), ("**blocking:** x", "blocking", "blocking:** x"),
            ("Verdict: blocking: x", "blocking", "blocking: x"),
            ("blocked: x", "blocked", "blocked: x"), ("`blocked: y`", "blocked", "blocked: y"),
            ("Blocked: z", "blocked", "Blocked: z"), ("blocked: none", "blocked", "blocked: none"),  # N5: intended
            ("OKAY", "none", None), ("not OK", "none", None), ("blocking: none", "none", None),
            ("OK, blocking: x", "none", None), ("", "none", None),
            ("__OK__", "ok", "OK"), ("**blocked**: x", "blocked", "blocked**: x"),  # cr-1 finding 5: _ strip, bold blocked
            ("OK\nmore output\nblocking: late", "blocking", "blocking: late"),
            (long_line, "blocking", long_line[:200]),
        ]
        for text, verdict, line in cases:
            with self.subTest(text=text[:30]):
                self.assertEqual(seat_runs.log_verdict(text, 0), (verdict, line))
        self.assertEqual(len(seat_runs.log_verdict(long_line, 0)[1]), 200)
        self.assertEqual(seat_runs.log_verdict("OK\n", 3), ("error", "OK"))
        self.assertEqual(seat_runs.log_verdict("no verdict here\n", 127), ("error", None))

    def test_s02_validate(self):
        ok = ("px3", "develop", "developer", "deepseek-v4.1")
        self.assertIsNone(seat_runs.validate(*ok))
        self.assertIsNone(seat_runs.validate("px3", "first-pass", "developer", "m"))
        self.assertIsNone(seat_runs.validate("px3", "qa", "qa", "openrouter/deepseek-v4.1-flash:free"))  # Review Focus 5
        phase_msg = "unknown phase review (one of spec, plan, develop, first-pass, code-review, qa)"
        cases = [
            (("Px3", "develop", "developer", "m"), "invalid slice Px3"),
            (("px_3", "develop", "developer", "m"), "invalid slice px_3"),
            (("", "develop", "developer", "m"), "invalid slice "),
            (("px3", "review", "developer", "m"), phase_msg),
            (("px3", "develop", "-x", "m"), "invalid seat -x"),
            (("px3", "develop", "developer", "a b"), "invalid model a b"),
            (("px3", "develop", "developer", "m" * 101), "invalid model " + "m" * 101),
            (("Px3", "review", "-x", "a b"), "invalid slice Px3"),  # first failure in R2 order
        ]
        for args, reason in cases:
            with self.subTest(args=args[:3]):
                self.assertEqual(seat_runs.validate(*args), reason)
        # SO2a Task 5/§3.5: the no-actor suggestion names the config commands, not a retired roster file.
        rule = seat_runs.no_actor_explanation("dev", "some/model", "a-0123456789ab", "dev")
        self.assertIn("seat dev model some/model has no actor", rule)
        self.assertIn('add [actors.a-0123456789ab] name="dev", model="some/model"', rule)
        self.assertIn("include a-0123456789ab in seats.dev.actors", rule)
        self.assertIn("anjir config export DIR; edit DIR; anjir config import DIR", rule)
        self.assertNotIn("roster.toml", rule)
        # the legacy 5-argument signature still works (the final argument is ignored)
        self.assertEqual(rule, seat_runs.no_actor_explanation(
            "dev", "some/model", "a-0123456789ab", "dev", "/old/roster.toml"))
        # §3.7: the no-actor suggestion is a valid new actor id, `a-` plus 12 lowercase hex digits
        for _ in range(3):
            self.assertRegex(seat_runs.suggested_actor_id(), r"^a-[0-9a-f]{12}$")

    def test_s16_phase_guards(self):
        c = sqlite3.connect(":memory:"); c.row_factory = sqlite3.Row; c.executescript(db.SCHEMA)
        self.addCleanup(c.close)  # SO2a Fix 9 (finding 2): the fixture closes its own in-memory ledger
        def row(i, phase, model, verdict="ok", end=1, seat="x", project="p"):
            c.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,verdict) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", (f"r-{i:012d}", "px7", phase, seat, model, project, "c", "/w", "/l", i, end, verdict))
        row(2, "first-pass", "m", "blocked", None); row(1, "first-pass", "m", "error")
        self.assertEqual(seat_runs.guard_rules(c, "px7", "qa", "qa", "m", "p"), [seat_runs.Rule("model-separation", "model m also ran first-pass (r-000000000001)")])
        row(3, "develop", "n"); row(4, "qa", "n")
        self.assertEqual(seat_runs.guard_rules(c, "px7", "first-pass", "x", "n", "p"), [seat_runs.Rule("model-separation", "model n also ran develop (r-000000000003), qa (r-000000000004)")])
        self.assertEqual(seat_runs.guard_rules(c, "px7", "first-pass", "x", "no-phase", "p"), [])
        row(9, "develop", "develop-only")
        self.assertEqual(seat_runs.guard_rules(c, "px7", "first-pass", "x", "develop-only", "p"), [seat_runs.Rule("model-separation", "model develop-only also ran develop (r-000000000009)")])
        row(10, "qa", "qa-only")
        self.assertEqual(seat_runs.guard_rules(c, "px7", "first-pass", "x", "qa-only", "p"), [seat_runs.Rule("model-separation", "model qa-only also ran qa (r-000000000010)")])
        self.assertEqual(seat_runs.guard_rules(c, "px7", "qa", "qa", "z", "p"), [])
        row(5, "first-pass", "z", end=None)
        self.assertEqual(seat_runs.guard_rules(c, "px7", "qa", "co-pm", "z", "p"), [seat_runs.Rule("model-separation", "model z also ran first-pass (r-000000000005)")])
        self.assertEqual(seat_runs.guard_rules(c, "px7", "qa", "qa", "z", "p"), [seat_runs.Rule("model-separation", "model z also ran first-pass (r-000000000005)")])
        self.assertEqual(seat_runs.guard_rules(c, "px7", "qa", "qa", "m", "other"), [seat_runs.Rule("no-first-pass", "slice px7 has no first-pass run")])
        row(6, "first-pass", "other", project="reuse"); row(7, "code-review", "m", project="reuse")
        self.assertEqual(seat_runs.guard_rules(c, "px7", "qa", "qa", "m", "reuse"), [])
        c2 = sqlite3.connect(":memory:"); c2.row_factory = sqlite3.Row; c2.executescript(db.SCHEMA)
        self.addCleanup(c2.close)  # SO2a Fix 9 (finding 2): the fixture closes its own in-memory ledger
        c2.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at) VALUES(?,?,?,?,?,?,?,?,?,?)", ("r-000000000008", "px7", "first-pass", "review", "open-model", "open", "c", "/w", "/l", 8))
        self.assertEqual(seat_runs.guard_rules(c2, "px7", "qa", "qa", "qa-model", "open"), [])
        c8 = sqlite3.connect(":memory:"); c8.row_factory = sqlite3.Row; c8.executescript(db.SCHEMA)
        self.addCleanup(c8.close)  # SO2a Fix 9 (finding 2): the fixture closes its own in-memory ledger
        def r8(rid, phase, model, started, verdict="ok", seat="x", project="p", slice="px7"):
            c8.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,verdict) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", (rid, slice, phase, seat, model, project, "c", "/w", "/l", started, None if verdict is None else started, verdict))
        r8("r-z-old", "first-pass", "m", 10); r8("r-a-new", "first-pass", "m", 20); r8("r-foreign", "first-pass", "m", 1, slice="other")
        r8("r-wrong-phase", "develop", "m", 2); r8("r-wrong-model", "first-pass", "other", 3)
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "qa", "qa", "m", "p"), [seat_runs.Rule("model-separation", "model m also ran first-pass (r-z-old)")])
        r8("r-z-tie", "first-pass", "tie", 30); r8("r-a-tie", "first-pass", "tie", 30)
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "qa", "qa", "tie", "p"), [seat_runs.Rule("model-separation", "model tie also ran first-pass (r-a-tie)")])
        r8("r-open-first", "first-pass", "open-qa", 40, None)
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "qa", "qa", "open-qa", "p"), [seat_runs.Rule("model-separation", "model open-qa also ran first-pass (r-open-first)")])
        r8("r-any-first", "first-pass", "somebody-else", 41)
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "qa", "qa", "missing", "p"), [])
        r8("r-code-only", "code-review", "code-only", 42)
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "first-pass", "x", "code-only", "p"), [])
        r8("r-wrong-dev", "develop", "other", 43); r8("r-z-develop", "develop", "n", 50); r8("r-a-develop", "develop", "n", 50)
        r8("r-wrong-qa", "qa", "other", 44); r8("r-z-qa", "qa", "n", 51); r8("r-a-qa", "qa", "n", 51)
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "first-pass", "x", "n", "p"), [seat_runs.Rule("model-separation", "model n also ran develop (r-a-develop), qa (r-a-qa)")])
        r8("r-open-develop", "develop", "open-first", 60, None); r8("r-open-qa", "qa", "open-first", 61, None)
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "first-pass", "x", "open-first", "p"), [seat_runs.Rule("model-separation", "model open-first also ran develop (r-open-develop), qa (r-open-qa)")])
        r8("r-first-claude", "first-pass", "claude-both", 70, seat="review"); r8("r-block-one", "qa", "claude-both", 71, "blocking", seat="review"); r8("r-block-two", "qa", "claude-both", 72, "blocked", seat="review")
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "qa", "review", "claude-both", "p"), [seat_runs.Rule("model-separation", "model claude-both also ran first-pass (r-first-claude)"), seat_runs.Rule("claude-two-blocks", "seat review has two blocking Claude runs in phase qa since its last ok (r-block-one, r-block-two)")])
        r8("r-first-after", "first-pass", "claude-after", 73, seat="review"); r8("r-ok-after", "qa", "claude-after", 74, seat="review")
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "qa", "review", "claude-after", "p"), [seat_runs.Rule("model-separation", "model claude-after also ran first-pass (r-first-after)"), seat_runs.Rule("claude-after-ok", "seat review has an ok of a Claude run in phase qa (r-ok-after); the next run of this seat in this phase runs on a model that is not Claude")])
        c9 = sqlite3.connect(":memory:"); c9.row_factory = sqlite3.Row; c9.executescript(db.SCHEMA)
        self.addCleanup(c9.close)  # SO2a Fix 9 (finding 2): the fixture closes its own in-memory ledger
        def r9(rid, phase, model, seat="x", project="p", verdict="ok"):
            c9.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,verdict) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", (rid, "px7", phase, seat, model, project, "c", "/w", "/l", 1, 1, verdict))
        r9("r-err-dev", "develop", "err-dev", verdict="error")
        self.assertEqual(seat_runs.guard_rules(c9, "px7", "first-pass", "x", "err-dev", "p"), [seat_runs.Rule("model-separation", "model err-dev also ran develop (r-err-dev)")])
        r9("r-seat-dev", "develop", "seat-dev", seat="other")
        self.assertEqual(seat_runs.guard_rules(c9, "px7", "first-pass", "x", "seat-dev", "p"), [seat_runs.Rule("model-separation", "model seat-dev also ran develop (r-seat-dev)")])
        r9("r-nonclaude-first", "first-pass", "nonclaude", seat="x"); r9("r-nonclaude-dev", "develop", "nonclaude", seat="x"); r9("r-nonclaude-qa", "qa", "nonclaude", seat="x")
        self.assertEqual(seat_runs.guard_rules(c9, "px7", "code-review", "x", "nonclaude", "p"), [])
        r9("r-null-dev", "develop", "null-dev", project=None)
        self.assertEqual(seat_runs.guard_rules(c9, "px7", "first-pass", "x", "null-dev", None), [seat_runs.Rule("model-separation", "model null-dev also ran develop (r-null-dev)")])
        r9("r-ok-first", "first-pass", "claude-guard-evidence", seat="review")
        self.assertEqual(seat_runs.guard_rules(c9, "px7", "first-pass", "review", "claude-other", "p"), [seat_runs.Rule("claude-after-ok", "seat review has an ok of a Claude run in phase first-pass (r-ok-first); the next run of this seat in this phase runs on a model that is not Claude")])
        # PX8 Task 1: refusal rows never reach guard history; legacy NULL kind still does.
        with self.subTest(px8_guard_kinds=True):
            c10 = sqlite3.connect(":memory:"); c10.row_factory = sqlite3.Row; c10.executescript(db.SCHEMA)
            c10.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                        "ended_at,verdict,kind) VALUES('r-ref-guard','px7','develop','dev','ref-model','p',"
                        "'claude','/w','/l',1,1,'ok','refusal')")
            c10.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                        "ended_at,verdict,kind) VALUES('r-pm-guard','','','pm','pm-model','p',"
                        "'claude','/w','/l',1,1,'ok','pm-session')")
            c10.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                        "ended_at,verdict,kind) VALUES('r-null-guard','px7','develop','dev','null-model','p',"
                        "'claude','/w','/l',1,1,'ok',NULL)")
            self.assertEqual(seat_runs.guard_rules(c10, "px7", "first-pass", "x", "ref-model", "p"), [])
            self.assertEqual(seat_runs.guard_rules(c10, "px7", "first-pass", "x", "null-model", "p"),
                             [seat_runs.Rule("model-separation",
                                             "model null-model also ran develop (r-null-guard)")])
            self.assertEqual(seat_runs.guard_rules(c10, "", "first-pass", "x", "pm-model", "p"), [])
            c10.close()

    def test_s17_claude_history(self):
        c = sqlite3.connect(":memory:"); c.row_factory = sqlite3.Row; c.executescript(db.SCHEMA)
        self.addCleanup(c.close)  # SO2a Fix 9 (finding 2): the fixture closes its own in-memory ledger
        def row(i, verdict, model="claude-x", seat="review", phase="plan", project="p"):
            c.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,verdict) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", (f"r-{i:012d}", "px7", phase, seat, model, project, "c", "/w", "/l", i, i, verdict))
        row(1, "ok")
        self.assertEqual(seat_runs.guard_rules(c, "px7", "plan", "review", "claude-y", "p"), [seat_runs.Rule("claude-after-ok", "seat review has an ok of a Claude run in phase plan (r-000000000001); the next run of this seat in this phase runs on a model that is not Claude")])
        row(2, "error"); self.assertEqual(seat_runs.guard_rules(c, "px7", "plan", "review", "claude-y", "p"), [])
        row(3, "blocking"); row(4, "blocked")
        self.assertEqual(seat_runs.guard_rules(c, "px7", "plan", "review", "claude-y", "p"), [seat_runs.Rule("claude-two-blocks", "seat review has two blocking Claude runs in phase plan since its last ok (r-000000000003, r-000000000004)")])
        row(5, "ok"); row(6, "blocking"); row(7, "blocked")
        self.assertEqual(seat_runs.guard_rules(c, "px7", "plan", "review", "claude-z", "p"), [seat_runs.Rule("claude-two-blocks", "seat review has two blocking Claude runs in phase plan since its last ok (r-000000000006, r-000000000007)")])
        row(8, "blocking")
        row(9, "ok", seat="other"); row(10, "ok", phase="qa"); row(11, "ok", project="other"); row(12, "blocking", seat="co-pm"); row(13, "blocked", seat="co-pm"); row(14, "ok", model="opus")
        self.assertEqual(seat_runs.guard_rules(c, "px7", "plan", "review", "claude-z", "p"), [seat_runs.Rule("claude-two-blocks", "seat review has two blocking Claude runs in phase plan since its last ok (r-000000000007, r-000000000008)")])
        self.assertEqual(seat_runs.guard_rules(c, "px7", "plan", "co-pm", "claude-z", "p"), [])
        self.assertEqual(seat_runs.guard_rules(c, "px7", "plan", "review", "opus", "p"), [])
        c2 = sqlite3.connect(":memory:"); c2.row_factory = sqlite3.Row; c2.executescript(db.SCHEMA)
        self.addCleanup(c2.close)  # SO2a Fix 9 (finding 2): the fixture closes its own in-memory ledger
        def r2(i, verdict, model="claude-long-model", seat="review", phase="plan", project="p"):
            c2.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,verdict) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", (f"r-{i:012d}", "px7", phase, seat, model, project, "c", "/w", "/l", i, i, verdict))
        r2(1, "blocking"); r2(2, "blocked")
        self.assertEqual(seat_runs.guard_rules(c2, "px7", "plan", "review", "claude-other-model", "p"), [seat_runs.Rule("claude-two-blocks", "seat review has two blocking Claude runs in phase plan since its last ok (r-000000000001, r-000000000002)")])
        r2(3, "ok"); r2(4, "blocking"); r2(5, "blocked"); r2(6, "blocking")
        self.assertEqual(seat_runs.guard_rules(c2, "px7", "plan", "review", "claude-other-model", "p"), [seat_runs.Rule("claude-two-blocks", "seat review has two blocking Claude runs in phase plan since its last ok (r-000000000005, r-000000000006)")])
        c3 = sqlite3.connect(":memory:"); c3.row_factory = sqlite3.Row; c3.executescript(db.SCHEMA)
        self.addCleanup(c3.close)  # SO2a Fix 9 (finding 2): the fixture closes its own in-memory ledger
        def r3(i, verdict):
            c3.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,verdict) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", (f"r-{i:012d}", "px7", "plan", "review", "claude-reset", "p", "c", "/w", "/l", i, i, verdict))
        r3(1, "blocking"); r3(2, "ok"); r3(3, "blocking")
        self.assertEqual(seat_runs.guard_rules(c3, "px7", "plan", "review", "claude-reset", "p"), [])
        c4 = sqlite3.connect(":memory:"); c4.row_factory = sqlite3.Row; c4.executescript(db.SCHEMA)
        self.addCleanup(c4.close)  # SO2a Fix 9 (finding 2): the fixture closes its own in-memory ledger
        self.assertEqual(seat_runs.guard_rules(c4, "px7", "plan", "review", "claude-new", "p"), [])
        c5 = sqlite3.connect(":memory:"); c5.row_factory = sqlite3.Row; c5.executescript(db.SCHEMA)
        self.addCleanup(c5.close)  # SO2a Fix 9 (finding 2): the fixture closes its own in-memory ledger
        def r5(i, verdict, model="claude-x", seat="review", phase="plan", project="p"):
            c5.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,verdict) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", (f"r-{i:012d}", "px7", phase, seat, model, project, "c", "/w", "/l", i, i, verdict))
        r5(1, "ok")
        self.assertEqual(seat_runs.guard_rules(c5, "px7", "plan", "review", "open-model", "p"), [])
        r5(2, "blocking", phase="qa"); r5(3, "blocked", phase="qa")
        self.assertEqual(seat_runs.guard_rules(c5, "px7", "plan", "review", "claude-y", "p"), [seat_runs.Rule("claude-after-ok", "seat review has an ok of a Claude run in phase plan (r-000000000001); the next run of this seat in this phase runs on a model that is not Claude")])
        c6 = sqlite3.connect(":memory:"); c6.row_factory = sqlite3.Row; c6.executescript(db.SCHEMA)
        self.addCleanup(c6.close)  # SO2a Fix 9 (finding 2): the fixture closes its own in-memory ledger
        def r6(i, seat="other", project="p"):
            c6.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,verdict) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", (f"r-{i:012d}", "px7", "plan", seat, "claude-x", project, "c", "/w", "/l", i, i, "blocking" if i == 1 else "blocked"))
        r6(1); r6(2); self.assertEqual(seat_runs.guard_rules(c6, "px7", "plan", "review", "claude-y", "p"), [])
        r6(3, seat="review", project="other"); r6(4, seat="review", project="other"); self.assertEqual(seat_runs.guard_rules(c6, "px7", "plan", "review", "claude-y", "p"), [])
        c7 = sqlite3.connect(":memory:"); c7.row_factory = sqlite3.Row; c7.executescript(db.SCHEMA)
        self.addCleanup(c7.close)  # SO2a Fix 9 (finding 2): the fixture closes its own in-memory ledger
        c7.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,verdict) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", ("r-000000000001", "px7", "plan", "review", "open-model", "p", "c", "/w", "/l", 1, 1, "blocking")); c7.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,verdict) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", ("r-000000000002", "px7", "plan", "review", "open-model", "p", "c", "/w", "/l", 2, 2, "blocked"))
        self.assertEqual(seat_runs.guard_rules(c7, "px7", "plan", "review", "claude-y", "p"), [])
        c4.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,verdict) VALUES(?,?,?,?,?,?,?,?,?,?,?)",
                   ("r-000000000015", "px7", "plan", "review", "claude-old", "p", "c", "/w", "/l", 15, None))
        self.assertEqual(seat_runs.guard_rules(c4, "px7", "plan", "review", "claude-new", "p"), [])
        c8 = sqlite3.connect(":memory:"); c8.row_factory = sqlite3.Row; c8.executescript(db.SCHEMA)
        self.addCleanup(c8.close)  # SO2a Fix 9 (finding 2): the fixture closes its own in-memory ledger
        def r8(rid, verdict, started, model="claude-x", seat="review", phase="plan", project="p", slice="px7"):
            c8.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,verdict) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", (rid, slice, phase, seat, model, project, "c", "/w", "/l", started, None if verdict is None else started, verdict))
        r8("r-z-error", "error", 1, model="claude-order"); r8("r-a-ok", "ok", 2, model="claude-order")
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-order", "p"), [seat_runs.Rule("claude-after-ok", "seat review has an ok of a Claude run in phase plan (r-a-ok); the next run of this seat in this phase runs on a model that is not Claude")])
        c8.execute("DELETE FROM seat_runs"); r8("r-ok-none", "ok", 10, model="claude-none"); r8("r-none", "none", 11, model="claude-none")
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-none", "p"), [])
        c8.execute("DELETE FROM seat_runs"); r8("r-ok-open", "ok", 12, model="claude-open"); r8("r-open", None, 13, model="claude-open")
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-open", "p"), [])
        c8.execute("DELETE FROM seat_runs"); r8("r-ok-error", "ok", 14, model="claude-error"); r8("r-error", "error", 15, model="claude-error")
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-error", "p"), [])
        c8.execute("DELETE FROM seat_runs"); r8("r-b1", "blocking", 20, model="claude-blocks"); r8("r-error-mid", "error", 21, model="claude-blocks"); r8("r-none-mid", "none", 22, model="claude-blocks"); r8("r-open-mid", None, 23, model="claude-blocks"); r8("r-b2", "blocked", 24, model="claude-blocks")
        two = [seat_runs.Rule("claude-two-blocks", "seat review has two blocking Claude runs in phase plan since its last ok (r-b1, r-b2)")]
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-blocks", "p"), two)
        c8.execute("DELETE FROM seat_runs"); r8("r-b1", "blocking", 27, model="claude-three"); r8("r-b2", "blocked", 28, model="claude-three"); r8("r-b3", "blocking", 29, model="claude-three")
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-three", "p"), [seat_runs.Rule("claude-two-blocks", "seat review has two blocking Claude runs in phase plan since its last ok (r-b2, r-b3)")])
        c8.execute("DELETE FROM seat_runs"); r8("r-b3", "blocking", 30, model="claude-one"); r8("r-error-one", "error", 31, model="claude-one"); r8("r-none-one", "none", 32, model="claude-one"); r8("r-open-one", None, 33, model="claude-one")
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-one", "p"), [])
        c8.execute("DELETE FROM seat_runs"); r8("r-ok-one", "ok", 40, model="claude-reset"); r8("r-b4", "blocking", 41, model="claude-reset"); r8("r-b5", "blocked", 42, model="claude-reset"); r8("r-ok-two", "ok", 43, model="claude-reset"); r8("r-b6", "blocking", 44, model="claude-reset")
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-reset", "p"), [])
        r8("r-ok-three", "ok", 45, model="claude-reset"); r8("r-b7", "blocking", 46, model="claude-reset"); r8("r-b8", "blocked", 47, model="claude-reset")
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-reset", "p"), [seat_runs.Rule("claude-two-blocks", "seat review has two blocking Claude runs in phase plan since its last ok (r-b7, r-b8)")])
        c8.execute("DELETE FROM seat_runs"); r8("r-b1", "blocking", 20, model="claude-blocks"); r8("r-b2", "blocked", 24, model="claude-blocks"); r8("r-other-slice-ok", "ok", 60, model="claude-blocks", slice="other")
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-blocks", "p"), two)
        c8.execute("DELETE FROM seat_runs")
        c8.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,verdict,override_reason) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)", ("r-overridden", "px7", "plan", "review", "claude-override", "p", "c", "/w", "/l", 50, 50, "blocked", "reason"))
        r8("r-after-override", "blocking", 51, model="claude-override")
        self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-override", "p"), [seat_runs.Rule("claude-two-blocks", "seat review has two blocking Claude runs in phase plan since its last ok (r-overridden, r-after-override)")])
        # PX8 Task 1: a refusal row in the same seat/phase cannot reset or extend Claude history.
        with self.subTest(px8_history_kinds=True):
            c8.execute("DELETE FROM seat_runs")
            c8.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                       "ended_at,verdict,kind) VALUES('r-h-ref','px7','plan','review','claude-y','p','c',"
                       "'/w','/l',1,1,'ok','refusal')")
            self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-y", "p"), [])
            c8.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                       "ended_at,verdict,kind) VALUES('r-h-null','px7','plan','review','claude-y','p','c',"
                       "'/w','/l',2,2,'ok',NULL)")
            self.assertEqual(seat_runs.guard_rules(c8, "px7", "plan", "review", "claude-z", "p"),
                             [seat_runs.Rule("claude-after-ok", "seat review has an ok of a Claude run in "
                                             "phase plan (r-h-null); the next run of this seat in this phase "
                                             "runs on a model that is not Claude")])

    def test_s03_union_minutes(self):
        self.assertEqual(seat_runs.union_minutes([(0, 600), (300, 900), (1200, 1800)]), 25.0)
        self.assertEqual(seat_runs.union_minutes([(0, 600), (100, 200)]), 10.0)
        self.assertEqual(seat_runs.union_minutes([]), 0.0)
        self.assertEqual(seat_runs.union_minutes([(0, 600), (1200, 1800), (2400, 3000)]), 30.0)  # three disjoint groups


class RosterGuardTest(unittest.TestCase):
    """ROSTER R3/AC4: guard history is merged by canonical seat; stored spellings are never rewritten."""

    def ledger(self):
        conn = sqlite3.connect(":memory:")
        conn.row_factory = sqlite3.Row
        conn.executescript(db.SCHEMA)
        self.addCleanup(conn.close)
        return conn

    @staticmethod
    def add(conn, rid, seat, verdict, started, *, phase="plan", model="claude-x", project="p", slice="px7",
            kind=None):
        conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                     "ended_at,verdict,kind) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)",
                     (rid, slice, phase, seat, model, project, "c", "/w", "/l", started, started, verdict, kind))

    def names(self, conn, seat, phase="plan", model="claude-y", project="p", slice="px7"):
        return [rule.name for rule in seat_runs.guard_rules(conn, slice, phase, seat, model, project)]

    def test_old_ok_refuses_new_name_in_both_directions(self):
        for old, new, phase in (("fabian", "spec-reviewer", "spec"), ("ba", "spec-reviewer", "spec"),
                                ("plan-review", "plan-reviewer", "plan"), ("code-review", "code-reviewer", "code-review"),
                                ("dry-run", "plan-dry-runner", "plan"), ("spec-reviewer", "ba", "spec")):
            with self.subTest(old=old, new=new):
                conn = self.ledger()
                self.add(conn, "r-ok", old, "ok", 1, phase=phase)
                self.assertEqual(self.names(conn, new, phase=phase), ["claude-after-ok"])
                self.assertEqual(self.names(conn, old, phase=phase), ["claude-after-ok"])
                self.assertEqual(self.names(conn, new, phase=phase, model="opus"), [])

    def test_mixed_old_new_blocks_trigger_two_blocks_both_directions(self):
        for first, second in (("plan-review", "plan-reviewer"), ("plan-reviewer", "plan-review")):
            with self.subTest(first=first):
                conn = self.ledger()
                self.add(conn, "r-b1", first, "blocking", 1)
                self.assertEqual(self.names(conn, "plan-reviewer"), [])
                self.add(conn, "r-b2", second, "blocked", 2)
                for asked in ("plan-reviewer", "plan-review"):
                    rules = seat_runs.guard_rules(conn, "px7", "plan", asked, "claude-y", "p")
                    self.assertEqual([rule.name for rule in rules], ["claude-two-blocks"])
                    self.assertIn("r-b1, r-b2", rules[0].explanation)
                    self.assertIn("seat plan-reviewer", rules[0].explanation)

    def test_tied_timestamps_use_id_order_and_last_ok_resets(self):
        conn = self.ledger()
        self.add(conn, "r-z", "plan-reviewer", "blocking", 5)
        self.add(conn, "r-a", "plan-review", "ok", 5)  # same started_at: r-a sorts before r-z
        self.assertEqual(self.names(conn, "plan-reviewer"), [])  # ok, then one block since it
        self.add(conn, "r-zz", "plan-review", "blocked", 6)
        self.assertEqual(self.names(conn, "plan-reviewer"), ["claude-two-blocks"])
        self.add(conn, "r-ok2", "plan-reviewer", "ok", 7)
        self.assertEqual(self.names(conn, "plan-review"), ["claude-after-ok"])

    def test_isolation_and_exemption_and_evidence_kinds(self):
        conn = self.ledger()
        self.add(conn, "r-1", "fabian", "ok", 1, phase="spec")
        self.assertEqual(self.names(conn, "spec-reviewer", phase="plan"), [])  # other phase
        self.assertEqual(self.names(conn, "spec-reviewer", phase="spec", project="other"), [])
        self.assertEqual(self.names(conn, "spec-reviewer", phase="spec", slice="other"), [])
        self.assertEqual(self.names(conn, "plan-writer", phase="spec"), [])  # other seat
        # the senior-advisor exemption replaces only the co-pm exemption, under either spelling
        conn2 = self.ledger()
        self.add(conn2, "r-a", "co-pm", "blocking", 1)
        self.add(conn2, "r-b", "senior-advisor", "blocked", 2)
        self.add(conn2, "r-c", "co-pm", "ok", 3)
        for name in ("co-pm", "senior-advisor"):
            self.assertEqual(self.names(conn2, name), [])
        # refusal and pm-session rows are not executed evidence; null-kind rows are
        conn3 = self.ledger()
        self.add(conn3, "r-ref", "ba", "ok", 1, phase="spec", kind="refusal")
        self.add(conn3, "r-pm", "pm", "ok", 2, phase="spec", kind="pm-session")
        self.assertEqual(self.names(conn3, "spec-reviewer", phase="spec"), [])
        self.add(conn3, "r-null", "ba", "ok", 3, phase="spec", kind=None)
        self.assertEqual(self.names(conn3, "spec-reviewer", phase="spec"), ["claude-after-ok"])

    def test_retired_reviewer_history_stays_separate_and_stored_spelling_survives(self):
        conn = self.ledger()
        self.add(conn, "r-rev", "reviewer", "ok", 1)
        # reviewer is never merged into a review job: its ok does not bind plan-reviewer ...
        self.assertEqual(self.names(conn, "plan-reviewer"), [])
        # ... but is still executed evidence for a reviewer lookup and the model-separation rules
        self.assertEqual(self.names(conn, "reviewer"), ["claude-after-ok"])
        self.add(conn, "r-fp", "reviewer", "ok", 2, phase="first-pass", model="shared")
        self.assertEqual([rule.name for rule in seat_runs.guard_rules(conn, "px7", "qa", "behavior-verifier", "shared", "p")],
                         ["model-separation"])
        self.assertEqual({row["seat"] for row in conn.execute("SELECT seat FROM seat_runs")}, {"reviewer"})
        # PF basis and the slice report treat the historical reviewer row as executed evidence by model/project
        self.assertEqual(seat_runs.pf_basis_reasons(conn, "p", "claude-x", "plan", "r-rev"), [])
        self.assertEqual(seat_runs.pf_basis_reasons(conn, "p", "claude-x", "plan", "first-of-kind")[0]["code"], "basis")
        self.assertEqual(seat_runs.report_data(conn, "px7")["groups"][0][0], ("plan", "reviewer", "claude-x"))
        self.add(conn, "r-ref", "reviewer", "ok", 3, kind="refusal")
        self.assertEqual(seat_runs.report_data(conn, "px7")["total"]["runs"], 2)

    @staticmethod
    def effective():
        return {"seats": {"reviewer-x": {"actors": ["old", "sol-a", "sol-b", "glm"], "allowed_models": [
                              "openai/gpt-6.1-sol", "zai/glm-5.3", "kenari/glm-5-3"]},
                          "legacy": {"actors": ["old"], "allowed_models": []},
                          "code-writer": {"actors": ["w"], "allowed_models": ["claude-sonnet-5-5"]}},
                "actors": {"old": {"model": None}, "sol-a": {"model": "openai/gpt-6.1-sol"},
                           "sol-b": {"model": "openai/gpt-6.1-sol"}, "glm": {"model": "zai/glm-5.3"},
                           "w": {"model": "claude-sonnet-5-5"}}}

    def test_admit_is_exact_and_never_offers_an_override(self):
        eff = self.effective()
        self.assertEqual(seat_runs.admit(eff, "reviewer-x", "openai/gpt-6.1-sol"), ("sol-a", None))
        self.assertEqual(seat_runs.admit(eff, "reviewer-x", "zai/glm-5.3"), ("glm", None))
        # an old spelling resolves to its canonical selected seat
        self.assertEqual(seat_runs.admit(eff, "dev", "claude-sonnet-5-5"), ("w", None))
        for seat, model, needle in (
                ("reviewer-x", "evil/gpt-6.1-sol", "requested model evil/gpt-6.1-sol is not permitted"),
                ("reviewer-x", "gpt-6.1-sol", "is not permitted"),
                ("reviewer-x", "openai/gpt-6.1-sol-x", "is not permitted"),
                ("reviewer-x", "claude-sonnet-5-5", "permitted models: openai/gpt-6.1-sol, zai/glm-5.3, kenari/glm-5-3"),
                ("legacy", "openai/gpt-6.1-sol", "permitted models: none; available actors: none"),
                ("nobody", "openai/gpt-6.1-sol", "seat nobody is not a selected seat"),
                ("reviewer", "openai/gpt-6.1-sol", "seat reviewer is not a selected seat")):
            with self.subTest(seat=seat, model=model):
                actor, reason = seat_runs.admit(eff, seat, model)
                self.assertIsNone(actor)
                self.assertTrue(reason.startswith("seat-policy: "), reason)
                self.assertIn(needle, reason)
                self.assertNotIn("override", reason)
        # the model is permitted but only a null-model actor (no wildcard) or a filtered actor remains
        eff["seats"]["reviewer-x"]["actors"] = ["old"]
        actor, reason = seat_runs.admit(eff, "reviewer-x", "kenari/glm-5-3")
        self.assertIsNone(actor)
        self.assertIn("seat reviewer-x has no effective actor for requested model kenari/glm-5-3", reason)
        self.assertIn("available actors: none", reason)
        # two routed spellings of one model are two actors: the zai actor never serves the kenari id
        eff["seats"]["reviewer-x"]["actors"] = ["glm"]
        actor, reason = seat_runs.admit(eff, "reviewer-x", "kenari/glm-5-3")
        self.assertIsNone(actor)
        self.assertIn("available actors: glm (zai/glm-5.3)", reason)

    def test_model_separation_is_by_model_not_actor_or_seat(self):
        conn = self.ledger()
        self.add(conn, "r-fp", "code-reviewer", "ok", 1, phase="first-pass", model="shared-model")
        for seat in ("qa", "behavior-verifier", "luna-maya"):
            self.assertEqual([rule.name for rule in seat_runs.guard_rules(conn, "px7", "qa", seat, "shared-model", "p")],
                             ["model-separation"])


class RowTest(Base):
    def test_s04_start_then_finish(self):
        rid = seat_runs.start(self.conn, "px3", "develop", "developer", "m1", "abc", "claude", "/w", "/w/l.log", 100.0)
        self.assertRegex(rid, r"^r-[0-9a-f]{12}$")
        q = "SELECT * FROM seat_runs WHERE id=?"
        row = self.conn.execute(q, (rid,)).fetchone()
        keys = ("slice", "phase", "seat", "model", "project_id", "command", "cwd", "log", "started_at")
        self.assertEqual([row[k] for k in keys],
                         ["px3", "develop", "developer", "m1", "abc", "claude", "/w", "/w/l.log", 100.0])
        for k in ("ended_at", "exit_code", "verdict", "verdict_line", "override_reason"):
            self.assertIsNone(row[k])
        seat_runs.finish(self.conn, rid, 160.0, 3, "error", "OK")
        row = self.conn.execute(q, (rid,)).fetchone()
        self.assertEqual([row[k] for k in ("ended_at", "exit_code", "verdict", "verdict_line", "override_reason")], [160.0, 3, "error", "OK", None])
        rid2 = seat_runs.start(self.conn, "px3", "qa", "qa", "m1", None, "claude", "/w", "/w/l2.log", 101.0,
                               override_reason="model-separation: why")
        row = self.conn.execute(q, (rid2,)).fetchone()
        self.assertIsNone(row["project_id"])
        self.assertEqual(row["override_reason"], "model-separation: why")
        # §3.5/§3.12: the recorder's override/actor/seat-address/harness-reference inputs land in their own
        # columns, in the declared positional order
        rid3 = seat_runs.start(self.conn, "px3", "develop", "developer", "m1", "abc", "claude", "/w",
                               "/w/l3.log", 102.0, "override: reason", "a-0123456789ab", "developer@abc",
                               "h-ref")
        row = self.conn.execute(q, (rid3,)).fetchone()
        self.assertEqual([row[k] for k in ("override_reason", "actor", "seat_address", "harness_ref")],
                         ["override: reason", "a-0123456789ab", "developer@abc", "h-ref"])

        # PX8 Task 8: the trailing `run_id` lets the host runner supply the trusted id it already allocated an
        # area, profile and marker for; omitting it keeps the old UUID default exactly (spec §3).
        with self.subTest(aspect="a supplied trusted id is stored verbatim"):
            supplied = "r-0123456789ab"
            got = seat_runs._start(self.conn, "px3", "develop", "developer", "m1", "abc", "claude", "/w",
                                   "/w/supplied.log", 200.0, run_id=supplied)
            self.assertEqual(got, supplied)
            row = self.conn.execute(q, (supplied,)).fetchone()
            self.assertEqual(row["log"], "/w/supplied.log")
            self.assertEqual(row["started_at"], 200.0)
            self.assertEqual(row["command"], "claude")
            self.assertEqual(seat_runs.start(self.conn, "px3", "develop", "developer", "m1", "abc", "claude",
                                             "/w", "/w/supplied2.log", 201.0, run_id="r-ba9876543210"),
                             "r-ba9876543210")
        with self.subTest(aspect="the public start() forwards actor, address and harness_ref"):
            # The Task-8 change adds one trailing argument to this delegation; the property that the three
            # preceding positional arguments still arrive unchanged is asserted here, so dropping any of them
            # cannot pass unnoticed.
            rid3 = seat_runs.start(self.conn, "px3", "develop", "developer", "m1", "abc", "claude", "/w",
                                   "/w/forwarded.log", 400.0, "why", "ana", "developer@abc", "harness-x")
            row = self.conn.execute(q, (rid3,)).fetchone()
            self.assertEqual((row["override_reason"], row["actor"], row["seat_address"], row["harness_ref"]),
                             ("why", "ana", "developer@abc", "harness-x"))
            rid4 = seat_runs.start(self.conn, "px3", "develop", "developer", "m1", "abc", "claude", "/w",
                                   "/w/forwarded2.log", 401.0, actor="bo", harness_ref="harness-y")
            row = self.conn.execute(q, (rid4,)).fetchone()
            self.assertEqual((row["actor"], row["seat_address"], row["harness_ref"]),
                             ("bo", None, "harness-y"))
        with self.subTest(aspect="an omitted id keeps the old UUID default"):
            for _ in range(3):
                got = seat_runs._start(self.conn, "px3", "develop", "developer", "m1", "abc", "claude", "/w",
                                       "/w/default.log", 300.0)
                self.assertRegex(got, r"^r-[0-9a-f]{12}$")
                self.assertNotEqual(got, "r-0123456789ab")
                self.assertEqual(self.conn.execute(q, (got,)).fetchone()["log"], "/w/default.log")
            ids = [row["id"] for row in self.conn.execute("SELECT id FROM seat_runs WHERE log='/w/default.log'")]
            self.assertEqual(len(ids), len(set(ids)), "a default id must be unique per call")


def add_run(conn, rid, phase, seat, model, project, start, end, exit_code=None, verdict=None, line=None, slice="f12", override=None):
    conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,exit_code,verdict,verdict_line,override_reason) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                 (rid, slice, phase, seat, model, project, "claude", "/w", f"/w/{rid}.log", T0 + start,
                  None if end is None else T0 + end, exit_code, verdict, line, override))


FIXTURE = [
    ("r-000000000001", "plan", "plan-author", "opus", "p1", 0, 600, 0, "ok", "OK"),
    ("r-000000000002", "plan", "plan-review", "opus", "p1", 300, 900, 0, "blocking", "blocking: x"),
    ("r-000000000003", "develop", "developer", "deepseek", "p1", 1200, 1800, 0, "none", None),
    ("r-000000000004", "code-review", "code-review", "glm", "p2", 1800, 2100, 3, "error", "OK"),
    ("r-000000000005", "code-review", "terra", "terra", "p1", 2100, 2400, 0, "blocked", "blocked: needs input"),
    ("r-000000000006", "qa", "qa", "glm", "p1", 2400, None, None, None, None),
]

EXPECTED = "\n".join([
    "# Seat runs: f12",
    "",
    "Runs: 6 (open: 1). Projects: 2. First start: 2023-11-14 22:00. Last end: 2023-11-14 22:40. Wall: 40.0 min. Times: UTC.",
    "",
    "## Per phase",
    "",
    "| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |",
    "| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |",
    "| spec | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |",
    "| plan | 2 | 15.0 | 15.0 | 1 | 1 | 0 | 0 | 0 | 0 |",
    "| develop | 1 | 10.0 | 10.0 | 0 | 0 | 0 | 1 | 0 | 0 |",
    "| first-pass | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |",
    "| code-review | 2 | 10.0 | 10.0 | 0 | 0 | 1 | 0 | 1 | 0 |",
    "| qa | 1 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 1 |",
    "| total | 6 | 35.0 | 40.0 | 1 | 1 | 1 | 1 | 1 | 1 |",
    "",
    "## Per seat and model",
    "",
    "| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |",
    "| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |",
    "| plan | plan-author | opus | 1 | 10.0 | 1 | 0 | 0 | 0 | 0 | 0 |",
    "| plan | plan-review | opus | 1 | 10.0 | 0 | 1 | 0 | 0 | 0 | 0 |",
    "| develop | developer | deepseek | 1 | 10.0 | 0 | 0 | 0 | 1 | 0 | 0 |",
    "| code-review | code-review | glm | 1 | 5.0 | 0 | 0 | 0 | 0 | 1 | 0 |",
    "| code-review | terra | terra | 1 | 5.0 | 0 | 0 | 1 | 0 | 0 | 0 |",
    "| qa | qa | glm | 1 | 0.0 | 0 | 0 | 0 | 0 | 0 | 1 |",
    "",
    "## Runs",
    "",
    "| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line | Override |",
    "| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |",
    "| r-000000000001 | plan | plan-author | opus | 2023-11-14 22:00 | 2023-11-14 22:10 | 10.0 | 0 | ok | OK |  |",
    "| r-000000000002 | plan | plan-review | opus | 2023-11-14 22:05 | 2023-11-14 22:15 | 10.0 | 0 | blocking | blocking: x |  |",
    "| r-000000000003 | develop | developer | deepseek | 2023-11-14 22:20 | 2023-11-14 22:30 | 10.0 | 0 | none |  |  |",
    "| r-000000000004 | code-review | code-review | glm | 2023-11-14 22:30 | 2023-11-14 22:35 | 5.0 | 3 | error | OK |  |",
    "| r-000000000005 | code-review | terra | terra | 2023-11-14 22:35 | 2023-11-14 22:40 | 5.0 | 0 | blocked | blocked: needs input |  |",
    "| r-000000000006 | qa | qa | glm | 2023-11-14 22:40 | — | — | — | open |  |  |",
])


class ReportTest(Base):
    def setUp(self):
        super().setUp()
        prev = os.environ.get("TZ")
        self.addCleanup(self._restore_tz, prev)
        os.environ["TZ"] = "UTC"
        time.tzset()

    @staticmethod
    def _restore_tz(prev):
        if prev is None:
            os.environ.pop("TZ", None)
        else:
            os.environ["TZ"] = prev
        time.tzset()

    def fixture(self):
        for row in reversed(FIXTURE):  # inserted out of order: the report sorts
            add_run(self.conn, *row)

    def test_s05_report_text(self):
        self.fixture()
        self.assertEqual(seat_runs.report_text(self.conn, "f12"), (0, EXPECTED))

    def test_s06_no_rows(self):
        self.assertEqual(seat_runs.report_text(self.conn, "f12"), (1, "slice f12: no seat runs"))
        old = db.SCHEMA.split("CREATE TABLE IF NOT EXISTS seat_runs")[0]
        path = os.path.join(self.tmp.name, "old.db")
        raw = sqlite3.connect(path)
        raw.executescript(old)
        raw.close()
        before = open(path, "rb").read()
        with self.assertRaises(db.AnjirError) as caught:  # SO §3.13 read-only pre-migration refusal
            db.connect(path, readonly=True)
        self.assertEqual(caught.exception.code, 2)
        self.assertIn("predates the seat migration", str(caught.exception))
        self.assertEqual(open(path, "rb").read(), before)
        migrated = db.connect(path)  # SO2a Fix 9 (finding 2): closed here, not left to the collector
        try:
            self.assertEqual(seat_runs.report_text(migrated, "f12"), (1, "slice f12: no seat runs"))
        finally:
            migrated.close()
        # R6: an old readonly database whose seat_runs table lacks override_reason still renders metrics,
        # with an empty Override cell.
        old2 = db.SCHEMA.split("CREATE TABLE IF NOT EXISTS seat_runs")[0]
        path2 = os.path.join(self.tmp.name, "old2.db")
        raw = sqlite3.connect(path2)
        raw.executescript(old2)
        raw.execute("CREATE TABLE seat_runs(id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL,"
                    " seat TEXT NOT NULL, model TEXT NOT NULL, project_id TEXT, command TEXT NOT NULL,"
                    " cwd TEXT NOT NULL, log TEXT NOT NULL, started_at REAL NOT NULL, ended_at REAL,"
                    " exit_code INTEGER, verdict TEXT, verdict_line TEXT)")
        raw.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                    "ended_at,exit_code,verdict,verdict_line) VALUES('r-0000000000d1','f12','plan','p','m','p1',"
                    "'claude','/w','/w/l.log',1000.0,1060.0,0,'ok','OK')")
        raw.commit()
        raw.execute("PRAGMA user_version=2")  # a version-2 ledger whose seat_runs table predates override_reason
        raw.close()
        ro2 = db.connect(path2, readonly=True)  # version 2 reads; the missing column is handled by _col
        self.addCleanup(ro2.close)
        rc, text = seat_runs.report_text(ro2, "f12")
        self.assertEqual(rc, 0)
        self.assertIn("| r-0000000000d1 | plan | p | m |", text)
        self.assertIn("| ok | OK |  |", text)
        # cr-1 finding 3: only "no such table" means "no rows"; any other OperationalError is raised
        class Locked:
            def execute(self, *a, **k):
                raise sqlite3.OperationalError("database is locked")
        with self.assertRaises(sqlite3.OperationalError):
            seat_runs.report_data(Locked(), "f12")
        # a pre-migration read-only ledger that has no seat_runs table yet is the one "no rows" case
        class NoTable:
            def execute(self, *a, **k):
                raise sqlite3.OperationalError("no such table: seat_runs")
        self.assertEqual(seat_runs.report_data(NoTable(), "f12")["rows"], [])
        self.assertEqual(seat_runs.report_text(NoTable(), "f12"), (1, "slice f12: no seat runs"))
        # PX8 Task 1: a kind-less read-only ledger renders historical metrics without migrating.
        with self.subTest(px8_kind_absent_readonly=True):
            path3 = os.path.join(self.tmp.name, "old3.db")
            raw = sqlite3.connect(path3, isolation_level=None)
            raw.executescript(db.SCHEMA.split("CREATE TABLE IF NOT EXISTS seat_runs")[0])
            raw.execute("CREATE TABLE seat_runs(id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL,"
                        " seat TEXT NOT NULL, model TEXT NOT NULL, project_id TEXT, command TEXT NOT NULL,"
                        " cwd TEXT NOT NULL, log TEXT NOT NULL, started_at REAL NOT NULL, ended_at REAL,"
                        " exit_code INTEGER, verdict TEXT, verdict_line TEXT)")
            raw.execute("INSERT INTO seat_runs VALUES('r-0000000000e1','f12','plan','p','m','p1','claude',"
                        "'/w','/w/l.log',1000.0,1060.0,0,'ok','OK')")
            raw.execute("PRAGMA user_version=2")
            raw.close()
            ro3 = db.connect(path3, readonly=True)
            try:
                self.assertIs(seat_runs._has_kind(ro3), False)
                rc3, text3 = seat_runs.report_text(ro3, "f12")
                self.assertEqual(rc3, 0)
                self.assertIn("| r-0000000000e1 | plan | p | m |", text3)
            finally:
                ro3.close()

        # PX8 Task 8 (§11): the exact predicate and both call forms. These are the changed-boundary carriers
        # for the alias/default distinction the readers rely on: the default form, the aliased form, and the
        # kind-less fallback (which must be the literal `1`, never the aliased predicate).
        with self.subTest(px8_predicate_exact_forms=True):
            self.assertEqual(seat_runs.executed_predicate(), "(kind IS NULL OR kind='seat')")
            self.assertEqual(seat_runs.executed_predicate("r"), "(r.kind IS NULL OR r.kind='seat')")
            self.assertEqual(seat_runs.executed_predicate("seat_runs"),
                             "(seat_runs.kind IS NULL OR seat_runs.kind='seat')")
            self.assertEqual(seat_runs._executed(self.conn), "(kind IS NULL OR kind='seat')")
            self.assertEqual(seat_runs._executed(self.conn, "seat_runs"),
                             "(seat_runs.kind IS NULL OR seat_runs.kind='seat')")
            self.assertNotEqual(seat_runs.executed_predicate(), seat_runs.executed_predicate("seat_runs"))
            path4 = os.path.join(self.tmp.name, "old4.db")
            raw = sqlite3.connect(path4, isolation_level=None)
            raw.executescript(db.SCHEMA.split("CREATE TABLE IF NOT EXISTS seat_runs")[0])
            raw.execute("CREATE TABLE seat_runs(id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL,"
                        " seat TEXT NOT NULL, model TEXT NOT NULL, project_id TEXT, command TEXT NOT NULL,"
                        " cwd TEXT NOT NULL, log TEXT NOT NULL, started_at REAL NOT NULL)")
            raw.execute("PRAGMA user_version=2")
            raw.close()
            legacy = db.connect(path4, readonly=True)
            try:
                self.assertEqual(seat_runs._executed(legacy), "1")
                self.assertEqual(seat_runs._executed(legacy, "seat_runs"), "1")
            finally:
                legacy.close()

    def test_s07_cell_rules(self):
        add_run(self.conn, "r-0000000000a1", "qa", "qa", "glm", "p1", 0, 60, 0, "ok", "a|" + "b" * 118, slice="s7")
        add_run(self.conn, "r-0000000000a2", "qa", "qa", "glm", "p1", 120, None, slice="s7")
        text = seat_runs.report_text(self.conn, "s7")[1]
        add_run(self.conn, "r-0000000000a9", "qa", "qa", "glm", "p1", 180, 240, 0, "ok", "OK", slice="s7", override="a|" + "b" * 118)
        text = seat_runs.report_text(self.conn, "s7")[1]
        self.assertIn("a\\|" + "b" * 118, text)
        self.assertIn("| ok | a\\|" + "b" * 78 + " |", text)
        verdict_cell = [ln for ln in text.splitlines() if ln.startswith("| r-0000000000a1 ")][0].split(" | ")
        self.assertEqual(verdict_cell[9], "a\\|" + "b" * 78)  # 80 source chars ("a|" + 78 b's), `|` escaped
        self.assertIn("| — | — | — | open |  |", text)
        add_run(self.conn, "r-0000000000a3", "qa", "sa", "mz", "p1", 0, 60, 0, "ok", "OK", slice="s7b")
        add_run(self.conn, "r-0000000000a4", "qa", "sb", "my", "p1", 120, 180, 0, "ok", "OK", slice="s7b")
        text = seat_runs.report_text(self.conn, "s7b")[1]
        self.assertLess(text.index("| qa | sa | mz | 1 |"), text.index("| qa | sb | my | 1 |"))  # seat order, not model order

    def test_s08_only_open_runs(self):
        add_run(self.conn, "r-0000000000b1", "plan", "p", "m", "p1", 0, None, slice="s8")
        add_run(self.conn, "r-0000000000b2", "plan", "p", "m", "p1", 60, None, slice="s8")
        add_run(self.conn, "r-0000000000b3", "first-pass", "p", "m", "p1", 120, None, slice="s8")
        text = seat_runs.report_text(self.conn, "s8")[1]
        self.assertIn("Runs: 3 (open: 3). Projects: 1. First start: 2023-11-14 22:00. Last end: —. Wall: — min.", text)
        self.assertIn("\n| plan | 2 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 2 |\n", text)
        self.assertIn("\n| first-pass | 1 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 1 |\n", text)
        self.assertIn("\n| total | 3 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 3 |\n", text)
        self.assertIn("\n| spec | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |\n", text)
        self.assertIn("| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line | Override |", text)
        add_run(self.conn, "r-0000000000c1", "qa", "p", "m", "p1", 0, None, slice="s8b")
        add_run(self.conn, "r-0000000000c2", "qa", "p", "m", "p1", 60, 180, 0, "ok", "OK", slice="s8b")
        text = seat_runs.report_text(self.conn, "s8b")[1]
        self.assertIn("\n| qa | 2 | 2.0 | 2.0 | 1 | 0 | 0 | 0 | 0 | 1 |\n", text)
        self.assertIn("\n| total | 2 | 2.0 | 3.0 | 1 | 0 | 0 | 0 | 0 | 1 |\n", text)  # total wall starts at the open run
        # §3.7/§3.12 `runs=<n>`: this project's open addressed rows inside the 24-hour window only.
        window = seat_runs.RUN_WINDOW
        for rid, start, address, project, end in (
                ("r-0000000000e1", 0, "dev@p1", "p1", None),
                ("r-0000000000e2", 100, "dev@p1", "p1", None),
                ("r-0000000000e3", 0, "qa@p1", "p1", None),
                ("r-0000000000e4", 0, "dev@p2", "p2", None),
                ("r-0000000000e5", 0, "dev@p1", None, None),
                ("r-0000000000e6", -window - 10, "dev@p1", "p1", None),
                ("r-0000000000e7", -window - 20, "dev@p1", "p1", None),
                ("r-0000000000e8", 0, "dev@p1", "p1", T0 + 60)):
            self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                              "started_at,ended_at,seat_address) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)",
                              (rid, "s8c", "qa", "p", "m", project, "c", "/w", "/w/l", T0 + start, end, address))
        now = T0 + 200
        self.assertEqual(seat_runs.open_run_counts(self.conn, "p1", now), {"dev@p1": 2, "qa@p1": 1})
        self.assertEqual(seat_runs.open_run_counts(self.conn, "p2", now), {"dev@p2": 1})
        self.assertEqual(seat_runs.stale_open_runs(self.conn, now),
                         [{"id": "r-0000000000e7", "project_id": "p1", "seat_address": "dev@p1",
                           "started_at": T0 - window - 20},
                          {"id": "r-0000000000e6", "project_id": "p1", "seat_address": "dev@p1",
                           "started_at": T0 - window - 10}])

    @staticmethod
    def metrics(slice):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = anjir.main(["metrics", slice])
        return rc, out.getvalue(), err.getvalue()

    def test_s15_metrics_command(self):
        # stderr is never compared with "": under python3 3.14 the full suite lets GC emit unrelated ResourceWarning
        # text (unclosed HTTP responses left by tests/test_api.py) into an open capture window (observed dry-3).
        self.fixture()
        rc, out, err = self.metrics("f12")
        self.assertEqual((rc, out), (0, EXPECTED + "\n"))
        self.assertNotIn("anjir:", err)
        rc, out, err = self.metrics("Bad")
        self.assertEqual((rc, out), (2, ""))
        self.assertIn("anjir: metrics: invalid slice Bad\n", err)
        rc, out, err = self.metrics("f99")
        self.assertEqual((rc, out), (1, "slice f99: no seat runs\n"))
        self.assertNotIn("slice f99", err)
        # PX8 Task 1: metrics groups only executed seats; refusal and PM rows never reach PHASES.
        with self.subTest(px8_kind_filtering=True):
            for rid, kind, slice, phase, seat in (("r-f12-ref", "refusal", "f12", "develop", "dev"),
                                                  ("r-f12-pm", "pm-session", "", "", "pm")):
                self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                                  "started_at,ended_at,seat_address,kind) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)",
                                  (rid, slice, phase, seat, "m", "p1", "claude", "/w", "/w/x.log",
                                   T0, T0 + 1, None, kind))
            rc, out, err = self.metrics("f12")
            self.assertEqual((rc, out), (0, EXPECTED + "\n"))
            self.assertNotIn("r-f12-ref", out)
            self.assertEqual(seat_runs.report_data(self.conn, "")["rows"], [])
            self.assertEqual(seat_runs.report_text(self.conn, ""), (2, "anjir: metrics: invalid slice "))
