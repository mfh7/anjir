"""anjir tests: TestVerdictSend, TestWaiveAdopt, TestGate, TestVerdictVisibility, TestB2bReviewFixes (moved verbatim from test_anjir.py, FT)."""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
import anjirlib.core.sessions as sessions
import anjirlib.core.send as core_send
import anjirlib.core.outbox as core_outbox

class TestVerdictSend(VBase):
    def test_fyi_refused_while_blocked(self):  # the 11:29 incident, spec §4 rule 1
        q = self.send("cc", "terra", "please review")
        b = self.send("terra", "cc", "blocking: fix x", reply_to=[q])
        self.assertEqual(self.row(b, "cc")["verdict"], "blocking")  # recorded on a plain reply (Fable B-1)
        with self.assertRaises(anjir.AnjirError) as cm:
            self.send("cc", "terra", "revision applied", reply_to=[b], fyi=True)
        self.assertIn("answered blocking", str(cm.exception))
        with self.assertRaises(anjir.AnjirError):
            self.send("cc", "fab", "unrelated note", fyi=True)
        anjir.open_conversation(self.conn, "c2", "p", max_hops=12)
        self.send("cc", "fab", "fyi elsewhere", conv="c2", fyi=True)  # another conversation is not blocked

    def test_discussion_allowed_and_does_not_clear(self):  # spec §4 rule 3
        q = self.send("cc", "terra", "please review")
        b = self.send("terra", "cc", "blocking: fix x", reply_to=[q])
        d = self.send("cc", "terra", "clarify: which x?", reply_to=[b])
        self.send("terra", "cc", "OK", reply_to=[d])
        self.assertEqual([x["msg_id"] for x in anjir.open_blocks(self.conn, requester="cc")], [b])

    def test_revision_with_verdict_clears(self):
        q = self.send("cc", "terra", "please review")
        b = self.send("terra", "cc", "blocking: fix x", reply_to=[q])
        r = self.send("cc", "terra", "revision", reply_to=[b], verdict=True)
        self.assertEqual(self.row(r, "terra")["asks_verdict"], 1)
        self.send("terra", "cc", "OK, fixed", reply_to=[r])
        self.assertEqual(anjir.open_blocks(self.conn, requester="cc"), [])

    def test_reply_to_verdict_request_needs_verdict(self):  # spec §3
        r = self.send("cc", "terra", "please decide", verdict=True)
        for text in ("Review done, looks fine", "LGTM"):
            with self.assertRaises(anjir.AnjirError) as cm:
                self.send("terra", "cc", text, reply_to=[r])
            self.assertIn("must start with OK or blocking", str(cm.exception))
        self.assertIsNone(self.row(r, "terra")["answered_by"])  # nothing claimed
        self.send("terra", "cc", "OK", reply_to=[r])
        n = self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='verdict_refused'").fetchone()[0]
        self.assertEqual(n, 2)

    def test_verdict_and_fyi_exclude_each_other(self):
        with self.assertRaises(anjir.AnjirError):
            self.send("cc", "terra", "x", verdict=True, fyi=True)

    def test_room_for_the_answers(self):  # spec §4 rule 2
        anjir.open_conversation(self.conn, "c3", "p", max_hops=4)
        self.send("cc", ["terra", "fab"], "first", conv="c3", verdict=True)  # 0 + 4 <= 4
        with self.assertRaises(anjir.AnjirError) as cm:
            self.send("cc", ["terra", "fab"], "second", conv="c3", verdict=True)  # 2 + 4 > 4
        self.assertIn("anjir extend", str(cm.exception))
        anjir.extend(self.conn, "c3", "more room")
        self.send("cc", ["terra", "fab"], "second", conv="c3", verdict=True)

    def test_new_request_supersedes_older_one(self):
        r1 = self.send("cc", "terra", "rev 1", verdict=True)
        r2 = self.send("cc", "terra", "rev 2", verdict=True)
        self.assertEqual(self.row(r1, "terra")["verdict_superseded_by"], r2)
        self.assertIsNone(self.row(r2, "terra")["verdict_superseded_by"])

    def test_outbox_and_final_answer_paths(self):  # review focus 1
        work = os.path.join(self.tmp.name, "w"); os.makedirs(work)
        thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"
        name = "codex-d6294e240f66"
        fc = FakeCodex(started=time.time() - 60)
        ad = {"claude": fc, "codex": fc}
        def stop(msg=""):
            core_outbox.codex_stop(self.conn, {"session_id": thread, "turn_id": "u", "cwd": work, "model": "m",
                                         "last_assistant_message": msg}, adapters=ad)
        stop()
        anjir.open_conversation(self.conn, "cx", "p", cross_project=True, max_hops=12)
        core_outbox.outbox_write(work, "cx", ["cc"], "please review", thread=thread)
        stop()
        qid = self.conn.execute("SELECT msg_id FROM messages WHERE body='please review'").fetchone()[0]
        anjir.send(self.conn, "cx", "cc", [name], "blocking: fix", reply_to=[qid], adapters=ad)
        core_outbox.outbox_write(work, "cx", ["cc"], "revised", fyi=True, thread=thread)
        stop()
        ev = [json.loads(r[0]) for r in self.conn.execute("SELECT detail FROM events WHERE kind='outbox_failed'")]
        self.assertTrue(any("answered blocking" in e.get("error", "") for e in ev))
        r = anjir.send(self.conn, "cx", "cc", [name], "decide", verdict=True, adapters=ad)[0]
        fc.started = time.time() + 1
        stop(f"[reply_to={r}] looks good to me")
        ev = [json.loads(r_[0]) for r_ in self.conn.execute("SELECT detail FROM events WHERE kind='reply_failed'")]
        self.assertTrue(any("must start with OK or blocking" in e.get("error", "") for e in ev))
    def test_cli_verdict_flags(self):
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        self.assertEqual(anjir.main(["outbox-write", "--conv", "c1", "--to", "cc", "--verdict", "--fyi", "x"]), 2)
        self.assertEqual(anjir.main(["outbox-write", "--conv", "c1", "--kind", "extend", "--verdict", "x"]), 2)
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}), \
             mock.patch.object(core_send.adapters_module, "ADAPTERS", self.ad):
            self.assertEqual(anjir.main(["send", "--conv", "c1", "--to", "terra", "--verdict", "decide"]), 0)
        self.assertEqual(self.conn.execute("SELECT asks_verdict FROM messages WHERE body='decide'").fetchone()[0], 1)


