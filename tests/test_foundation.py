"""anjir tests: TestFoundationNet (moved verbatim from test_anjir.py, FT)."""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import

class TestFoundationNet(Base):
    HERE = os.path.dirname(os.path.abspath(anjir.__file__))  # FT/FR: tests live in tests/; HERE is the repo root

    def run_entry(self, path, *args, cwd=None):
        env = {k: v for k, v in os.environ.items() if k not in ("CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID")}
        return subprocess.run([sys.executable, path, *args], cwd=cwd or self.tmp.name, env=env,
                              capture_output=True, text=True, timeout=60)

    def test_entry_runs_from_another_cwd_and_through_a_symlink(self):
        script = os.path.join(self.HERE, "anjir.py")
        link = os.path.join(self.tmp.name, "anjir-link")
        os.symlink(script, link)
        for path in (script, link):
            r = self.run_entry(path, "--help")
            self.assertEqual(r.returncode, 0, r.stderr)
            self.assertIn("session-start", r.stdout)
        r = self.run_entry(link, "roster")
        self.assertEqual(r.returncode, 0, r.stderr)

    def test_hooks_survive_missing_anjirlib(self):
        d = os.path.join(self.tmp.name, "no_anjirlib")
        os.makedirs(d)
        copy = os.path.join(d, "anjir.py")
        shutil.copy(os.path.join(self.HERE, "anjir.py"), copy)
        r = subprocess.run([sys.executable, copy, "codex-stop"], input="{}", cwd=d,
                           capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("anjir: cannot import anjirlib", r.stderr)
        r2 = subprocess.run([sys.executable, copy, "--help"], cwd=d, stdin=subprocess.DEVNULL,
                            capture_output=True, text=True, timeout=30)
        self.assertEqual(r2.returncode, 2)

    @unittest.skipUnless(_OLD_USR_PY3, "no pre-3.12 /usr/bin/python3 on this machine")
    def test_version_guard_under_old_system_python(self):
        script = os.path.join(self.HERE, "anjir.py")
        r = subprocess.run([_OLD_USR_PY3, script, "session-start", "claude"], input="{}",
                           capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 0, r.stderr)
        r2 = subprocess.run([_OLD_USR_PY3, script, "whoami"], stdin=subprocess.DEVNULL,
                            capture_output=True, text=True, timeout=30)
        self.assertEqual(r2.returncode, 2)

    def test_import_surface_is_kept(self):
        with open(os.path.join(self.HERE, "testdata", "import_surface.txt")) as f:
            expected = {l.strip() for l in f if l.strip()}
        missing = sorted(expected - set(dir(anjir)))
        self.assertEqual(missing, [], "names the facade must keep")

    def test_pre_c4_database_gets_handoffs_and_lineages(self):
        path = os.path.join(self.tmp.name, "prec4.db")
        old = sqlite3.connect(path)
        schema = anjir.SCHEMA
        for table in ("handoffs", "lineages"):
            start = schema.index(f"CREATE TABLE IF NOT EXISTS {table}(")
            schema = schema[:start] + schema[schema.index(";", start) + 1:]
        schema = schema.replace("CREATE UNIQUE INDEX IF NOT EXISTS handoffs_open_key ON handoffs(key) "
                                "WHERE state='open' AND key IS NOT NULL;", "")
        old.executescript(schema)
        old.commit(); old.close()
        rw = anjir.connect(path)
        tables = {r[0] for r in rw.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        self.assertTrue({"handoffs", "lineages"} <= tables)
        hid, _, _ = anjir.write_handoff(rw, "claude", "sid", "cc", self.tmp.name, "t", "body")
        self.assertEqual(rw.execute("SELECT state FROM handoffs WHERE id=?", (hid,)).fetchone()[0], "open")
        rw.close()

    TABLES_FOR_ROWCOUNT = ("sessions", "conversations", "messages", "events", "notices", "handoffs", "handovers")

    def _rowcounts(self, conn):
        return {t: conn.execute(f"SELECT COUNT(*) FROM {t}").fetchone()[0] for t in self.TABLES_FOR_ROWCOUNT}

    def test_read_only_database_refusals(self):
        """F1 item 3: current behaviour of every writing command against a truly read-only database. Luna
        Maya's dry run found that a writable DB file inside a 0555 directory still accepts writes, so the file
        (and any -wal/-shm left after the last close) is chmod'd 0444 as well as the directory 0555. Pins exit
        code and message; no row count moves."""
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, self.tmp.name, None, "t")
        anjir.upsert_session(self.conn, "x", "claude", "sid2", None, self.tmp.name, None, "t")
        anjir.open_conversation(self.conn, "c", None, max_hops=12)
        handoff_file = os.path.join(self.tmp.name, "handoff.txt")
        with open(handoff_file, "w") as f:
            f.write("body text")
        before = self._rowcounts(self.conn)
        self.conn.close()
        os.environ["CLAUDE_CODE_SESSION_ID"] = "sid"
        os.environ.pop("CODEX_THREAD_ID", None)  # FT Task 0: a Codex host session must not turn wrap into the outbox path
        db_files = [self.db] + [p for p in (self.db + "-wal", self.db + "-shm") if os.path.exists(p)]
        for p in db_files:
            os.chmod(p, 0o444)

        cases = [  # (label, argv, stdin, expected rc, expected stderr substring)
            ("send", ["send", "--conv", "c", "--to", "x", "hi"], None,
             1, "attempt to write a readonly database"),
            ("wrap", ["wrap", "--title", "t"], "b", 1, "attempt to write a readonly database"),
            ("handover", ["handover", "--seat", "pm", "--file", handoff_file], None,
             2, "handover needs a writable anjir database"),
            ("extend", ["extend", "--conv", "c", "--reason", "r"], None,
             1, "attempt to write a readonly database"),
            ("adopt", ["adopt", "--block", "m-x"], None, 1, "attempt to write a readonly database"),
            ("register", ["register", "--name", "n"], None, 1, "attempt to write a readonly database"),
            # waive is refused by the by_user_allowed() guard before any DB access (a harness session env is
            # set, so it is never "the user's own terminal"), even with --by-user: the read-only directory is
            # never reached for this one.
            ("waive", ["waive", "--msg", "m-x", "--reason", "r", "--by-user"], None,
             4, "waive needs --by-user from the user's own terminal"),
        ]
        os.chmod(self.tmp.name, 0o555)
        try:
            for label, argv, stdin_text, want_rc, want_msg in cases:
                old_stdin = sys.stdin
                if stdin_text is not None:
                    sys.stdin = io.StringIO(stdin_text)
                err = io.StringIO()
                try:
                    with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(err):
                        rc = anjir.main(argv)
                finally:
                    sys.stdin = old_stdin
                self.assertEqual(rc, want_rc, f"{label}: {err.getvalue()}")
                self.assertIn(want_msg, err.getvalue(), label)
        finally:
            os.chmod(self.tmp.name, 0o755)
            for p in db_files:
                os.chmod(p, 0o644)
            self.conn = anjir.connect(self.db)
        self.assertEqual(self._rowcounts(self.conn), before)

    def test_install_hooks_names_the_entry_script(self):
        repo = os.path.join(self.tmp.name, "r")
        subprocess.run(["git", "init", "-q", repo], check=True)
        with mock.patch.object(anjir.shutil, "which", return_value=None):
            anjir.install_hooks(repo)
        with open(os.path.join(repo, ".git", "hooks", "pre-commit")) as f:
            text = f.read()
        self.assertIn(shlex.quote(os.path.abspath(anjir.__file__)), text)
        self.assertEqual(os.path.basename(anjir.__file__), "anjir.py")  # FR: independent of the checkout dir name

    def test_generated_hook_passes_when_anjir_is_missing(self):
        repo = os.path.join(self.tmp.name, "r2")
        subprocess.run(["git", "init", "-q", repo], check=True)
        anjir.install_hooks(repo, anjir_bin=os.path.join(self.tmp.name, "gone"), python=sys.executable)
        env = dict(os.environ, CLAUDE_CODE_SESSION_ID="sid")
        r = subprocess.run([os.path.join(repo, ".git", "hooks", "pre-commit")], env=env,
                           capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 0)
        self.assertIn("not found; not gating", r.stderr)

    FIXED_TIME = 1790000000.0

    def _pin_utc(self):
        """Renderers format timestamps with datetime.fromtimestamp (local time): pin TZ=UTC so the snapshot
        files are portable across machines, restoring the previous zone in cleanup."""
        old_tz = os.environ.get("TZ")
        os.environ["TZ"] = "UTC"
        time.tzset()

        def restore():
            if old_tz is None:
                os.environ.pop("TZ", None)
            else:
                os.environ["TZ"] = old_tz
            time.tzset()
        self.addCleanup(restore)

    def fixture_db(self):
        """A small deterministic DB (fixed timestamps, fixed msg/handoff ids): sessions cc (claude) and terra
        (codex), conversation c1 with a question, an answer and a --verdict request, one open handoff. All-alive
        Fake adapters. anjir.uuid.uuid4 is patched to a counter so ids are stable across runs."""
        fake = Fake()
        ad = {"claude": fake, "codex": fake}
        counter = iter(range(1, 1000))
        with mock.patch.object(anjir.time, "time", return_value=self.FIXED_TIME), \
             mock.patch.object(anjir.uuid, "uuid4", side_effect=lambda: anjir.uuid.UUID(int=next(counter) << 80)):
            anjir.upsert_session(self.conn, "cc", "claude", "sid", None, self.tmp.name, None, "t", adapters=ad)
            anjir.upsert_session(self.conn, "terra", "codex", "t1", None, self.tmp.name, None, "t", adapters=ad)
            anjir.open_conversation(self.conn, "c1", None, cross_project=True, max_hops=12)
            q = anjir.send(self.conn, "c1", "cc", ["terra"], "please review", adapters=ad)[0]
            a = anjir.send(self.conn, "c1", "terra", ["cc"], "looks fine, one nit", reply_to=[q], adapters=ad)[0]
            anjir.send(self.conn, "c1", "cc", ["terra"], "fixed the nit", reply_to=[a], verdict=True, adapters=ad)
            anjir.write_handoff(self.conn, "claude", "sid", "cc", self.tmp.name, "handoff title", "handoff body")
        return ad

    def _snapshot(self, name):
        with open(os.path.join(self.HERE, "testdata", name)) as f:
            return f.read()

    def test_status_standup_log_snapshots(self):
        """F1 item 5: status/standup/log output for a fixed DB, pinned byte for byte. `doctor` is not
        snapshotted (it probes live binaries); its checks are covered by TestDoctor. The temp directory path
        never appears in any of the three renderers' output, so no <TMP> redaction is needed.

        SO2a Task 5: this snapshot is pinned against an empty valid defaults object locally, so the newly
        shipped default seats do not appear in the pre-cutover TEAM section."""
        self._pin_utc()
        defaults = empty_defaults()
        defaults.start()
        self.addCleanup(defaults.stop)
        ad = self.fixture_db()
        with mock.patch.object(anjir.time, "time", return_value=self.FIXED_TIME):
            status = anjir.status_text(self.conn, all_projects=True, adapters=ad)
            standup = anjir.standup_text(self.conn, since="24h", all_projects=True, adapters=ad,
                                         now=self.FIXED_TIME)
            log = anjir.log_text(self.conn, "c1", adapters=ad)
        self.assertEqual(status, self._snapshot("snapshot_status.txt"))
        self.assertEqual(standup, self._snapshot("snapshot_standup.txt"))
        self.assertEqual(log, self._snapshot("snapshot_log.txt"))

    def test_tail_keeps_newest_exchange_assistant_first_within_budget(self):
        messages = [("user", "q1 long text here"), ("assistant", "a1 long text here"),
                    ("user", "q2"), ("assistant", "a2")]
        self.assertEqual(anjir._tail(messages, max_chars=1000, max_tokens=600),
                         "user: q2\nassistant: a2\nuser: q1 long text here\nassistant: a1 long text here")
        # tight budget: only the newest exchange's assistant text survives (budgeted before its own user line)
        self.assertEqual(anjir._tail(messages, max_chars=1000, max_tokens=3), "assistant: a")

    def test_fit_stays_within_max_tokens_and_ends_with_delim_close(self):
        out = anjir._fit("src", "x" * 500, 50)
        self.assertLessEqual(anjir.tokens(out), 50)
        self.assertTrue(out.endswith(anjir.DELIM_CLOSE))

    def test_cc_chain_returns_live_branch_when_a_branch_was_abandoned(self):
        rows = [
            {"type": "user", "uuid": "u1", "parentUuid": None},
            {"type": "assistant", "uuid": "a1", "parentUuid": "u1"},  # abandoned: edited/retried
            {"type": "assistant", "uuid": "a2", "parentUuid": "u1"},  # live: last in file order
        ]
        self.assertEqual([r["uuid"] for r in anjir._cc_chain(rows)], ["u1", "a2"])

    def test_codex_messages_drops_injected_and_agents_md_user_texts(self):
        rows = [
            {"type": "response_item", "payload": {"type": "message", "role": "user",
             "content": [{"type": "input_text", "text": "<injected data>"}]}},
            {"type": "response_item", "payload": {"type": "message", "role": "user",
             "content": [{"type": "input_text", "text": "# AGENTS.md rules here"}]}},
            {"type": "response_item", "payload": {"type": "message", "role": "user",
             "content": [{"type": "input_text", "text": "real question"}]}},
            {"type": "response_item", "payload": {"type": "message", "role": "assistant",
             "content": [{"type": "output_text", "text": "real answer"}]}},
        ]
        path = os.path.join(self.tmp.name, "rollout.jsonl")
        with open(path, "w") as f:
            for r in rows:
                f.write(json.dumps(r) + "\n")
        self.assertEqual(anjir.codex_messages(path), [("user", "real question"), ("assistant", "real answer")])

if __name__ == "__main__":
    unittest.main()
