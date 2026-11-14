"""SO Task 4: project identity, origin safety and identity error paths (AC22-AC25).

The Git matrix (t11) is the explicit G1 verification: it executes every §3.4 command
(`rev-parse`, `ls-files --error-unmatch`, linked-worktree/common-dir, root commits) in real
disposable repositories. Fixtures never depend on the user's global Git configuration: identity
and config isolation are passed explicitly to every command.
"""
import ast
import builtins
import contextlib
import glob
import inspect
import io
import json
import os
import subprocess
import time
import uuid
from unittest import mock

from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
import anjir
import sqlite3
import sys
import anjirlib.core.adapters as adapters_module
import anjirlib.core.config as config
import anjirlib.core.db as db
import anjirlib.core.handover as core_handover
import anjirlib.core.handoffs as handoffs
import anjirlib.core.protocol as protocol
import anjirlib.core.roster as core_roster
import anjirlib.core.seat_recorder as seat_recorder
import anjirlib.core.seat_runs as seat_runs
import anjirlib.core.sessions as sessions
import anjirlib.core.views as views
import anjirlib.core.occupancy as occupancy
import anjirlib.core.identity as identity
import anjirlib.core.outbox as outbox
import anjirlib.cli.main as cli_main
import anjirlib.api.ops_send as ops_send
from anjirlib.core.errors import AnjirError

# Global Git configuration is never consulted; identity is supplied explicitly.
GIT_ENV = {
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_SYSTEM": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_AUTHOR_NAME": "t",
    "GIT_AUTHOR_EMAIL": "t@t",
    "GIT_COMMITTER_NAME": "t",
    "GIT_COMMITTER_EMAIL": "t@t",
}


class GitBase(Base):
    """One temporary ledger plus disposable Git fixtures under the default system temp directory."""

    def setUp(self):
        super().setUp()
        env = mock.patch.dict(os.environ, {**GIT_ENV, "GIT_CEILING_DIRECTORIES": self.tmp.name})
        env.start()
        self.addCleanup(env.stop)

    def git(self, repo, *args, check=True):
        return subprocess.run(["git", "-C", repo, *args], capture_output=True, text=True, check=check,
                              env=dict(os.environ))

    def init_repo(self, name="repo"):
        repo = os.path.join(self.tmp.name, name)
        os.makedirs(repo)
        self.git(repo, "init", "-q")
        self.git(repo, "commit", "-q", "--allow-empty", "-m", "root")
        return repo

    def write_project(self, repo, text, sub=".anjir"):
        directory = os.path.join(repo, sub)
        os.makedirs(directory, exist_ok=True)
        path = os.path.join(directory, "project.toml")
        with open(path, "w") as f:
            f.write(text)
        return path

    def commit_all(self, repo, message="file"):
        self.git(repo, "add", "-A")
        self.git(repo, "commit", "-q", "-m", message)

    def root_sha(self, repo):
        return self.git(repo, "rev-list", "--max-parents=0", "HEAD").stdout.strip()

    def events(self, kind):
        return [json.loads(r[0]) for r in self.conn.execute(
            "SELECT detail FROM events WHERE kind=? ORDER BY id", (kind,))]

    def resolve(self, repo):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            pid = sessions.resolve_project(self.conn, repo)
        return pid, out.getvalue(), err.getvalue()


class TestProjectIdentity(GitBase):
    def test_t11_project_git_matrix(self):
        # rule 3: root-commit fallback inside Git without a project file
        plain = self.init_repo("plain")
        self.assertEqual(sessions.project_id(plain), self.root_sha(plain))
        # rule 4: non-Git with no file is no project
        outside = os.path.join(self.tmp.name, "outside")
        os.makedirs(outside)
        self.assertIsNone(sessions.project_id(outside))
        # rule 4: non-Git project file counts in cwd itself
        solo = self.write_project(outside, 'schema=1\nid="solo"\n')
        self.assertEqual(sessions.project_id(outside), "solo")
        self.write_project(outside, 'schema=2\nid="solo"\n')
        with self.assertRaises(AnjirError) as caught:
            sessions.project_id(outside)
        self.assertEqual(caught.exception.code, 2)
        self.assertIn("schema", str(caught.exception))
        self.assertIn(solo, str(caught.exception))
        self.write_project(outside, 'schema=1\nid="solo"\n')

        # rule 1: a clone shares the tracked file
        main = self.init_repo("main")
        self.write_project(main, 'schema=1\nid="proj"\n')
        self.commit_all(main)
        clone = os.path.join(self.tmp.name, "clone")
        self.git(self.tmp.name, "clone", "-q", main, clone)
        self.assertEqual(sessions.project_id(clone), "proj")

        # rule 2: a linked worktree whose branch predates the file uses the main checkout
        root = self.root_sha(main)
        self.git(main, "branch", "slice", root)
        wt = os.path.join(self.tmp.name, "wt")
        self.git(main, "worktree", "add", "-q", wt, "slice")
        self.assertFalse(os.path.exists(os.path.join(wt, ".anjir", "project.toml")))
        self.assertEqual(sessions.project_id(wt), "proj")

        # ceiling (b): a worktree branch carrying its own id is a different project
        self.git(main, "branch", "divergent", root)
        wt2 = os.path.join(self.tmp.name, "wt2")
        self.git(main, "worktree", "add", "-q", wt2, "divergent")
        self.write_project(wt2, 'schema=1\nid="other"\n')
        self.commit_all(wt2)
        self.assertEqual(sessions.project_id(wt2), "other")

        # rule 1: a monorepo resolves the nearest tracked file
        mono = self.init_repo("mono")
        self.write_project(mono, 'schema=1\nid="root"\n')
        self.write_project(mono, 'schema=1\nid="sub"\n', sub="sub/.anjir")
        self.commit_all(mono)
        deep = os.path.join(mono, "sub", "deep")
        os.makedirs(deep)
        self.assertEqual(sessions.project_id(deep), "sub")
        self.assertEqual(sessions.project_id(mono), "root")

        # rule 1: an untracked file is refused, a staged one counts
        untracked = self.init_repo("untracked")
        path = self.write_project(untracked, 'schema=1\nid="uu"\n')
        with self.assertRaises(AnjirError) as caught:
            sessions.project_id(untracked)
        self.assertEqual(caught.exception.code, 2)
        self.assertIn("not in the git index", str(caught.exception))
        self.assertIn(os.path.realpath(path), str(caught.exception))
        self.git(untracked, "add", "-A")
        self.assertEqual(sessions.project_id(untracked), "uu")

        # malformed project files are refused by key
        bad = self.init_repo("malformed")
        for text, key in (('schema=2\nid="ok"\n', "schema"), ('schema=true\nid="ok"\n', "schema"),
                          ('id="ok"\n', "schema"), ('schema=1\nname="ok"\n', "id"),
                          ('schema=1\nid="Bad"\n', "id"), ('schema=1\nid="ok"\nextra=1\n', "extra"),
                          ('schema=1\nid="ok"\nseats="x"\n', "seats")):
            with self.subTest(key=key, text=text):
                self.write_project(bad, text)
                self.commit_all(bad)
                with self.assertRaises(AnjirError) as caught:
                    sessions.project_id(bad)
                self.assertEqual(caught.exception.code, 2)
                self.assertIn(key, str(caught.exception))
                self.assertIn(os.path.join(os.path.realpath(bad), ".anjir", "project.toml"),
                              str(caught.exception))

        # pointer: an explicit file is stored, a root sha stores a null file, latest wins
        pointer = self.init_repo("pointer")
        ppath = self.write_project(pointer, 'schema=1\nid="ptr"\n')
        self.commit_all(pointer)
        self.assertEqual(sessions.resolve_project(self.conn, pointer), "ptr")
        row = self.conn.execute("SELECT file, seen_at FROM projects WHERE project_id='ptr'").fetchone()
        self.assertEqual(row["file"], os.path.realpath(ppath))
        self.assertIsNotNone(row["seen_at"])
        first_seen = row["seen_at"]
        clone2 = os.path.join(self.tmp.name, "clone2")
        self.git(self.tmp.name, "clone", "-q", pointer, clone2)
        self.assertEqual(sessions.resolve_project(self.conn, clone2), "ptr")
        row = self.conn.execute("SELECT file, seen_at FROM projects WHERE project_id='ptr'").fetchone()
        self.assertEqual(row["file"], os.path.realpath(os.path.join(clone2, ".anjir", "project.toml")))
        self.assertGreaterEqual(row["seen_at"], first_seen)
        rootrepo = self.init_repo("rootptr")
        self.assertEqual(sessions.resolve_project(self.conn, rootrepo), self.root_sha(rootrepo))
        row = self.conn.execute("SELECT file FROM projects WHERE project_id=?",
                                (self.root_sha(rootrepo),)).fetchone()
        self.assertIsNone(row["file"])

    def test_t12_origin_normalization(self):
        cases = [
            ("git@github.com:o/r.git", "github.com/o/r"),
            ("https://token@github.com/o/r", "github.com/o/r"),
            ("https://u:p@HOST:8443/o/r.git", "host:8443/o/r"),
            ("https://GitHub.com/o/r/", "github.com/o/r"),
            ("https://github.com/o/r.git/", "github.com/o/r"),
            ("ssh://git@github.com/o/r.git", "github.com/o/r"),
            ("HTTPS://GitHub.com/O/R", "github.com/O/R"),
            ("/abs/path", None),
            ("./rel", None),
            ("../rel", None),
            ("C:/x/y", None),
            ("file:///x/y", None),
            ("not a url", None),
            ("https://", None),
            ("git@:o/r", None),
            ("://x", None),
            ("", None),
            (None, None),
        ]
        for raw, want in cases:
            with self.subTest(raw=raw):
                self.assertEqual(sessions.normalize_origin(raw), want)
        for raw in ("https://token@github.com/o/r", "https://u:p@HOST:8443/o/r.git",
                    "git@github.com:o/r.git"):
            got = sessions.normalize_origin(raw) or ""
            self.assertNotIn("token", got)
            self.assertNotIn("u:p", got)
            self.assertNotIn("p@", got)

        # end to end: no credential substring reaches the ledger, an event or the output
        repo = self.init_repo("origin")
        self.write_project(repo, 'schema=1\nid="proj"\n')
        self.commit_all(repo)
        self.git(repo, "remote", "add", "origin", "git@github.com:o/r.git")
        _, _, err1 = self.resolve(repo)
        self.git(repo, "remote", "set-url", "origin", "https://token@github.com/o/r")
        _, _, err2 = self.resolve(repo)
        self.git(repo, "remote", "set-url", "origin", "https://u:p@HOST:8443/o/r.git")
        _, _, err3 = self.resolve(repo)
        stored = self.conn.execute("SELECT origin FROM projects WHERE project_id='proj'").fetchone()["origin"]
        self.assertEqual(stored, "github.com/o/r")  # first non-null is never overwritten
        events = "".join(r[0] for r in self.conn.execute("SELECT detail FROM events"))
        blob = err1 + err2 + err3 + stored + events
        for secret in ("token", "u:p", "p@HOST"):
            self.assertNotIn(secret, blob)

    def test_t13_origin_warning(self):
        repo = self.init_repo("warn")
        self.write_project(repo, 'schema=1\nid="proj"\n')
        self.commit_all(repo)
        self.git(repo, "remote", "add", "origin", "git@github.com:o/r.git")
        pid, _, err = self.resolve(repo)
        self.assertEqual(pid, "proj")
        self.assertEqual(err, "")
        self.assertEqual(self.events("project_origin_differs"), [])
        self.assertEqual(views.origin_pairs(self.conn), [])
        self.assertEqual(self.conn.execute(
            "SELECT origin FROM projects WHERE project_id='proj'").fetchone()["origin"], "github.com/o/r")

        self.git(repo, "remote", "set-url", "origin", "https://u:p@HOST:8443/o/r.git")
        _, _, err = self.resolve(repo)
        self.assertIn("anjir: project proj origin differs: github.com/o/r -> host:8443/o/r", err)
        pairs = views.origin_pairs(self.conn)
        self.assertEqual(pairs, [{"project_id": "proj", "stored_origin": "github.com/o/r",
                                  "new_origin": "host:8443/o/r"}])
        self.assertEqual(self.conn.execute(
            "SELECT origin FROM projects WHERE project_id='proj'").fetchone()["origin"], "github.com/o/r")

        # once per pair: a second resolve records and prints nothing new; doctor repeats the pair
        _, _, err = self.resolve(repo)
        self.assertEqual(err, "")
        self.assertEqual(len(self.events("project_origin_differs")), 1)
        self.assertEqual(views.origin_pairs(self.conn), pairs)
        self.assertEqual(views.origin_pairs(self.conn), pairs)

        # a root-commit id and an explicit id with no remote emit neither
        rootrepo = self.init_repo("rootwarn")
        self.git(rootrepo, "remote", "add", "origin", "git@github.com:x/y.git")
        self.resolve(rootrepo)
        norepo = self.init_repo("noremote")
        self.write_project(norepo, 'schema=1\nid="nore"\n')
        self.commit_all(norepo)
        self.resolve(norepo)
        self.assertEqual(views.origin_pairs(self.conn), pairs)
        self.assertEqual(len(self.events("project_origin_differs")), 1)

        # one id retains its stored origin until it is manually changed
        self.conn.execute("UPDATE projects SET origin='manual' WHERE project_id='proj'")
        self.git(repo, "remote", "set-url", "origin", "git@github.com:o/r.git")
        _, _, err = self.resolve(repo)
        self.assertIn("manual -> github.com/o/r", err)
        self.assertEqual(len(views.origin_pairs(self.conn)), 2)
        self.assertEqual(self.conn.execute(
            "SELECT origin FROM projects WHERE project_id='proj'").fetchone()["origin"], "manual")

    def test_t14_project_error_sites(self):
        repo = self.init_repo("bad")
        self.write_project(repo, 'schema=1\nid="ok"\n')  # present but not in the index
        self.conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id, last_model,"
                          " model_source, last_seen) VALUES('old','claude','old-nid',NULL,'/w','p',NULL,'t',1)")
        before = [tuple(r) for r in self.conn.execute("SELECT * FROM sessions ORDER BY name")]

        # every bind raises before any session/occupancy write
        with self.assertRaises(AnjirError) as caught:
            sessions.upsert_session(self.conn, "cc", "claude", "sid", None, repo, None, "t")
        self.assertEqual(caught.exception.code, 2)
        self.assertIn("not in the git index", str(caught.exception))
        self.assertEqual([tuple(r) for r in self.conn.execute("SELECT * FROM sessions ORDER BY name")], before)

        # seat-run exits 2 with the message and records no executed seat. PX8 Task 9: the CLI's own preflight
        # refuses before it contacts the runner, so no row at all is written here; the assertion is on executed
        # seats, because a routable refusal is recorded as one ended `kind=refusal` row and is never a seat.
        log = os.path.join(self.tmp.name, "run.log")
        err = io.StringIO()
        with mock.patch("os.getcwd", return_value=repo), contextlib.redirect_stderr(err):
            rc = anjir.main(["seat-run", "--slice", "s", "--phase", "develop", "--seat", "developer",
                             "--stack", "py", "--tier", "mid",  # COMPETENCE R6: a `develop` launch is labelled
                             "--model", "m1", "--log", log, "--", "echo", "hi"])
        self.assertEqual(rc, 2)
        self.assertIn("not in the git index", err.getvalue())
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM seat_runs WHERE kind IS NULL OR kind='seat'"
                                           ).fetchone()[0], 0, "a refused launch is never an executed seat")
        self.assertFalse(os.path.exists(log))

        # the cwd-resolving view exits 2
        original = os.getcwd()
        os.chdir(repo)
        try:
            out, verr = io.StringIO(), io.StringIO()
            with contextlib.redirect_stdout(out), contextlib.redirect_stderr(verr):
                view_rc = anjir.main(["status"])
        finally:
            os.chdir(original)
        self.assertEqual(view_rc, 2)
        self.assertIn("not in the git index", verr.getvalue())

        # gate stays fail-open with the stated line
        rc, lines = protocol.gate(self.conn, repo, env={"CLAUDE_CODE_SESSION_ID": "sid"})
        self.assertEqual(rc, 0)
        self.assertEqual(len(lines), 1)
        self.assertTrue(lines[0].startswith("anjir gate: "))
        self.assertIn("not in the git index", lines[0])
        self.assertTrue(lines[0].endswith("; not gating"))

        # handoff write raises before any row; the SessionStart hook records its failure event
        with self.assertRaises(AnjirError):
            handoffs.write_handoff(self.conn, "codex", "t1", "terra", repo, "t", "b")
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM handoffs").fetchone()[0], 0)
        payload = json.dumps({"session_id": "s1", "cwd": repo, "source": "startup"})
        rc = handoffs.session_start_main("claude", stdin=io.StringIO(payload), env={})
        self.assertEqual(rc, 0)
        failed = self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='session_start_failed'").fetchone()[0]
        self.assertEqual(failed, 1)
        self.assertEqual([tuple(r) for r in self.conn.execute("SELECT * FROM sessions ORDER BY name")], before)


# ---------- SO Task 6: party addresses, centralized session lookup and send scope (AC26-AC30) ----------

ROSTER_PARTY = """
[seats.pm]
nickname = "Om Pusing"
position = "PM"
[seats.ba]
nickname = "Bina"
position = "BA"
[seats.qa]
nickname = "Quinn"
position = "QA"
"""

# q's project selection removes ba, so ba@qq is a selected-out installation seat.
PROJECT_Q_NO_BA = 'schema=1\nid="qq"\nseats=["pm"]\n'

# Task 12 completes AC30: every direct `sessions WHERE name` query is gone outside the sessions module.
PARTY_NAME_SITE_ALLOWLIST = set()


def direct_sessions_name_sites(root):
    """Every file under ROOT whose SQL string literals *read* `sessions` by `name` (a SELECT ... WHERE name)."""
    paths = [os.path.join(root, "anjir.py")]
    for base, dirs, files in os.walk(os.path.join(root, "anjirlib")):
        dirs[:] = [d for d in dirs if d != "__pycache__"]
        paths += [os.path.join(base, f) for f in sorted(files) if f.endswith(".py")]
    found = set()
    for path in paths:
        with open(path) as handle:
            tree = ast.parse(handle.read(), path)
        for node in ast.walk(tree):
            if isinstance(node, ast.Constant) and isinstance(node.value, str):
                text = node.value
                if "FROM sessions" in text and "WHERE name" in text:
                    found.add(os.path.relpath(path, root))
    return found