class TestWaiveAdopt(VBase):
    def test_waive_needs_by_user_from_a_tty(self):
        q, b = self.blocked()
        for kw in ({"by_user": True, "isatty": False, "env": {}}, {"by_user": False, "isatty": True, "env": {}},
                   {"by_user": True, "isatty": True, "env": {"CLAUDE_CODE_SESSION_ID": "sid"}}):
            with self.assertRaises(anjir.AnjirError) as cm:
                anjir.waive(self.conn, b, "reason", adapters=self.ad, **kw)
            self.assertEqual(cm.exception.code, 4)
        self.assertEqual(self.blocks(), [b])

    def test_waive_clears_block_and_notes_reviewer(self):
        q, b = self.blocked()
        self.assertEqual(anjir.waive(self.conn, b, "reviewer gone", adapters=self.ad, by_user=True, isatty=True,
                                     env={}), ["terra"])
        self.assertEqual(self.blocks(), [])
        notes = [t for n, t in self.fake.sent if n == "t1" and t.startswith("[anjir notice")]
        self.assertTrue(any(f"waived your verdict on {b}: reviewer gone" in t for t in notes))
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='verdict_waived'").fetchone()[0], 1)

    def test_waive_pending_request(self):
        r = self.send("cc", "terra", "decide", verdict=True)
        anjir.waive(self.conn, r, "obsolete", adapters=self.ad, by_user=True, isatty=True, env={})
        self.assertEqual(self.row(r, "terra")["verdict_waived"], 1)

    def test_adopt_refused_while_requester_alive_or_unknown(self):
        q, b = self.blocked()
        with self.assertRaises(anjir.AnjirError):
            anjir.adopt(self.conn, b, "fab", adapters=self.ad, env={})

        class Unknown(Fake):
            def is_alive(self, s):
                raise PermissionError("lsof denied")
        u = Unknown()
        with self.assertRaises(anjir.AnjirError):
            anjir.adopt(self.conn, b, "fab", adapters={"claude": u, "codex": u}, env={})

    def test_adopt_dead_requester_then_revision_clears(self):  # spec §4 rule 4, Fable rev 2 B-1
        q, b = self.blocked()
        self.fake.dead.add("sid")
        anjir.adopt(self.conn, b, "fab", adapters=self.ad, env={})
        self.assertEqual((self.blocks("fab"), self.blocks("cc")), ([b], []))
        r = self.send("fab", "terra", "revision after restart", verdict=True)
        self.send("terra", "fab", "OK", reply_to=[r])
        self.assertEqual(self.blocks("fab"), [])

    def test_rename_keeps_the_block(self):  # Fable plan B-1
        q, b = self.blocked()
        anjir.upsert_session(self.conn, "cc-new", "claude", "sid", "/tmp/anjir-vbase-cc.sock", "/w", None, "t", adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='cc-new'")
        self.assertEqual(self.blocks("cc-new"), [b])
        with self.assertRaises(anjir.AnjirError):
            self.send("cc-new", "terra", "revised", fyi=True)
        with self.assertRaises(anjir.AnjirError):  # the requester is alive under its new name
            anjir.adopt(self.conn, b, "fab", adapters=self.ad, env={})
        # Claude /clear: new session id, same socket, new name. History does not move by socket (review #7: a PID
        # socket can be reused); the block is orphaned, gates the project, and the new session adopts it.
        anjir.upsert_session(self.conn, "cc-clear", "claude", "sid2", "/tmp/anjir-vbase-cc.sock", "/w", None, "t",
                             adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='cc-clear'")
        self.assertEqual((self.blocks("cc-clear"), self.blocks("cc-new")), ([], [b]))
        self.assertIs(anjir._session_dead(self.conn, "cc-new", self.ad, {}, env={}), True)
        anjir.adopt(self.conn, b, "cc-clear", adapters=self.ad, env={})
        self.assertEqual(self.blocks("cc-clear"), [b])
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='session_renamed'").fetchone()[0], 1)

    def test_liveness_for_orphans(self):  # plan decision 1, Fable plan N-1, N-2
        # PX8 §14/AC14: an owned short fixture root (the run area inside a seat) instead of /tmp; a bind
        # failure is a test failure, never a platform exemption, and cleanup removes this file only.
        path = fixture_socket(os.path.join(fixture_root(self, "verdicts"), "orphan.sock"))
        srv = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        srv.bind(path)
        srv.close()  # the file stays, nobody listens: a crashed session
        self.addCleanup(lambda: os.path.exists(path) and os.remove(path))
        self.conn.execute("UPDATE sessions SET socket=? WHERE name='cc'", (path,))
        ads = {"claude": anjir.Claude, "codex": self.fake}
        self.assertIs(anjir._session_dead(self.conn, "cc", ads, {}, env={}), True)
        self.assertIsNone(anjir._session_dead(self.conn, "cc", ads, {}, env={"CODEX_SANDBOX": "seatbelt"}))
        self.conn.execute("UPDATE sessions SET socket=NULL WHERE name='cc'")
        self.assertIsNone(anjir._session_dead(self.conn, "cc", ads, {}, env={}))
        self.assertIs(anjir._session_dead(self.conn, "gone", ads, {}, env={}), True)

    def test_cli_waive_refused_inside_a_harness(self):
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}):
            self.assertEqual(anjir.main(["waive", "--msg", "m-x", "--reason", "r", "--by-user"]), 4)


