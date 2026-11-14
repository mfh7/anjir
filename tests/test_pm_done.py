"""PM-DONE: `anjir pm done` writes the seat handoff, then releases the `project-manager` occupancy (AC1-AC6)."""
import contextlib
import io
import json
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile
from unittest import mock

from support import Base, Fake
import anjir
import anjirlib.core.adapters as adapters_module
import anjirlib.core.db as db
import anjirlib.core.handoffs as handoffs
import anjirlib.core.occupancy as occupancy
import anjirlib.core.pm_done as pm_done
import anjirlib.core.pm_start as pm_start
import anjirlib.core.seat_sandbox as seat_sandbox
from anjirlib.core.errors import AnjirError

GIT_ENV = {
    "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_SYSTEM": os.devnull, "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
}
IDENT = ("CODEX_THREAD_ID", "CLAUDE_CODE_SESSION_ID", "PI_SESSION_ID")
PM = "project-manager"
KEY = "seat:project-manager@alphaid"


class PmDoneTest(Base):
    def setUp(self):
        super().setUp()
        self.root = os.path.realpath(tempfile.mkdtemp(dir=os.environ["TMPDIR"]))
        self.addCleanup(shutil.rmtree, self.root, True)
        self.base = os.path.join(self.root, "wt-base")
        p = mock.patch.object(pm_start, "_worktrees_base", return_value=self.base)
        p.start()
        self.addCleanup(p.stop)
        self.fake = Fake()
        p = mock.patch.dict(adapters_module.ADAPTERS, {"claude": self.fake})
        p.start()
        self.addCleanup(p.stop)
        self.repo = self.make_repo("alpha", "alphaid")
        self.other_repo = self.make_repo("beta", "betaid")

    def make_repo(self, name, project_id):
        path = os.path.join(self.root, name)
        os.makedirs(os.path.join(path, ".anjir"))
        with open(os.path.join(path, ".anjir", "project.toml"), "w", encoding="utf-8") as handle:
            handle.write(f'schema=1\nid="{project_id}"\n')
        env = {**os.environ, **GIT_ENV}
        for args in (("init", "-q"), ("add", "-A"), ("commit", "-q", "-m", "root")):
            subprocess.run(["git", "-C", path, *args], check=True, capture_output=True, timeout=20, env=env)
        return path

    # -- drivers ----------------------------------------------------------------------------------------
    def cli(self, argv, sid="sid1", body="", cwd=None, env=None):
        e = {k: v for k, v in os.environ.items() if k not in IDENT}
        if sid is not None:
            e["CLAUDE_CODE_SESSION_ID"] = sid
        e.update(env or {})
        out, err = io.StringIO(), io.StringIO()
        with mock.patch.dict(os.environ, e, clear=True), mock.patch.object(sys, "stdin", io.StringIO(body)), \
                contextlib.chdir(cwd or self.repo), contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = anjir.main(argv)
        return code, out.getvalue(), err.getvalue()

    def register(self, sid, seat=None, cwd=None):
        code, out, err = self.cli(["register", *(["--name", seat] if seat else [])], sid=sid, cwd=cwd)
        self.assertEqual(code, 0, err)
        return out

    def done(self, title="end of day", body="notes for the next PM", **kw):
        return self.cli(["pm", "done", "--title", title], body=body, **kw)

    def q(self, sql, *args):
        return self.conn.execute(sql, args).fetchall()

    def tables(self):
        return [[tuple(r) for r in self.q(f"SELECT * FROM {t} ORDER BY rowid")]
                for t in ("handoffs", "occupancies", "events")]

    def pm_row(self, sid="sid1"):
        return self.q("SELECT * FROM occupancies WHERE native_id=? AND seat=? ORDER BY rowid DESC", sid, PM)[0]

    def open_handoffs(self):
        return self.q("SELECT * FROM handoffs WHERE state='open'")

    # -- AC1: usage and limits --------------------------------------------------------------------------
    def test_ac1_usage_and_limit_failures_exit_2_and_write_nothing(self):
        self.register("sid1", PM)
        before = self.tables()
        cases = [
            self.cli(["pm", "done"], body="b"),
            self.cli(["pm", "done", "--title", "x" * 81], body="b"),
            self.cli(["pm", "done", "--title", ""], body="b"),
            self.cli(["pm", "done", "--title", "t"], body="   "),
            self.cli(["pm", "done", "--title", "t"], body="x" * 8001),
            self.cli(["pm", "done", "--title", "t", "--harness", "claude"], body="b"),
            self.cli(["pm", "done", "--title", "t", "--model", "m"], body="b"),
            self.cli(["pm", "done", "--title", "t", "--", "foo"], body="b"),
            self.cli(["pm", "start", "--title", "t"], body="b"),
        ]
        for i, (code, out, err) in enumerate(cases):
            self.assertEqual((i, code, out), (i, 2, ""), err)
            self.assertEqual(len(err.strip().splitlines()), 1, err)
        self.assertEqual(self.tables(), before)

    # -- AC2: authority ---------------------------------------------------------------------------------
    def test_ac2_refusals_exit_2_and_write_nothing(self):
        self.register("sid1", PM)
        self.register("sid2")  # a session with no occupancy
        self.register("sid3", "code-writer")  # a session holding another seat
        self.register("sid4", PM, cwd=self.other_repo)  # holds project-manager in another project
        plain = os.path.join(self.root, "plain")
        os.makedirs(plain)
        before = self.tables()
        cases = {
            "no session": (self.done(sid=None), "no session id"),
            "no occupancy": (self.done(sid="sid2"), "held by another session"),
            "other seat": (self.done(sid="sid3"), "held by another session"),
            "other project": (self.done(sid="sid4"), "held by another session"),
            "outside a repo": (self.done(sid="sid1", cwd=plain), "inside a git repository"),
            "unregistered session": (self.done(sid="sid9"), "held by another session"),
        }
        for label, ((code, out, err), words) in cases.items():
            self.assertEqual((label, code, out), (label, 2, ""), err)
            self.assertIn(words, err, label)
            self.assertEqual(len(err.strip().splitlines()), 1, err)
        self.assertEqual(self.tables(), before)

    def test_ac2_no_holder_at_all_says_no_seat(self):
        self.register("sid2")
        code, out, err = self.done(sid="sid2")
        self.assertEqual((code, out), (2, ""))
        self.assertIn("holds no project-manager seat", err)
        self.assertEqual(self.open_handoffs(), [])

    # -- AC3: handoff keyed by the seat, delivered on the next register ---------------------------------
    def test_ac3_handoff_is_seat_keyed_supersedes_and_next_register_delivers_it(self):
        self.register("sid1", PM)
        old, _, _ = handoffs.write_handoff(self.conn, "claude", "other", "someone", self.repo, "old", "old body",
                                           key=KEY)
        code, out, err = self.done(title="end of day", body="notes for the next PM")
        self.assertEqual((code, err), (0, ""))
        (new,) = self.open_handoffs()
        self.assertIn(new["key"], handoffs._key_variants(KEY))
        self.assertEqual((new["title"], new["body"], new["project_id"]), ("end of day", "notes for the next PM",
                                                                           "alphaid"))
        self.assertEqual(self.q("SELECT state FROM handoffs WHERE id=?", old)[0][0], "superseded")
        out2 = self.register("sid2", PM)
        self.assertIn(f"handoff {new['id']} for seat project-manager@alphaid delivered", out2)
        self.assertEqual(self.q("SELECT state FROM handoffs WHERE id=?", new["id"])[0][0], "claimed")
        self.assertTrue(any("notes for the next PM" in text for _, text in self.fake.sent))

    # -- AC4: release -----------------------------------------------------------------------------------
    def test_ac4_release_ends_only_the_pm_occupancy_and_frees_the_seat(self):
        self.register("sid1", PM)
        pm = self.pm_row()
        with anjir.tx(self.conn):  # a second active occupancy of the same runtime in another project
            extra = occupancy._start_occupancy(self.conn, anjir.get_session(self.conn, self.q(
                "SELECT name FROM sessions WHERE native_id='sid1'")[0][0]), "code-writer", "otherid", None, None,
                "register", "hash")
        code, out, err = self.done()
        self.assertEqual((code, err), (0, ""))
        row = self.q("SELECT * FROM occupancies WHERE id=?", pm["id"])[0]
        self.assertEqual((row["state"], row["ended_reason"]), ("ended", "released"))
        self.assertEqual(self.q("SELECT state FROM occupancies WHERE id=?", extra)[0][0], "active")
        self.assertEqual(self.q("SELECT COUNT(*) FROM occupancies WHERE native_id='sid1' AND seat=? AND"
                                " project_id='alphaid' AND state='active'", PM)[0][0], 0)
        ended = [r for r in self.q("SELECT detail FROM events WHERE kind='occupancy_ended'") if pm["id"] in r[0]]
        self.assertEqual(len(ended), 1)
        self.assertIn('"reason": "released"', ended[0][0])
        self.register("sid2", PM)  # no live-holder refusal
        self.assertEqual(self.pm_row("sid2")["state"], "active")

    # -- AC8: the key comes from the released occupancy -------------------------------------------------
    def test_ac8_handoff_key_is_the_pm_key_when_the_caller_holds_another_seat_too(self):
        self.register("sid1", PM)
        with anjir.tx(self.conn):
            occupancy._start_occupancy(self.conn, anjir.get_session(self.conn, self.q(
                "SELECT name FROM sessions WHERE native_id='sid1'")[0][0]), "code-writer", "otherid", None, None,
                "register", "hash")
        code, out, err = self.done()
        self.assertEqual((code, err), (0, ""))
        (hand,) = self.open_handoffs()
        self.assertIn(hand["key"], handoffs._key_variants(KEY))
        self.assertIn("for seat project-manager@alphaid", out)
        out2 = self.register("sid2", PM)  # the next PM receives it
        self.assertIn(f"handoff {hand['id']} for seat project-manager@alphaid delivered", out2)

    # -- AC5: a failed release after the handoff commit ------------------------------------------------
    def test_ac5_sqlite_error_on_release_exit_1_names_the_handoff_and_a_rerun_recovers(self):
        self.register("sid1", PM)
        with mock.patch.object(occupancy, "release_occupancy",
                               side_effect=sqlite3.OperationalError("database is locked")):
            code, out, err = self.done(body="first")
        self.assertEqual((code, out), (1, ""))
        (first,) = self.open_handoffs()
        self.assertIn(first["id"], err)
        self.assertIn("database is locked", err)
        self.assertNotIn("Traceback", err)
        self.assertEqual(len(err.strip().splitlines()), 1, err)
        self.assertEqual(self.pm_row()["state"], "active")
        code, out, err = self.done(body="second")
        self.assertEqual((code, err), (0, ""))
        (second,) = self.open_handoffs()
        self.assertNotEqual(second["id"], first["id"])
        self.assertEqual(second["body"], "second")
        self.assertIn(second["key"], handoffs._key_variants(KEY))
        self.assertEqual(self.q("SELECT state FROM handoffs WHERE id=?", first["id"])[0][0], "superseded")
        self.assertEqual(self.pm_row()["state"], "ended")

    def test_ac5_sqlite_error_before_the_handoff_exit_1_writes_nothing(self):
        self.register("sid1", PM)
        before = self.tables()
        with mock.patch.object(handoffs, "write_handoff", side_effect=sqlite3.OperationalError("disk I/O error")):
            code, out, err = self.done()
        self.assertEqual((code, out), (1, ""))
        self.assertIn("disk I/O error", err)
        self.assertNotIn("Traceback", err)
        self.assertEqual(self.tables(), before)

    def test_ac5_row_already_ended_between_check_and_release_is_a_failure(self):
        self.register("sid1", PM)
        real = occupancy.release_occupancy
        pm = self.pm_row()

        def ended_meanwhile(conn, occ, reason="released"):
            conn.execute("UPDATE occupancies SET state='ended', ended_reason='rebound' WHERE id=?", (occ["id"],))
            return real(conn, occ, reason)

        with mock.patch.object(occupancy, "release_occupancy", side_effect=ended_meanwhile):
            code, out, err = self.done()
        self.assertEqual((code, out), (1, ""))
        (hand,) = self.open_handoffs()
        self.assertIn(hand["id"], err)
        self.assertIn("already ended", err)
        self.assertIn("next holder's register", err)
        self.assertNotIn("run pm done again", err)
        self.assertNotIn("Traceback", err)
        self.assertEqual(len(err.strip().splitlines()), 1, err)
        ended = [r for r in self.q("SELECT detail FROM events WHERE kind='occupancy_ended'") if pm["id"] in r[0]]
        self.assertEqual(ended, [])  # rowcount 0 writes no second event

    def test_release_occupancy_reports_rowcount(self):
        self.register("sid1", PM)
        pm = self.pm_row()
        self.assertTrue(occupancy.release_occupancy(self.conn, pm))
        self.assertFalse(occupancy.release_occupancy(self.conn, pm))
        self.assertEqual(len(self.q("SELECT id FROM events WHERE kind='occupancy_ended' AND detail LIKE ?",
                                    f"%{pm['id']}%")), 1)

    # -- AC6: output and side effects -------------------------------------------------------------------
    def test_ac6_output_is_the_two_lines_and_nothing_else_changes(self):
        self.register("sid1", PM)
        os.makedirs(self.base)
        os.makedirs(os.path.join(self.base, "alpha"))
        state = pm_start.state_path()
        with open(state, "w", encoding="utf-8") as handle:
            handle.write('{"schema": 1, "projects": {}}')
        config_db = os.path.join(os.path.dirname(self.db), "config.db")

        def snapshot():
            data = {}
            for path in (state, config_db):
                if os.path.exists(path):
                    with open(path, "rb") as handle:
                        data[path] = handle.read()
            return data, sorted(os.listdir(self.base)), sorted(os.listdir(os.path.join(self.base, "alpha")))

        before = snapshot()
        code, out, err = self.done()
        self.assertEqual((code, err), (0, ""))
        (hand,) = self.open_handoffs()
        self.assertEqual(out.splitlines(), [f"handoff {hand['id']} saved for seat project-manager@alphaid",
                                            "seat project-manager@alphaid released; close this session when ready"])
        self.assertEqual(snapshot(), before)

    # -- exact refusal and failure texts, argument passing, error mapping, connection close ---------------
    def run_direct(self, ident, cwd=None, env=None, connect=None, title="t", body="b"):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = pm_done.run(title=title, body=body, caller_ident=ident, cwd=cwd, env=env, connect=connect)
        return code, out.getvalue()

    def session_name(self, sid):
        return self.q("SELECT name FROM sessions WHERE native_id=?", sid)[0][0]

    def test_refusal_lines_are_exact(self):
        self.register("sid1", PM)
        self.register("sid2")
        self.register("sid3", cwd=self.other_repo)
        plain = os.path.join(self.root, "plain")
        os.makedirs(plain)
        self.assertEqual(self.done(sid="sid2")[1:], (
            "", "anjir: pm done: the project-manager seat of project alphaid is held by another session\n"))
        self.assertEqual(self.done(sid="sid3", cwd=self.other_repo)[1:], (
            "", "anjir: pm done: this session holds no project-manager seat in project betaid\n"))
        self.assertEqual(self.done(sid=None)[1:], (
            "", "anjir: pm done: run it inside a Claude Code, Codex or Pi session (no session id in the"
                " environment)\n"))
        self.assertEqual(self.done(sid="sid1", cwd=plain)[1:], (
            "", "anjir: pm done: run it from inside a git repository\n"))

    def test_refuse_tells_the_holder_from_another_session(self):
        self.register("sid1", PM)
        self.assertEqual(pm_done._refuse(self.conn, "claude", "sid1", "alphaid"),
                         "pm done: this session holds no project-manager seat in project alphaid")
        self.assertEqual(pm_done._refuse(self.conn, "claude", "sid2", "alphaid"),
                         "pm done: the project-manager seat of project alphaid is held by another session")
        self.assertEqual(pm_done._refuse(self.conn, "codex", "sid1", "alphaid"),
                         "pm done: the project-manager seat of project alphaid is held by another session")

    def test_no_project_identity_exit_2_with_the_root_named(self):
        root = seat_sandbox.git_root(self.repo)
        with mock.patch.object(pm_done.sessions, "project_id", return_value=None):
            with self.assertRaises(AnjirError) as caught:
                self.run_direct(lambda conn, env: self.fail("not reached"), cwd=self.repo)
        self.assertEqual(caught.exception.code, 2)
        self.assertEqual(str(caught.exception), f"pm done: project root {root} has no project identity")

    def test_run_uses_the_given_cwd_and_env_and_the_callers_identity(self):
        self.register("sid1", PM)
        name = self.session_name("sid1")
        self.assertNotEqual(name, "sid1")
        env = {"MARK": "x"}
        seen = []

        def ident(conn, got_env):
            seen.append(got_env)
            return name, "claude", "sid1"

        with contextlib.chdir(self.root):  # not a repository: only the explicit cwd leads to the project
            code, out = self.run_direct(ident, cwd=self.repo, env=env)
        self.assertEqual(code, 0)
        self.assertEqual(len(seen), 1)
        self.assertIs(seen[0], env)
        (hand,) = self.open_handoffs()
        self.assertEqual((hand["author_harness"], hand["author_native"], hand["author_name"], hand["cwd"]),
                         ("claude", "sid1", name, self.repo))
        self.assertEqual(hand["project_id"], "alphaid")

    def test_an_unnamed_caller_gets_the_auto_name(self):
        self.register("sid1", PM)
        code, out = self.run_direct(lambda conn, env: ("sid1", "claude", "sid1"), cwd=self.repo)
        self.assertEqual(code, 0)
        (hand,) = self.open_handoffs()
        self.assertEqual(hand["author_name"], handoffs._auto_name("claude", "sid1"))
        self.assertEqual(hand["author_name"], "claude-sid1")

    def test_failure_lines_are_exact(self):
        self.register("sid1", PM)
        with mock.patch.object(handoffs, "write_handoff", side_effect=sqlite3.OperationalError("disk I/O error")):
            code, out, err = self.done()
        self.assertEqual((code, out, err), (1, "", "anjir: pm done: disk I/O error; nothing was written\n"))
        with mock.patch.object(occupancy, "release_occupancy",
                               side_effect=sqlite3.OperationalError("database is locked")):
            code, out, err = self.done(body="first")
        (first,) = self.open_handoffs()
        self.assertEqual((code, out, err), (1, "", f"anjir: pm done: handoff {first['id']} saved but the seat was"
                                                    " not released: database is locked; run pm done again to write"
                                                    " a new handoff and retry the release\n"))
        real = occupancy.release_occupancy

        def ended_meanwhile(conn, occ, reason="released"):
            conn.execute("UPDATE occupancies SET state='ended', ended_reason='rebound' WHERE id=?", (occ["id"],))
            return real(conn, occ, reason)

        with mock.patch.object(occupancy, "release_occupancy", side_effect=ended_meanwhile):
            code, out, err = self.done(body="second")
        (second,) = self.open_handoffs()
        self.assertEqual((code, out, err), (1, "", f"anjir: pm done: handoff {second['id']} saved, but the"
                                                    " project-manager seat was already ended before this command"
                                                    " released it; the handoff waits for the next holder's"
                                                    " register\n"))

    def test_connect_failure_is_exit_1_nothing_written(self):
        def refuse():
            raise sqlite3.OperationalError("unable to open database file")

        with self.assertRaises(AnjirError) as caught:
            self.run_direct(lambda conn, env: self.fail("not reached"), cwd=self.repo, connect=refuse)
        self.assertEqual(caught.exception.code, 1)
        self.assertEqual(str(caught.exception), "pm done: unable to open database file; nothing was written")

    def test_an_anjir_error_after_the_handoff_keeps_its_own_code_and_text(self):
        self.register("sid1", PM)
        with mock.patch.object(occupancy, "release_occupancy", side_effect=AnjirError("boom", 2)):
            self.assertEqual(self.done(), (2, "", "anjir: boom\n"))
        self.assertEqual(len(self.open_handoffs()), 1)  # the handoff was committed before the failure
        with mock.patch.object(handoffs, "write_handoff", side_effect=AnjirError("odd", 1)):
            self.assertEqual(self.done(), (1, "", "anjir: odd\n"))

    def test_the_connection_is_closed_after_the_run(self):
        self.register("sid1", PM)
        name = self.session_name("sid1")
        opened = []

        def connect():
            conn = db.connect()
            self.addCleanup(conn.close)
            opened.append(conn)
            return conn

        code, out = self.run_direct(lambda conn, env: (name, "claude", "sid1"), cwd=self.repo, connect=connect)
        self.assertEqual(code, 0)
        self.assertEqual(len(opened), 1)
        with self.assertRaises(sqlite3.ProgrammingError):
            opened[0].execute("SELECT 1")

    def test_release_occupancy_defaults_to_the_reason_released(self):
        self.register("sid1", PM)
        pm = self.pm_row()
        self.assertTrue(occupancy.release_occupancy(self.conn, pm))
        row = self.q("SELECT state, ended_reason FROM occupancies WHERE id=?", pm["id"])[0]
        self.assertEqual((row["state"], row["ended_reason"]), ("ended", "released"))
        (detail,) = [r[0] for r in self.q("SELECT detail FROM events WHERE kind='occupancy_ended'") if pm["id"] in r[0]]
        self.assertEqual(json.loads(detail), {"id": pm["id"], "reason": "released"})