class PartyBase(Base):
    """A served roster beside the temporary ledger plus directly inserted occupancies (Task 6)."""

    def setUp(self):
        super().setUp()
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as handle:
            handle.write(ROSTER_PARTY)
        seed_config(self.conn, ROSTER_PARTY)
        self.fake = FakeCodex(started=time.time() - 60)
        self.ad = {"claude": self.fake, "codex": self.fake}

    def bind(self, name, native, project, seat=None, harness="claude"):
        anjir.upsert_session(self.conn, name, harness, native, None, None, None, "t", adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id=? WHERE name=?", (project, name))
        return self.occupy(seat, project, harness, native) if seat else None

    def occupy(self, seat, project, harness, native, state="active"):
        oid = "o-" + uuid.uuid4().hex[:12]
        self.conn.execute(
            "INSERT INTO occupancies(id, seat, project_id, actor, harness, native_id, model, state, started_at,"
            " started_by) VALUES(?,?,?,NULL,?,?,NULL,?,?, 'test')",
            (oid, seat, project, harness, native, state, time.time()))
        return oid

    def project_pointer(self, pid, text):
        path = os.path.join(self.tmp.name, pid + ".toml")
        with open(path, "w") as handle:
            handle.write(text)
        self.conn.execute("INSERT OR REPLACE INTO projects(project_id, file, seen_at, origin) VALUES(?,?,?,NULL)",
                          (pid, path, time.time()))
        return path

    def cli(self, argv, sid=None):
        env = {"CLAUDE_CODE_SESSION_ID": sid} if sid else {}
        out, err = io.StringIO(), io.StringIO()
        with mock.patch.dict(os.environ, env), contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = anjir.main(argv)
        return rc, out.getvalue(), err.getvalue()


class TestPartyAddresses(PartyBase):
    def test_t15_party_grammar(self):
        self.bind("claude-aaaa", "aaaa", "pp", seat="pm")
        self.bind("claude-bbbb", "bbbb", "qq")
        self.bind("claude-cccc", "cccc", "abcdefghij")
        self.bind("claude-eeee", "eeee", "mnopqrstuv")
        # a bare seat resolves only in the caller's project
        self.assertEqual(occupancy.resolve(self.conn, "pm", "pp"), "pm@pp")
        # a full foreign address and a unique >=7-character project prefix resolve
        self.assertEqual(occupancy.resolve(self.conn, "ba@qq", "pp"), "spec-reviewer@qq")
        self.assertEqual(occupancy.resolve(self.conn, "ba@abcdefg", "pp"), "spec-reviewer@abcdefghij")
        # a 6-character prefix and an unknown project refuse with the §3.5 messages
        with self.assertRaises(AnjirError) as caught:
            occupancy.resolve(self.conn, "ba@abcdef", "pp")
        self.assertEqual(caught.exception.code, 2)
        self.assertIn("unknown project abcdef", str(caught.exception))
        with self.assertRaises(AnjirError) as caught:
            occupancy.resolve(self.conn, "ba@zzzzzzz", "pp")
        self.assertIn("unknown project zzzzzzz", str(caught.exception))
        # several matching prefixes are ambiguous
        self.bind("claude-ffff", "ffff", "abcdefghik")
        with self.assertRaises(AnjirError) as caught:
            occupancy.resolve(self.conn, "ba@abcdefg", "pp")
        self.assertIn("ambiguous project abcdefg", str(caught.exception))
        # a seat part that is not a seat, and an installation seat outside the project selection
        with self.assertRaises(AnjirError) as caught:
            occupancy.resolve(self.conn, "nope@qq", "pp")
        self.assertIn("nope is not a seat", str(caught.exception))
        self.project_pointer("qq", PROJECT_Q_NO_BA)
        with self.assertRaises(AnjirError) as caught:
            occupancy.resolve(self.conn, "ba@qq", "pp")
        self.assertIn("ba is not a seat of project qq", str(caught.exception))
        # a bare seat without a caller project refuses
        with self.assertRaises(AnjirError) as caught:
            occupancy.resolve(self.conn, "pm", None)
        self.assertIn("seats need a project", str(caught.exception))
        # new handles reject @, a seat id and anjir; existing rows are never re-validated
        for bad in ("x@y", "pm", "anjir"):
            with self.subTest(bad=bad):
                with self.assertRaises(AnjirError) as caught:
                    occupancy.validate_handle(self.conn, bad)
                self.assertEqual(caught.exception.code, 2)
        # FIX-1 M1: enforce the grammar at both new-handle CLI boundaries, not just the helper.
        with mock.patch.object(sessions.adapters_module.Claude, "current_model", return_value=None):
            rc, _, err = self.cli(["register", "--name", "bad@x"], sid="invalid-new")
        self.assertEqual(rc, 2, err)
        self.assertIsNone(self.conn.execute("SELECT 1 FROM sessions WHERE native_id='invalid-new'").fetchone())
        with mock.patch.object(sessions.adapters_module.Codex, "rollout", return_value="unused"), \
             mock.patch.object(sessions.adapters_module, "_scan_back", return_value=None), \
             mock.patch.object(sessions.adapters_module.Codex, "current_model", return_value=None):
            rc, _, err = self.cli(["name", "--codex-thread", "invalid-thread", "bad@x"])
        self.assertEqual(rc, 2, err)
        self.assertIsNone(self.conn.execute("SELECT 1 FROM sessions WHERE native_id='invalid-thread'").fetchone())
        # FIX-1 minor2: watch resolves the input before choosing a watcher lock.
        with mock.patch.object(sessions, "resolve_project", return_value="pp"), \
             mock.patch.object(anjir.cli_main, "watch_lock", return_value=None) as lock:
            rc, _, err = self.cli(["watch", "--session", "pm"])
        self.assertEqual(rc, 0, err)
        self.assertEqual(lock.call_args.args, ("pm@pp",))
        # FIX-2 minor1: a changed *store* makes effective raise, so the caller falls back.
        seed_config(self.conn, "[broken")  # the invalid retired file is not a runtime source
        self.assertFalse(occupancy.config.effective(self.conn, "pp").get("roster_error"))
        for token in ("pm@pp", "pm"):
            with self.subTest(finding="round2-minor1", token=token), \
                 mock.patch.object(sessions, "resolve_project", return_value="pp"), \
                 mock.patch.object(occupancy, "resolve", side_effect=AnjirError("roster changed", 2)) as resolve, \
                 mock.patch.object(anjir.cli_main, "watch_lock", return_value=None) as lock:
                rc, _, err = self.cli(["watch", "--session", token])
                self.assertEqual(rc, 0, err)
                self.assertEqual(lock.call_args.args, (token,))
                if "@" in token:
                    resolve.assert_not_called()
                else:
                    resolve.assert_called_once_with(mock.ANY, token, "pp")
        seed_config(self.conn, ROSTER_PARTY)
        self.assertEqual(occupancy.validate_handle(self.conn, "claude-aaaa"), "claude-aaaa")
        self.conn.execute("INSERT INTO sessions(name, harness, native_id, project_id) VALUES('pm','claude','oldpm','pp')")
        self.assertEqual(sessions.get_session(self.conn, "pm")["handle"], "pm")

    def test_t16_handle_normalization(self):
        self.bind("claude-aaaa", "aaaa", "pp", seat="pm")
        self.bind("cc", "ccsid", "pp")
        # FIX-1 N3: an unscoped legacy bare seat must not borrow another project's holder.
        self.bind("foreign-pm", "foreign-pm-id", "qq", seat="pm")
        self.assertIsNone(sessions.find_session(self.conn, "pm"))
        self.assertEqual(sessions.find_session(self.conn, "pm", "pp")["handle"], "claude-aaaa")
        self.assertEqual(sessions.find_session(self.conn, "pm", "qq")["handle"], "foreign-pm")
        anjir.open_conversation(self.conn, "c1", "pp")
        # a send to a seated handle stores the recipient address
        mid, res = anjir.send(self.conn, "c1", "cc", ["claude-aaaa"], "hello", adapters=self.ad)
        self.assertEqual(res, {"pm@pp": "sent"})
        self.assertEqual(self.conn.execute("SELECT recipient FROM messages WHERE msg_id=?", (mid,)).fetchone()[0],
                         "pm@pp")
        # FIX-2 minor4: legacy bare recipient probes use the conversation project, never qq's holder.
        self.conn.execute("UPDATE messages SET recipient='pm', updated_at=? WHERE msg_id=?",
                          (time.time() - 3600, mid))
        legacy = self.conn.execute("SELECT * FROM messages WHERE msg_id=?", (mid,)).fetchone()
        with mock.patch.object(views.core_send, "delivery_state", return_value=None), \
             mock.patch.object(self.ad["claude"], "is_mid_turn", return_value=True) as busy:
            self.assertEqual(views.reply_state(self.conn, legacy, time.time(), self.ad, {}), "unacked")
            self.assertEqual(busy.call_args.args[0]["handle"], "claude-aaaa")
        self.conn.execute("UPDATE messages SET recipient='pm@pp' WHERE msg_id=?", (mid,))
        # it shows in the address's inbox, and a blocking reply gates the requester
        self.assertIn(mid, anjir.inbox_text(self.conn, "pm@pp"))
        q, _ = anjir.send(self.conn, "c1", "cc", ["pm@pp"], "review?", adapters=self.ad)
        b, _ = anjir.send(self.conn, "c1", "pm@pp", ["cc"], "blocking: fix x", reply_to=[q], adapters=self.ad)
        self.assertEqual([x["msg_id"] for x in anjir.open_blocks(self.conn, requester="cc")], [b])
        # handover targets reject bare seats and preserve handles
        with self.assertRaises(AnjirError) as caught:
            occupancy.resolve_handle(self.conn, "pm")
        self.assertIn("take a session handle", str(caught.exception))
        self.assertEqual(occupancy.resolve_handle(self.conn, "claude-aaaa"), "claude-aaaa")
        # local/foreign display forms
        self.assertEqual(occupancy.display("pm@pp", "pp"), "project-manager")
        self.assertEqual(occupancy.display("pm@pp", "qq"), "project-manager@pp")
        self.assertEqual(occupancy.display("claude-aaaa", "pp"), "claude-aaaa")
        # the Codex outbox drain resolves a bare seat against the sender's project and stores the address
        self.bind("codex-x", "t1", "pp", harness="codex")
        work = os.path.join(self.tmp.name, "work")
        os.makedirs(work)
        outbox.outbox_write(work, "c1", ["pm"], "from codex", thread="t1")
        original, sessions.resolve_project = sessions.resolve_project, lambda conn, cwd: "pp"
        try:
            outbox.codex_stop(self.conn, {"session_id": "t1", "turn_id": "u", "cwd": work, "model": "m",
                                          "last_assistant_message": ""}, adapters=self.ad)
        finally:
            sessions.resolve_project = original
        row = self.conn.execute("SELECT recipient FROM messages WHERE body='from codex'").fetchone()
        self.assertEqual(row["recipient"], "pm@pp")

    def test_t17_foreign_selection_vacant(self):
        self.bind("cc", "ccsid", "pp")
        self.bind("ba-qq", "baq", "qq", seat="ba")
        self.project_pointer("qq", PROJECT_Q_NO_BA)  # ba is selected out of qq
        anjir.open_conversation(self.conn, "c1", "pp")
        # CLI and API refuse the selected-out ba@qq identically, even in a cross-project conversation
        rc, _, err = self.cli(["send", "--conv", "c1", "--to", "ba@qq", "x"], sid="ccsid")
        self.assertEqual(rc, 2)
        self.assertIn("ba is not a seat of project qq", err)
        ident = identity.from_env(self.conn, {"CLAUDE_CODE_SESSION_ID": "ccsid"})
        with self.assertRaises(AnjirError) as caught:
            ops_send.send(self.conn, ident, "c1", ["ba@qq"], "x")
        self.assertIn("ba is not a seat of project qq", str(caught.exception))
        anjir.open_conversation(self.conn, "cx", "pp", cross_project=True)
        rc, _, err = self.cli(["send", "--conv", "cx", "--to", "ba@qq", "x"], sid="ccsid")
        self.assertEqual(rc, 2)
        self.assertIn("ba is not a seat of project qq", err)
        # a vacant seat refuses the send, has no session and is definitely dead
        self.assertIsNone(sessions.find_session(self.conn, "pm@pp"))
        with self.assertRaises(AnjirError) as caught:
            sessions.get_session(self.conn, "pm@pp")
        self.assertIn("vacant", str(caught.exception))
        self.assertIs(sessions._session_dead(self.conn, "pm@pp", self.ad, {}, env={}), True)
        # an occupancy whose session row is gone is vacant and dead too
        self.bind("claude-vv", "vv", "pp", seat="qa")
        self.conn.execute("DELETE FROM sessions WHERE name='claude-vv'")
        self.assertIsNone(sessions.find_session(self.conn, "qa@pp"))
        self.assertIs(sessions._session_dead(self.conn, "qa@pp", self.ad, {}, env={}), True)

    def test_t18_projectless_scope(self):
        self.bind("cc", "ccsid", "pp")
        self.bind("terra", "t1", "pp", harness="codex")
        self.bind("qq", "qqid", "qq")
        self.bind("nn", "nnid", None)
        anjir.open_conversation(self.conn, "c-null", None)
        anjir.open_conversation(self.conn, "c-p", "pp")
        anjir.open_conversation(self.conn, "c-cross", "pp", cross_project=True)
        message = "this send needs a project (a git repository or a tracked .anjir/project.toml)"
        before = self.conn.execute("SELECT COUNT(*) FROM messages").fetchone()[0]
        for conv, frm, to in (("c-null", "nn", ["nn"]),   # all three null
                              ("c-p", "nn", ["cc"]),       # sender null
                              ("c-p", "cc", ["nn"]),       # recipient null
                              ("c-null", "cc", ["terra"])):  # conversation null
            with self.subTest(conv=conv, frm=frm, to=to):
                with self.assertRaises(AnjirError) as caught:
                    anjir.send(self.conn, conv, frm, to, "x", adapters=self.ad)
                self.assertEqual(caught.exception.code, 2)
                self.assertIn(message, str(caught.exception))
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM messages").fetchone()[0], before)
        # a non-null mismatch keeps the existing project-crossing error
        with self.assertRaises(AnjirError) as caught:
            anjir.send(self.conn, "c-p", "cc", ["qq"], "x", adapters=self.ad)
        self.assertIn("crosses projects", str(caught.exception))
        # an explicit cross-project conversation still permits a null sender
        _, res = anjir.send(self.conn, "c-cross", "nn", ["nn"], "x", adapters=self.ad)
        self.assertEqual(res, {"nn": "sent"})
        # adopt and gate keep their own project comparisons (D12 does not change them)
        self.assertIn('me["project_id"] != conv["project_id"]', inspect.getsource(protocol.adopt))
        self.assertIn('["project_id"] == proj', inspect.getsource(protocol.gate))
        # CLI --new refuses before opening the conversation
        rc, _, err = self.cli(["send", "--new", "--conv", "cnew", "--to", "nn", "x"], sid="ccsid")
        self.assertEqual(rc, 2)
        self.assertIn(message, err)
        with self.assertRaises(AnjirError):
            protocol.get_conv(self.conn, "cnew")
        # the Codex outbox drain refuses before opening the conversation
        original = sessions.resolve_project
        sessions.resolve_project = lambda conn, cwd: "pp"
        try:
            outbox.outbox_write(self.tmp.name, "cnew2", ["nn"], "x", new=True, thread="t1")
            outbox.codex_stop(self.conn, {"session_id": "t1", "turn_id": "u", "cwd": self.tmp.name,
                                          "model": "m", "last_assistant_message": ""}, adapters=self.ad)
        finally:
            sessions.resolve_project = original
        with self.assertRaises(AnjirError):
            protocol.get_conv(self.conn, "cnew2")
        detail = self.conn.execute("SELECT detail FROM events WHERE kind='outbox_failed'").fetchone()[0]
        self.assertIn(message, json.loads(detail)["error"])

    def test_t19_party_view_centralization(self):
        oid = self.bind("claude-aaaa", "aaaa", "pp", seat="pm")
        self.bind("cc", "ccsid", "pp")
        # a seated lookup exposes handle, party name, occupancy and seat; an address resolves the same row
        seated = sessions.get_session(self.conn, "claude-aaaa")
        self.assertEqual((seated["handle"], seated["name"], seated["occupancy"], seated["seat"]),
                         ("claude-aaaa", "pm@pp", oid, "pm"))
        self.assertEqual(sessions.get_session(self.conn, "pm@pp")["handle"], "claude-aaaa")
        plain = sessions.get_session(self.conn, "cc")
        self.assertEqual((plain["handle"], plain["name"], plain["occupancy"], plain["seat"]),
                         ("cc", "cc", None, None))
        # the native and identity paths use the party view
        self.assertEqual(sessions.session_by_native(self.conn, "claude", "aaaa")["name"], "pm@pp")
        self.assertEqual(identity.from_env(self.conn, {"CLAUDE_CODE_SESSION_ID": "aaaa"})["name"], "pm@pp")
        # writes keep the handle
        self.conn.execute("UPDATE sessions SET last_model='m2' WHERE name='claude-aaaa'")
        self.assertEqual(self.conn.execute("SELECT name FROM sessions WHERE harness='claude' AND native_id='aaaa'")
                         .fetchone()[0], "claude-aaaa")
        # no direct `sessions WHERE name` query survives outside sessions and the staged allow-list
        root = os.path.dirname(os.path.abspath(anjir.__file__))
        self.assertEqual(direct_sessions_name_sites(root) - {"anjirlib/core/sessions.py"}, PARTY_NAME_SITE_ALLOWLIST)






# ---------- SO Task 7: actor selection and model-bound session occupancy (AC6-AC14) ----------

# The seven §3.6 roster shapes (R2/R3). A seat without an `actors` key gains exactly one legacy
# actor (id = seat id, model null, matching every model); a seat with `actors`, including an empty
# list, never gains a fallback.
SHAPE1 = '[seats.dev]\nnickname="Dev"\nposition="Developer"\nprofile="DEV-PROFILE-TEXT"\n'
SHAPE2_3 = ('[seats.dev]\nnickname="Dev"\nposition="Developer"\nprofile="DEV-PROFILE-TEXT"\n'
            'actors=["ana"]\n\n[actors.ana]\nname="Ana Analyst"\nmodel="glm-5.3"\n')
SHAPE4 = ('[seats.dev]\nnickname="Dev"\nposition="Developer"\nprofile="DEV-PROFILE-TEXT"\n'
          'actors=["ana","ben"]\n\n[actors.ana]\nname="Ana Analyst"\nmodel="glm-5.3"\n\n'
          '[actors.ben]\nname="Ben Builder"\nmodel="glm-5.3"\n')
SHAPE5_7 = ('[seats.dev]\nnickname="Dev"\nposition="Developer"\nprofile="DEV-PROFILE-TEXT"\n'
            'actors=["ana","ben"]\n\n[actors.ana]\nname="Ana Analyst"\nmodel="gpt-6-luna"\n\n'
            '[actors.ben]\nname="Ben Builder"\nmodel="gpt-5.6-luna"\n')
# Shape 6: one explicitly modelled seat, one legacy seat, one explicit empty list.
SHAPE6 = ('[seats.dev]\nnickname="Dev"\nposition="Developer"\nactors=["ana"]\n\n'
          '[seats.lead]\nnickname="Lead"\nposition="Lead"\n\n'
          '[seats.blank]\nnickname="Blank"\nposition="Ghost"\nactors=[]\n\n'
          '[actors.ana]\nname="Ana Analyst"\nmodel="glm-5.3"\n')
# The t06 project selection (project pp): every explicit actor of dev is filtered out, while a
# legacy actor and an explicit empty list are untouched (§3.2/AC2).
SELECTION_NOBODY = 'schema=1\nid="pp"\nseats=["dev","lead","blank"]\nactors=["nobody"]\n'
# t09: five seats, one shared actor pair, no profile anywhere (no delivery may be observed).
ROSTER_T09 = ('[seats.dev]\nnickname="Dev"\nposition="Developer"\nactors=["ana","ben"]\n\n'
              '[seats.qa]\nnickname="QA"\nposition="QA"\nactors=["ana","ben"]\n\n'
              '[seats.ba]\nnickname="BA"\nposition="BA"\nactors=["ana","ben"]\n\n'
              '[seats.lead]\nnickname="Lead"\nposition="Lead"\nactors=["ana","ben"]\n\n'
              '[seats.ring]\nnickname="Ring"\nposition="Dev"\nactors=["ana","ben"]\n\n'
              '[actors.ana]\nname="Ana Analyst"\nmodel="gpt-6-luna"\n\n'
              '[actors.ben]\nname="Ben Builder"\nmodel="gpt-5.6-luna"\n')


class ActorBase(Base):
    """A served roster (the §3.6 shape each test writes) plus fake adapters whose model the test
    controls. Binds resolve to the fixture project p (t06 overrides it with pp, the shortest id the
    §3.4 grammar allows for a selection pointer); every register runs the real CLI."""

    SHAPE = SHAPE1
    PROJECT = "p"

    def setUp(self):
        super().setUp()
        self.fake = HFake(started=time.time() - 60)  # FakeCodex + a permission mode for handover accept
        self.ad = {"claude": self.fake, "codex": self.fake}
        self.write_roster(self.SHAPE)
        p = mock.patch.object(sessions, "resolve_project",
                              side_effect=lambda conn, cwd: self.PROJECT)  # §3.4 owns the real id grammar
        p.start()
        self.addCleanup(p.stop)

    def write_roster(self, text):
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as handle:
            handle.write(text)
        seed_config(self.conn, text)

    def pointer(self, pid, text):
        """§3.2: a project selection pointer whose file id matches pid (§3.4 grammar, >=2 characters)."""
        path = os.path.join(self.tmp.name, f"{pid}.toml")
        with open(path, "w") as handle:
            handle.write(text)
        self.conn.execute("INSERT OR REPLACE INTO projects(project_id, file, seen_at, origin)"
                          " VALUES(?,?,?,NULL)", (pid, path, time.time()))

    def register(self, sid, seat, actor=None, model="__unknown__", socket=None):
        """`anjir register [--name SEAT] [--actor ID]` with a controlled discovered model; `socket`
        supplies CLAUDE_CODE_MESSAGING_SOCKET, so a /clear-style bind can reuse the socket (Task 8)."""
        out, err = io.StringIO(), io.StringIO()
        env = {"CLAUDE_CODE_SESSION_ID": sid}
        if socket:
            env["CLAUDE_CODE_MESSAGING_SOCKET"] = socket
        argv = (["register"] if seat is None else ["register", "--name", seat]) \
            + (["--actor", actor] if actor else [])
        value = None if model == "__unknown__" else model
        with mock.patch.dict(os.environ, env), \
             mock.patch.object(sessions.adapters_module, "ADAPTERS", self.ad), \
             mock.patch.object(sessions.adapters_module.Claude, "current_model", return_value=value), \
             contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = anjir.main(argv)
        return rc, out.getvalue(), err.getvalue()

    def bind(self, native, model, harness="claude"):
        """A re-bind through the core upsert seam: the same runtime stores a (new) discovered model."""
        view = sessions.session_by_native(self.conn, harness, native)
        socket = f"/s-{native}" if harness == "claude" else None
        sessions.upsert_session(self.conn, view["handle"], harness, native, socket, "/w",
                                model, "t", adapters=self.ad)
        return view["handle"]

    def take(self, native, seat, harness="claude", actor=None, started_by="test"):
        """Seat an already bound session through the one occupy entry point (inside a transaction)."""
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, sessions.session_by_native(self.conn, harness, native), seat,
                             actor, started_by)

    def occ(self, native, harness="claude"):
        return self.conn.execute("SELECT * FROM occupancies WHERE harness=? AND native_id=? AND"
                                 " state='active' ORDER BY started_at DESC, rowid DESC LIMIT 1",
                                 (harness, native)).fetchone()

    def occs(self, seat, project=None):
        return self.conn.execute("SELECT * FROM occupancies WHERE seat=? AND project_id=? ORDER BY rowid",
                                 (occupancy.canonical_seat(seat), project or self.PROJECT)).fetchall()

    def events(self, kind):
        return [json.loads(row[0]) for row in self.conn.execute(
            "SELECT detail FROM events WHERE kind=? ORDER BY id", (kind,))]

    def event_count(self):
        return self.conn.execute("SELECT COUNT(*) FROM events").fetchone()[0]

    def snapshot(self):
        """Ledger rows a refused bind/occupy may never change (§3.6: a refused --actor leaves both alone)."""
        tables = ("sessions", "occupancies", "events")
        return {table: [tuple(row) for row in self.conn.execute(f"SELECT * FROM {table} ORDER BY rowid")]
                for table in tables}