class TestGate(VBase):
    def gate(self, env, adapters=None, proj="p"):
        with mock.patch.object(sessions, "project_id", return_value=proj):
            return anjir.gate(self.conn, "/r", env=env, adapters=adapters or self.ad)

    def test_no_env_and_unregistered(self):
        self.assertEqual(self.gate({}), (0, []))
        rc, lines = self.gate({"CLAUDE_CODE_SESSION_ID": "nope"})
        self.assertEqual(rc, 0)
        self.assertIn("not registered", lines[0])
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='gate_unregistered'").fetchone()[0], 1)

    def test_open_block_gates_until_ok(self):
        q, b = self.blocked()
        rc, lines = self.gate({"CLAUDE_CODE_SESSION_ID": "sid"})
        self.assertEqual(rc, 1)
        self.assertTrue(any(f"open block c1 {b}" in l for l in lines))
        r = self.send("cc", "terra", "revision", reply_to=[b], verdict=True)
        self.send("terra", "cc", "OK", reply_to=[r])
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "sid"})[0], 0)

    def test_other_project_and_pending_do_not_gate(self):
        q, b = self.blocked()
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "sid"}, proj="other")[0], 0)
        r = self.send("fab", "terra", "decide", verdict=True)
        rc, lines = self.gate({"CLAUDE_CODE_SESSION_ID": "fid"})
        self.assertEqual(rc, 0)
        self.assertTrue(any(f"pending verdict request c1 {r}" in l for l in lines))

    def test_orphan_gates_everyone_until_adopt(self):  # review focus 4
        q, b = self.blocked()
        self.fake.dead.add("sid")
        rc, lines = self.gate({"CLAUDE_CODE_SESSION_ID": "fid"})
        self.assertEqual(rc, 1)
        self.assertTrue(any(f"orphaned block c1 {b}" in l and "anjir adopt" in l for l in lines))
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "unregistered"})[0], 1)  # spec §6: orphans gate all

        class Unknown(Fake):
            def is_alive(self, s):
                raise PermissionError("lsof denied")
        u = Unknown()
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "fid"}, adapters={"claude": u, "codex": u})[0], 0)
        anjir.adopt(self.conn, b, "fab", adapters=self.ad, env={})
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "fid"})[0], 1)  # the adopter is gated
        self.assertEqual(self.gate({"CODEX_THREAD_ID": "t1"})[0], 0)  # others are not, once adopted

    def test_codex_requester_is_gated(self):  # spec §10 test 6, Fable plan N-8
        q = self.send("terra", "cc", "please review")
        b = self.send("cc", "terra", "blocking: broken", reply_to=[q])
        self.assertEqual(self.gate({"CODEX_THREAD_ID": "t1", "CLAUDE_CODE_SESSION_ID": "sid"})[0], 1)  # Codex wins
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "sid"})[0], 0)

    def git_repo(self, name="repo"):
        repo = os.path.join(self.tmp.name, name)
        os.makedirs(repo)
        run = lambda *a: subprocess.run(["git", "-C", repo, *a], check=True, capture_output=True)
        run("init", "-q")
        run("-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "root")
        return repo

    def test_install_hooks(self):
        repo = self.git_repo()
        hooks = os.path.join(repo, ".git", "hooks")
        with open(os.path.join(hooks, "pre-commit"), "w") as f:
            f.write("#!/bin/sh\nexit 0\n")
        out = anjir.install_hooks(repo)
        self.assertEqual(out, ["pre-commit: installed", "pre-merge-commit: installed", "pre-push: installed",
                               "pre-rebase: installed"])
        self.assertTrue(os.path.exists(os.path.join(hooks, "pre-commit.local")))
        self.assertIn("already installed", anjir.install_hooks(repo)[0])
        other = self.git_repo("r2")
        subprocess.run(["git", "-C", other, "config", "core.hooksPath", ".husky"], check=True)
        with self.assertRaises(anjir.AnjirError):
            anjir.install_hooks(other)

    def test_hook_refuses_real_commit(self):  # review focus 3
        repo = self.git_repo()
        q, b = self.blocked()  # while c1 and the sessions share project p (send checks scope)
        self.conn.execute("UPDATE conversations SET project_id=?", (anjir.project_id(repo),))  # gate compares this
        anjir.install_hooks(repo, anjir_bin=os.path.abspath(anjir.__file__))
        env = {**os.environ, "ANJIR_DB": self.db, "PATH": "/usr/bin:/bin"}  # minimal PATH, no anjir on it (Fable B-3)
        env.pop("CODEX_THREAD_ID", None)
        commit = ["git", "-C", repo, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "--allow-empty", "-m", "x"]
        gated = {**env, "CLAUDE_CODE_SESSION_ID": "sid"}
        r = subprocess.run(commit, env=gated, capture_output=True, text=True)
        self.assertNotEqual(r.returncode, 0)
        self.assertIn("open block", r.stderr)
        r = subprocess.run(["sh", "-c", " ".join(commit)], env=gated, capture_output=True, text=True)
        self.assertNotEqual(r.returncode, 0)
        env.pop("CLAUDE_CODE_SESSION_ID", None)
        self.assertEqual(subprocess.run(commit, env=env, capture_output=True).returncode, 0)


class TestPiGate(TestGate):
    """PI-N2: a registered Pi session obeys verdict blocks like Claude and Codex (spec AC1-AC4)."""
    def setUp(self):
        super().setUp()
        self.ad["pi"] = self.fake
        anjir.upsert_session(self.conn, "pip", "pi", "p1", None, "/w", None, "t", adapters=self.ad)
        self.conn.execute("UPDATE sessions SET project_id='p' WHERE name='pip'")

    def pi_blocked(self):
        q = self.send("pip", "terra", "please review")
        return q, self.send("terra", "pip", "blocking: broken", reply_to=[q])

    def test_pi_open_block_gates_until_ok(self):  # AC2
        q, b = self.pi_blocked()
        rc, lines = self.gate({"PI_SESSION_ID": "p1"})
        self.assertEqual(rc, 1)
        self.assertTrue(any(f"open block c1 {b}" in l for l in lines))
        r = self.send("pip", "terra", "revision", reply_to=[b], verdict=True)
        self.assertEqual(self.gate({"PI_SESSION_ID": "p1"})[0], 1)  # a revision alone does not clear the block
        self.send("terra", "pip", "OK", reply_to=[r])
        self.assertEqual(self.gate({"PI_SESSION_ID": "p1"}), (0, []))
        p = self.send("pip", "terra", "decide", verdict=True)
        rc, lines = self.gate({"PI_SESSION_ID": "p1"})
        self.assertEqual(rc, 0)
        self.assertTrue(any(f"pending verdict request c1 {p}" in l for l in lines))  # pending never gates

    def test_pi_is_last_and_unregistered_pi_is_reported(self):  # AC3, AC4
        self.pi_blocked()
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "sid", "PI_SESSION_ID": "p1"})[0], 0)  # Claude wins
        self.assertEqual(self.gate({"CODEX_THREAD_ID": "t1", "PI_SESSION_ID": "p1"})[0], 0)  # Codex wins
        rc, lines = self.gate({"PI_SESSION_ID": "nope"})
        self.assertEqual(rc, 0)
        self.assertIn("not registered", lines[0])
        # CR-1 finding 1: an unregistered inner marker falls through to the Pi row, as sessions._caller_row
        self.assertEqual(self.gate({"CLAUDE_CODE_SESSION_ID": "unreg", "PI_SESSION_ID": "p1"})[0], 1)
        self.assertEqual(self.gate({"CODEX_THREAD_ID": "unreg", "PI_SESSION_ID": "p1"})[0], 1)

    def test_pi_orphan_gates(self):  # CR-1 finding 2: orphaned block with a Pi caller
        self.blocked()
        self.fake.dead.add("sid")
        self.assertEqual(self.gate({"PI_SESSION_ID": "p1"})[0], 1)

    def test_pi_cli_exit_codes(self):  # AC2, AC3 through the CLI
        q, b = self.pi_blocked()
        cli = lambda env: self.cli_gate(env)
        self.assertEqual(cli({"PI_SESSION_ID": "p1", "ANJIR_DB": self.db}), 10)
        self.assertEqual(cli({"PI_SESSION_ID": "p1", "ANJIR_DB": os.path.join(self.tmp.name, "none.db")}), 0)
        self.assertEqual(cli({"ANJIR_DB": self.db}), 0)
        r = self.send("pip", "terra", "revision", reply_to=[b], verdict=True)
        self.send("terra", "pip", "OK", reply_to=[r])
        self.assertEqual(cli({"PI_SESSION_ID": "p1", "ANJIR_DB": self.db}), 0)

    def cli_gate(self, extra):
        env = {k: v for k, v in os.environ.items()
               if k not in ("CODEX_THREAD_ID", "CLAUDE_CODE_SESSION_ID", "PI_SESSION_ID")}
        env.update(extra)
        self.conn.commit()
        with mock.patch.dict(os.environ, env, clear=True), \
                mock.patch.object(sessions, "project_id", return_value="p"), \
                contextlib.redirect_stderr(io.StringIO()):
            return anjir.main(["gate"])

    def test_pi_hook_refuses_real_commit(self):  # AC1
        repo = self.git_repo()
        q, b = self.pi_blocked()
        self.conn.execute("UPDATE conversations SET project_id=?", (anjir.project_id(repo),))
        anjir.install_hooks(repo, anjir_bin=os.path.abspath(anjir.__file__))
        env = {**os.environ, "ANJIR_DB": self.db, "PATH": "/usr/bin:/bin"}
        for k in ("CODEX_THREAD_ID", "CLAUDE_CODE_SESSION_ID"):
            env.pop(k, None)
        commit = ["git", "-C", repo, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "--allow-empty", "-m", "x"]
        before = subprocess.run(["git", "-C", repo, "rev-parse", "HEAD"], capture_output=True, text=True).stdout
        r = subprocess.run(commit, env={**env, "PI_SESSION_ID": "p1"}, capture_output=True, text=True)
        self.assertNotEqual(r.returncode, 0)
        self.assertIn("open block", r.stderr)
        after = subprocess.run(["git", "-C", repo, "rev-parse", "HEAD"], capture_output=True, text=True).stdout
        self.assertEqual(before, after)  # no commit side effect on refusal
        self.conn.execute("UPDATE conversations SET project_id='p'")  # send checks the sessions' scope
        r2 = self.send("pip", "terra", "revision", reply_to=[b], verdict=True)
        self.send("terra", "pip", "OK", reply_to=[r2])
        self.conn.execute("UPDATE conversations SET project_id=?", (anjir.project_id(repo),))
        self.assertEqual(subprocess.run(commit, env={**env, "PI_SESSION_ID": "p1"}, capture_output=True).returncode, 0)


class TestVerdictVisibility(VBase):
    def test_status_open_verdicts(self):
        q, b = self.blocked()
        r = self.send("cc", "fab", "pending one", verdict=True)
        with mock.patch.object(sessions, "project_id", return_value="p"):
            out = anjir.status_text(self.conn, cwd="/r", adapters=self.ad)
        sec = out.split("OPEN VERDICTS")[1].split("UNANSWERED")[0]
        self.assertIn(f"c1 {b} terra blocks cc", sec)
        self.assertIn(f"c1 {r} cc->fab verdict pending", sec)

    def test_inbox_markers(self):
        q, b = self.blocked()
        self.send("cc", "fab", "decide", verdict=True)
        self.assertIn(f"BLOCKED c1 {b} by terra", anjir.inbox_text(self.conn, "cc"))
        self.assertIn("VERDICT REQUESTED", anjir.inbox_text(self.conn, "fab"))

    def test_log_tags(self):
        q = self.send("cc", "terra", "please review", verdict=True)
        b = self.send("terra", "cc", "blocking: fix x", reply_to=[q])
        out = anjir.log_text(self.conn, "c1", adapters=self.ad)
        self.assertIn(" asks_verdict", [l for l in out.splitlines() if f"msg_id={q}" in l][0])
        self.assertIn(" verdict=blocking", [l for l in out.splitlines() if f"msg_id={b}" in l][0])

    def test_readonly_unmigrated(self):  # review focus 5, SO §3.13
        path = os.path.join(self.tmp.name, "b2a.db")
        old = sqlite3.connect(path)
        old.executescript(anjir.SCHEMA.replace(B2B_COLS, ""))
        old.execute("INSERT INTO conversations(id, max_hops) VALUES('old', 6)")
        old.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at, updated_at)"
                    " VALUES('m','b','old','a','hi','sent',1,1)")
        old.commit(); old.close()
        before = open(path, "rb").read()
        with self.assertRaises(anjir.AnjirError) as caught:
            anjir.connect(path, readonly=True)
        self.assertEqual(caught.exception.code, 2)
        self.assertIn("predates the seat migration", str(caught.exception))
        self.assertEqual(open(path, "rb").read(), before)
        migrated = anjir.connect(path)
        self.assertIn("msg_id=m", anjir.log_text(migrated, "old"))
        self.assertIn("INBOX b", anjir.inbox_text(migrated, "b"))
        migrated.close()