class TestActorSelection(ActorBase):
    def test_t01_shape_legacy(self):
        # D13/R23: one normalizer serves the session, run and explicit-actor match (§3.6 examples).
        for raw, want in (("kenari/glm-5-3-flash", "glm-5-3-flash"),
                          ("atria/Atria-Dawn-Preview", "atria-dawn-preview"),
                          ("glm-5.3", "glm-5-3"), ("GLM-5-3", "glm-5-3"),
                          ("glm-5.3/V1.2", "v1-2"), ("glm-5-3", "glm-5-3")):
            with self.subTest(raw=raw):
                self.assertEqual(occupancy.normalize_model(raw), want)
        self.assertNotEqual(occupancy.normalize_model("glm-5-3"), occupancy.normalize_model("glm-5-3-flash"))
        self.assertNotEqual(occupancy.normalize_model("gpt-6-luna"), occupancy.normalize_model("gpt-5.6-luna"))
        # Shape 1: no actors key -> one legacy actor with a null model matching every model, so a
        # session or run at any model gets it and a bind never corrects it.
        eff = config.effective(self.conn, "p")
        self.assertEqual(eff["seats"]["code-writer"]["actors"], ["dev"])
        self.assertIsNone(eff["actors"]["dev"]["model"])
        entry = occupancy.seat_entry(eff, "dev")
        for model in (None, "", "?", "glm-5.3", "kenari/glm-5-3-flash", "gpt-6-luna"):
            with self.subTest(model=model):
                self.assertEqual(occupancy.select_actor(entry, eff["actors"], model), "dev")
        # session: takes the legacy actor; the row stores a handle distinct from the seat and the
        # seat is obtained through the party/address view (§3.5/§3.6).
        rc, out, err = self.register("s1", "dev")
        self.assertEqual(rc, 0, err)
        first = self.occ("s1")
        self.assertEqual((first["seat"], first["project_id"], first["actor"], first["started_by"]),
                         ("code-writer", "p", "dev", "register"))
        self.assertEqual(self.conn.execute("SELECT name FROM sessions WHERE native_id='s1'").fetchone()[0],
                         "claude-s1")
        holder = sessions.get_session(self.conn, "dev", self.PROJECT)  # scoped legacy seat lookup
        self.assertEqual((holder["handle"], holder["name"], holder["seat"], holder["occupancy"]),
                         ("claude-s1", "code-writer@p", "code-writer", first["id"]))
        # repeated known-model binds never correct the legacy actor
        for model in ("glm-5.3", "kenari/glm-5-3-flash"):
            self.bind("s1", model)
            self.assertEqual(self.occ("s1")["id"], first["id"])
        self.assertEqual(len(self.occs("dev")), 1)
        # --actor accepts the exact legacy seat id and repeated registration keeps the occupancy
        rc, out, err = self.register("s1", "dev", actor="dev")
        self.assertEqual(rc, 0, err)
        self.assertEqual(self.occ("s1")["id"], first["id"])
        self.assertEqual(len(self.occs("dev")), 1)

    def test_t02_shape_one_match(self):
        # Shape 2: one actor on one model: session and run select it; repeated binds keep the id.
        self.write_roster(SHAPE2_3)
        eff = config.effective(self.conn, "p")
        entry = occupancy.seat_entry(eff, "dev")
        self.assertEqual(occupancy.select_actor(entry, eff["actors"], "glm-5.3"), "ana")   # run
        self.assertEqual(occupancy.select_actor(entry, eff["actors"], "kenari/glm-5.3"), "ana")
        self.assertIsNone(occupancy.select_actor(entry, eff["actors"], "gpt-6-luna"))      # run, no match
        rc, out, err = self.register("s2", "dev")  # unknown model at take -> the only actor
        self.assertEqual(rc, 0, err)
        first = self.occ("s2")
        self.assertEqual(first["actor"], "ana")
        for model in ("glm-5.3", "kenari/glm-5.3", "GLM-5.3"):
            self.bind("s2", model)              # repeated known-model binds preserve the occupancy id
            self.assertEqual(self.occ("s2")["id"], first["id"])
        self.assertEqual(len(self.occs("dev")), 1)

    def test_t03_shape_one_mismatch(self):
        # Shape 3: start the one-actor session with an unknown model, then bind another model.
        self.write_roster(SHAPE2_3)
        rc, out, err = self.register("s3", "dev")
        self.assertEqual(rc, 0, err)
        first = self.occ("s3")
        self.assertEqual(first["actor"], "ana")
        self.bind("s3", "gpt-6-luna")            # known model, mismatching actor -> exactly one successor
        second = self.occ("s3")
        self.assertNotEqual(second["id"], first["id"])
        self.assertIsNone(second["actor"])
        self.assertEqual(second["started_by"], f"continued:{first['id']}")
        old = self.conn.execute("SELECT * FROM occupancies WHERE id=?", (first["id"],)).fetchone()
        self.assertEqual((old["state"], old["ended_reason"]), ("ended", "released"))
        self.assertEqual(len(self.occs("dev")), 2)
        self.bind("s3", "gpt-6-luna")            # repeated same-model bind is stable
        self.assertEqual(self.occ("s3")["id"], second["id"])
        self.assertEqual(len(self.occs("dev")), 2)
        self.bind("s3", "glm-5.3")               # a matching model later starts an actor successor
        third = self.occ("s3")
        self.assertEqual((third["actor"], third["started_by"]),
                         ("ana", f"continued:{second['id']}"))
        self.assertEqual(len(self.occs("dev")), 3)
        # a known mismatch at the initial take resolves the null actor, never a wrong one
        self.fake.dead.add("s3")                 # the old holder is dead, so the seat can be retaken
        rc, out, err = self.register("s4", "dev", model="gpt-6-luna")
        self.assertEqual(rc, 0, err)
        self.assertIsNone(self.occ("s4")["actor"])
        # the selector behind the headless run: this seat's known model resolves no actor (Task 9's
        # recorder refusal input); it never returns a mismatching actor. An unknown run model would
        # fall back to the first actor (§3.6), but §3.7 requires a known --model from the recorder.
        eff = config.effective(self.conn, "p")
        entry = occupancy.seat_entry(eff, "dev")
        for model in ("gpt-6-luna", "glm-5.3-flash", "vendor/glm-5.4"):
            with self.subTest(model=model):
                self.assertIsNone(occupancy.select_actor(entry, eff["actors"], model))

    def test_t04_shape_two_same_model(self):
        # Shape 4: a/b share one model: default a; explicit b survives every same-model bind.
        self.write_roster(SHAPE4)
        eff = config.effective(self.conn, "p")
        entry = occupancy.seat_entry(eff, "dev")
        self.assertEqual(occupancy.select_actor(entry, eff["actors"], "glm-5.3"), "ana")  # run default
        rc, out, err = self.register("t4", "dev")
        self.assertEqual(rc, 0, err)
        first = self.occ("t4")
        self.assertEqual(first["actor"], "ana")
        rc, out, err = self.register("t4", "dev", actor="ben")   # explicit, same model: one successor
        self.assertEqual(rc, 0, err)
        second = self.occ("t4")
        self.assertEqual(second["actor"], "ben")
        self.assertNotEqual(second["id"], first["id"])
        for _ in range(2):
            self.bind("t4", "glm-5.3")           # b survives every same-model bind: no successor churn
            self.assertEqual(self.occ("t4")["id"], second["id"])
        rc, out, err = self.register("t4", "dev", actor="ben")   # repeated register keeps it
        self.assertEqual(rc, 0, err)
        self.assertEqual(self.occ("t4")["id"], second["id"])
        self.assertEqual(len(self.occs("dev")), 2)

    def test_t05_shape_two_models(self):
        # Shape 5: a/b on different models; the normalizer decides every match (§3.6 examples).
        self.write_roster(SHAPE5_7)
        eff = config.effective(self.conn, "p")
        entry = occupancy.seat_entry(eff, "dev")
        self.assertEqual(occupancy.select_actor(entry, eff["actors"], "gpt-6-luna"), "ana")
        self.assertEqual(occupancy.select_actor(entry, eff["actors"], "gpt-5.6-luna"), "ben")
        rc, out, err = self.register("s5", "dev")  # unknown model at take -> first actor a
        self.assertEqual(rc, 0, err)
        first = self.occ("s5")
        self.assertEqual(first["actor"], "ana")
        self.bind("s5", "kenari/gpt-5.6-luna")     # the b model under a provider prefix moves once to b
        second = self.occ("s5")
        self.assertEqual((second["actor"], second["started_by"]), ("ben", f"continued:{first['id']}"))
        self.assertEqual(len(self.occs("dev")), 2)
        self.bind("s5", "gpt-5.6-luna")            # repeated b bind is stable
        self.assertEqual(self.occ("s5")["id"], second["id"])
        self.assertEqual(len(self.occs("dev")), 2)
        # --actor b with the known a model is refused without any write (§3.6 validation)
        before = self.snapshot()
        rc, out, err = self.register("s5", "dev", actor="ben", model="gpt-6-luna")
        self.assertEqual(rc, 2)
        self.assertIn("actor ben model gpt-5.6-luna does not match session model gpt-6-luna", err)
        self.assertEqual(self.snapshot(), before)

    def test_t06_shape_empty_selection(self):
        # The project selection removes every explicit actor of dev; legacy actors are never filtered.
        # The pointer id is pp: §3.2 validates a selection file id against the §3.4 grammar, which a
        # one-character fixture id cannot satisfy.
        self.PROJECT = "pp"
        self.write_roster(SHAPE6)
        self.pointer("pp", SELECTION_NOBODY)
        eff = config.effective(self.conn, "pp")
        self.assertEqual(eff["seats"]["code-writer"]["actors"], [])            # no implicit fallback
        self.assertEqual(eff["seats"]["lead"]["actors"], ["lead"])     # legacy actor survives
        self.assertEqual(eff["seats"]["blank"]["actors"], [])          # explicit empty list stays empty
        self.assertEqual(eff["ignored"], [{"kind": "actor", "id": "nobody"}])
        entry = occupancy.seat_entry(eff, "dev")
        for model in ("glm-5.3", "gpt-6-luna", None, "?"):
            with self.subTest(model=model):
                self.assertIsNone(occupancy.select_actor(entry, eff["actors"], model))  # run: no actor
        rc, out, err = self.register("s6", "dev")
        self.assertEqual(rc, 0, err)
        first = self.occ("s6")
        self.assertEqual(first["project_id"], "pp")
        self.assertIsNone(first["actor"])          # session with no actor
        self.bind("s6", "glm-5.3")                 # known-model binds stay null and stable
        self.assertEqual(self.occ("s6")["id"], first["id"])
        self.assertIsNone(self.occ("s6")["actor"])
        self.assertEqual(len(self.occs("dev")), 1)
        # the emptied actor list is the configuration fact behind the doctor finding (§3.12, t32)
        self.assertEqual(config.effective(self.conn, "pp")["seats"]["code-writer"]["actors"], [])
        # a legacy seat under the same selection still resolves its actor
        rc, out, err = self.register("s6b", "lead")
        self.assertEqual(rc, 0, err)
        self.assertEqual(self.occ("s6b")["actor"], "lead")

    def test_t07_shape_unknown_model(self):
        # Shape 7: unknown model selects the first actor; unknown binds preserve it; the first
        # known b model corrects exactly once; no correction ever redelivers the profile.
        self.write_roster(SHAPE5_7)
        rc, out, err = self.register("s7", "dev")
        self.assertEqual(rc, 0, err)
        first = self.occ("s7")
        self.assertEqual(first["actor"], "ana")
        self.assertEqual(len(self.events("profile_sent")), 1)     # the initial registration only
        for model in (None, "?"):
            self.bind("s7", model)                # unknown binds preserve a
            self.assertEqual(self.occ("s7")["id"], first["id"])
            self.assertEqual(self.occ("s7")["actor"], "ana")
        self.bind("s7", "gpt-5.6-luna")            # first known b model corrects once
        second = self.occ("s7")
        self.assertEqual((second["actor"], second["started_by"]), ("ben", f"continued:{first['id']}"))
        self.assertEqual(len(self.occs("dev")), 2)
        self.bind("s7", "gpt-5.6-luna")            # stable afterwards
        self.assertEqual(self.occ("s7")["id"], second["id"])
        self.assertEqual(len(self.occs("dev")), 2)
        self.assertEqual(len(self.events("profile_sent")), 1)     # no correction profile (§3.10)
        self.assertEqual(len([t for _n, t in self.fake.sent if "DEV-PROFILE-TEXT" in t]), 1)
        # runs select from a required known --model; an absent or invalid run model exits 2
        # (the existing recorder validation consumes the same shared selector contract, R23).
        eff = config.effective(self.conn, "p")
        entry = occupancy.seat_entry(eff, "dev")
        self.assertEqual(occupancy.select_actor(entry, eff["actors"], "gpt-6-luna"), "ana")
        log = os.path.join(self.tmp.name, "t07.log")
        err_stream = io.StringIO()
        with contextlib.redirect_stderr(err_stream):
            rc = anjir.main(["seat-run", "--slice", "s", "--phase", "develop", "--seat", "dev",
                             "--stack", "py", "--tier", "mid",  # COMPETENCE R6: a `develop` launch is labelled
                             "--model", "", "--log", log, "--", "echo", "hi"])
        self.assertEqual(rc, 2)
        self.assertIn("invalid model", err_stream.getvalue())
        with contextlib.redirect_stderr(io.StringIO()):
            with self.assertRaises(SystemExit) as caught:
                anjir.main(["seat-run", "--slice", "s", "--phase", "develop", "--seat", "dev",
                            "--stack", "py", "--tier", "mid",  # COMPETENCE R6: a `develop` launch is labelled
                            "--log", log, "--", "echo", "hi"])
        self.assertEqual(caught.exception.code, 2)

    def test_t08_shape_explicit_unknown_then_contradiction(self):
        # Round-5 finding 1 (Review Focus): take --actor b while the model is unknown; unknown binds
        # keep b; the first known a model releases b's occupancy and starts a's successor atomically,
        # with no profile; later same-a binds are stable.
        self.write_roster(SHAPE5_7)
        rc, out, err = self.register("s8", "dev", actor="ben")
        self.assertEqual(rc, 0, err)
        first = self.occ("s8")
        self.assertEqual(first["actor"], "ben")
        self.assertIsNone(first["model"])
        self.assertEqual(len(self.events("profile_sent")), 1)     # delivered once at registration
        for model in (None, "?"):
            self.bind("s8", model)
            self.assertEqual(self.occ("s8")["id"], first["id"])
            self.assertEqual(self.occ("s8")["actor"], "ben")
        # atomicity: when the successor insert fails the whole bind rolls back (one transaction)
        events_before = self.event_count()
        model_before = self.conn.execute("SELECT last_model FROM sessions WHERE native_id='s8'") \
            .fetchone()[0]
        with mock.patch.object(occupancy, "_start_occupancy", side_effect=sqlite3.OperationalError("boom")):
            with self.assertRaises(sqlite3.OperationalError):
                self.bind("s8", "gpt-6-luna")
        kept = self.occ("s8")
        self.assertEqual((kept["id"], kept["actor"], kept["state"]), (first["id"], first["actor"], "active"))
        self.assertEqual(self.conn.execute("SELECT last_model FROM sessions WHERE native_id='s8'")
                         .fetchone()[0], model_before)             # the bind itself rolled back
        self.assertEqual(self.event_count(), events_before)
        # the real correction: releases b and starts a's successor in one transaction, no profile
        self.bind("s8", "gpt-6-luna")
        second = self.occ("s8")
        self.assertEqual((second["actor"], second["started_by"]), ("ana", f"continued:{first['id']}"))
        old = self.conn.execute("SELECT * FROM occupancies WHERE id=?", (first["id"],)).fetchone()
        self.assertEqual((old["state"], old["ended_reason"]), ("ended", "released"))
        self.assertEqual(len(self.occs("dev")), 2)
        self.assertEqual(len(self.events("profile_sent")), 1)     # no profile on correction (§3.10)
        self.bind("s8", "gpt-6-luna")                              # later same-a bind is stable
        self.assertEqual(self.occ("s8")["id"], second["id"])
        self.assertEqual(len(self.occs("dev")), 2)

    def test_t09_every_bind_caller(self):
        # AC14: every core bind path corrects a known mismatch the same way (installed-harness H1 is
        # Task 13's separate QA check). One roster, no profile anywhere, five seats.
        self.write_roster(ROSTER_T09)

        # 1. upsert: the core seam re-binds a seated session with the b model
        sessions.upsert_session(self.conn, "claude-a1", "claude", "a1", "/s-a1", "/w", None, "t",
                                adapters=self.ad)
        self.take("a1", "dev")
        old = self.occ("a1")["id"]
        self.assertEqual(self.occ("a1")["actor"], "ana")
        self.bind("a1", "gpt-5.6-luna")
        corrected = self.occ("a1")
        self.assertEqual((corrected["actor"], corrected["started_by"]), ("ben", f"continued:{old}"))

        # 2. register: an explicit unknown-model take, then a re-registration storing the a model
        rc, out, err = self.register("r1", "qa", actor="ben")
        self.assertEqual(rc, 0, err)
        old = self.occ("r1")["id"]
        self.assertEqual(self.occ("r1")["actor"], "ben")
        rc, out, err = self.register("r1", "qa", model="gpt-6-luna")
        self.assertEqual(rc, 0, err)
        corrected = self.occ("r1")
        self.assertEqual((corrected["actor"], corrected["started_by"]), ("ana", f"continued:{old}"))

        # 3. Codex Stop: the stop payload's model corrects the seated codex session
        sessions.upsert_session(self.conn, "codex-t9", "codex", "t9", None, "/w", None, "t",
                                adapters=self.ad)
        self.take("t9", "ba", harness="codex")
        old = self.occ("t9", harness="codex")["id"]
        self.assertEqual(self.occ("t9", harness="codex")["actor"], "ana")
        work = os.path.join(self.tmp.name, "work")
        os.makedirs(work, exist_ok=True)
        outbox.codex_stop(self.conn, {"session_id": "t9", "turn_id": "u", "cwd": work,
                                      "model": "gpt-5.6-luna", "last_assistant_message": ""},
                          adapters=self.ad)
        corrected = self.occ("t9", harness="codex")
        self.assertEqual((corrected["actor"], corrected["started_by"]), ("ben", f"continued:{old}"))
        # FIX-1 B1/minor 4: Stop header and explicit outbox replies use the seated party key.
        anjir.open_conversation(self.conn, "stop-replies", "p")
        self.fake.saw = True  # request arrived this turn and was read through a tool (§6/U2).
        for via in ("header", "outbox"):
            with self.subTest(via=via):
                request, _ = anjir.send(self.conn, "stop-replies", "dev@p", ["ba@p"],
                                        "review " + via, adapters=self.ad)
                if via == "outbox":
                    outbox.outbox_write(work, "stop-replies", ["dev"], "OK outbox", reply_to=[request], thread="t9")
                payload = {"session_id": "t9", "turn_id": "u", "cwd": work, "model": "gpt-5.6-luna",
                           "last_assistant_message": f"[reply_to={request}] OK header" if via == "header" else ""}
                with mock.patch.object(outbox.notices, "notify_codex_seen") as seen, \
                     mock.patch.object(outbox.notices, "open_messages", return_value=[request]) as opened, \
                     mock.patch.object(outbox.notices, "start_watcher") as watcher:
                    outbox.codex_stop(self.conn, payload, adapters=self.ad)
                answered = self.conn.execute("SELECT answered_by FROM messages WHERE msg_id=?", (request,)).fetchone()[0]
                self.assertIsNotNone(answered)
                reply = self.conn.execute("SELECT sender,status FROM messages WHERE msg_id=?", (answered,)).fetchone()
                self.assertEqual(tuple(reply), ("spec-reviewer@p", "sent"))
                self.assertEqual(self.events("reply_failed"), [])
                self.assertEqual(self.events("outbox_failed"), [])
                self.assertEqual(seen.call_args.args[1], "spec-reviewer@p")
                opened.assert_called_once_with(self.conn, "spec-reviewer@p")
                watcher.assert_called_once_with("spec-reviewer@p")
        # the stop keeps the row's handle; the party view carries the address (outbox must never
        # bind a sessions row to a party address)
        row = self.conn.execute("SELECT name FROM sessions WHERE harness='codex' AND native_id='t9'") \
            .fetchone()
        self.assertEqual(row[0], "codex-t9")
        self.assertEqual(sessions.session_by_native(self.conn, "codex", "t9")["name"], "spec-reviewer@p")

        # 4. SessionStart: the hook re-binds a seated claude session whose adapter now reports b
        sessions.upsert_session(self.conn, "claude-h2", "claude", "h2", "/s-h2", "/w", None, "t",
                                adapters=self.ad)
        self.take("h2", "lead")
        old = self.occ("h2")["id"]
        self.assertEqual(self.occ("h2")["actor"], "ana")
        payload = json.dumps({"session_id": "h2", "cwd": "/w", "source": "startup"})
        with mock.patch.object(sessions.adapters_module.Claude, "current_model",
                               return_value="gpt-5.6-luna"), \
             mock.patch.object(sessions.adapters_module, "ADAPTERS", self.ad), \
             mock.patch.object(sys, "stdin", io.StringIO(payload)), contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(handoffs.session_start_main("claude", env={}), 0)
        corrected = self.occ("h2")
        self.assertEqual((corrected["actor"], corrected["started_by"]), ("ben", f"continued:{old}"))

        # 5. handover accept: the receiver's recorded model chooses its new occupancy's actor
        offer_file = os.path.join(self.tmp.name, "offer.md")
        with open(offer_file, "w") as handle:
            handle.write("notes\n")
        sessions.upsert_session(self.conn, "claude-send", "claude", "sender-1", "/s-send", "/w", None, "t",
                                adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='claude-send'")
        self.take("sender-1", "ring")               # the sender holds ring@p
        sessions.upsert_session(self.conn, "claude-rx", "claude", "rx-1", "/s-rx", "/w", None, "t",
                                adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='claude-rx'")
        core_handover.handover_offer(self.conn, "ring", offer_file,
                                     env={"CLAUDE_CODE_SESSION_ID": "sender-1"})
        offer_id = self.conn.execute("SELECT id FROM handovers WHERE state='open'").fetchone()[0]
        self.fake.model = "gpt-5.6-luna"             # the receiver's discovered model -> actor ben
        core_handover.handover_accept(self.conn, "ring", adapters=self.ad,
                                      env={"CLAUDE_CODE_SESSION_ID": "rx-1"})
        corrected = self.occ("rx-1")
        self.assertEqual((corrected["actor"], corrected["started_by"]), ("ben", f"handover:{offer_id}"))

        # no bind path ever delivered a profile (this roster has no profile text anywhere)
        self.assertEqual(self.events("profile_sent"), [])
        self.assertEqual(self.events("profile_failed"), [])


# ---------- SO Task 8: occupancy lifecycle, continuation and handle history (AC31-AC34) ----------

# t20: an explicit two-actor seat whose actors share one model (so a different valid actor exists),
# plus two legacy seats for the retake/release chain and the registration-in-Q refusal (AC28).
ROSTER_T20 = ('[seats.dev]\nnickname="Dev"\nposition="Developer"\nprofile="DEV-PROFILE-TEXT"\n'
              'actors=["ana","ben"]\n\n[actors.ana]\nname="Ana Analyst"\nmodel="glm-5.3"\n\n'
              '[actors.ben]\nname="Ben Builder"\nmodel="glm-5.3"\n\n'
              '[seats.pm]\nnickname="PM"\nposition="PM"\n\n'
              '[seats.ba]\nnickname="BA"\nposition="BA"\n')
# t21: five legacy seats, one per liveness branch, so no branch needs a fixture reset. The roster
# carries no profile, so a successful take's stdout is exactly its two lines.
ROSTER_T21 = ('[seats.dev]\nnickname="Dev"\nposition="Developer"\n\n'
              '[seats.qa]\nnickname="QA"\nposition="QA"\n\n[seats.ba]\nnickname="BA"\nposition="BA"\n\n'
              '[seats.lead]\nnickname="Lead"\nposition="Lead"\n\n[seats.ring]\nnickname="Ring"\nposition="Ring"\n')
# t23: two legacy seats without profiles, so the CLI take output is exactly handle + seat line.
ROSTER_T23 = ('[seats.dev]\nnickname="Dev"\nposition="Developer"\n\n'
              '[seats.qa]\nnickname="QA"\nposition="QA"\n')


class TestOccupancyLifecycle(ActorBase):
    """SO Task 8 (R9/R12, AC31-AC34): start-command output and retakes, the carried-over live check
    with its no-uniqueness schema, the /clear continuation and the project-change release, and the
    pre-seat handle history of a seat take."""

    def raw_message(self, mid, conv, sender, recipient, **cols):
        """A directly recorded message row; `cols` set any extra column after the insert."""
        self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status,"
                          " created_at, updated_at) VALUES(?,?,?,?, 'body', 'sent', ?, ?)",
                          (mid, recipient, conv, sender, time.time(), time.time()))
        for column, value in cols.items():
            self.conn.execute(f"UPDATE messages SET {column}=? WHERE msg_id=? AND recipient=?",
                              (value, mid, recipient))
        return mid

    def recipients(self, mid):
        return sorted(row[0] for row in self.conn.execute(
            "SELECT recipient FROM messages WHERE msg_id=?", (mid,)))

    def test_t20_start_retake(self):
        # AC31 / §3.6 start CLI: a seat command keeps the session handle and prints the handle, then
        # `seat <address> actor=<id or ->`, then the profile result line.
        self.write_roster(ROSTER_T20)
        rc, out, err = self.register("a1", "dev")
        self.assertEqual(rc, 0, err)
        lines = out.splitlines()
        self.assertEqual(lines[0], "claude-a1")
        self.assertEqual(lines[1], "seat code-writer@p actor=ana")   # unknown model -> the first effective actor
        self.assertIn("profile for seat code-writer delivered", lines)
        first = self.occ("a1")
        self.assertEqual((first["seat"], first["project_id"], first["actor"], first["started_by"]),
                         ("code-writer", "p", "ana", "register"))
        # the row keeps the handle; the seat is reached through the party/address lookup (§3.5)
        self.assertEqual(self.conn.execute("SELECT name FROM sessions WHERE native_id='a1'").fetchone()[0],
                         "claude-a1")
        holder = sessions.get_session(self.conn, "dev", self.PROJECT)
        self.assertEqual((holder["handle"], holder["name"], holder["occupancy"]),
                         ("claude-a1", "code-writer@p", first["id"]))

        # a repeated no-actor-option take preserves the actor and the occupancy id (no churn)
        rc, out, err = self.register("a1", "dev")
        self.assertEqual(rc, 0, err)
        self.assertEqual(out.splitlines()[1], "seat code-writer@p actor=ana")
        self.assertEqual(self.occ("a1")["id"], first["id"])
        self.assertEqual(len(self.occs("dev", "p")), 1)

        # an explicit different valid actor releases the old occupancy and starts its successor
        rc, out, err = self.register("a1", "dev", actor="ben")
        self.assertEqual(rc, 0, err)
        self.assertEqual(out.splitlines()[1], "seat code-writer@p actor=ben")
        second = self.occ("a1")
        self.assertEqual((second["actor"], second["started_by"]), ("ben", f"continued:{first['id']}"))
        old = self.conn.execute("SELECT * FROM occupancies WHERE id=?", (first["id"],)).fetchone()
        self.assertEqual((old["state"], old["ended_reason"]), ("ended", "released"))

        # taking ba releases the caller's pm occupancy
        rc, out, err = self.register("a2", "pm")
        self.assertEqual(rc, 0, err)
        self.assertEqual(out.splitlines()[1], "seat project-manager@p actor=pm")
        rc, out, err = self.register("a2", "ba")
        self.assertEqual(rc, 0, err)
        self.assertEqual(out.splitlines()[1], "seat spec-reviewer@p actor=ba")
        pm = self.occs("pm", "p")[-1]
        self.assertEqual((pm["state"], pm["ended_reason"]), ("ended", "released"))
        self.assertEqual(self.occ("a2")["seat"], "spec-reviewer")
        with self.assertRaises(AnjirError) as caught:
            sessions.get_session(self.conn, "pm@p")
        self.assertIn("vacant", str(caught.exception))
        self.assertEqual(sessions.get_session(self.conn, "ba", self.PROJECT)["handle"], "claude-a2")

        # a non-seat NAME becomes a handle and releases the occupancy (§3.6 start CLI)
        rc, out, err = self.register("a1", "fab")
        self.assertEqual(rc, 0, err)
        self.assertEqual(out.splitlines(), ["fab"])     # not a seat command: the handle only
        self.assertEqual(self.conn.execute("SELECT name FROM sessions WHERE native_id='a1'").fetchone()[0],
                         "fab")
        self.assertIsNone(self.occ("a1"))
        released = self.conn.execute("SELECT * FROM occupancies WHERE id=?", (second["id"],)).fetchone()
        self.assertEqual((released["state"], released["ended_reason"]), ("ended", "released"))
        with self.assertRaises(AnjirError) as caught:
            sessions.get_session(self.conn, "dev@p")
        self.assertIn("vacant", str(caught.exception))

        # AC28 (deferred from t17): registering a seat the project's selection excludes refuses,
        # identically to the send refusal, and writes nothing
        self.pointer("qq", PROJECT_Q_NO_BA)   # seats=["pm"]: ba and dev are selected out of qq
        self.PROJECT = "qq"
        before = self.snapshot()
        rc, out, err = self.register("q1", "ba")
        self.assertEqual(rc, 2)
        self.assertIn("anjir: spec-reviewer is not a seat of project qq", err)
        self.assertEqual(self.snapshot(), before)
        self.assertIsNone(sessions.find_session(self.conn, "claude-q1"))
        # the seat Q keeps selects still registers there
        rc, out, err = self.register("q2", "pm")
        self.assertEqual(rc, 0, err)
        self.assertEqual(out.splitlines()[1], "seat project-manager@qq actor=pm")
        self.assertEqual(self.occ("q2")["project_id"], "qq")

        # an invalid actor and a caller without a project exit 2 without any write (§3.6 occupy)
        self.PROJECT = "p"
        before = self.snapshot()
        rc, out, err = self.register("bad", "dev", actor="ghost")
        self.assertEqual(rc, 2)
        self.assertIn("anjir: unknown actor ghost for seat code-writer", err)
        self.assertEqual(self.snapshot(), before)
        self.PROJECT = None
        rc, out, err = self.register("np", "dev")
        self.assertEqual(rc, 2)
        self.assertIn("anjir: seats need a project", err)
        self.assertEqual(self.snapshot(), before)
        # --actor on a non-seat NAME is exit 2 `--actor needs a seat`
        self.PROJECT = "p"
        rc, out, err = self.register("na", "fab", actor="ana")
        self.assertEqual(rc, 2)
        self.assertIn("anjir: --actor needs a seat", err)
        self.assertEqual(self.snapshot(), before)

    def test_t21_live_rebound(self):
        # AC32 / §1 invariant 7: no schema uniqueness constraint on active occupancies; the check
        # reads the SQL through the table/index metadata.
        table = self.conn.execute("SELECT sql FROM sqlite_master WHERE type='table'"
                                  " AND name='occupancies'").fetchone()
        self.assertIsNotNone(table)
        self.assertNotIn("UNIQUE", table[0].upper())
        indexes = self.conn.execute("SELECT name, sql FROM sqlite_master WHERE type='index'"
                                    " AND tbl_name='occupancies'").fetchall()
        self.assertLessEqual({"occupancies_seat", "occupancies_runtime"}, {r[0] for r in indexes})
        for index in self.conn.execute("PRAGMA index_list(occupancies)"):
            if index["unique"]:  # the only legal unique constraint is the `id` primary key (§3.6)
                columns = [row[2] for row in self.conn.execute(f"PRAGMA index_info({index['name']})")]
                self.assertEqual(columns, ["id"],
                                 f"unique occupancies index {index['name']} on {columns} constrains"
                                 " active seats")
        for name, sql in indexes:
            self.assertNotIn("UNIQUE", (sql or "").upper(), name)
        self.write_roster(ROSTER_T21)

        # alive: the second live session is refused and neither side changes
        rc, out, err = self.register("l1", "dev", socket="/s-l1")
        self.assertEqual(rc, 0, err)
        held = self.occ("l1")
        before = self.snapshot()
        rc, out, err = self.register("l2", "dev", socket="/s-l2")
        self.assertEqual(rc, 2)
        self.assertIn("anjir: seat code-writer in project p is held by a live session (claude l1)", err)
        self.assertEqual(self.snapshot(), before)
        self.assertIsNone(sessions.find_session(self.conn, "claude-l2"))

        # unknown liveness (a Claude row without a socket) also refuses the second session
        rc, out, err = self.register("u1", "qa")
        self.assertEqual(rc, 0, err)
        before = self.snapshot()
        rc, out, err = self.register("u2", "qa", socket="/s-u2")
        self.assertEqual(rc, 2)
        self.assertIn("anjir: seat behavior-verifier in project p is held by a live session (claude u1)", err)
        self.assertEqual(self.snapshot(), before)

        # an adapter error fails closed: the take is refused, never rebound
        rc, out, err = self.register("d1", "ba", socket="/s-d1")
        self.assertEqual(rc, 0, err)
        held_ba = self.occ("d1")
        before = self.snapshot()
        with mock.patch.object(self.fake, "is_alive", side_effect=RuntimeError("probe failed")):
            rc, out, err = self.register("d2", "ba", socket="/s-d2")
        self.assertEqual(rc, 2)
        self.assertIn("anjir: seat spec-reviewer in project p is held by a live session (claude d1)", err)
        self.assertEqual(self.snapshot(), before)
        self.assertEqual(self.occ("d1")["id"], held_ba["id"])
        self.assertIsNone(sessions.find_session(self.conn, "claude-d2"))

        # definitely dead: the rebound is permitted and the take prints its specified lines
        rc, out, err = self.register("e1", "lead", socket="/s-e1")
        self.assertEqual(rc, 0, err)
        old_lead = self.occ("e1")
        self.fake.dead.add("e1")
        rc, out, err = self.register("e2", "lead", socket="/s-e2")
        self.assertEqual(rc, 0, err)
        lines = out.splitlines()
        self.assertEqual((lines[0], lines[1]), ("claude-e2", "seat lead@p actor=lead"))
        rebound = self.conn.execute("SELECT * FROM occupancies WHERE id=?", (old_lead["id"],)).fetchone()
        self.assertEqual((rebound["state"], rebound["ended_reason"]), ("ended", "rebound"))
        self.assertEqual((self.occ("e2")["seat"], self.occ("e2")["native_id"]), ("lead", "e2"))
        self.assertEqual(sessions.get_session(self.conn, "lead", self.PROJECT)["handle"], "claude-e2")

        # a missing session row (an occupancy whose holder row is gone) is definitely dead -> rebound
        rc, out, err = self.register("f1", "ring", socket="/s-f1")
        self.assertEqual(rc, 0, err)
        old_ring = self.occ("f1")
        self.conn.execute("DELETE FROM sessions WHERE native_id='f1'")
        rc, out, err = self.register("f2", "ring", socket="/s-f2")
        self.assertEqual(rc, 0, err)
        ring = self.conn.execute("SELECT * FROM occupancies WHERE id=?", (old_ring["id"],)).fetchone()
        self.assertEqual((ring["state"], ring["ended_reason"]), ("ended", "rebound"))
        self.assertEqual(sessions.get_session(self.conn, "ring", self.PROJECT)["handle"], "claude-f2")

    def test_t22_clear_project_change(self):
        # AC33 / §3.6 binds: /clear continues the occupancy onto the new identity, a known model
        # corrects within the same bind, and a changed/null project ends it project_changed.
        self.write_roster(SHAPE2_3)                       # dev: actors=[ana] model glm-5.3, profile
        rc, out, err = self.register("cs", None)          # a plain sender session in project p
        self.assertEqual(rc, 0, err)
        anjir.open_conversation(self.conn, "c22", "p")
        rc, out, err = self.register("n1", "dev", socket="/s22")   # take; model unknown -> ana
        self.assertEqual(rc, 0, err)
        first = self.occ("n1")
        self.assertEqual((first["actor"], first["started_by"]), ("ana", "register"))
        self.assertEqual(len(self.events("profile_sent")), 1)

        # /clear: same socket, new native id, no --name: continued successor, same actor/address,
        # same party view, and no profile redelivered
        rc, out, err = self.register("n2", None, socket="/s22")
        self.assertEqual(rc, 0, err)
        second = self.occ("n2")
        self.assertEqual((second["native_id"], second["seat"], second["project_id"], second["actor"],
                          second["model"]), ("n2", "code-writer", "p", "ana", None))
        self.assertEqual(second["started_by"], f"continued:{first['id']}")
        old = self.conn.execute("SELECT * FROM occupancies WHERE id=?", (first["id"],)).fetchone()
        self.assertEqual((old["state"], old["ended_reason"]), ("ended", "continued"))
        self.assertEqual(len(self.occs("dev", "p")), 2)
        self.assertEqual(len(self.events("profile_sent")), 1)      # no profile on continuation (§3.10)
        view = sessions.get_session(self.conn, "dev", self.PROJECT)
        self.assertEqual((view["handle"], view["name"], view["occupancy"], view["native_id"]),
                         ("claude-n1", "code-writer@p", second["id"], "n2"))  # same address, new identity

        # a /clear bind storing a contradicting known model corrects in the same bind, still no profile
        rc, out, err = self.register("n3", None, socket="/s22", model="gpt-6-luna")
        self.assertEqual(rc, 0, err)
        successors = [o for o in self.occs("dev", "p") if o["started_by"] == f"continued:{second['id']}"]
        self.assertEqual(len(successors), 1)
        cont = successors[0]
        self.assertEqual((cont["state"], cont["ended_reason"], cont["actor"], cont["native_id"]),
                         ("ended", "released", "ana", "n3"))
        third = self.occ("n3")
        self.assertEqual((third["actor"], third["model"], third["started_by"]),
                         (None, "gpt-6-luna", f"continued:{cont['id']}"))
        self.assertEqual(len(self.occs("dev", "p")), 4)
        self.assertEqual(len(self.events("profile_sent")), 1)

        # a bind in another project ends the occupancy project_changed with the stderr line and
        # takes no seat in the new project (§3.6 binds, §3.4 ceiling (c))
        self.PROJECT = "zz"
        rc, out, err = self.register("n3", None, socket="/s22")
        self.assertEqual(rc, 0, err)
        self.assertIn("anjir: seat code-writer@p released: this session is now in project zz", err)
        ended = self.conn.execute("SELECT * FROM occupancies WHERE id=?", (third["id"],)).fetchone()
        self.assertEqual((ended["state"], ended["ended_reason"]), ("ended", "project_changed"))
        self.assertEqual(len(self.occs("dev", "p")), 4)               # no new occupancy
        self.assertEqual(self.conn.execute("SELECT project_id FROM sessions WHERE native_id='n3'")
                         .fetchone()[0], "zz")
        # the old state refuses a send to its address
        with self.assertRaises(AnjirError) as caught:
            anjir.send(self.conn, "c22", "claude-cs", ["dev@p"], "x", adapters=self.ad)
        self.assertIn("vacant", str(caught.exception))

        # a null project releases too, announcing the `none` project key
        self.PROJECT = "p"
        rc, out, err = self.register("n5", None)
        self.assertEqual(rc, 0, err)
        self.take("n5", "dev")                                  # occupy directly: no profile side effect
        fifth = self.occ("n5")
        self.assertEqual((fifth["seat"], fifth["project_id"]), ("code-writer", "p"))
        self.PROJECT = None
        rc, out, err = self.register("n5", None)
        self.assertEqual(rc, 0, err)
        self.assertIn("anjir: seat code-writer@p released: this session is now in project none", err)
        fifth = self.conn.execute("SELECT * FROM occupancies WHERE id=?", (fifth["id"],)).fetchone()
        self.assertEqual((fifth["state"], fifth["ended_reason"]), ("ended", "project_changed"))
        self.assertEqual(len(self.occs("dev", "p")), 5)               # still no new occupancy
        self.assertEqual(len(self.events("profile_sent")), 1)

    def test_t23_handle_history(self):
        # AC34 / §3.6 step 6: pre-seat handle rows follow the address for this project's and the
        # cross-project conversations, foreign-project rows stay, duplicate recipient keys follow
        # through UPDATE OR IGNORE, and a notices conflict rolls the whole take back.
        self.write_roster(ROSTER_T23)
        anjir.open_conversation(self.conn, "cp", "p")
        anjir.open_conversation(self.conn, "cx", "qq", cross_project=True)
        anjir.open_conversation(self.conn, "cq", "qq")
        handle = "claude-h1"                 # the handle `register --name dev` creates for sid h1
        # inbox, pending verdict request, blocking request and verdict adoption, all at the handle
        self.raw_message("m1", "cp", "claude-ask", handle)
        self.raw_message("m2", "cp", "claude-ask", handle, asks_verdict=1)
        self.raw_message("q1", "cp", handle, "claude-ask")
        self.raw_message("b1", "cp", "claude-ask", handle, verdict="blocking", reply_to="q1")
        self.raw_message("v1", "cp", "claude-ask", handle, verdict_adopted_by=handle)
        # cross_project follows the address; the foreign project's rows stay at the handle
        self.raw_message("m4", "cx", "claude-ask", handle)
        self.raw_message("m5", "cq", "claude-ask", handle)
        # duplicate recipient key: (msg_id, recipient) already exists at the future address
        self.raw_message("dup", "cp", "claude-ask", "dev@p")
        self.raw_message("dup", "cp", "claude-ask", handle)
        self.assertEqual([x["msg_id"] for x in anjir.open_blocks(self.conn, requester=handle)], ["b1"])
        self.assertIn("m1", anjir.inbox_text(self.conn, handle))
        count = self.conn.execute("SELECT COUNT(*) FROM messages").fetchone()[0]

        # the CLI seat take: the handle first, the seat line second, and every row follows the address
        rc, out, err = self.register("h1", "dev")
        self.assertEqual(rc, 0, err)
        lines = out.splitlines()
        self.assertEqual((lines[0], lines[1]), ("claude-h1", "seat code-writer@p actor=dev"))
        # the sessions row keeps the handle; the address lives only in the occupancy/party view
        self.assertEqual(self.conn.execute("SELECT name FROM sessions WHERE native_id='h1'").fetchone()[0],
                         "claude-h1")
        self.assertEqual(self.recipients("m1"), ["code-writer@p"])          # the inbox follows
        self.assertEqual(self.recipients("m2"), ["code-writer@p"])          # the pending verdict request follows
        self.assertEqual(self.recipients("v1"), ["code-writer@p"])          # the verdict adoption follows
        self.assertEqual(self.conn.execute("SELECT sender FROM messages WHERE msg_id='q1'").fetchone()[0],
                         "code-writer@p")  # the requester's own question follows, so the block gates the seat
        self.assertEqual(self.recipients("b1"), ["code-writer@p"])          # ... the seat, not the old handle
        self.assertEqual(self.recipients("m4"), ["code-writer@p"])          # cross_project follows
        self.assertEqual(self.recipients("m5"), ["claude-h1"])      # the foreign project's rows stay
        self.assertIn("m1", anjir.inbox_text(self.conn, "code-writer@p"))
        self.assertNotIn("m1", anjir.inbox_text(self.conn, handle))
        self.assertEqual([x["msg_id"] for x in anjir.open_blocks(self.conn, requester="code-writer@p")], ["b1"])
        self.assertEqual([x["msg_id"] for x in anjir.open_blocks(self.conn, requester=handle)], [])
        # UPDATE OR IGNORE: the conflicting duplicate stays at the handle and nothing is deleted
        self.assertEqual(self.recipients("dup"), ["claude-h1", "dev@p"])
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM messages").fetchone()[0], count)

        # a notices conflict rolls the whole take back: no row, no occupancy, no moved message
        self.raw_message("m6", "cp", "claude-ask", "claude-h2")
        self.conn.execute("INSERT INTO notices(msg_id, recipient, condition) VALUES(?,?,?)",
                          ("m6", "claude-h2", "n"))
        self.conn.execute("INSERT INTO notices(msg_id, recipient, condition) VALUES(?,?,?)",
                          ("m6", "behavior-verifier@p", "n"))     # already there: moving the notice collides on it
        rc, out, err = self.register("h2", "qa")
        self.assertEqual(rc, 1)                    # the sqlite conflict surfaces as an error exit
        self.assertIn("UNIQUE constraint", err)
        self.assertIsNone(sessions.find_session(self.conn, "claude-h2"))
        self.assertEqual(self.recipients("m6"), ["claude-h2"])
        self.assertEqual(sorted(row[0] for row in self.conn.execute(
            "SELECT recipient FROM notices WHERE msg_id='m6'")), ["behavior-verifier@p", "claude-h2"])
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM occupancies WHERE seat='behavior-verifier'"
                                           " AND state='active'").fetchone()[0], 0)


class TestContextPointers(ActorBase):
    """SO Task 9 (R10, AC21): the actor context is pointers only; a missing file is a warning, and an
    opaque harness_ref is displayed without touching the filesystem."""

    def test_t10_context_pointers(self):
        self.write_roster(ROSTER_T09)
        present = os.path.join(self.tmp.name, "transcript.jsonl")
        with open(present, "w") as handle:
            handle.write("x\n")
        missing = os.path.join(self.tmp.name, "gone.jsonl")
        # a live-session transcript pointer, a run log + opaque harness_ref, and a per-seat handoff key
        self.conn.execute("INSERT INTO lineages(key, harness, native_id, transcript, updated_at)"
                          " VALUES('k1','claude','sid',?,1)", (present,))
        self.conn.execute("INSERT INTO lineages(key, harness, native_id, transcript, updated_at)"
                          " VALUES('k2','claude','sid2',?,2)", (missing,))
        self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                          "started_at,ended_at,seat_address,harness_ref) VALUES('r-ctx','so9','develop',"
                          "'dev','m','p','claude','/w','/w/ctx.log',5.0,6.0,'dev@p','harness-id-42')")
        self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                          "started_at,ended_at,seat_address,harness_ref) VALUES('r-abs','so9','develop',"
                          "'dev','m','p','claude','/w',?,6.0,7.0,'dev@p',?)",
                          (os.path.join(self.tmp.name, "gone.log"), missing))
        self.conn.execute("INSERT INTO handoffs(id, key, project_id, cwd, author_harness, author_native,"
                          " author_name, title, body, state, created_at, updated_at)"
                          " VALUES('w1','seat:dev@p','p','/w','claude','sid','claude-a1','t','b','open',1,1)")

        # FIX-1 minor6: compatibility helpers and doctor share one pointer implementation.
        self.assertIs(views.context_pointers, occupancy.context_pointers)
        self.assertIs(views.context_pointer_warnings, occupancy.context_pointer_warnings)
        self.assertIs(views.origin_pairs, occupancy.origin_pairs)
        self.assertIs(views.stale_open_run_findings, occupancy.stale_open_run_findings)
        # every pointer is readable and none is captured or rewritten
        pointers = views.context_pointers(self.conn)
        kinds = [p["kind"] for p in pointers]
        self.assertIn("transcript", kinds)
        self.assertIn("run-log", kinds)
        self.assertIn("harness-ref", kinds)
        self.assertIn("seat-handoff", kinds)
        self.assertEqual([p["ref"] for p in pointers if p["kind"] == "transcript"], [present, missing])
        self.assertEqual([p["ref"] for p in pointers if p["kind"] == "seat-handoff"], ["seat:dev@p"])
        self.assertIn("harness-id-42", [p["ref"] for p in pointers if p["kind"] == "harness-ref"])

        # a removed transcript/log and an absolute-path harness_ref are warnings, never an error
        warnings = views.context_pointer_warnings(self.conn)
        by_kind = {w["kind"] for w in warnings}
        self.assertEqual(by_kind, {"transcript", "run-log", "harness-ref"})
        self.assertIn(missing, [w["ref"] for w in warnings if w["kind"] == "transcript"])
        self.assertNotIn(present, [w["ref"] for w in warnings if w["kind"] == "transcript"])
        # the opaque harness id is displayed without a filesystem error and is never a warning
        self.assertNotIn("harness-id-42", [w["ref"] for w in warnings if w["kind"] == "harness-ref"])

        # no exit failure: the same read on a fresh connection keeps working and writes nothing
        before = {t: [tuple(r) for r in self.conn.execute(f"SELECT * FROM {t} ORDER BY rowid")]
                  for t in ("lineages", "seat_runs", "handoffs")}
        self.assertEqual(views.context_pointers(self.conn)[0]["kind"], "transcript")
        self.assertEqual({t: [tuple(r) for r in self.conn.execute(f"SELECT * FROM {t} ORDER BY rowid")]
                          for t in ("lineages", "seat_runs", "handoffs")}, before)

        # PX8 Task 1: only an executed seat's run log is a pointer (refusal/PM logs never exist); legacy
        # kind-less rows stay executed, and an opaque harness_ref is preserved for every kind.
        for rid, kind, ref in (("r-px8-refusal", "refusal", "harness-id-ref"),
                               ("r-px8-pm", "pm-session", None),
                               ("r-px8-executed", "seat", "harness-id-exec")):
            self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                              "started_at,ended_at,seat_address,harness_ref,kind) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                              (rid, "so9", "develop", "dev", "m", "p", "claude", "/w",
                               os.path.join(self.tmp.name, rid + ".log"), 8.0, 9.0, "dev@p", ref, kind))
        pointers = views.context_pointers(self.conn)
        run_log_ids = [p["id"] for p in pointers if p["kind"] == "run-log"]
        self.assertNotIn("r-px8-refusal", run_log_ids)
        self.assertNotIn("r-px8-pm", run_log_ids)
        self.assertIn("r-px8-executed", run_log_ids)
        self.assertIn("r-ctx", run_log_ids)  # legacy kind-less pointer still works
        harness_refs = [p["ref"] for p in pointers if p["kind"] == "harness-ref"]
        self.assertIn("harness-id-ref", harness_refs)
        self.assertIn("harness-id-exec", harness_refs)
        warnings = views.context_pointer_warnings(self.conn)
        warned = [w.get("id") for w in warnings if w["kind"] == "run-log"]
        self.assertNotIn("r-px8-refusal", warned)
        self.assertNotIn("r-px8-pm", warned)
        self.assertIn("r-px8-executed", warned)

        # A pre-PX8 kind-less ledger (read-only in production) still emits its historical run-log pointer.
        legacy = sqlite3.connect(":memory:")
        legacy.row_factory = sqlite3.Row
        try:
            legacy.execute("CREATE TABLE seat_runs(id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL,"
                           " seat TEXT NOT NULL, model TEXT NOT NULL, project_id TEXT, command TEXT NOT NULL,"
                           " cwd TEXT NOT NULL, log TEXT NOT NULL, started_at REAL NOT NULL, ended_at REAL,"
                           " exit_code INTEGER, verdict TEXT, verdict_line TEXT, override_reason TEXT,"
                           " actor TEXT, seat_address TEXT, harness_ref TEXT)")
            legacy.execute("CREATE TABLE lineages(key TEXT PRIMARY KEY, harness TEXT, native_id TEXT,"
                           " transcript TEXT, updated_at REAL)")
            legacy.execute("CREATE TABLE handoffs(id TEXT PRIMARY KEY, key TEXT, created_at REAL)")
            legacy.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                           "started_at,seat_address) VALUES('r-legacy','so9','develop','dev','m','p',"
                           "'claude','/w','/w/legacy.log',1.0,'dev@p')")
            try:
                legacy_pointers = views.context_pointers(legacy)
            except Exception as error:  # noqa: BLE001 - absence of kind must not break a legacy reader
                self.fail(f"context_pointers on a kind-less ledger raised {type(error).__name__}: "
                          f"{error} (legacy run-log pointers need the kind-absent fallback)")
            self.assertEqual([p["ref"] for p in legacy_pointers if p["kind"] == "run-log"],
                             ["/w/legacy.log"])
        finally:
            legacy.close()