class TestB2bReviewFixes(VBase):
    """Opus review of the B2b branch, 2026-09-25."""
    def test_blocking_answer_to_superseded_revision_does_not_block(self):  # review #3
        v1 = self.send("cc", "terra", "v1", verdict=True)
        v2 = self.send("cc", "terra", "v2", verdict=True)
        self.send("terra", "cc", "blocking: v1 is wrong", reply_to=[v1])
        self.send("terra", "cc", "OK", reply_to=[v2])
        self.assertEqual(self.blocks(), [])

    def test_rename_with_shared_message_does_not_fail(self):  # review #6
        for name, nid in (("a", "n1"), ("bb", "n2")):
            anjir.upsert_session(self.conn, name, "codex", nid, None, "/w", None, "t", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        q = self.send("fab", ["a", "bb"], "to both")
        self.fake.dead.add("n2")
        anjir.upsert_session(self.conn, "bb", "codex", "n1", None, "/w", None, "t", adapters=self.ad)  # a -> bb
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM messages WHERE msg_id=? AND recipient='bb'",
                                           (q,)).fetchone()[0], 1)

    def test_indexes_exist(self):  # review #5
        names = {r[0] for r in self.conn.execute("SELECT name FROM sqlite_master WHERE type='index'")}
        self.assertTrue({"messages_verdict", "messages_pair"} <= names)

    def test_gate_cli_fails_open(self):  # review #1
        os.environ["ANJIR_DB"] = os.path.join(self.tmp.name, "corrupt.db")
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        with open(os.environ["ANJIR_DB"], "w") as f:
            f.write("not a database")
        with mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}):
            self.assertEqual(anjir.main(["gate"]), 0)
        env = {k: v for k, v in os.environ.items() if k not in ("CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID")}
        with mock.patch.dict(os.environ, env, clear=True):
            self.assertEqual(anjir.main(["gate"]), 0)

    def test_gate_cli_refusal_uses_exit_code_10(self):  # review #1
        q, b = self.blocked()
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        with mock.patch.object(sessions, "project_id", return_value="p"), \
             mock.patch.object(sessions.adapters_module, "ADAPTERS", self.ad), \
             mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}):
            self.assertEqual(anjir.main(["gate"]), 10)

if __name__ == "__main__":
    unittest.main()