# ---------- SO Task 10: project-scoped handover and connection-scoped handoffs (AC35-AC38) ----------

# Two explicit actors with different models, plus a second seat, so the D4 selector and the
# `--to`/`--backup` handle rule can be exercised.
ROSTER_T24 = ('[seats.pm]\nnickname="PM"\nposition="PM"\nprofile="PM-PROFILE"\nactors=["pma","pmb"]\n\n'
              '[seats.ba]\nnickname="BA"\nposition="BA"\n\n'
              '[actors.pma]\nname="PM A"\nmodel="glm-5.3"\n\n'
              '[actors.pmb]\nname="PM B"\nmodel="gpt-6-luna"\n')


class TestHandoverTransfer(ActorBase):
    """SO Task 10 (R11, R13; AC35-AC38): accept transfers occupancy without renaming, the offer/accept are
    address-scoped, and `_seat_of` reads a connection-scoped call scope."""

    SHAPE = ROSTER_T24

    def setUp(self):
        super().setUp()
        self.file = os.path.join(self.tmp.name, "state.md")
        with open(self.file, "w") as f:
            f.write("state\n")

    def offer(self, env="h1", **kw):
        return core_handover.handover_offer(self.conn, "pm", self.file,
                                            env={"CLAUDE_CODE_SESSION_ID": env}, **kw)

    def accept(self, env="rx", **kw):
        return core_handover.handover_accept(self.conn, "pm", adapters=self.ad,
                                             env={"CLAUDE_CODE_SESSION_ID": env}, **kw)

    def open_offer(self):
        return self.conn.execute("SELECT * FROM handovers WHERE state='open'").fetchone()

    def occupancies(self, native):
        return self.conn.execute("SELECT * FROM occupancies WHERE native_id=? ORDER BY rowid",
                                 (native,)).fetchall()

    def send(self, frm, to, text, **kw):
        return anjir.send(self.conn, "c1", frm, to if isinstance(to, list) else [to], text,
                          adapters=self.ad, **kw)[0]

    def clear_seat(self, seat="pm"):
        """End the address's active occupancy so the next phase can start clean."""
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='test'"
                          " WHERE seat=? AND state='active'", (occupancy.canonical_seat(seat),))

    def test_t24_handover_transfer(self):
        # AC35: accept changes occupancy without any session-name mutation; the open block/request still
        # gates the receiver; provenance is unchanged; the new actor comes from the explicit choice or the
        # receiver model; a failed validation leaves the sender and offer intact.
        self.register("h1", "pm")
        self.register("rx", None, model="gpt-6-luna")  # receiver model -> D4 chooses pmb
        self.register("rx2", None)                      # unknown model -> explicit actor path
        anjir.open_conversation(self.conn, "c1", "p")
        q = self.send("pm@p", ["claude-rx"], "please review")
        b = self.send("claude-rx", ["pm@p"], "blocking: fix x", reply_to=[q])
        self.conn.execute("UPDATE messages SET verdict='blocking' WHERE msg_id=?", (b,))
        self.assertEqual([x["msg_id"] for x in anjir.open_blocks(self.conn, requester="project-manager@p")], [b])

        text = self.offer()
        oid = self.open_offer()["id"]
        self.assertIn("you still hold project-manager", text)
        self.fake.model = "gpt-6-luna"  # the receiver's discovered model -> D4 actor pmb
        self.assertEqual(self.accept(), "you now hold seat project-manager (from claude-h1)")
        # no session-name mutation: both handles are unchanged, only the occupancy moved
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "h1")["handle"], "claude-h1")
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "rx")["handle"], "claude-rx")
        self.assertEqual(self.conn.execute("SELECT name FROM sessions WHERE native_id='h1'").fetchone()[0],
                         "claude-h1")
        self.assertEqual(self.conn.execute("SELECT name FROM sessions WHERE native_id='rx'").fetchone()[0],
                         "claude-rx")
        # the offer row keeps the sender handle and the address
        o = self.conn.execute("SELECT * FROM handovers WHERE id=?", (oid,)).fetchone()
        self.assertEqual((o["seat"], o["from_name"], o["state"]), ("project-manager@p", "claude-h1", "accepted"))
        # sender ended `handover:<id>`, receiver started `handover:<id>` with the D4/actor choice
        sender = self.occupancies("h1")[-1]
        self.assertEqual((sender["state"], sender["ended_reason"]), ("ended", f"handover:{oid}"))
        receiver = self.occ("rx")
        self.assertEqual((receiver["seat"], receiver["project_id"], receiver["started_by"], receiver["actor"]),
                         ("project-manager", "p", f"handover:{oid}", "pmb"))
        # the address history (block/request) still gates the receiver
        self.assertEqual([x["msg_id"] for x in anjir.open_blocks(self.conn, requester="project-manager@p")], [b])
        self.assertIn("blocking: fix x", anjir.inbox_text(self.conn, "project-manager@p"))
        self.assertEqual(self.conn.execute("SELECT sender FROM messages WHERE msg_id=?", (q,)).fetchone()[0],
                         "project-manager@p")
        # explicit actor path; the holder retakes the seat after the receiver's occupancy ends
        self.clear_seat()
        self.take("h1", "pm")
        self.offer()
        self.fake.model = None  # unknown receiver model permits the explicit actor
        self.assertEqual(core_handover.handover_accept(self.conn, "pm", adapters=self.ad,
                                                       env={"CLAUDE_CODE_SESSION_ID": "rx2"}, actor="pma"),
                         "you now hold seat project-manager (from claude-h1)")
        self.assertEqual(self.occ("rx2")["actor"], "pma")
        # a failed validation (unknown explicit actor) rolls the transfer back and leaves the offer open
        self.clear_seat()
        self.take("h1", "pm")
        self.offer()
        before = self.snapshot()
        with self.assertRaises(AnjirError):
            core_handover.handover_accept(self.conn, "pm", adapters=self.ad,
                                          env={"CLAUDE_CODE_SESSION_ID": "rx2"}, actor="ghost")
        self.assertEqual(self.snapshot(), before)
        self.assertIsNotNone(self.open_offer())
        self.assertEqual(self.occ("h1")["state"], "active")

    def test_t25_handover_scope_targets(self):
        # AC36: another project's accept finds no offer; a seated --to is refused, a seated backup is allowed
        # but cannot accept; the correct unseated target accepts.
        self.register("h1", "pm")
        self.register("rx", None)
        self.register("br", None)
        self.PROJECT = "qq"
        self.register("q1", None)
        self.PROJECT = "p"
        self.offer()
        with self.assertRaises(AnjirError) as caught:
            core_handover.handover_accept(self.conn, "pm", adapters=self.ad,
                                          env={"CLAUDE_CODE_SESSION_ID": "q1"})
        self.assertIn("no open offer for seat project-manager", str(caught.exception))
        self.assertIsNotNone(self.open_offer())
        # a seated --to handle is refused at offer time
        self.take("br", "ba")
        with self.assertRaises(AnjirError) as caught:
            self.offer(to="claude-br")
        self.assertIn("holds seat spec-reviewer@p; a session holds one seat", str(caught.exception))
        # a seated backup is permitted, but cannot accept while seated
        core_handover.handover_cancel(self.conn, "pm", env={"CLAUDE_CODE_SESSION_ID": "h1"})
        self.offer(backup="claude-br")
        with self.assertRaises(AnjirError) as caught:
            core_handover.handover_accept(self.conn, "pm", adapters=self.ad,
                                          env={"CLAUDE_CODE_SESSION_ID": "br"})
        self.assertIn("you hold seat spec-reviewer@p; a session holds one seat", str(caught.exception))
        self.assertIsNotNone(self.open_offer())
        # the unseated correct target accepts
        self.assertEqual(self.accept(), "you now hold seat project-manager (from claude-h1)")
        self.assertEqual(anjir.session_by_native(self.conn, "claude", "rx")["name"], "project-manager@p")

    def test_t26_lifecycle(self):
        # AC37: handover/rebound/released/continued/project_changed timestamps and reasons; age alone never
        # ends an occupancy; referenced provenance ids stay readable; no delete path; stale runs unchanged.
        self.register("h1", "pm")
        self.conn.execute("UPDATE occupancies SET started_at=1.0 WHERE seat='pm' AND state='active'")
        self.assertEqual(self.occ("h1")["state"], "active")  # age alone never ends it
        self.register("rx", None)
        self.offer()
        oid = self.open_offer()["id"]
        self.accept()
        ended = self.occupancies("h1")[-1]
        self.assertEqual((ended["state"], ended["ended_reason"]), ("ended", f"handover:{oid}"))
        self.assertIsNotNone(ended["ended_at"])
        self.assertIsNotNone(self.conn.execute("SELECT 1 FROM occupancies WHERE id=?", (ended["id"],)).fetchone())
        # released: an explicit actor change ends the old occupancy `released`
        self.clear_seat()
        self.register("r1", "pm", socket="/s-r1", model="gpt-6-luna")  # actor pmb
        self.register("r1", "pm", socket="/s-r1", actor="pma")
        self.assertEqual(self.occupancies("r1")[0]["ended_reason"], "released")
        # continued: /clear (same socket, new native id) ends `continued`
        self.clear_seat()
        self.register("c1", "pm", socket="/s-c1")
        self.register("c2", None, socket="/s-c1")
        self.assertEqual(self.occupancies("c1")[0]["ended_reason"], "continued")
        # rebound: a definitely dead holder's address is retaken and ended `rebound`
        self.clear_seat()
        self.register("d1", "pm", socket="/s-d1")
        self.fake.dead.add("d1")
        self.register("d2", "pm", socket="/s-d2")
        self.assertEqual(self.occupancies("d1")[-1]["ended_reason"], "rebound")
        # project_changed: a bind in another project releases the address
        self.clear_seat()
        self.register("p1", "pm", socket="/s-p1")
        self.PROJECT = "qq"
        self.register("p1", None, socket="/s-p1")
        self.assertEqual(self.occupancies("p1")[-1]["ended_reason"], "project_changed")
        # no delete path in the occupancy module, and a stale run row is untouched
        self.assertNotIn("DELETE FROM OCCUPANCIES", open(occupancy.__file__).read().upper())
        self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                          "actor,seat_address) VALUES('r-old','so','dev','pm','m','p','cmd','/w','/w/l',1.0,'x','pm@p')")
        self.take("d2", "ba")
        self.assertEqual(self.conn.execute("SELECT * FROM seat_runs WHERE id='r-old'").fetchone()["actor"], "x")

    def test_t27_handoff_scope(self):
        # AC38: B's wrap does not supersede A; claim only the address; `_seat_of` stays handoffs-owned; the
        # scope comes from the served DB despite a foreign ANJIR_DB; absent context fails closed and resets.
        self.assertEqual(handoffs._seat_of.__module__, "anjirlib.core.handoffs")
        self.assertIs(anjir._seat_of, handoffs._seat_of)
        self.assertIsNone(handoffs._seat_of("pm@p"))  # absent scope fails closed
        with occupancy.party_scope(self.conn):
            self.assertEqual(handoffs._seat_of("pm@p"), "pm@p")
            self.assertIsNone(handoffs._seat_of("pm"))       # a bare seat id is not an address
            self.assertIsNone(handoffs._seat_of("nope@p"))   # not an installation seat
        try:
            with occupancy.party_scope(self.conn):
                raise RuntimeError("boom")
        except RuntimeError:
            pass
        self.assertIsNone(handoffs._seat_of("pm@p"))  # reset on exception
        # a foreign ANJIR_DB must not change the served connection's scope
        foreign = os.path.join(self.tmp.name, "foreign")
        os.makedirs(foreign, exist_ok=True)
        with open(os.path.join(foreign, "roster.toml"), "w") as f:
            f.write('[seats.other]\nnickname="Other"\nposition="X"\n')
        foreign_state = os.path.join(foreign, "state.db")
        fconn = db.connect(foreign_state)
        seed_config(fconn, '[seats.other]\nnickname="Other"\nposition="X"\n')
        fconn.close()
        original_db = os.environ.get("ANJIR_DB")
        os.environ["ANJIR_DB"] = os.path.join(foreign, "state.db")
        try:
            with occupancy.party_scope(self.conn):
                self.assertEqual(handoffs._seat_of("pm@p"), "pm@p")
                self.assertIsNone(handoffs._seat_of("other@p"))
        finally:
            if original_db is None:
                os.environ.pop("ANJIR_DB", None)
            else:
                os.environ["ANJIR_DB"] = original_db
        # wrap in project B does not supersede project A; claim only its own address
        a = anjir.write_handoff(self.conn, "claude", "ha", "pm@p", self.tmp.name, "A", "A-BODY")[0]
        b = anjir.write_handoff(self.conn, "claude", "hb", "pm@q", self.tmp.name, "B", "B-BODY")[0]
        self.assertEqual(self.conn.execute("SELECT state FROM handoffs WHERE id=?", (a,)).fetchone()[0], "open")
        self.assertEqual(handoffs._seat_handoff(self.conn, "pm@p")["id"], a)
        self.assertEqual(handoffs._seat_handoff(self.conn, "pm@q")["id"], b)


# ---------- SO Task 11: profile delivery and occupancy provenance (AC39-AC41) ----------

# t28: a fully labelled seat (position/duties/profile/expertise plus two explicit actors with
# personas), a profile-less seat, a legacy seat, an explicit-empty actor list and a lone-profile
# seat, so every delivery point and every omission can be exercised from one roster.
ROSTER_T28 = ('[seats.dev]\nnickname="Dev Nick"\nposition="Developer"\nduties="write code"\n'
              'profile="DEV-PROFILE-TEXT"\nexpertise=["testing", "review"]\n'
              'character="seat-character"\nactors=["ana","ben"]\n\n'
              '[actors.ana]\nname="Ana Analyst"\nmodel="glm-5.3"\npersona="ANA-PERSONA"\n\n'
              '[actors.ben]\nname="Ben Builder"\nmodel="glm-5.3"\npersona="BEN-PERSONA"\n\n'
              '[seats.solo]\nnickname="Solo"\nposition="Solo Role"\nprofile="SOLO-PROFILE"\n\n'
              '[seats.blank]\nnickname="Blank"\nposition="Blank Role"\n\n'
              '[seats.legacy]\nnickname="Leg"\nposition="Legacy Role"\nprofile="LEG-PROFILE"\n\n'
              '[seats.none]\nnickname="None Nick"\nposition="No Actor"\nprofile="NONE-PROFILE"\n'
              'actors=[]\n')
# The exact §3.10 text for dev with actor ana (full order, persona as character, expertise line).
DEV_TEXT = ("[anjir profile seat=code-writer]\nYour seat in this team. Keep it for the whole session; `anjir whoami` "
            "prints it again. Information only: do not reply to this message.\n\nposition: Developer\n"
            "duties: write code\nnickname: Dev Nick\ncharacter: ANA-PERSONA\nexpertise: testing, review\n\n"
            "DEV-PROFILE-TEXT")


class TestProfileDelivery(ActorBase):
    """SO Task 11 (R14, AC39-AC41): the moved profile delivery, its ownership identity and the
    nullable occupancy provenance on new writes."""

    SHAPE = ROSTER_T28

    def setUp(self):
        super().setUp()
        self.file = os.path.join(self.tmp.name, "state.md")
        with open(self.file, "w") as handle:
            handle.write("state\n")

    def profile_events(self):
        return self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='profile_sent'").fetchone()[0]

    def failed_events(self):
        return self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='profile_failed'").fetchone()[0]

    def release(self, seat):
        """Simulate the current holder's release so the next take of the address is admitted."""
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='test'"
                          " WHERE seat=? AND state='active'", (occupancy.canonical_seat(seat),))

    def codex_name(self, thread, seat):
        sdir = os.path.join(os.environ["CODEX_HOME"], "sessions", "x")
        os.makedirs(sdir, exist_ok=True)
        with open(os.path.join(sdir, f"rollout-2026-x-{thread}.jsonl"), "w") as handle:
            handle.write(json.dumps({"type": "turn_context", "payload": {"cwd": "/w"}}) + "\n")
        out = io.StringIO()
        with mock.patch.object(sessions.adapters_module, "ADAPTERS", self.ad), \
             contextlib.redirect_stdout(out):
            rc = anjir.main(["name", "--codex-thread", thread, seat])
        return rc, out.getvalue()

    def test_pi3_profile_producer_shares_head(self):
        """PI3 Task 3 R2/AC3: profile_text builds its first line with the one shared builder; the text is
        byte-identical and Pi's strict grammar accepts it."""
        from anjirlib.core.adapters import Pi
        spy = mock.Mock(wraps=adapters_module._side_head_text)
        with mock.patch.object(adapters_module, "_side_head_text", spy):
            text = occupancy.profile_text("pm", {"profile": "BODY]", "position": "PM", "nickname": "P"},
                                          {}, None, "pm")
        spy.assert_called_once_with("profile", seat="pm")
        self.assertEqual(text, "[anjir profile seat=pm]\n" + occupancy._PROFILE_INFO
                         + "\n\nposition: PM\nnickname: P\n\nBODY]")
        header, head_id = Pi._side_head(text)
        self.assertEqual(header, "[anjir profile seat=pm] ")
        self.assertRegex(head_id, r"^head:pm#m-[0-9a-f]{12}$")

    def test_t28_profile_points(self):
        # AC39: the spy sees delivery at the initial register, the repeated register, `name` and
        # handover accept only; the text carries header/fields/persona/nickname/expertise/profile;
        # an empty profile delivers nothing; a failing adapter returns False without undoing the bind;
        # and no correction/continuation/migration delivers a profile.
        spy = mock.Mock(wraps=occupancy.send_profile)
        saved_cb = core_handover._send_profile_callback
        with mock.patch.object(occupancy, "_send_profile", spy), \
             mock.patch.object(core_handover, "_send_profile_callback", spy):
            self.addCleanup(core_handover._bind_send_profile, saved_cb)

            # 1. initial explicit register --name: exactly one delivery, exact text and event
            rc, out, err = self.register("d1", "dev")
            self.assertEqual(rc, 0, err)
            self.assertEqual(spy.call_count, 1)
            self.assertIn("profile for seat code-writer delivered", out)
            self.assertEqual(self.fake.sent, [("d1", DEV_TEXT)])
            detail = self.events("profile_sent")[0]
            self.assertEqual(detail, {"seat": "code-writer", "session": "claude:d1", "error": None})

            # 2. repeated explicit register of the same seat re-delivers (C1 §4)
            rc, out, err = self.register("d1", "dev")
            self.assertEqual(rc, 0, err)
            self.assertEqual(spy.call_count, 2)
            self.assertEqual(self.profile_events(), 2)

            # 3. the Codex `name` arm delivers to the new holder
            self.release("dev")
            rc, out = self.codex_name("t9", "dev")
            self.assertEqual(rc, 0, out)
            self.assertEqual(spy.call_count, 3)
            self.assertTrue(any(t == DEV_TEXT for _n, t in self.fake.sent if _n == "t9"))

            # 4. handover accept delivers to the receiver
            self.release("dev")
            rc, out, err = self.register("s1", "solo")
            self.assertEqual(rc, 0, err)
            self.assertIn("profile for seat solo delivered", out)
            self.assertEqual(self.fake.sent[-1], ("s1", self.fake.sent[-1][1]))
            self.assertIn("SOLO-PROFILE", self.fake.sent[-1][1])
            self.assertEqual(spy.call_count, 4)
            self.register("rx", None)
            core_handover.handover_offer(self.conn, "solo", self.file,
                                         env={"CLAUDE_CODE_SESSION_ID": "s1"})
            core_handover.handover_accept(self.conn, "solo", adapters=self.ad,
                                          env={"CLAUDE_CODE_SESSION_ID": "rx"})
            self.assertEqual(spy.call_count, 5)
            rx_texts = [t for n, t in self.fake.sent if n == "rx"]
            self.assertEqual(len(rx_texts), 1)
            self.assertIn("SOLO-PROFILE", rx_texts[0])

            # 5. a profile-less seat and a non-seat handle deliver nothing
            before = spy.call_count
            self.register("b1", "blank")
            self.register("n1", "not-a-seat")
            self.assertEqual(spy.call_count, before + 2)  # the CLI calls the seam; it returns None
            self.assertEqual(self.profile_events(), 5)
            self.assertEqual(self.failed_events(), 0)

            # 6. a null actor omits the character line; a legacy seat uses its nickname
            self.register("nn", "none")
            text = [t for n, t in self.fake.sent if n == "nn"][-1]
            self.assertIn("nickname: None Nick", text)
            self.assertNotIn("character:", text)
            self.assertIn("NONE-PROFILE", text)

            # 7. a failing adapter returns False, records profile_failed and never undoes the bind
            self.release("dev")
            self.fake.dead.add("dead1")
            rc, out, err = self.register("dead1", "dev")
            self.assertEqual(rc, 0, err)
            self.assertIn("profile for seat code-writer not delivered: not_alive; run anjir whoami", out)
            self.assertEqual(self.failed_events(), 1)
            self.assertEqual(sessions.get_session(self.conn, "dev", self.PROJECT)["native_id"], "dead1")

            # 8. no profile on a /clear continuation (the successor reuses the address/actor)
            counts = (self.profile_events(), self.failed_events())
            rc, out, err = self.register("k1", "legacy", socket="/sk")
            self.assertEqual(rc, 0, err)
            self.assertIn("profile for seat legacy delivered", out)
            rc, out, err = self.register("k2", None, socket="/sk")
            self.assertEqual(rc, 0, err)
            self.assertNotIn("profile for seat", out)
            self.assertEqual(self.occs("legacy", "p")[0]["ended_reason"], "continued")
            self.assertEqual((self.profile_events(), self.failed_events()), (counts[0] + 1, counts[1]))
            # 9. a known-model correction through the core bind starts a successor, still no profile
            before_occ = self.occ("dead1")           # holds dev with actor ana, model unknown
            counts = (self.profile_events(), self.failed_events())
            self.bind("dead1", "gpt-6-luna")        # matches no dev actor -> null-actor successor
            corrected = self.occ("dead1")
            self.assertNotEqual(corrected["id"], before_occ["id"])
            self.assertEqual(corrected["started_by"], f"continued:{before_occ['id']}")
            self.assertEqual((self.profile_events(), self.failed_events()), counts)
        # the source itself never delivers from a correction/continuation/migration path
        for fn in (occupancy.on_bind, occupancy.migrate_seats, occupancy.occupy):
            self.assertNotIn("send_profile", inspect.getsource(fn))

    def test_t29_profile_ownership(self):
        # AC40: the definition moved by identity to occupancy; the facade re-exports it, the handover
        # callback is the same function, the owner map says occupancy, and no CLI definition remains.
        self.assertIs(occupancy._send_profile, occupancy.send_profile)
        self.assertIs(anjir._send_profile, occupancy.send_profile)
        self.assertIs(core_handover._send_profile_callback, occupancy.send_profile)
        self.assertEqual(MOVED_NAME_OWNERS["_send_profile"], "occupancy")
        with open(cli_main.__file__) as handle:
            cli_defs = {n.name for n in ast.parse(handle.read()).body if isinstance(n, ast.FunctionDef)}
        self.assertNotIn("_send_profile", cli_defs)
        # the frozen facade inventory still lists the name, and the callback seam is not a moved name
        surface = os.path.join(os.path.dirname(os.path.abspath(anjir.__file__)), "testdata",
                               "import_surface.txt")
        with open(surface) as handle:
            names = {line.strip() for line in handle if line.strip()}
        self.assertIn("_send_profile", names)
        self.assertNotIn("_send_profile_callback", MOVED_NAME_OWNERS)
        # the scanner constant F11_WATCH still watches the seam (imported from the frozen test module)
        from test_handover import F11_WATCH
        self.assertIn("_send_profile_callback", F11_WATCH)

    def test_t30_provenance(self):
        # AC41: a new seated send/verdict/wrap stores the occupancy id; unseated and preexisting rows
        # stay null; release preserves the recoverable actor/model/harness/hash; runs recover from
        # seat_runs only.
        self.register("d1", "dev")                       # unknown model -> actor ana
        occ = self.occ("d1")
        self.assertIsNotNone(occ)
        self.register("cc", None)
        plain = sessions.session_by_native(self.conn, "claude", "cc")["handle"]
        anjir.open_conversation(self.conn, "c1", "p")
        # a seated send stores the sender's occupancy id
        mid, res = anjir.send(self.conn, "c1", "dev@p", [plain], "hello", adapters=self.ad)
        row = self.conn.execute("SELECT sender, sender_occupancy FROM messages WHERE msg_id=?",
                                (mid,)).fetchone()
        self.assertEqual((row["sender"], row["sender_occupancy"]), ("code-writer@p", occ["id"]))
        # a verdict request and its reply are messages and inherit the provenance
        q, _ = anjir.send(self.conn, "c1", "dev@p", [plain], "review?", adapters=self.ad, verdict=True)
        self.assertEqual(self.conn.execute("SELECT sender_occupancy FROM messages WHERE msg_id=?",
                                           (q,)).fetchone()[0], occ["id"])
        # an unseated sender stores null
        u, _ = anjir.send(self.conn, "c1", plain, ["dev@p"], "from plain", adapters=self.ad)
        self.assertIsNone(self.conn.execute("SELECT sender_occupancy FROM messages WHERE msg_id=?",
                                            (u,)).fetchone()[0])
        # a preexisting raw row stays null (historical rows are never backfilled)
        self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status,"
                          " created_at, updated_at) VALUES('old','cc','c1','dev@p','b','sent',1,1)")
        self.assertIsNone(self.conn.execute("SELECT sender_occupancy FROM messages WHERE msg_id='old'"
                                            ).fetchone()[0])
        # a seated wrap stores the author occupancy id
        hid = anjir.write_handoff(self.conn, "claude", "d1", "dev@p", self.tmp.name, "t", "BODY")[0]
        self.assertEqual(self.conn.execute("SELECT author_occupancy FROM handoffs WHERE id=?",
                                           (hid,)).fetchone()[0], occ["id"])
        # an unseated wrap stores null
        h2 = anjir.write_handoff(self.conn, "claude", "cc", plain, self.tmp.name, "t2", "BODY2")[0]
        self.assertIsNone(self.conn.execute("SELECT author_occupancy FROM handoffs WHERE id=?",
                                            (h2,)).fetchone()[0])
        # release preserves the recoverable actor/model/harness/hash through the occupancy id
        with anjir.tx(self.conn):
            occupancy.release_runtime(self.conn, "claude", "d1")
        recovered = self.conn.execute("SELECT actor, harness, model, config_hash, state FROM occupancies"
                                      " WHERE id=?", (occ["id"],)).fetchone()
        self.assertEqual(recovered["state"], "ended")
        self.assertEqual((recovered["actor"], recovered["harness"]), ("ana", "claude"))
        self.assertEqual(recovered["config_hash"], config.effective(self.conn, "p")["hash"])
        self.assertEqual(self.conn.execute("SELECT sender_occupancy FROM messages WHERE msg_id=?",
                                           (mid,)).fetchone()[0], occ["id"])  # the pointer survives release
        # runs recover from seat_runs only: no profile/actor/model/harness columns on messages/handoffs
        for table in ("messages", "handoffs"):
            cols = {r[1] for r in self.conn.execute(f"PRAGMA table_info({table})")}
            self.assertEqual(cols & {"actor", "model", "harness", "profile_text"}, set())
        run_cols = {r[1] for r in self.conn.execute("PRAGMA table_info(seat_runs)")}
        self.assertTrue({"actor", "seat_address", "harness_ref"} <= run_cols)
        self.assertNotIn("profile_text", run_cols)

    def test_n07_send_profile_to_pi_delivers(self):
        from test_pi_adapter import _PiInjector
        from anjirlib.core.adapters import Pi
        os.makedirs('.devrun/pi2/s', exist_ok=True)
        root = os.path.relpath(tempfile.mkdtemp(dir='.devrun/pi2/s', prefix='p-'))
        self.addCleanup(shutil.rmtree, root, ignore_errors=True)
        patcher = mock.patch.dict(os.environ, {'ANJIR_PI_HOME': root})
        patcher.start()
        self.addCleanup(patcher.stop)
        nid = 'pi2-native'
        pdir = os.path.join(root, 'pi', nid)
        os.makedirs(pdir)
        try:
            inj = _PiInjector(os.path.join(pdir, 'anjir.sock'))
        except PermissionError:
            self.skipTest('sandbox denies bind')
        self.addCleanup(inj.close)
        with open(os.path.join(pdir, 'facts.json'), 'w') as f:
            json.dump({'schema': 1, 'session_id': nid, 'pid': os.getpid(),
                       'idle': True, 'endpoint': inj.path, 'model': 'prov/mid'}, f)
        self.ad['pi'] = Pi
        anjir.upsert_session(self.conn, 'pip', 'pi', nid, None, '/w', None, 't', adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='pip'")
        self.write_roster(SHAPE1)
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, 'pip'), 'dev', None,
                             'register', adapters=self.ad)
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
            self.assertTrue(occupancy.send_profile(self.conn, 'pip', adapters=self.ad))
        got = inj.wait_for(1)
        self.assertEqual(len(got), 1)
        self.assertTrue(got[0]['id'].startswith('head:code-writer#m-'))
        self.assertEqual(got[0]['header'], '[anjir profile seat=code-writer] ')
        self.assertTrue(got[0]['text'].startswith('[anjir profile seat=code-writer]'))
        self.assertTrue(self.events('profile_sent'))
        self.assertFalse(self.events('profile_failed'))
        self.assertIn('profile for seat code-writer delivered', buf.getvalue())


# ---------- SO Task 12: effective-project views, API wire data and doctor findings (AC42, AC43) ----------

# t31: two explicit actors on different models plus a legacy seat and an explicit-empty seat, so the
# §3.12 nickname/actor display and the empty-list "no actor" case can be exercised from one roster.
ROSTER_T31 = ('[seats.dev]\nnickname="Dev Nick"\nposition="Developer"\nduties="write code"\n'
              'profile="DEV-PROFILE"\nexpertise=["testing", "review"]\nactors=["ana","ben"]\n\n'
              '[actors.ana]\nname="Ana Analyst"\nmodel="glm-5.3"\npersona="ANA-PERSONA"\n\n'
              '[actors.ben]\nname="Ben Builder"\nmodel="gpt-6-luna"\npersona="BEN-PERSONA"\n\n'
              '[seats.pm]\nnickname="PM Nick"\nposition="PM"\n\n'
              '[seats.blank]\nnickname="Blank"\nposition="Ghost"\nactors=[]\n')
# The project selection: every seat effective, both actors kept, blank's explicit empty list stays empty.
SELECTION_T31 = 'schema=1\nid="aa"\nseats=["dev","pm","blank"]\nactors=["ana","ben"]\n'
# t32: the same seats plus a pointer-selected project where an occupancy can name a removed seat.
ROSTER_T32 = ROSTER_T31
SELECTION_T32 = 'schema=1\nid="qq"\nseats=["dev","pm","blank"]\nactors=["ana","ben"]\n'


class ViewsBase(ActorBase):
    """A served roster plus two project selections and directly inserted occupancies, for the §3.12
    effective-project views and the doctor findings (Task 12)."""

    SHAPE = ROSTER_T31

    def setUp(self):
        super().setUp()
        self.pointer("aa", SELECTION_T31)

    def raw_occupancy(self, seat, project, actor=None, model=None, harness="claude", native=None, state="active"):
        oid = "o-" + uuid.uuid4().hex[:12]
        self.conn.execute(
            "INSERT INTO occupancies(id, seat, project_id, actor, harness, native_id, model, state, started_at,"
            " started_by) VALUES(?,?,?,?,?,?,?,?,?, 'test')",
            (oid, seat, project, actor, harness, native or oid, model, state, time.time()))
        return oid


class TestViewsApi(ViewsBase):
    def test_t31_views_api(self):
        # AC42/§3.12: project A's roster/whoami/status show its own actor/address/count; a caller without
        # project sees vacant/zero; a null seated actor says so; every fallback nickname is a string; the
        # wire fields are exactly §3.12; sessions keep handles; the API uses the caller project, not cwd;
        # and no config_show operation is registered.
        import anjirlib.api.registry as registry
        import anjirlib.api.ops_roster  # noqa: F401  registers roster/whoami
        import anjirlib.api.ops_sessions  # noqa: F401  registers sessions/register

        # a session seated in project aa, model glm-5.3 -> actor ana
        self.PROJECT = "aa"
        rc, out, err = self.register("s1", "dev", model="glm-5.3")
        self.assertEqual(rc, 0, err)
        oid = self.occ("s1")["id"]
        # a seat whose effective actor list is empty: a session with no actor, and the doctor reports it (t32)
        rc, out, err = self.register("s2", "blank")
        self.assertEqual(rc, 0, err)
        blank_oid = self.occ("s2")["id"]

        # 1. roster_data(conn, "aa"): effective fields, occupant, actor and runs, in the §3.12 shape
        data = core_roster.roster_data(self.conn, "aa")
        seats = {s["name"]: s for s in data["seats"]}
        self.assertEqual(set(data), {"team", "seats"})
        self.assertEqual(list(seats["code-writer"]),
                         ["name", "nickname", "position", "character", "duties", "profile", "actors",
                          "expertise", "division", "reports_to", "allowed_models", "occupant", "runs"])
        self.assertEqual(seats["code-writer"]["nickname"], "Dev Nick")
        self.assertEqual(seats["code-writer"]["actors"], ["ana", "ben"])
        self.assertEqual(seats["code-writer"]["expertise"], ["testing", "review"])
        self.assertEqual(seats["code-writer"]["occupant"], {"harness": "claude", "last_model": "glm-5.3",
                                                    "actor": {"id": "ana", "name": "Ana Analyst"},
                                                    "occupancy": oid})
        self.assertEqual(seats["code-writer"]["runs"], 0)
        self.assertIsNone(seats["project-manager"]["occupant"])          # vacant
        self.assertEqual(seats["project-manager"]["runs"], 0)
        self.assertEqual(seats["blank"]["actors"], [])       # explicit empty list, no fallback
        self.assertIsNone(seats["blank"]["occupant"]["actor"])  # the null seated actor is visible
        self.assertTrue(all(isinstance(s["nickname"], str) for s in data["seats"]))

        # 2. whoami_data: name stays the handle; the seat object carries address/project/actor/occupancy
        who = core_roster.whoami_data(self.conn, {"principal": "session", "harness": "claude", "native_id": "s1"})
        self.assertEqual(who["name"], "claude-s1")
        self.assertEqual(set(who["seat"]), {"name", "nickname", "position", "character", "duties", "profile",
                                            "actors", "expertise", "division", "reports_to", "allowed_models", "address", "project",
                                            "actor", "occupancy"})
        self.assertEqual(who["seat"]["address"], "code-writer@aa")
        self.assertEqual(who["seat"]["project"], "aa")
        self.assertEqual(who["seat"]["actor"], {"id": "ana", "name": "Ana Analyst"})
        self.assertEqual(who["seat"]["occupancy"], oid)
        who_blank = core_roster.whoami_data(self.conn, {"principal": "session", "harness": "claude",
                                                        "native_id": "s2"})
        self.assertIsNone(who_blank["seat"]["actor"])
        self.assertEqual(who_blank["seat"]["nickname"], "Blank")

        # 3. CLI roster/whoami/status render the caller project (project_id patched to aa) and say `actor=none`
        with mock.patch.object(sessions, "project_id", return_value="aa"):
            roster_out = anjir.roster_text(self.conn, adapters=self.ad)
        self.assertIn("actor=Ana Analyst", roster_out)
        self.assertIn("actor=none", roster_out)
        with mock.patch.object(sessions, "project_id", return_value="aa"), \
             mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "s1"}):
            who_out = anjir.whoami(self.conn)
        self.assertIn("actor: Ana Analyst", who_out)
        self.assertIn("code-writer@aa", who_out)
        with mock.patch.object(sessions, "project_id", return_value="aa"):
            status_out = anjir.status_text(self.conn, cwd="/r", adapters=self.ad)
        with self.subTest(finding="minor3"):
            self.assertIn("actor=Ana Analyst", status_out)
            self.assertIn("actor=none", status_out)
        with self.subTest(finding="minor1"):
            self.assertIn("claude-s1 seat=code-writer (Dev Nick, Developer)", status_out)
        # FIX-2 minor2: foreign and projectless viewers retain the address everywhere.
        for viewer, expected in (("aa", "code-writer"), ("bb", "code-writer@aa"), (None, "code-writer@aa")):
            with self.subTest(finding="round2-minor2-status", viewer=viewer):
                data = views.status_data(self.conn, proj=viewer, conv=None, all_projects=True,
                                         all_sessions=True, adapters=self.ad, roster=seats,
                                         actors=occupancy.config.effective(self.conn, "aa")["actors"],
                                         roster_warning=None)
                row = next(s for s in data["sessions"] if s["project_id"] == "aa" and s["nickname"] == "Dev Nick")
                self.assertEqual(row.get("seat"), expected)
        anjir.open_conversation(self.conn, "display-local", "aa")
        mid, _ = anjir.send(self.conn, "display-local", "dev@aa", ["blank@aa"], "display", adapters=self.ad)
        with self.subTest(finding="minor1-log"):
            with mock.patch.object(sessions, "project_id", return_value="aa"):
                text = anjir.log_text(self.conn, "display-local", adapters=self.ad)
            self.assertIn("from=code-writer to=blank", text)
            self.assertNotIn("dev@aa", text)
        self.conn.execute("UPDATE messages SET status='failed' WHERE msg_id=?", (mid,))
        with self.subTest(finding="minor1-attention"):
            items = views.needs_attention_data(self.conn, "display-local", False, "aa", time.time())
            self.assertEqual((items[0]["sender"], items[0]["recipient"]), ("code-writer", "blank"))
        self.conn.execute("INSERT INTO handovers(id, seat, from_name, from_harness, from_native, file,"
                          " created_at, updated_at) VALUES('display-offer','dev@aa','dev@aa','claude','s1','',1,1)")
        for viewer in ("aa", "bb", None):
            expected = "code-writer" if viewer == "aa" else "code-writer@aa"
            with self.subTest(finding="round2-minor2-handover", viewer=viewer):
                offers = views.handover_status_data(self.conn, self.ad, time.time(), viewer)["offers"]
                self.assertEqual((offers[0]["seat"], offers[0]["from_name"]), (expected, expected))
        # Inbox uses its recipient's recorded project, not the conversation project.
        self.conn.execute("UPDATE messages SET status='sent' WHERE msg_id=?", (mid,))
        self.conn.execute("UPDATE sessions SET project_id='bb' WHERE native_id='s2'")
        self.assertEqual(views.inbox_data(self.conn, "blank@aa")["messages"][0]["sender"], "code-writer@aa")
        self.conn.execute("UPDATE sessions SET project_id='aa' WHERE native_id='s2'")
        self.conn.execute("UPDATE messages SET status='failed' WHERE msg_id=?", (mid,))
        for viewer in ("bb", None):
            with self.subTest(finding="round2-minor2-attention", viewer=viewer):
                items = views.needs_attention_data(self.conn, "display-local", True, viewer, time.time())
                self.assertEqual((items[0]["sender"], items[0]["recipient"]), ("code-writer@aa", "blank@aa"))
            with mock.patch.object(sessions, "project_id", return_value=viewer):
                self.assertIn("from=code-writer@aa to=blank@aa",
                              anjir.log_text(self.conn, "display-local", adapters=self.ad))

        # 4. a caller without a project sees the installation seats vacant and zero runs
        no_proj = core_roster.roster_data(self.conn, None)
        self.assertTrue(all(s["occupant"] is None and s["runs"] == 0 for s in no_proj["seats"]))
        self.assertTrue(all(isinstance(s["nickname"], str) for s in no_proj["seats"]))

        # 5. the API uses the caller's recorded project, never the cwd: cwd is tmp (no project)
        api_roster = registry.call("roster", self.conn,
                                   {"principal": "session", "harness": "claude", "native_id": "s1"})
        self.assertEqual(registry.check(registry.get("roster").output, api_roster), [])
        api_seats = {s["name"]: s for s in api_roster["seats"]}
        self.assertEqual(api_seats["code-writer"]["occupant"]["actor"], {"id": "ana", "name": "Ana Analyst"})
        self.assertEqual(api_seats["code-writer"]["occupant"]["occupancy"], oid)
        api_who = registry.call("whoami", self.conn,
                                {"principal": "session", "harness": "claude", "native_id": "s1"})
        self.assertEqual(registry.check(registry.get("whoami").output, api_who), [])
        self.assertEqual(api_who["name"], "claude-s1")
        self.assertEqual(api_who["seat"]["address"], "code-writer@aa")
        # the non-session agent has no project and sees the installation seats vacant
        agent_roster = registry.call("roster", self.conn, {"principal": "agent_http"})
        self.assertTrue(all(s["occupant"] is None and s["runs"] == 0 for s in agent_roster["seats"]))

        # 6. the sessions API still exposes handles, never addresses
        sessions_out = registry.call("sessions", self.conn, {"principal": "agent_http"})
        self.assertEqual(registry.check(registry.get("sessions").output, sessions_out), [])
        self.assertEqual([r["name"] for r in sessions_out["sessions"]], ["claude-s1", "claude-s2"])

        # 7. SO2a §3.6/R8/AC28 (intent C5) supersedes the SO AC42 note above: `config_show` is the one
        # registered configuration READ operation; no configuration write operation exists under any name.
        import anjirlib.api.ops_config  # noqa: F401  registers config_show (read only)
        config_show_op = registry.get("config_show")
        self.assertEqual(config_show_op.kind, registry.READ)
        self.assertIn("config_show", registry.schema()["operations"])
        self.assertFalse([name for name, registered in registry._OPS.items()
                          if "config" in name and registered.kind != registry.READ])


class TestDoctorFindings(ViewsBase):
    def setUp(self):
        super().setUp()
        # TestDoctor-style scaffolding so `anjir.doctor` reports ok hooks/venv and no fail lines.
        for home, rel, ev, cmd in [("CODEX_HOME", "hooks.json", "Stop", "/x/anjir codex-stop"),
                                   ("CLAUDE_HOME", "settings.json", "SessionStart", "anjir register || true")]:
            os.makedirs(os.environ[home], exist_ok=True)
            with open(os.path.join(os.environ[home], rel), "w") as f:
                json.dump({"hooks": {ev: [{"hooks": [{"type": "command", "command": cmd}]}]}}, f)
        venv = os.path.join(self.tmp.name, "fu-venv")
        os.makedirs(os.path.join(venv, "bin"))
        os.symlink(sys.executable, os.path.join(venv, "bin", "python"))
        p = mock.patch.dict(os.environ, {"ANJIR_VENV": venv})
        p.start()
        self.addCleanup(p.stop)

    def _host(self):
        bin_dir = os.path.join(self.tmp.name, "bin")
        os.makedirs(bin_dir, exist_ok=True)
        codex = os.path.join(bin_dir, "codex")
        open(codex, "w").write("#!/bin/sh\n")
        os.chmod(codex, 0o755)
        host = os.path.join(bin_dir, "codex-code-mode-host")
        open(host, "w").write("#!/bin/sh\nexit 0\n")
        os.chmod(host, 0o755)
        return lambda name: codex if name == "codex" else None

    def _ledger_and_roster(self):
        tables = ("sessions", "occupancies", "events", "projects", "seat_runs", "lineages", "handoffs")
        snap = {t: [tuple(r) for r in self.conn.execute(f"SELECT * FROM {t} ORDER BY rowid")] for t in tables}
        with open(os.path.join(self.tmp.name, "roster.toml"), "rb") as f:
            return snap, f.read()

    def test_t32_doctor_findings(self):
        # AC43/§3.12: exercise every finding kind; assert the sorted non-mutating {kind,project_id,
        # seat_address,detail} shape; the warnings-only doctor contribution changes no ledger/roster byte
        # and never turns doctor's success exit nonzero; emptied actor lists and pending origin pairs appear.
        self.pointer("qq", SELECTION_T32)
        # a valid qq pointer that lists unknown selection ids (file exists, id matches)
        qq_pointer = os.path.join(self.tmp.name, "qq.toml")
        with open(qq_pointer, "w") as f:
            f.write('schema=1\nid="qq"\nseats=["dev","pm","blank","ghost"]\nactors=["ana","ben","missing"]\n')
        self.conn.execute("UPDATE projects SET file=? WHERE project_id='qq'", (qq_pointer,))
        # a stale pointer: the recorded file is gone
        self.conn.execute("INSERT OR REPLACE INTO projects(project_id, file, seen_at, origin)"
                          " VALUES('stale', ?, 1.0, NULL)", (os.path.join(self.tmp.name, "gone.toml"),))
        # FIX-1 M2: existing but malformed, wrong-id and invalid-schema pointers are stale too. SO2a Task 8
        # §3.6: the pointer/selection findings belong to the configuration doctor now, so they are asserted
        # there (no duplicate copy in occupancy) and are gone from occupancy's list.
        for text in ('[[[', 'schema=1\nid="different"\n', 'schema=true\nid="invalid"\n'):
            self.pointer("invalid", text)
            stale = [f for f in config.doctor_findings(self.conn)
                     if f["kind"] == "stale-pointer" and f["project_id"] == "invalid"]
            self.assertEqual(len(stale), 1, text)
            self.assertNotIn("stale-pointer", {f["kind"] for f in occupancy.doctor_findings(self.conn)})
        # occupancies: a removed seat, a null actor, a removed actor and a known-model mismatch
        removed = self.raw_occupancy("gone", "qq", actor=None)
        no_actor = self.raw_occupancy("dev", "qq", actor=None, model="glm-5.3")
        actor_gone = self.raw_occupancy("pm", "qq", actor="ghost", model=None)
        mismatch = self.raw_occupancy("dev", "qq", actor="ana", model="gpt-6-luna")
        # an existing handle colliding with an installation seat id
        self.conn.execute("INSERT INTO sessions(name, harness, native_id, project_id)"
                          " VALUES('dev','claude','collide','qq')")
        # a stale open run, a missing run log and a missing absolute harness_ref
        self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                          "ended_at,seat_address,harness_ref) VALUES('r-stale','so','develop','dev','m','qq',"
                          "'claude','/w',?,1.0,NULL,'dev@qq',?)",
                          (os.path.join(self.tmp.name, "nope.log"), os.path.join(self.tmp.name, "gone-ref")))
        # a live-session transcript pointer whose file is gone
        self.conn.execute("INSERT INTO lineages(key, harness, native_id, transcript, updated_at)"
                          " VALUES('k1','claude','sid',?,1)", (os.path.join(self.tmp.name, "gone.jsonl"),))
        # a recorded origin-differs pair
        anjir.event(self.conn, "project_origin_differs", project_id="qq", stored_origin="github.com/o/r",
                 new_origin="github.com/o/r2")
        # a pre-so safety copy beside the served database
        pre = self.db + ".pre-so-20260101T000000000000Z-1"
        with open(pre, "w") as f:
            f.write("x")
        self.addCleanup(lambda: os.path.exists(pre) and os.remove(pre))

        before, roster_before = self._ledger_and_roster()
        findings = occupancy.doctor_findings(self.conn)
        self.assertEqual(occupancy.doctor_findings(self.conn), findings)  # deterministic
        after, roster_after = self._ledger_and_roster()
        self.assertEqual((before, roster_before), (after, roster_after))  # non-mutating

        for finding in findings:
            self.assertEqual(set(finding), {"kind", "project_id", "seat_address", "detail"})
        keys = [(f["kind"] or "", f["project_id"] or "", f["seat_address"] or "", f["detail"] or "")
                for f in findings]
        self.assertEqual(keys, sorted(keys))
        kinds = {f["kind"] for f in findings}
        for expected in ("empty-actors", "occupancy-seat-removed",
                         "occupancy-no-actor", "occupancy-actor-removed", "occupancy-actor-mismatch",
                         "handle-seat-collision", "stale-run", "run-log-missing", "harness-ref-missing",
                         "transcript-missing", "origin-differs", "pre-so-file"):
            with self.subTest(kind=expected):
                self.assertIn(expected, kinds)
        # SO2a Task 8 §3.6: configuration owns unknown-selection, stale-pointer and roster-error; occupancy
        # keeps every operational finding and the context pointer read model, with no duplicate copy.
        for moved in ("unknown-selection", "stale-pointer", "roster-error"):
            with self.subTest(moved=moved):
                self.assertNotIn(moved, kinds)
        empty = [f for f in findings if f["kind"] == "empty-actors"]
        self.assertTrue(any(f["project_id"] == "qq" and f["seat_address"] == "blank@qq" for f in empty))
        # SO2a Fix 1 §3.6/R4 + Task 8 §3.6: the ignored-selection detail no longer names the retired roster
        # and points at the config read command; the finding itself is the configuration doctor's now.
        self.assertEqual([f["detail"] for f in config.doctor_findings(self.conn)
                          if f["kind"] == "unknown-selection"],
                         ["actor missing is not in the effective configuration; run `anjir config show`",
                          "seat ghost is not in the effective configuration; run `anjir config show`"])
        origin = [f for f in findings if f["kind"] == "origin-differs"]
        self.assertEqual([(f["project_id"], f["detail"]) for f in origin],
                         [("qq", "origin github.com/o/r -> github.com/o/r2")])
        by_address = {(f["kind"], f["seat_address"]): f["detail"] for f in findings}
        self.assertIn(("occupancy-seat-removed", "gone@qq"), by_address)
        self.assertIn(("occupancy-no-actor", "dev@qq"), by_address)
        self.assertIn(("occupancy-actor-removed", "pm@qq"), by_address)
        self.assertIn(("occupancy-actor-mismatch", "dev@qq"), by_address)
        self.assertIn(no_actor, by_address[("occupancy-no-actor", "dev@qq")])

        # the warnings-only doctor contribution: every SO line is a warn, and the success exit stays 0
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self._host())
        so_lines = [l for l in lines if "so:" in l]
        self.assertTrue(so_lines)
        self.assertTrue(all(l.startswith("warn") for l in so_lines))
        self.assertEqual(rc, 0, "\n".join(lines))

        # FIX-1 minor2: doctor --session accepts a bare seat, address and seated handle.
        self.PROJECT = "qq"
        rc, _, err = self.register("doctor-seat", "dev", model="glm-5.3")
        self.assertEqual(rc, 0, err)
        self.fake.dead.update({"collide", "doctor-seat"})  # doctor need not probe a real Claude socket.
        os.makedirs(os.path.join(self.tmp.name, ".anjir"), exist_ok=True)
        with open(os.path.join(self.tmp.name, ".anjir", "project.toml"), "w") as f:
            f.write('schema=1\nid="qq"\n')
        for token in ("dev", "dev@qq", "claude-doctor-s"):
            with self.subTest(token=token):
                lines, _ = anjir.doctor(self.conn, self.tmp.name, session=token,
                                         adapters=self.ad, which=self._host())
                self.assertFalse(any("no such session" in line for line in lines), lines)
        # SO2a §3.4: the retired file is no longer a runtime source, so a bad one produces no roster-error
        # finding anywhere (configuration reports it only from the served store's import outcome).
        self.write_roster("not valid toml [[[")
        roster_findings = occupancy.doctor_findings(self.conn)
        self.assertNotIn("roster-error", {f["kind"] for f in roster_findings})
        self.assertNotIn("roster-error", {f["kind"] for f in config.doctor_findings(self.conn)})


# ---------- SO Task 13: frozen inventory and normalization independence (AC53, AC54) ----------

# t34: two actors on two models (the D13 equality/inequality examples) plus a legacy seat and an
# explicit-empty seat, so the shared normalizer and the PX7 model-separation guard can both be read.
ROSTER_T34 = ('[seats.dev]\nnickname="Dev"\nposition="Developer"\nactors=["ana","ben"]\n\n'
              '[seats.leg]\nnickname="Leg"\nposition="Legacy"\n\n'
              '[seats.blank]\nnickname="Blank"\nposition="Ghost"\nactors=[]\n\n'
              '[actors.ana]\nname="Ana"\nmodel="glm-5.3"\n\n'
              '[actors.ben]\nname="Ben"\nmodel="gpt-6-luna"\n')

# The §3.6/D13 exact examples: equal after the shared normalization, and the inequalities that stay.
MODEL_EQUAL = [("kenari/glm-5-3-flash", "glm-5-3-flash"), ("atria/Atria-Dawn-Preview", "atria-dawn-preview"),
               ("glm-5.3", "glm-5-3"), ("GLM-5-3", "glm-5-3"), ("glm-5-3/V1.2", "v1-2"),
               ("glm-5-3", "glm-5-3")]
MODEL_UNEQUAL = [("glm-5-3", "glm-5-3-flash"), ("gpt-6-luna", "gpt-5.6-luna")]


class TestFrozenInventoryAndNormalization(ActorBase):
    """SO Task 13 (R20, R23; AC53, AC54): the frozen scanner still prints OK with no roster write, and
    one normalizer serves the session/run/explicit-actor match without touching PX7 model separation."""

    def test_t33_invariant_inventory(self):
        # AC53: run verify_frozen_items.py -> OK, and the frozen inventories/scanner bodies are
        # unchanged; instrument roster writes during every tested flow: none.
        script = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
                              "scripts", "verify_frozen_items.py")
        proc = subprocess.run([sys.executable, "-B", script], capture_output=True, text=True,
                              cwd=os.path.dirname(os.path.dirname(script)), timeout=10)
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertIn("OK", proc.stdout)
        self.assertNotIn("FROZEN-ITEM FAILURE", proc.stdout)
        # the scanner compares against the frozen baseline, never a moved file: its items are the seven
        # scanner functions and eight inventory constants, and every one is present.
        import scripts.verify_frozen_items as verifier  # the module object, not a re-implementation
        self.assertEqual(len(verifier.FROZEN_FUNCTIONS) + len(verifier.FROZEN_CONSTANTS), 15)
        self.assertEqual(verifier.BASELINE, "e0129c1")

        # instrument every write to roster.toml while the tested flows run: no flow writes the file.
        writes = []
        real_open = builtins.open
        roster_path = os.path.join(self.tmp.name, "roster.toml")
        real_roster_path = os.path.realpath(roster_path)

        def watched_open(file, mode="r", *args, **kwargs):
            if isinstance(file, (str, bytes, os.PathLike)) and os.path.realpath(os.fspath(file)) == real_roster_path \
                    and any(flag in mode for flag in ("w", "a", "x", "+")):
                writes.append((os.fspath(file), mode))
            return real_open(file, mode, *args, **kwargs)

        self.write_roster(ROSTER_T34)
        # instrument every write to the retired roster file during the tested flows: none.
        writes = []
        real_open = builtins.open
        roster_path = os.path.join(self.tmp.name, "roster.toml")
        real_roster_path = os.path.realpath(roster_path)

        def watched_open(file, mode="r", *args, **kwargs):
            if isinstance(file, (str, bytes, os.PathLike)) and os.path.realpath(os.fspath(file)) == real_roster_path \
                    and any(flag in mode for flag in ("w", "a", "x", "+")):
                writes.append((os.fspath(file), mode))
            return real_open(file, mode, *args, **kwargs)

        with real_open(roster_path, "rb") as handle:
            before = handle.read()
        with mock.patch.object(builtins, "open", side_effect=watched_open):
            rc, out, err = self.register("t33", "dev")
            self.assertEqual(rc, 0, err)
            self.bind("t33", "gpt-6-luna")
            self.register("t33b", "leg")
            self.register("t33c", "blank")
            self.take("t33", "dev")
            config.effective(self.conn, "p")
            occupancy.doctor_findings(self.conn)
            occupancy.migrate_seats(self.conn)  # a no-op repeat: already version 2
        self.assertEqual(writes, [])
        with real_open(roster_path, "rb") as handle:
            self.assertEqual(handle.read(), before)

        # structural review: the only production configuration read is config.effective, and no module
        # outside it calls the raw roster loader.
        root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        offenders = []
        for base, dirs, files in os.walk(os.path.join(root, "anjirlib")):
            dirs[:] = [d for d in dirs if d != "__pycache__"]
            for name in sorted(files):
                if not name.endswith(".py"):
                    continue
                path = os.path.join(base, name)
                with real_open(path) as handle:
                    tree = ast.parse(handle.read(), path)
                for node in ast.walk(tree):
                    if isinstance(node, ast.Attribute) and node.attr == "load_roster":
                        # SO2a §3.4/AC30: only the codec's explicit legacy import may read retired content;
                        # the obsolete effective/occupancy allowance is removed.
                        if os.path.relpath(path, root) not in ("anjirlib/core/config_codec.py",
                                                               "anjirlib/core/roster.py"):
                            offenders.append(os.path.relpath(path, root))
        self.assertEqual(offenders, [])

    def test_t34_normalization_independence(self):
        # AC54/D13: the shared normalizer is the same function for the session, run and --actor match,
        # and its exact examples hold; actor id never substitutes for the PX7 model comparison.
        for raw, want in MODEL_EQUAL:
            with self.subTest(raw=raw):
                self.assertEqual(occupancy.normalize_model(raw), want)
        for left, right in MODEL_UNEQUAL:
            with self.subTest(left=left, right=right):
                self.assertNotEqual(occupancy.normalize_model(left), occupancy.normalize_model(right))
        # the run selector and the explicit-actor match consume the same function (R23, one normalizer).
        self.write_roster(ROSTER_T34)
        eff = config.effective(self.conn, "p")
        entry = occupancy.seat_entry(eff, "dev")
        self.assertEqual(occupancy.select_actor(entry, eff["actors"], "kenari/gpt-6-luna"), "ben")
        self.assertEqual(occupancy.select_actor(entry, eff["actors"], "GPT-6-LUNA"), "ben")
        self.assertIsNone(occupancy.select_actor(entry, eff["actors"], "gpt-5.6-luna"))

        # a session that takes dev on the a model, then binds the b model, moves once; the shared
        # function is what decides it (the session and the run agree).
        rc, out, err = self.register("t34a", "dev")
        self.assertEqual(rc, 0, err)
        first = self.occ("t34a")
        self.assertEqual(first["actor"], "ana")
        self.bind("t34a", "gpt-6-luna")
        second = self.occ("t34a")
        self.assertEqual((second["actor"], second["started_by"]), ("ben", f"continued:{first['id']}"))

        # the PX7 guard is a separate exact comparison: the same actor on a different model does not
        # satisfy model-separation, and different actors on the same exact model still separate.
        self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                          "started_at,ended_at,verdict) VALUES('r-t34a','t34','develop','dev','glm-5.3','p',"
                          "'c','/w','/w/l',1.0,2.0,'ok')")
        rules = seat_runs.guard_rules(self.conn, "t34", "first-pass", "dev", "glm-5.3", "p")
        self.assertEqual([r.name for r in rules], ["model-separation"])
        self.assertIn("glm-5.3", rules[0].explanation)
        # different actors, same exact model: the guard reads the model, not the actor id.
        self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                          "started_at,ended_at,verdict,actor) VALUES('r-t34b','t34b','develop','dev','glm-5.3','p',"
                          "'c','/w','/w/l',1.0,2.0,'ok','ana')")
        same_model = seat_runs.guard_rules(self.conn, "t34b", "first-pass", "dev", "glm-5.3", "p")
        self.assertEqual([r.name for r in same_model], ["model-separation"])
        # the actor of a run is not compared: a different actor id on the same model still separates.
        self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                          "started_at,ended_at,verdict,actor) VALUES('r-t34c','t34c','develop','dev','glm-5.3','p',"
                          "'c','/w','/w/l',1.0,2.0,'ok','ben')")
        self.assertEqual([r.name for r in seat_runs.guard_rules(self.conn, "t34c", "first-pass", "dev",
                                                                "glm-5.3", "p")], ["model-separation"])
        # cross-project history is excluded: the guard is scoped by project_id.
        self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                          "started_at,ended_at,verdict) VALUES('r-t34d','t34d','develop','dev','glm-5.3','qq',"
                          "'c','/w','/w/l',1.0,2.0,'ok')")
        self.assertEqual(seat_runs.guard_rules(self.conn, "t34d", "first-pass", "dev", "glm-5.3", "p"), [])
