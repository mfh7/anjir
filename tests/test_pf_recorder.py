"""PF Task 4 (spec R7, AC10, AC11): stored brief bytes, slice root, cwd HEAD and the closed harness handoff.

Every Git fixture (root-commit repositories X and Y, X's second worktree, symlinks, stored copies) is created
under this test's own temporary directory with isolated Git config, `DEVNULL` stdin and a timeout; nothing is
written to this copy's own `.git`. These are adapter tests: no harness is spawned and no seat is recorded, so
"no child" means a refused handoff carries no runnable argv. Task 6 strengthens these same two methods through
the real recorder instead of adding duplicate verifier names.
"""
import hashlib, json, os, shutil, time

import support  # noqa: F401  shared test isolation and the facade guard
import anjirlib.core.db as db
import anjirlib.core.preflight as preflight
import anjirlib.core.seat_runs as seat_runs
import anjirlib.core.sessions as sessions
import pf_helpers
from support import Base, seed_config
from test_seat_runs_process import (FIXTURE_LABELS, HARNESS_HOMES, LocalRunner, RunnerHarness,
                                    seed_fixture_competence, seed_fixture_policy)

T0 = 1699999200.0
CLAUDE_MODEL = "claude-opus-5-5"
OPENAI_MODEL = "openai/gpt-6.1-sol"
KENARI_MODEL = "kenari/deepseek-v4-1-flash"
ZAI_MODEL = "zai/glm-5"
_UNSET = object()


def _pair(reasons):
    """The (code, message) pairs of a reason tuple, in order."""
    return [(reason.code, reason.message) for reason in reasons]


def px8_argv(argv):
    """PX8 section 6 requires an explicit Claude `--permission-mode` and Codex `-s danger-full-access`.

    Merged onto PX8, every launch through the runner carries them; a test that does not care appends them here,
    and a test that names them keeps its own value.
    """
    argv = list(argv)
    name = os.path.basename(argv[0])
    if name == "claude" and not any(arg.split("=", 1)[0] == "--permission-mode" for arg in argv):
        argv += ["--permission-mode", "plan"]
    if name == "codex" and not any(arg in ("-s", "--sandbox") or arg.startswith("--sandbox=") for arg in argv):
        argv += ["-s", "danger-full-access"]
    return argv


def start_px8_runner(case, *, repo, ledger, project, slice_name="pf"):
    """One in-process PX8 fixture runner for this case (`LocalRunner`: production `handle_request`, doubled
    sandbox/spawn/ingestion seams), with the real clock so recorded times order like the PF fixtures expect."""
    import anjirlib.core.seat_runner as seat_runner
    harness = RunnerHarness(case, os.path.join(case.tmp.name, "px8"), slice=slice_name, ledger=ledger,
                            project=project, repo=repo, slice_dir="px8ops")
    seed_fixture_policy(ledger)  # ROSTER R7: the in-process runner never calls `start()`; admit the fixture seat
    runner = LocalRunner(case, harness)
    runner.__enter__()
    clock = mock.patch.object(seat_runner, "_now", time.time)
    clock.start()
    stopped = []

    def stop():
        """Stop the runner before the case's temporary directory goes (`Base.tearDown` removes it first)."""
        if not stopped:
            stopped.append(True)
            clock.stop()
            runner.__exit__(None, None, None)

    case.addCleanup(stop)
    case.stop_px8 = stop
    return harness


class PFRecorderTest(Base):
    """P3: the stored-brief/root/HEAD binding and the closed harness argv grammar."""

    def setUp(self):
        super().setUp()
        root = self.tmp.name
        self.ext = os.path.join(root, "ext")
        self.pi_ext = os.path.join(root, "pi-ext")
        for path in (self.ext, self.pi_ext):
            os.makedirs(path)
        # X: one repository whose root commit is the project identity of both worktrees.
        self.x = pf_helpers.git_fixture(root)
        self.head_x = pf_helpers.git(self.x, "rev-parse", "HEAD").strip()
        self.x2 = os.path.join(root, "x2")
        pf_helpers.git(self.x, "worktree", "add", "-q", "-b", "side", self.x2)
        self.head_x2 = pf_helpers.git_commit(self.x2, "second worktree commit")
        # Y: an unrelated repository with a genuinely different root commit (a distinct root tree, so the
        # root-commit project identity can never collide with X's).
        self.y = os.path.join(root, "other", "repo-y")
        os.makedirs(self.y)
        pf_helpers.git(self.y, "init", "-q")
        with open(os.path.join(self.y, "identity.txt"), "w") as handle:
            handle.write("project y\n")
        pf_helpers.git(self.y, "add", "identity.txt")
        pf_helpers.git(self.y, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "y root")
        self.head_y = pf_helpers.git(self.y, "rev-parse", "HEAD").strip()
        self.copy = os.path.join(root, "copy")
        os.makedirs(self.copy)
        for repo in (self.x, self.x2, self.y):
            os.makedirs(os.path.join(repo, ".devrun", "pf"), exist_ok=True)
        self.env = pf_helpers.isolated_env()
        self.env["HOME"] = os.path.join(root, "home")
        os.makedirs(self.env["HOME"])
        self.assertEqual(len({self.head_x, self.head_x2, self.head_y}), 3)

    def tearDown(self):
        if hasattr(self, "stop_px8"):
            self.stop_px8()
        super().tearDown()

    # ---------- fixtures ----------
    def _write(self, path, data):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "wb") as handle:
            handle.write(data)
        return path

    def _snapshot(self, data=b"the brief\n", name="brief.md"):
        return preflight.read_brief(self._write(os.path.join(self.copy, name), data))

    def _briefs(self, repo=None, slice="pf"):
        return os.path.join(repo or self.x, ".devrun", slice, "briefs")

    def _log(self, repo=None, slice="pf", name="run.log"):
        return os.path.join(repo or self.x, ".devrun", slice, name)

    def _reset_briefs(self, repo=None):
        shutil.rmtree(self._briefs(repo), ignore_errors=True)

    def _project(self, repo=None):
        return sessions.project_id(repo or self.x)

    def _bind(self, snapshot, *, log=None, expected=None, project=_UNSET, slice="pf", cwd=None, env=None):
        return preflight.bind_brief_head(
            snapshot=snapshot, cwd=cwd or self.x, log=self._log() if log is None else log, slice=slice,
            project_id=self._project() if project is _UNSET else project,
            expected_head=self.head_x if expected is None else expected, env=env or self.env)

    def _stored(self, data=b"the brief\n", name="brief.md", repo=None):
        return self._write(os.path.join(self._briefs(repo), name), data)


    # ---------- Task 6: the same contracts through the real recorder ----------
    def _wired(self):
        """Fixture state for the recorder-level strengthening: a fake direct-name harness and a served log."""
        if not hasattr(self, "_wired_bin"):
            self._wired_bin = os.path.join(self.tmp.name, "wired bin")
            self._wired_harness = pf_helpers.fake_harness(self._wired_bin, "claude")
            self._wired_pi = pf_helpers.fake_harness(self._wired_bin, "pi")
            self._wired_code = pf_helpers.write_code(os.path.join(self.tmp.name, "wired code"),
                                                    "print('OK')\n")
            self._wired_capture = os.path.join(self.tmp.name, "wired capture")
            self._wired_log = self._log()
            self._wired_runner = start_px8_runner(self, repo=self.x, ledger=self.db, project=self._project())
        return self._wired_harness

    def _wired_env(self):
        # An empty explicit config dir clears the variable, so the launch is Claude account `a` regardless of the
        # caller's own environment (this suite's launcher may set CLAUDE_CONFIG_DIR). A harness-home variable
        # is a PX8 redirect refusal, so the launch carries none.
        env = mock.patch.dict(os.environ, {"PF_FAKE_CODE": self._wired_code,
                                           "PF_FAKE_CAPTURE": self._wired_capture,
                                           "TMPDIR": self.ext, "CLAUDE_CONFIG_DIR": ""})
        return env

    def _wired_launch(self, argv, *, snapshot, head, model=CLAUDE_MODEL, cwd=None, seat="developer",
                      seat_slice="pf"):
        """One real recorder launch (through the PX8 runner); returns (rc, stdout, stderr, rows).

        PX8 section 4 needs exactly one `writable-root:` line equal to the cwd in the brief, so the supplied copy
        and every byte-equal stored copy of `snapshot` get that line appended; `self._wired_snapshot` is the
        snapshot of the bytes the launch really carried.
        """
        self._wired()
        # The adapter subcases above leave their own rows; each wired launch starts from a clean ledger.
        self.conn.execute("DELETE FROM seat_runs")
        self.conn.commit()
        if os.path.exists(self._wired_log):
            os.remove(self._wired_log)
        shutil.rmtree(self._wired_capture, ignore_errors=True)
        cwd = cwd or self.x
        extended = snapshot.data + f"writable-root: {os.path.realpath(cwd)}\n".encode()
        for base, _dirs, files in os.walk(self._briefs()):
            for name in files:
                path = os.path.join(base, name)
                with open(path, "rb") as handle:
                    if handle.read() == snapshot.data:
                        with open(path, "wb") as target:
                            target.write(extended)
        with open(snapshot.path, "wb") as handle:
            handle.write(extended)
        self._wired_snapshot = preflight.read_brief(snapshot.path)
        out_path = os.path.join(self.tmp.name, "wired-out.txt")
        err_path = os.path.join(self.tmp.name, "wired-err.txt")
        reader = mock.Mock(return_value=preflight.CapacityRead(
            0, pf_helpers.capacity_output("claude" if model == CLAUDE_MODEL else "codex",
                                          "a" if model == CLAUDE_MODEL else "-"), None))
        with self._wired_env(), mock.patch.object(preflight, "read_capacity", reader), \
                mock.patch("os.getcwd", return_value=cwd), \
                open(out_path, "w+", encoding="utf-8") as out, open(err_path, "w+", encoding="utf-8") as err:
            for name in HARNESS_HOMES:
                os.environ.pop(name, None)
            rc = seat_recorder.run_seat(
                px8_argv(argv), seat_slice, "develop", seat, model, self._wired_log, None, (),
                stdout=out, stderr=err, brief=snapshot.path,
                pf_inputs=seat_recorder.PFInput((snapshot.path,), (head,), ("0pct",), ("first-of-kind",)),
                competence=dict(FIXTURE_LABELS))  # COMPETENCE R6: a `develop` launch is labelled
        with open(out_path, encoding="utf-8") as handle:
            out_text = handle.read()
        with open(err_path, encoding="utf-8") as handle:
            err_text = handle.read()
        rows = [dict(row) for row in self.conn.execute("SELECT * FROM seat_runs ORDER BY started_at, id")]
        return rc, out_text, err_text, rows

    def _spawned(self):
        return os.path.exists(os.path.join(self._wired_capture, "record.json"))

    # ---------- AC10 ----------
    def test_p3_stored_bytes_cwd_head_vs_flag_and_root(self):
        """AC10: stored byte equality, slice root, cwd HEAD and the pre-spawn identity recheck."""
        project = self._project()
        briefs = self._briefs()
        snapshot = self._snapshot()
        with self.subTest(case="one supplied-byte read yields the snapshot and its hash"):
            self.assertEqual(snapshot.data, b"the brief\n")
            self.assertEqual(snapshot.sha256, hashlib.sha256(b"the brief\n").hexdigest())
            self.assertTrue(os.path.isabs(snapshot.path))
        with self.subTest(case="a byte-equal stored copy passes and reports the observed fields"):
            self._stored()
            check, observed = self._bind(snapshot)
            self.assertEqual((check.id, check.state, check.reasons), ("P3", "pass", ()))
            self.assertEqual(observed, {"slice_root": os.path.realpath(self.x),
                                        "observed_head": self.head_x})
            self.assertEqual(check.as_dict(), {"id": "P3", "state": "pass", "reasons": []})
        with self.subTest(case="the searched briefs directory follows the requested slice"):
            self._reset_briefs()
            os.makedirs(self._briefs(), exist_ok=True)
            self._write(os.path.join(self.x, ".devrun", "alt", "briefs", "copy.md"), snapshot.data)
            os.makedirs(os.path.join(self.x, ".devrun", "alt"), exist_ok=True)
            check, _ = self._bind(snapshot, log=self._log(slice="alt"), slice="alt")
            self.assertEqual((check.state, check.reasons), ("pass", ()), _pair(check.reasons))
        with self.subTest(case="a nested stored copy is found recursively"):
            self._reset_briefs()
            self._stored(name=os.path.join("sub", "deep", "copy.md"))
            check, _ = self._bind(snapshot)
            self.assertEqual((check.state, check.reasons), ("pass", ()))
        with self.subTest(case="an untracked stored copy is accepted (tracking is not required)"):
            self.assertIn("?? .devrun/", pf_helpers.git(self.x, "status", "--short"))
            self.assertEqual(self._bind(snapshot)[0].state, "pass")
        with self.subTest(case="a contained symlink to a stored copy is accepted"):
            self._reset_briefs()
            target = self._stored(name=os.path.join("sub", "copy.md"))
            os.symlink(target, os.path.join(briefs, "alias.md"))
            self.assertEqual(self._bind(snapshot)[0].state, "pass")
        with self.subTest(case="a byte-different stored copy refuses"):
            self._reset_briefs()
            self._stored(b"the brief\r\n")
            check, _ = self._bind(snapshot)
            self.assertEqual(_pair(check.reasons), [("stored-brief", f"P3: brief {snapshot.path} has no "
                                                                   f"byte-equal stored copy under {briefs}")])
        with self.subTest(case="a CRLF stored copy is not byte-equal"):
            self._reset_briefs()
            self._stored(b"the brief\r\n")
            crlf = self._snapshot(b"the brief\r\n", name="crlf.md")
            self._reset_briefs()
            self._stored(b"the brief\n")
            self.assertEqual([code for code, _ in _pair(self._bind(crlf)[0].reasons)], ["stored-brief"])
        with self.subTest(case="a missing stored copy refuses"):
            self._reset_briefs()
            check, _ = self._bind(snapshot)
            self.assertEqual([code for code, _ in _pair(check.reasons)], ["stored-brief"])
        with self.subTest(case="an escaping symlink is not a stored copy"):
            self._reset_briefs()
            leak = self._write(os.path.join(self.tmp.name, "leak.md"), snapshot.data)
            os.makedirs(briefs)
            os.symlink(leak, os.path.join(briefs, "leak.md"))
            self.assertEqual([code for code, _ in _pair(self._bind(snapshot)[0].reasons)], ["stored-brief"])
        with self.subTest(case="the owned snapshot bytes decide, not a fresh read of its path"):
            self._reset_briefs()
            stored = self._stored()
            owned = preflight.BriefSnapshot(stored, b"other bytes\n",
                                           hashlib.sha256(b"other bytes\n").hexdigest())
            self.assertEqual([code for code, _ in _pair(self._bind(owned)[0].reasons)], ["stored-brief"])
        other_project = self._project(self.y)
        self.assertNotEqual(other_project, project)
        with self.subTest(case="a wrong slice is a root error"):
            self._stored()
            check, _ = self._bind(snapshot, log=self._log(slice="other"))
            self.assertEqual([code for code, _ in _pair(check.reasons)], ["root"])
            self.assertIn("is not under", check.reasons[0].message)
            self.assertIn(os.path.join(self.x, ".devrun", "pf"), check.reasons[0].message)
        with self.subTest(case="a project mismatch is reported before a log-root convention error"):
            # cwd is X but the log lives under Y's own non-convention directory: both errors apply.
            self._write(os.path.join(self.y, "logs", "keep"), b"x\n")
            check, _ = self._bind(snapshot, log=os.path.join(self.y, "logs", "run.log"))
            self.assertEqual([code for code, _ in _pair(check.reasons)], ["root"])
            self.assertIn(f"belongs to project {other_project}, not {project}", check.reasons[0].message)
            self.assertNotIn("is not under", check.reasons[0].message)
        with self.subTest(case="a project mismatch is reported before a stored-copy error"):
            check, _ = self._bind(snapshot, log=self._log(repo=self.y))
            self.assertEqual([code for code, _ in _pair(check.reasons)], ["root"])
            self.assertIn(f"belongs to project {other_project}, not {project}", check.reasons[0].message)
            self.assertNotIn("byte-equal", check.reasons[0].message)
        with self.subTest(case="a log under this project outside the slice convention is a root error"):
            self._write(os.path.join(self.x, "notes", "keep"), b"x\n")
            check, _ = self._bind(snapshot, log=os.path.join(self.x, "notes", "run.log"))
            self.assertEqual([code for code, _ in _pair(check.reasons)], ["root"])
            self.assertIn("is not under", check.reasons[0].message)
            self.assertIn(os.path.join(self.x, ".devrun", "pf"), check.reasons[0].message)
        with self.subTest(case="a log under the second worktree outside the convention is a root error"):
            check, _ = self._bind(snapshot, log=os.path.join(self.x2, "logs", "run.log"))
            self.assertEqual([code for code, _ in _pair(check.reasons)], ["root"])
            self.assertIn("is not under", check.reasons[0].message)
            self.assertIn(os.path.join(self.x2, ".devrun", "pf"), check.reasons[0].message)
        with self.subTest(case="lexical containment: an alias outside the root is refused"):
            alias = os.path.join(self.tmp.name, "alias")
            os.symlink(os.path.join(self.x, ".devrun", "pf"), alias)
            check, _ = self._bind(snapshot, log=os.path.join(alias, "run.log"))
            self.assertEqual([code for code, _ in _pair(check.reasons)], ["root"])
            self.assertIn("is not under", check.reasons[0].message)
            self.assertEqual(os.path.realpath(os.path.join(alias, "run.log")),
                             os.path.realpath(self._log()))
        with self.subTest(case="resolved containment: a log directory symlinked out of the convention"):
            self._write(os.path.join(self.x, "tmp", "logs", "keep"), b"x\n")
            os.symlink(os.path.join(self.x, "tmp", "logs"), os.path.join(self.x, ".devrun", "pf", "logs"))
            check, _ = self._bind(snapshot, log=self._log(name=os.path.join("logs", "run.log")))
            self.assertEqual([code for code, _ in _pair(check.reasons)], ["root"])
            self.assertIn("resolves outside", check.reasons[0].message)
        with self.subTest(case="resolved containment: a symlinked log file is refused"):
            self._write(self._log(name="keep"), b"x\n")
            outside = self._write(os.path.join(self.ext, "outside.log"), b"x\n")
            os.symlink(outside, self._log())
            check, _ = self._bind(snapshot)
            self.assertEqual([code for code, _ in _pair(check.reasons)], ["root"])
            self.assertIn("resolves outside", check.reasons[0].message)
            os.remove(self._log())
            self.assertEqual(self._bind(snapshot)[0].state, "pass", "the same log path passes without the link")
        with self.subTest(case="a relative or missing log is a root error"):
            for value in ("logs/run.log", os.path.join(self.x, "missing", "run.log")):
                check, _ = self._bind(snapshot, log=value)
                self.assertEqual([code for code, _ in _pair(check.reasons)], ["root"])
                self.assertTrue(check.reasons[0].message.startswith("P3: cannot resolve slice worktree: "))
        with self.subTest(case="no resolvable project is a root error, never a pass"):
            self._stored()
            for value in (None, ""):
                check, _ = self._bind(snapshot, project=value)
                self.assertEqual([code for code, _ in _pair(check.reasons)], ["root"])
                self.assertIn("no resolvable project", check.reasons[0].message)
        with self.subTest(case="HEAD is the cwd HEAD, never the log-root HEAD"):
            check, observed = self._bind(snapshot, expected=self.head_x2)
            self.assertEqual(observed["observed_head"], self.head_x)
            self.assertEqual(_pair(check.reasons),
                             [("head", f"P3: HEAD {self.head_x} does not match {self.head_x2}")])
        with self.subTest(case="a second X worktree as cwd keeps the log's root and its own HEAD"):
            self._reset_briefs()
            self._stored()
            check, observed = self._bind(snapshot, cwd=self.x2, expected=self.head_x2)
            self.assertEqual((check.state, check.reasons), ("pass", ()), _pair(check.reasons))
            self.assertEqual(observed, {"slice_root": os.path.realpath(self.x),
                                        "observed_head": self.head_x2})
            check, observed = self._bind(snapshot, cwd=self.x2, expected=self.head_x)
            self.assertEqual(_pair(check.reasons),
                             [("head", f"P3: HEAD {self.head_x2} does not match {self.head_x}")])
        with self.subTest(case="7- and 40-character uppercase prefixes match case-insensitively"):
            for prefix in (self.head_x[:7].upper(), self.head_x.upper(), self.head_x[:7]):
                self.assertEqual(self._bind(snapshot, expected=prefix)[0].state, "pass")
        with self.subTest(case="an invalid or absent expected HEAD refuses"):
            for value in ("abc", "", self.head_x + "0", "g" * 7):
                check, _ = self._bind(snapshot, expected=value)
                self.assertEqual([code for code, _ in _pair(check.reasons)], ["head"])
        with self.subTest(case="a dirty unrelated file is not a reviewed-input check"):
            self._write(os.path.join(self.x, "dirty.txt"), b"uncommitted\n")
            check, observed = self._bind(snapshot)
            self.assertEqual((check.state, check.reasons), ("pass", ()))
            self.assertEqual(sorted(observed), ["observed_head", "slice_root"])
            self.assertEqual(observed["observed_head"], self.head_x)
        with self.subTest(case="the recheck compares exact current bytes and full HEAD"):
            repo = pf_helpers.git_fixture(os.path.join(self.tmp.name, "recheck"))
            brief = self._write(os.path.join(self.copy, "recheck.md"), b"recheck\n")
            own = preflight.read_brief(brief)
            head = pf_helpers.git(repo, "rev-parse", "HEAD").strip()
            self.assertEqual(preflight.recheck_identity(own, repo, head, env=self.env), ())
            with open(brief, "wb") as handle:
                handle.write(b"recheck\r\n")
            self.assertEqual(_pair(preflight.recheck_identity(own, repo, head, env=self.env)),
                             [("changed", "P3: checked input changed before spawn: brief")])
            with open(brief, "wb") as handle:
                handle.write(b"recheck\n")
            moved = pf_helpers.git_commit(repo, "moved")
            self.assertNotEqual(moved, head)
            self.assertEqual(_pair(preflight.recheck_identity(own, repo, head, env=self.env)),
                             [("changed", "P3: checked input changed before spawn: HEAD")])
            with open(brief, "wb") as handle:
                handle.write(b"recheck\n")
            self.assertEqual(preflight.recheck_identity(own, repo, moved, env=self.env), ())
            with open(brief, "wb") as handle:
                handle.write(b"recheck\r\n")
            self.assertEqual(_pair(preflight.recheck_identity(own, repo, moved, env=self.env)),
                             [("changed", "P3: checked input changed before spawn: brief")])
            with open(brief, "wb") as handle:
                handle.write(b"recheck\n")
            # Full equality, never a 7-character prefix: the checked HEAD itself, shortened, is a change.
            self.assertEqual(preflight.recheck_identity(own, repo, moved, env=self.env), ())
            self.assertEqual(_pair(preflight.recheck_identity(own, repo, moved[:7], env=self.env)),
                             [("changed", "P3: checked input changed before spawn: HEAD")])
            os.remove(brief)
            self.assertEqual([code for code, _ in _pair(
                preflight.recheck_identity(own, repo, moved, env=self.env))], ["changed"])

        # Task 6: the same pass/refusal contract through the real recorder, so the adapters are proved wired.
        with self.subTest(case="wired: a byte-equal stored copy authorizes and spawns"):
            self._stored()
            self.capacity = None
            harness = self._wired()
            rc, out, err, rows = self._wired_launch([harness, "-p", "--model", CLAUDE_MODEL],
                                                    snapshot=snapshot, head=self.head_x, cwd=self.x)
            self.assertEqual(rc, 0, err)
            self.assertEqual(len(rows), 1)
            self.assertEqual((rows[0]["kind"], rows[0]["verdict"]), ("seat", "ok"))
            self.assertTrue(self._spawned())
            payload = json.loads(rows[0]["pf_json"])
            self.assertEqual(payload["brief_sha256"], self._wired_snapshot.sha256)
            self.assertEqual((payload["expected_head"], payload["observed_head"]),
                             (self.head_x, self.head_x))
            self.assertEqual(payload["checks"][3]["state"], "pass")
            self.conn.execute("DELETE FROM seat_runs")
            self.conn.commit()

        with self.subTest(case="wired: a byte-different stored copy is a durable P3 refusal with no child"):
            self._reset_briefs()
            self._stored(b"different bytes\n")
            harness = self._wired()
            rc, out, err, rows = self._wired_launch([harness, "-p", "--model", CLAUDE_MODEL],
                                                    snapshot=snapshot, head=self.head_x, cwd=self.x)
            self.assertEqual(rc, 2, err)
            self.assertEqual(len(rows), 1)
            # Overlap with PX8 section 4: the runner's launch validation checks the byte-equal stored copy
            # (and writes the one ended refusal row) before PF runs, with the same sentence PF's P3 uses, so
            # the refusal has no PF payload; PF's own `stored-brief` reason stays covered at the adapter level.
            self.assertEqual((rows[0]["kind"], rows[0]["pf_json"]), ("refusal", None))
            self.assertIn(f"has no byte-equal stored copy under {self._briefs()}/", err)
            self.assertFalse(self._spawned(), "a refusal never spawns")
            self.conn.execute("DELETE FROM seat_runs")
            self.conn.commit()
            self._reset_briefs()
            self._stored()

    # ---------- AC11 ----------
    def _pi_row(self, *, project=_UNSET, slice="pf", seat="developer", model=OPENAI_MODEL,
                session=_UNSET, ended=True, kind="seat", start=T0, pid_json=None):
        """One recorded Pi run in the served ledger, for the continuation link."""
        run_id = seat_runs.start(self.conn, slice, "develop", seat, model,
                                 self._project() if project is _UNSET else project, "pi", "/w",
                                 f"/w/{start}.log", start)
        payload = pid_json if pid_json is not None else {
            "version": 1, "pi_session_dir": os.path.realpath(self.pi_ext) if session is _UNSET else session}
        with db.tx(self.conn):
            self.conn.execute("UPDATE seat_runs SET pf_json=?, kind=?, ended_at=?, exit_code=0, verdict='ok'"
                              " WHERE id=?", (None if payload is _UNSET else json.dumps(payload), kind,
                                              start + 60 if ended else None, run_id))
        return run_id

    def test_p3_harness_argv_matrix(self):
        """AC11: closed grammar, model binding, Pi session link, fixed prompt and the opencode message."""
        snapshot = self._snapshot(b"harness brief\n", name="handoff.md")
        cwd = self.x
        project = self._project()
        prompt = f"Read {snapshot.path} and do exactly what it says. Work only in {os.path.abspath(cwd)}."
        pi_dir = os.path.realpath(self.pi_ext)

        def handoff(argv, *, model=CLAUDE_MODEL, snap=_UNSET, seat="developer", slice="pf",
                    project_id=_UNSET):
            return preflight.build_handoff(
                list(argv), model=model, snapshot=snapshot if snap is _UNSET else snap, cwd=cwd,
                env=self.env, conn=self.conn,
                project_id=project if project_id is _UNSET else project_id, slice=slice, seat=seat)

        with self.subTest(case="the product's closed option tables are exactly R7's"):
            self.assertEqual(preflight.CLAUDE_VALUE_OPTIONS, (
                "--output-format", "--setting-sources", "--permission-mode", "--allowedTools",
                "--disallowedTools", "--tools"))
            self.assertEqual(preflight.CLAUDE_SWITCHES, ("--verbose", "--safe-mode"))
            self.assertEqual(preflight.PI_VALUE_OPTIONS, (
                "--provider", "--mode", "--thinking", "--tools", "--exclude-tools", "--extension",
                "--session-dir"))
            self.assertEqual(preflight.PI_SWITCHES, (
                "--no-session", "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-themes",
                "-c", "--continue"))
            self.assertEqual(preflight.CODEX_VALUE_OPTIONS,
                             ("--sandbox", "--color", "--output-last-message", "-o"))
            self.assertEqual(preflight.CODEX_SWITCHES, ("--json", "--skip-git-repo-check", "--full-auto"))
            self.assertEqual(preflight.HARNESS_MODES,
                             {"claude": ("-p", "--print"), "pi": ("-p", "--print"), "codex": ("exec",)})

        accepted = [
            ("claude print form", ["claude", "-p", "--model", CLAUDE_MODEL], CLAUDE_MODEL,
             ("claude",), snapshot.data, None),
            ("claude --print with an absolute path and equals model",
             ["/opt/bin/claude", "--print", "--model=" + CLAUDE_MODEL], CLAUDE_MODEL,
             ("/opt/bin/claude", "--print", "--model=" + CLAUDE_MODEL), snapshot.data, None),
            ("claude every accepted value option and switch",
             ["claude", "-p", "--output-format", "json", "--setting-sources", "user", "--permission-mode",
              "plan", "--allowedTools", "Read", "--disallowedTools", "Bash", "--tools", "Read,Grep",
              "--verbose", "--model", CLAUDE_MODEL], CLAUDE_MODEL, None, snapshot.data, None),
            ("process BA form", ["claude", "-p", "--safe-mode", "--permission-mode", "plan", "--model",
                                 CLAUDE_MODEL], CLAUDE_MODEL, None, snapshot.data, None),
            ("Co-PM form", ["claude", "-p", "--model", CLAUDE_MODEL, "--permission-mode", "plan",
                            "--safe-mode"], CLAUDE_MODEL, None, snapshot.data, None),
            ("pi fresh with an external session directory",
             ["pi", "-p", "--model", OPENAI_MODEL, "--provider", "openai", "--mode", "json", "--thinking",
              "high", "--tools", "read", "--exclude-tools", "bash", "--extension", "ext.js",
              "--session-dir", self.pi_ext, "--no-session", "--no-extensions", "--no-skills",
              "--no-prompt-templates", "--no-themes"], OPENAI_MODEL, None, None, pi_dir),
            ("pi -e alias", ["pi", "-p", "--model", OPENAI_MODEL, "-e", "ext.js"], OPENAI_MODEL,
             None, None, None),
            ("pi provider matching a zai model", ["pi", "-p", "--model", ZAI_MODEL, "--provider", "zai"],
             ZAI_MODEL, None, None, None),
            ("codex exec with every accepted option",
             ["codex", "exec", "--sandbox", "workspace-write", "--color", "never", "-o", "out.txt",
              "--json", "--skip-git-repo-check", "--full-auto", "-m", OPENAI_MODEL], OPENAI_MODEL,
             None, None, None),
            ("codex long value options with equals",
             ["codex", "exec", "--output-last-message=out.txt", "--model=" + OPENAI_MODEL], OPENAI_MODEL,
             None, None, None),
        ]
        for name, argv, model, exact, stdin_bytes, session_dir in accepted:
            with self.subTest(case=name):
                hand = handoff(argv, model=model)
                self.assertEqual(hand.reasons, (), _pair(hand.reasons))
                self.assertIsInstance(hand.argv, tuple)
                self.assertIsInstance(hand.reasons, tuple)
                if hand.harness == "claude":
                    self.assertEqual(hand.argv, tuple(argv), "Claude gets no appended prompt")
                else:
                    self.assertEqual(hand.argv, tuple(argv) + (prompt,),
                                     "Pi/Codex get exactly one fixed prompt")
                self.assertEqual(hand.stdin_bytes, stdin_bytes)
                self.assertEqual(hand.pi_session_dir, session_dir)

        with self.subTest(case="a fixed prompt with spaces in both paths"):
            spaced = os.path.join(self.tmp.name, "space dir")
            os.makedirs(spaced)
            spaced_brief = self._write(os.path.join(spaced, "the brief.md"), b"spaced\n")
            snap = preflight.read_brief(spaced_brief)
            hand = preflight.build_handoff(["pi", "-p", "--model", OPENAI_MODEL], model=OPENAI_MODEL,
                                           snapshot=snap, cwd=spaced, env=self.env, conn=self.conn,
                                           project_id=project, slice="pf", seat="developer")
            self.assertEqual(hand.reasons, ())
            self.assertEqual(hand.argv[-1], f"Read {spaced_brief} and do exactly what it says. Work only in "
                                            f"{os.path.abspath(spaced)}.")
            self.assertEqual(len(hand.argv), 5)

        with self.subTest(case="an unsupported harness is the exact bare message"):
            for argv in (["opencode", "run", "x"], ["sh", "-c", "claude -p"], ["/usr/bin/env", "claude", "-p"],
                         ["/tmp/launch.sh", "-p"], []):
                hand = handoff(argv)
                self.assertEqual(hand.harness, None)
                self.assertEqual(_pair(hand.reasons), [("harness", "harness not supported")])
                self.assertEqual((hand.argv, hand.stdin_bytes, hand.pi_session_dir), ((), None, None))

        refusals = [
            ("unknown option", ["claude", "-p", "--model", CLAUDE_MODEL, "--api-key", "k"], CLAUDE_MODEL,
             [("argv", "P3: unsupported harness argv: unknown option --api-key")]),
            ("an account selector", ["claude", "-p", "--model", CLAUDE_MODEL, "--account", "b"],
             CLAUDE_MODEL, [("argv", "P3: unsupported harness argv: unknown option --account")]),
            ("a cwd selector", ["claude", "-p", "--model", CLAUDE_MODEL, "--cwd", "/elsewhere"],
             CLAUDE_MODEL, [("argv", "P3: unsupported harness argv: unknown option --cwd")]),
            ("an endpoint override", ["claude", "-p", "--model", CLAUDE_MODEL, "--base-url", "http://x"],
             CLAUDE_MODEL, [("argv", "P3: unsupported harness argv: unknown option --base-url")]),
            ("a session selector", ["pi", "-p", "--model", OPENAI_MODEL, "--session", "abc"],
             OPENAI_MODEL, [("argv", "P3: unsupported harness argv: unknown option --session")]),
            ("a resume mode", ["claude", "-p", "--resume", "abc", "--model", CLAUDE_MODEL], CLAUDE_MODEL,
             [("argv", "P3: unsupported harness argv: unknown option --resume")]),
            ("a bare --", ["claude", "-p", "--model", CLAUDE_MODEL, "--"], CLAUDE_MODEL,
             [("argv", "P3: unsupported harness argv: a bare -- is not allowed")]),
            ("a missing mode", ["claude", "--model", CLAUDE_MODEL], CLAUDE_MODEL,
             [("argv", "P3: unsupported harness argv: claude needs -p or --print first")]),
            ("another subcommand", ["codex", "exec", "resume"], OPENAI_MODEL,
             [("prompt", "P3: harness argv already carries a positional prompt")]),
            ("print's optional prompt", ["claude", "-p", "--model", CLAUDE_MODEL, "do the thing"],
             CLAUDE_MODEL, [("prompt", "P3: harness argv already carries a positional prompt")]),
            ("a positional prompt before the options", ["claude", "-p", "do the thing", "--model",
                                                        CLAUDE_MODEL], CLAUDE_MODEL,
             [("prompt", "P3: harness argv already carries a positional prompt")]),
            ("a missing model", ["claude", "-p", "--verbose"], CLAUDE_MODEL,
             [("model", f"P3: harness model must occur once and equal {CLAUDE_MODEL}")]),
            ("a duplicate model", ["claude", "-p", "--model", CLAUDE_MODEL, "--model=" + CLAUDE_MODEL],
             CLAUDE_MODEL, [("model", f"P3: harness model must occur once and equal {CLAUDE_MODEL}")]),
            ("a different model", ["claude", "-p", "--model", "claude-opus-5-6"], CLAUDE_MODEL,
             [("model", f"P3: harness model must occur once and equal {CLAUDE_MODEL}")]),
            ("an empty model", ["claude", "-p", "--model="], CLAUDE_MODEL,
             [("model", f"P3: harness model must occur once and equal {CLAUDE_MODEL}")]),
            ("a duplicate codex model through the short spelling",
             ["codex", "exec", "-m", OPENAI_MODEL, "--model", OPENAI_MODEL], OPENAI_MODEL,
             [("model", f"P3: harness model must occur once and equal {OPENAI_MODEL}")]),
            ("a short value option with equals", ["codex", "exec", "-o=out.txt", "-m", OPENAI_MODEL],
             OPENAI_MODEL, [("argv", "P3: unsupported harness argv: -o does not accept =VALUE")]),
            ("the Codex short model with equals", ["codex", "exec", "-m=" + OPENAI_MODEL], OPENAI_MODEL,
             [("argv", "P3: unsupported harness argv: -m does not accept =VALUE")]),
            ("a switch with a value", ["claude", "-p", "--verbose=1", "--model", CLAUDE_MODEL],
             CLAUDE_MODEL, [("argv", "P3: unsupported harness argv: --verbose does not take a value")]),
            ("a duplicated switch", ["claude", "-p", "--safe-mode", "--safe-mode", "--model", CLAUDE_MODEL],
             CLAUDE_MODEL, [("argv", "P3: unsupported harness argv: --safe-mode occurs twice")]),
            ("a duplicated value option", ["claude", "-p", "--permission-mode", "plan", "--permission-mode",
                                           "auto", "--model", CLAUDE_MODEL], CLAUDE_MODEL,
             [("argv", "P3: unsupported harness argv: --permission-mode occurs twice")]),
            ("a duplicated mode", ["claude", "-p", "-p", "--model", CLAUDE_MODEL], CLAUDE_MODEL,
             [("argv", "P3: unsupported harness argv: unknown option -p")]),
            ("a value option without a value", ["claude", "-p", "--model", CLAUDE_MODEL, "--tools"],
             CLAUDE_MODEL, [("argv", "P3: unsupported harness argv: --tools needs a value")]),
            ("an empty value", ["claude", "-p", "--tools=", "--model", CLAUDE_MODEL], CLAUDE_MODEL,
             [("argv", "P3: unsupported harness argv: --tools needs a nonempty value")]),
            ("a Pi provider conflict", ["pi", "-p", "--model", OPENAI_MODEL, "--provider", "anthropic"],
             OPENAI_MODEL, [("argv", f"P3: unsupported harness argv: provider anthropic does not match model "
                                     f"{OPENAI_MODEL}")]),
            ("a Pi session directory inside a git worktree",
             ["pi", "-p", "--model", OPENAI_MODEL, "--session-dir", os.path.join(self.x, "sessions")],
             OPENAI_MODEL, [("argv", "P3: unsupported harness argv: session directory "
                                     f"{os.path.join(self.x, 'sessions')} is not an external directory")]),
            ("a Pi session directory that is a missing path",
             ["pi", "-p", "--model", OPENAI_MODEL, "--session-dir", os.path.join(self.ext, "gone")],
             OPENAI_MODEL, [("argv", "P3: unsupported harness argv: session directory "
                                     f"{os.path.join(self.ext, 'gone')} is not an external directory")]),
            ("continue without a session directory", ["pi", "-p", "--model", OPENAI_MODEL, "-c"],
             OPENAI_MODEL, [("argv", "P3: unsupported harness argv: -c needs --session-dir")]),
            ("mixed continuation aliases", ["pi", "-p", "--model", OPENAI_MODEL, "--session-dir",
                                            self.pi_ext, "-c", "--continue"], OPENAI_MODEL,
             [("argv", "P3: unsupported harness argv: -c occurs twice")]),
            ("a continuation switch with equals", ["pi", "-p", "--model", OPENAI_MODEL, "--continue=yes"],
             OPENAI_MODEL, [("argv", "P3: unsupported harness argv: --continue does not take a value")]),
            ("a duplicated extension alias", ["pi", "-p", "--model", OPENAI_MODEL, "-e", "a", "--extension",
                                              "b"], OPENAI_MODEL,
             [("argv", "P3: unsupported harness argv: -e occurs twice")]),
        ]
        for name, argv, model, want in refusals:
            with self.subTest(case=name):
                hand = handoff(argv, model=model)
                self.assertEqual(_pair(hand.reasons), want)
                self.assertEqual(hand.argv, (), "a refused handoff carries no runnable argv")
                self.assertIsNone(hand.stdin_bytes)
                self.assertIsNone(hand.pi_session_dir)

        with self.subTest(case="a CR/LF/NUL path is refused rather than quoted"):
            for name in ("bad\nname.md", "bad\rname.md", "bad\x00name.md"):
                snap = preflight.BriefSnapshot(os.path.join(self.copy, name), b"x\n", "0" * 64)
                hand = handoff(["pi", "-p", "--model", OPENAI_MODEL], model=OPENAI_MODEL, snap=snap)
                self.assertEqual([code for code, _ in _pair(hand.reasons)], ["prompt"])
                self.assertEqual(hand.argv, ())
            hand = handoff(["pi", "-p", "--model", OPENAI_MODEL], model=OPENAI_MODEL, snap=None)
            self.assertEqual([code for code, _ in _pair(hand.reasons)], ["prompt"])

        # ---------- the Pi continuation link ----------
        linked = os.path.join(self.tmp.name, "pi-linked")
        os.makedirs(linked)
        row = self._pi_row(session=os.path.realpath(linked))
        with self.subTest(case="a bound continuation passes through -c and --continue separately"):
            for switch in ("-c", "--continue"):
                hand = handoff(["pi", "-p", "--model", OPENAI_MODEL, "--session-dir", linked, switch],
                               model=OPENAI_MODEL)
                self.assertEqual(hand.reasons, (), _pair(hand.reasons))
                self.assertEqual(hand.pi_session_dir, os.path.realpath(linked))
                self.assertEqual(hand.argv[-1], prompt, "the new brief and prompt checks apply on continue")
        with self.subTest(case="continuation refuses every unbound history shape"):
            # One row per refused shape, each recording its own external directory: the continuation for that
            # directory must find no qualifying earlier row even though a near miss exists.
            shapes = [
                ("another seat", dict(seat="reviewer")),
                ("another model", dict(model=KENARI_MODEL)),
                ("another project", dict(project="other-project")),
                ("another slice", dict(slice="other")),
                ("an open row", dict(ended=False)),
                ("a refusal row", dict(kind="refusal")),
                ("a pre-PF row with null metadata", dict(pid_json=_UNSET)),  # pf_json column is NULL
            ]
            for index, (name, kwargs) in enumerate(shapes):
                directory = os.path.join(self.tmp.name, f"pi-{index}")
                os.makedirs(directory)
                session = kwargs.pop("session", os.path.realpath(directory))
                self._pi_row(session=session, start=T0 + 1 + index, **kwargs)
                for switch in ("-c", "--continue"):
                    hand = handoff(["pi", "-p", "--model", OPENAI_MODEL, "--session-dir", directory, switch],
                                   model=OPENAI_MODEL)
                    self.assertEqual([code for code, _ in _pair(hand.reasons)], ["argv"], name)
                    self.assertIn("no ended executed Pi run", hand.reasons[0].message)
                    self.assertEqual(hand.argv, (), name)
        with self.subTest(case="continuation never accepts another seat, model, project or slice"):
            cases = [
                ("another recorded seat", dict(seat="reviewer"), "developer", "pf"),
                ("another requested seat", {}, "reviewer", "pf"),
                ("another requested slice", {}, "developer", "other"),
                ("another recorded slice", dict(slice="other"), "developer", "pf"),
            ]
            for name, kwargs, seat, slice_ in cases:
                directory = os.path.join(self.tmp.name, "pi-case-" + name.replace(" ", "-"))
                os.makedirs(directory, exist_ok=True)
                self._pi_row(session=os.path.realpath(directory), start=T0 + 20, **kwargs)
                hand = handoff(["pi", "-p", "--model", OPENAI_MODEL, "--session-dir", directory, "-c"],
                               model=OPENAI_MODEL, seat=seat, slice=slice_)
                self.assertEqual([code for code, _ in _pair(hand.reasons)], ["argv"], name)
                self.assertEqual(hand.argv, (), name)
        with self.subTest(case="ROSTER R3: a run recorded under an old seat spelling still links a continuation"):
            for index, (recorded, requested, links) in enumerate((
                    ("ba", "spec-reviewer", True), ("spec-reviewer", "fabian", True),
                    ("ba", "plan-reviewer", False), ("reviewer", "code-reviewer", False))):
                directory = os.path.join(self.tmp.name, f"pi-roster-{index}")
                os.makedirs(directory, exist_ok=True)
                self._pi_row(session=os.path.realpath(directory), start=T0 + 30 + index, seat=recorded,
                             slice="roster")
                hand = handoff(["pi", "-p", "--model", OPENAI_MODEL, "--session-dir", directory, "-c"],
                               model=OPENAI_MODEL, seat=requested, slice="roster")
                self.assertEqual(hand.reasons == (), links, (recorded, requested, _pair(hand.reasons)))
        with self.subTest(case="the recorded directory must be the one this launch would use"):
            hand = handoff(["pi", "-p", "--model", OPENAI_MODEL, "--session-dir", linked, "-c"],
                           model=OPENAI_MODEL)
            self.assertEqual(hand.reasons, (), _pair(hand.reasons))
            unlinked = os.path.join(self.tmp.name, "pi-unlinked")
            os.makedirs(unlinked)
            hand = handoff(["pi", "-p", "--model", OPENAI_MODEL, "--session-dir", unlinked, "-c"],
                           model=OPENAI_MODEL)
            self.assertEqual([code for code, _ in _pair(hand.reasons)], ["argv"],
                             "another directory is not the recorded one")
            self.assertIn(row, [r["id"] for r in self.conn.execute("SELECT id FROM seat_runs")])
        with self.subTest(case="a fresh Pi run records no continuation link but still reports its directory"):
            hand = handoff(["pi", "-p", "--model", OPENAI_MODEL, "--session-dir", self.pi_ext],
                           model=OPENAI_MODEL)
            self.assertEqual((hand.reasons, hand.pi_session_dir), ((), pi_dir))

        with self.subTest(case="every accepted option's arity and duplicates"):
            bases = {"claude": (["claude", "-p", "--model", CLAUDE_MODEL], CLAUDE_MODEL),
                     "pi": (["pi", "-p", "--model", OPENAI_MODEL], OPENAI_MODEL),
                     "codex": (["codex", "exec", "-m", OPENAI_MODEL], OPENAI_MODEL)}
            tables = {"claude": (preflight.CLAUDE_VALUE_OPTIONS, preflight.CLAUDE_SWITCHES),
                      "pi": (preflight.PI_VALUE_OPTIONS, preflight.PI_SWITCHES),
                      "codex": (preflight.CODEX_VALUE_OPTIONS, preflight.CODEX_SWITCHES)}
            for harness, (base, model) in bases.items():
                values, switches = tables[harness]
                for option in values:
                    value = {"--provider": "openai", "--session-dir": self.pi_ext}.get(option, "v")
                    with self.subTest(harness=harness, option=option, form="separate"):
                        hand = handoff(base + [option, value], model=model)
                        self.assertEqual(hand.reasons, (), _pair(hand.reasons))
                        self.assertEqual(hand.argv[:len(base) + 2], tuple(base + [option, value]),
                                         "the accepted option survives into the handoff argv")
                    with self.subTest(harness=harness, option=option, form="duplicate"):
                        hand = handoff(base + [option, value, option, value], model=model)
                        self.assertEqual([code for code, _ in _pair(hand.reasons)], ["argv"])
                        self.assertIn(f"{option} occurs twice", hand.reasons[0].message)
                    with self.subTest(harness=harness, option=option, form="unbound"):
                        hand = handoff(base + [option], model=model)
                        self.assertEqual([code for code, _ in _pair(hand.reasons)], ["argv"])
                        self.assertIn(f"{option} needs a value", hand.reasons[0].message)
                    with self.subTest(harness=harness, option=option, form="equals"):
                        hand = handoff(base + [f"{option}={value}"], model=model)
                        if option.startswith("--"):
                            self.assertEqual(hand.reasons, (), _pair(hand.reasons))
                            self.assertEqual(hand.argv[:len(base) + 1], tuple(base + [f"{option}={value}"]))
                        else:
                            self.assertEqual([code for code, _ in _pair(hand.reasons)], ["argv"])
                            self.assertIn(f"{option} does not accept =VALUE", hand.reasons[0].message)
                for option in switches:
                    # A continuation switch needs the bound session directory; every other switch stands alone.
                    prefix = base + (["--session-dir", linked] if option in ("-c", "--continue") else [])
                    with self.subTest(harness=harness, option=option, form="switch"):
                        self.assertEqual(handoff(prefix + [option], model=model).reasons, ())
                    with self.subTest(harness=harness, option=option, form="switch duplicate"):
                        hand = handoff(prefix + [option, option], model=model)
                        self.assertEqual([code for code, _ in _pair(hand.reasons)], ["argv"])
                        self.assertIn(f"{option} occurs twice", hand.reasons[0].message)
                    with self.subTest(harness=harness, option=option, form="switch with equals"):
                        hand = handoff(prefix + [f"{option}=1"], model=model)
                        self.assertEqual([code for code, _ in _pair(hand.reasons)], ["argv"])
                        self.assertIn(f"{option} does not take a value", hand.reasons[0].message)

        with self.subTest(case="PX8 runner-owned Pi session: --session-dir is refused and -c needs --resume-run"):
            # Overlap with PX8 section 5: the runner owns the Pi session directory (a new run's
            # `<area>/pi-session`, or the stored directory of the `--resume-run` row), so PF's R7 `--session-dir`
            # link is replaced by the binding the runner passes; PF still requires the continued row to be a Pi
            # run of exactly this model.
            session = os.path.join(self.tmp.name, "runner-owned-pi-session")

            def owned(argv, binding):
                return preflight.build_handoff(list(argv), model=OPENAI_MODEL, snapshot=snapshot, cwd=cwd,
                                               env=self.env, conn=self.conn, project_id=project, slice="pf",
                                               seat="developer", pi=binding)

            base = ["pi", "-p", "--model", OPENAI_MODEL]
            fresh = owned(base, preflight.PiBinding(session))
            self.assertEqual(fresh.reasons, ())
            self.assertEqual(fresh.pi_session_dir, session, "the recorded directory is the runner's")
            self.assertEqual(fresh.argv[-1], f"Read {snapshot.path} and do exactly what it says. "
                                             f"Work only in {os.path.abspath(cwd)}.")
            refused = owned(base + ["--session-dir", self.pi_ext], preflight.PiBinding(session))
            self.assertEqual(_pair(refused.reasons), [(
                "argv", "P3: unsupported harness argv: --session-dir is refused: the runner owns the Pi "
                        "session directory")])
            self.assertEqual(_pair(owned(base + ["-c"], preflight.PiBinding(session)).reasons), [(
                "argv", "P3: unsupported harness argv: -c needs --resume-run")])
            bound = preflight.PiBinding(session, "r-0000000000b1", OPENAI_MODEL)
            self.assertEqual(owned(base + ["-c"], bound).reasons, ())
            self.assertEqual(owned(base + ["--continue"], bound).reasons, ())
            other = preflight.PiBinding(session, "r-0000000000b1", "openai/gpt-6.1-other")
            self.assertEqual(_pair(owned(base + ["-c"], other).reasons), [(
                "argv", "P3: unsupported harness argv: resume run r-0000000000b1 is not an ended executed Pi "
                        f"run of {OPENAI_MODEL}")])

        # Task 6: the closed grammar through the real recorder: a supported form spawns, a wrapper does not.
        with self.subTest(case="wired: a supported direct-name harness spawns with the checked brief bytes"):
            self._reset_briefs()
            self._stored(snapshot.data)
            harness = self._wired()
            rc, out, err, rows = self._wired_launch(
                [harness, "-p", "--permission-mode", "plan", "--model", CLAUDE_MODEL],
                snapshot=snapshot, head=self.head_x, cwd=self.x)
            self.assertEqual(rc, 0, err)
            self.assertTrue(self._spawned())
            with open(os.path.join(self._wired_capture, "record.json"), encoding="utf-8") as handle:
                record = json.load(handle)
            self.assertEqual(bytes.fromhex(record["stdin_hex"]), self._wired_snapshot.data)
            self.assertEqual(record["argv"], ["-p", "--permission-mode", "plan", "--model", CLAUDE_MODEL])
            self.conn.execute("DELETE FROM seat_runs")
            self.conn.commit()

        with self.subTest(case="wired: a wrapper command is the exact bare unsupported-harness refusal"):
            self._reset_briefs()
            self._stored(snapshot.data)
            harness = self._wired()
            wrapper = os.path.join(self._wired_bin, "launch.sh")
            with open(wrapper, "w") as handle:
                handle.write("#!/bin/sh\n")
            os.chmod(wrapper, 0o755)
            rc, out, err, rows = self._wired_launch([wrapper, "-p", "--model", CLAUDE_MODEL],
                                                    snapshot=snapshot, head=self.head_x, cwd=self.x)
            self.assertEqual(rc, 2, err)
            # Overlap with PX8 section 4/6: an unrecognized harness basename is refused by the runner's launch
            # validation first (one ended refusal row, no PF payload); PF's bare `harness not supported` message
            # stays covered at the adapter level (`build_handoff`).
            self.assertIn("unknown harness 'launch.sh'", err)
            self.assertEqual((rows[0]["kind"], rows[0]["pf_json"]), ("refusal", None))
            self.assertFalse(self._spawned())
            self.conn.execute("DELETE FROM seat_runs")
            self.conn.commit()

        with self.subTest(case="wired: an unknown option is an argv refusal with no child"):
            self._reset_briefs()
            self._stored(snapshot.data)
            harness = self._wired()
            rc, out, err, rows = self._wired_launch(
                [harness, "-p", "--model", CLAUDE_MODEL, "--api-key", "k"],
                snapshot=snapshot, head=self.head_x, cwd=self.x)
            self.assertEqual(rc, 2, err)
            self.assertIn("P3: unsupported harness argv: unknown option --api-key", err)
            self.assertEqual(json.loads(rows[0]["pf_json"])["checks"][3]["reasons"][0]["code"], "argv")
            self.assertFalse(self._spawned())
            self.conn.execute("DELETE FROM seat_runs")
            self.conn.commit()


# ===========================================================================================================
# Task 6 (spec R1/R2/R3/R5/R7/R8, AC2/AC8/AC12/AC20): the real recorder owns the single authoritative
# authorization. Every case drives `seat_recorder.run_seat` in-process, with the capacity adapter patched at its
# core owner (`preflight.read_capacity`), a direct-name fixture harness that records the stdin/argv/env it was
# given, and a fixture project under this test's own temporary directory. No real harness, reader or credential
# is touched; "no child" is a missing capture file.
# ===========================================================================================================
import io, pty, sqlite3
from decimal import Decimal
from unittest import mock

import anjirlib.core.seat_recorder as seat_recorder
import anjirlib.core.seat_runner as seat_runner

ABSENT = object()


class _RecorderFixture:
    """A served ledger, a fixture project with a stored brief and a direct-name fixture harness.

    A mixin, not a `TestCase`: its helpers must not be collected as a second copy of the four verifiers.
    """

    SLICE = "pf"
    MODEL = CLAUDE_MODEL

    def setUp(self):
        super().setUp()
        root = self.tmp.name
        self.repo = pf_helpers.git_fixture(root)
        self.head = pf_helpers.git(self.repo, "rev-parse", "HEAD").strip()
        self.ext = os.path.join(root, "ext", "tmp")
        self.home = os.path.join(root, "ext", "home")
        for path in (self.ext, self.home):
            os.makedirs(path)
        # PX8 section 4: the brief names exactly one `writable-root:` equal to the run's cwd (the fixture repo).
        self.writable_root = f"writable-root: {os.path.realpath(self.repo)}\n".encode()
        self.brief_data = self.writable_root + b"the brief\n"
        # The stored copy lives under the slice worktree; the supplied brief is a separate copy elsewhere, so a
        # byte change on one side is a real P3 refusal rather than the same file compared with itself.
        self.stored = pf_helpers.stored_brief(self.repo, self.SLICE, self.brief_data)
        self.brief = os.path.join(root, "copy", "brief.md")
        os.makedirs(os.path.dirname(self.brief))
        with open(self.brief, "wb") as handle:
            handle.write(self.brief_data)
        self.bin = os.path.join(root, "fake bin")
        self.harness = pf_helpers.fake_harness(self.bin, "claude")
        self.pi_harness = pf_helpers.fake_harness(self.bin, "pi")
        self.codex_harness = pf_helpers.fake_harness(self.bin, "codex")
        self.code = pf_helpers.write_code(os.path.join(root, "code"), "print('OK')\n")
        self.capture = os.path.join(root, "capture")
        self.log = os.path.join(self.repo, ".devrun", self.SLICE, "run.log")
        os.makedirs(os.path.dirname(self.log), exist_ok=True)
        # The recorder reads `os.getcwd()`; the fixture project is the launch cwd for every case.
        cwd = mock.patch("os.getcwd", return_value=self.repo)
        cwd.start()
        self.addCleanup(cwd.stop)
        # SO2a: the served `config.db` user layer (`support.seed_config`): one actor whose model matches every fixture model, and one seat per
        # launch, so the recorder's pre-existing no-actor/claude-after-ok guards never fire in these subtests.
        models = (CLAUDE_MODEL, OPENAI_MODEL, KENARI_MODEL, ZAI_MODEL, "m1")
        actors = "".join(f'[actors.a{index}]\nname = "Actor {index}"\nmodel = "{model}"\n\n'
                         for index, model in enumerate(models))
        names = ", ".join(f'"a{index}"' for index in range(len(models)))
        seats = "".join(f'[seats.dev{index}]\nnickname = "Dev {index}"\nposition = "Developer"\n'
                        f'actors = [{names}]\n\n' for index in range(120))
        seed_config(self.conn, actors + seats)
        seed_fixture_competence(self.conn, actors={f"a{index}": model for index, model in enumerate(models)})
        self.seat_number = 0
        self.environ = mock.patch.dict(os.environ, {
            "HOME": self.home, "TMPDIR": self.ext, "PF_FAKE_CODE": self.code,
            "PF_FAKE_CAPTURE": self.capture, "ANTHROPIC_API_KEY": "secret",
            "ANTHROPIC_BASE_URL": "http://endpoint.invalid"})
        self.environ.start()
        self.addCleanup(self.environ.stop)
        os.environ.pop("CLAUDE_CONFIG_DIR", None)
        for name in HARNESS_HOMES:  # PX8 section 5 refuses an alternate harness home as a redirect
            os.environ.pop(name, None)
        self.product_capacity = preflight.CAPACITY_SCRIPT
        self.px8 = start_px8_runner(self, repo=self.repo, ledger=self.db, project=self.project())
        self.real_read_capacity = preflight.read_capacity
        self.reader = mock.patch.object(preflight, "read_capacity",
                                        return_value=preflight.CapacityRead(
                                            0, pf_helpers.capacity_output("claude", "a"), None))
        self.reader_mock = self.reader.start()
        self.addCleanup(self.reader.stop)
        hook = mock.patch.object(seat_recorder, "pf_before_spawn_hook", lambda: None)
        hook.start()
        self.addCleanup(hook.stop)

    def tearDown(self):
        self.stop_px8()
        super().tearDown()

    # ---------- helpers ----------
    def in_tree_tmpdir(self, directory):
        """Make the final child's TMPDIR `directory` (a P1 failure case).

        Merged onto PX8 the runner assigns `TMPDIR` after the caller's snapshot, so a caller-set root never reaches
        the child; the one place the final value is produced is the runner's `_child_env`, which this patches.
        """
        real = seat_runner._child_env

        def forced(payload, run_id, area, pi_session):
            env = real(payload, run_id, area, pi_session)
            env["TMPDIR"] = directory
            return env
        return mock.patch.object(seat_runner, "_child_env", forced)

    def evaluate_account(self, env_pairs=(), *, model=None, argv=None):
        """PF's lane/account evaluation for a final child environment the runner would refuse to launch.

        PX8 section 5 refuses a non-empty `CLAUDE_CONFIG_DIR` for every seat (the write list covers `~/.claude`
        only), so Claude account `b` and a custom directory cannot reach PF through the runner. The child
        environment is built exactly as the client builds it and evaluated directly, which keeps PF's R5
        account contract (a/b/custom, child HOME, scrubbed reader environment) tested. Returns
        `(result, context)`.
        """
        parsed = [tuple(pair.split("=", 1)) for pair in env_pairs]
        child_env = seat_recorder._child_env(parsed)
        child_env["TMPDIR"] = self.ext
        model = model or self.MODEL
        context = seat_recorder.PFContext(cwd=self.repo, log=self.log, slice=self.SLICE, phase="develop",
                                          seat="developer", model=model, project_id=self.project(),
                                          child_env=child_env)
        result = seat_recorder.evaluate(
            self.inputs(), context, conn=self.conn, now=time.time(),
            argv=px8_argv(argv or [self.harness, "-p", "--model", model]))
        return result, context

    def inputs(self, *, brief=ABSENT, head=ABSENT, estimate=ABSENT, basis=ABSENT):
        """The four raw PF values; passing `None` means that flag was absent from the launch."""
        values = {"brief": self.brief if brief is ABSENT else brief,
                  "head": self.head if head is ABSENT else head,
                  "estimate": "0pct" if estimate is ABSENT else estimate,
                  "basis": "first-of-kind" if basis is ABSENT else basis}
        return seat_recorder.PFInput(*[() if values[name] is None else (values[name],)
                                      for name in ("brief", "head", "estimate", "basis")])

    def launch(self, *, argv=None, model=None, pf_inputs=ABSENT, override=None, env_pairs=(), stdin=None,
               log=None, seat=None, phase="develop"):
        """One in-process client launch through the PX8 fixture runner against a fresh log; returns
        (rc, stdout, stderr).

        The client keeps PX8's `--brief` (the one value of the PF input's brief, read and hashed by the client)
        and sends the other three PF inputs to the runner, which owns the evaluation (spec A4). The streams are
        real files, because the runner writes the start/end lines to the caller's own descriptors.
        """
        argv = px8_argv(argv if argv is not None else [self.harness, "-p", "--model", model or self.MODEL])
        log = log or self.log
        if os.path.exists(log):
            os.remove(log)
        if seat is None:
            self.seat_number += 1
            seat = f"dev{self.seat_number}"
        inputs = self.inputs() if pf_inputs is ABSENT else pf_inputs
        brief = inputs.brief_values[-1] if inputs.brief_values else None
        self.launches = getattr(self, "launches", 0) + 1
        out_path = os.path.join(self.tmp.name, f"launch-out-{self.launches}.txt")
        err_path = os.path.join(self.tmp.name, f"launch-err-{self.launches}.txt")
        with open(out_path, "w+", encoding="utf-8") as out, open(err_path, "w+", encoding="utf-8") as err:
            rc = seat_recorder.run_seat(
                argv, self.SLICE, phase, seat, model or self.MODEL, log, override, env_pairs,
                stdin=stdin, stdout=out, stderr=err, brief=brief, pf_inputs=inputs,
                competence=dict(FIXTURE_LABELS) if phase == "develop" else None)  # COMPETENCE R6
        with open(out_path, encoding="utf-8") as handle:
            out_text = handle.read()
        with open(err_path, encoding="utf-8") as handle:
            err_text = handle.read()
        return rc, out_text, err_text

    def record(self):
        """The fixture harness's capture, or None when it never ran."""
        path = os.path.join(self.capture, "record.json")
        if not os.path.exists(path):
            return None
        with open(path, encoding="utf-8") as handle:
            return json.load(handle)

    def write_brief(self, data):
        """Write the same bytes to the supplied copy and its stored copy, so P3's equality still holds.

        PX8 section 4 needs the `writable-root:` line, so it is put first unless `data` already starts with it.
        """
        if not data.startswith(self.writable_root):
            data = self.writable_root + data
        for path in (self.brief, self.stored):
            with open(path, "wb") as handle:
                handle.write(data)

    def _restore_brief(self):
        """Recreate the supplied and stored briefs after a read-failure case removed one of them."""
        for path in (self.brief, self.stored):
            with open(path, "wb") as handle:
                handle.write(self.brief_data)

    def clear_capture(self):
        shutil.rmtree(self.capture, ignore_errors=True)

    def rows(self):
        return [dict(row) for row in self.conn.execute("SELECT * FROM seat_runs ORDER BY started_at, id")]

    def last(self):
        return self.rows()[-1]

    def payload(self, row=None):
        return json.loads((row or self.last())["pf_json"])

    def states(self, payload=None):
        return {check["id"]: check["state"] for check in (payload or self.payload())["checks"]}

    def log_text(self, log=None):
        with open(log or self.log, encoding="utf-8") as handle:
            return handle.read()

    def project(self):
        return sessions.project_id(self.repo)

    def capacity_for(self, lane, account="-", **kwargs):
        self.reader_mock.return_value = preflight.CapacityRead(
            0, pf_helpers.capacity_output(lane, account, **kwargs), None)

    def insert_ended(self, rid, *, start=T0, state=None, kind="seat", model=None, slice_name=None,
                     project=ABSENT):
        self.conn.execute(
            "INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,"
            "exit_code,verdict,verdict_line,kind,containment) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
            (rid, slice_name or self.SLICE, "develop", "developer", model or self.MODEL,
             self.project() if project is ABSENT else project, "claude", "/w", f"/w/{rid}.log", start,
             start + 60, 0, "ok", "OK", kind, state))
        self.conn.commit()
        return rid

    def reset(self):
        """Drop this subtest's rows, log, capture and reader stub so the next case starts clean."""
        self.conn.execute("DELETE FROM seat_runs")
        self.conn.execute("DELETE FROM pf_metadata")
        self.conn.commit()
        if os.path.exists(self.log):
            os.remove(self.log)
        self.clear_capture()
        self.capacity_for("claude", "a")
        self.reader_mock.reset_mock()


class PFRecorderWiredTest(_RecorderFixture, Base):
    """AC2/AC8/AC12/AC20: the real recorder through every refusal and pass."""

    # ---------- AC2 ----------
    def test_pf_refusal_is_durable_no_spawn(self):
        with self.subTest(case="PFInput.from_values keeps every occurrence and maps None to absent"):
            # In-process so the class (a) mutmut selection can reach this constructor.
            inputs = preflight.PFInput.from_values(["--brief=a", "--brief=b"], ["--head=c"],
                                                   ["--estimate=d"], ["--basis=e", "--basis=f"])
            self.assertEqual(inputs.brief_values, ("--brief=a", "--brief=b"))
            self.assertEqual(inputs.head_values, ("--head=c",))
            self.assertEqual(inputs.estimate_values, ("--estimate=d",))
            self.assertEqual(inputs.basis_values, ("--basis=e", "--basis=f"))
            self.assertEqual(preflight.PFInput.from_values([], [], [], None).basis_values, ())
            self.assertEqual(preflight.PFInput.from_values(), preflight.PFInput())
            self.assertEqual(preflight.PFInput.from_values(None, None, None, None), preflight.PFInput())
            # The recorder re-exports the frozen value type from its owner. Identity is not asserted: another
            # verifier may reload `preflight`, which rebinds the class object while the recorder keeps the old
            # one, and both remain the same frozen shape.
            self.assertEqual(seat_recorder.PFInput.__name__, preflight.PFInput.__name__)
            self.assertEqual(seat_recorder.PFInput.__dataclass_params__.frozen, True)
            self.assertEqual(seat_recorder.PFInput().brief_values, ())

        """AC2: one durable refusal per check, a combined failure, no spawn, --override and persistence errors."""
        with self.subTest(case="an input refusal: one row, exact bytes, no child, no override hint"):
            # PX8 section 4 owns `--brief` (a missing one is the client's own recorded refusal), so the PF input
            # refusal is shown with a missing `--head`.
            rc, out, err = self.launch(pf_inputs=self.inputs(head=None))
            self.assertEqual(rc, 2)
            self.assertEqual(err, "anjir: seat-run: pf: input: --head is required\n")
            (row,) = self.rows()
            self.assertEqual(out, f"seat-run {row['id']} refused\n")
            self.assertEqual((row["kind"], row["exit_code"], row["verdict"]), ("refusal", 2, "blocked"))
            self.assertIsNotNone(row["ended_at"])
            self.assertEqual(row["verdict_line"], "anjir: seat-run: pf: input: --head is required")
            self.assertEqual(row["command"], "claude")
            self.assertEqual(row["log"], self.log)
            self.assertIsNone(row["containment"])
            self.assertEqual(self.log_text(), err)
            self.assertIsNone(self.record(), "no harness ran")
            # A missing head is not an unresolvable estimate/basis, so P2 is evaluated and P1 has its bytes; P3
            # (no head to bind) is `not_evaluated`, never pass, and P4 stays inactive.
            self.assertEqual(self.states(), {"input": "fail", "P1": "pass", "P2": "pass",
                                             "P3": "not_evaluated", "P4": "inactive"})
            self.assertEqual(self.payload()["checks"][0]["reasons"],
                             [{"code": "input", "message": "input: --head is required"}])
            self.assertNotIn("override", err.lower())
            self.reset()

        with self.subTest(case="a missing brief is PX8's recorded refusal before PF, with no PF payload"):
            # Overlap with PX8 section 4: the client owns `--brief`; PF's own `input: --brief is required` reason
            # stays covered by `evaluate` (below) and is not reachable through the client.
            rc, out, err = self.launch(pf_inputs=self.inputs(brief=None))
            self.assertEqual(rc, 2)
            self.assertEqual(err, "anjir: seat-run: --brief FILE is required: every executable launch carries "
                                  "one brief\n")
            (row,) = self.rows()
            self.assertEqual((row["kind"], row["pf_json"]), ("refusal", None))
            self.assertIsNone(self.record())
            self.reset()

        with self.subTest(case="one P1 failure refuses with its exact message"):
            inside = os.path.join(self.repo, "tmp")
            os.makedirs(inside, exist_ok=True)
            with self.in_tree_tmpdir(inside):
                rc, out, err = self.launch()
            self.assertEqual(rc, 2, err)
            self.assertEqual(err, "anjir: seat-run: pf: P1: TMPDIR " + inside + " is inside a git tree\n")
            self.assertEqual(self.states()["P1"], "fail")
            self.assertIsNone(self.record())
            self.reset()

        with self.subTest(case="a P1 brief-text failure refuses with its exact message"):
            # The text half of P1 runs on the checked bytes; a forbidden token is a P1 refusal, not an input one.
            self.write_brief(b"Work in TMPDIR please\n")
            rc, out, err = self.launch()
            self.assertEqual(rc, 2, err)
            self.assertEqual(err, "anjir: seat-run: pf: P1: brief line 2 contains forbidden token TMPDIR\n")
            self.assertEqual(self.states()["P1"], "fail")
            self.assertEqual(self.payload()["checks"][1]["reasons"][0]["code"], "brief-token")
            self.assertIsNone(self.record())
            self.write_brief(self.brief_data)
            self.reset()

        with self.subTest(case="a P1 brief ending in a standalone CR refuses durably with no spawn"):
            # QA round 1 finding 1: a CR at EOF is content, not the CRLF ending of a consumed LF, so the exact
            # exemption sentence followed by it must refuse line 1 rather than authorize a child.
            self.write_brief((preflight.EXEMPT_TMPDIR_LINE + "\r").encode())
            try:
                rc, out, err = self.launch()
                self.assertEqual(rc, 2, err)
                self.assertEqual(err, "anjir: seat-run: pf: P1: brief line 2 contains forbidden token TMPDIR\n")
                (row,) = self.rows()
                self.assertEqual(out, f"seat-run {row['id']} refused\n")
                self.assertEqual((row["kind"], row["exit_code"], row["verdict"]), ("refusal", 2, "blocked"))
                self.assertEqual(row["verdict_line"],
                                 "anjir: seat-run: pf: P1: brief line 2 contains forbidden token TMPDIR")
                self.assertEqual(self.log_text(), err, "the refusal log holds the same diagnostic")
                self.assertEqual(self.states()["P1"], "fail")
                self.assertEqual(self.payload()["checks"][1]["reasons"][0]["code"], "brief-token")
                self.assertIsNone(self.record(), "a refused launch never spawns")
            finally:
                # A wrongly accepted launch inserts an executed row; clean it so a red isolates to this case.
                self.write_brief(self.brief_data)
                self.reset()

        with self.subTest(case="one P2 fit failure refuses with its exact message"):
            self.capacity_for("claude", "a", used_pct=99)
            rc, out, err = self.launch()
            self.assertEqual(rc, 2, err)
            self.assertEqual(err, "anjir: seat-run: pf: P2: estimate 0pct does not fit claude/a/1wk\n"
                                  "anjir: seat-run: pf: P2: estimate 0pct does not fit claude/a/5h\n")
            self.assertEqual(self.states()["P2"], "fail")
            self.assertIsNone(self.record())
            self.reset()

        with self.subTest(case="a long-precision over-ceiling reading refuses with no spawn (cr-2 finding 1)"):
            # The accepted grammar allows an unbounded number of fractional digits; adding it to the estimate
            # under the default 28-digit Decimal context rounds it down to 95 and would authorize the launch.
            for lane, account, model, argv in (
                    ("claude", "a", CLAUDE_MODEL, [self.harness, "-p", "--model", CLAUDE_MODEL]),
                    ("codex", "-", OPENAI_MODEL, [self.codex_harness, "exec", "-m", OPENAI_MODEL])):
                self.capacity_for(lane, account, used_pct="95.0000000000000000000000000001")
                rc, out, err = self.launch(argv=argv, model=model)
                with self.subTest(case="over-ceiling", lane=lane):
                    self.assertEqual(rc, 2, err)
                    self.assertEqual(err.splitlines(), [
                        f"anjir: seat-run: pf: P2: estimate 0pct does not fit {lane}/{account}/1wk",
                        f"anjir: seat-run: pf: P2: estimate 0pct does not fit {lane}/{account}/5h"])
                    self.assertEqual(self.states()["P2"], "fail")
                    self.assertIsNone(self.record(), "an over-ceiling reading never spawns")
                    self.assertEqual(self.last()["kind"], "refusal")
                self.reset()
            # equality at the ceiling still passes: the fix must not turn exact 95 into a refusal
            self.capacity_for("claude", "a", used_pct="95.0000000000000000000000000000")
            rc, out, err = self.launch()
            self.assertEqual(rc, 0, err)
            self.assertIsNotNone(self.record())
            self.reset()

        with self.subTest(case="an actual brief-read failure is an ordered input refusal (cr-2 finding 6)"):
            # The path passed isfile/access validation but the actual byte read fails (a disappearance or an
            # I/O/permission race). R3 requires an actionable first refusal message, persisted identically in
            # stderr, the refusal log and the verdict line; dependent checks stay not_evaluated and nothing spawns.
            real_read = preflight.read_brief

            def vanishing(path):
                os.remove(path)          # the race: the file disappears after validation
                return real_read(path)

            try:
                with mock.patch.object(preflight, "read_brief", side_effect=vanishing):
                    rc, out, err = self.launch()
            finally:
                self._restore_brief()    # never leave the fixture brief deleted, even on a failed assertion
            self.assertEqual(rc, 2, err)
            lines = err.splitlines()
            self.assertEqual(len(lines), 1, lines)
            self.assertTrue(lines[0].startswith(f"anjir: seat-run: pf: input: --brief {self.brief} cannot be "
                                                "read: "), lines[0])
            self.assertIn("No such file or directory", lines[0])
            row = self.last()
            self.assertEqual((row["kind"], row["exit_code"], row["verdict"]), ("refusal", 2, "blocked"))
            self.assertEqual(row["verdict_line"], lines[0][:200], "the first message is the verdict line")
            self.assertEqual(self.log_text(), err, "the refusal log holds the same diagnostic")
            self.assertEqual(self.states(), {"input": "fail", "P1": "not_evaluated", "P2": "pass",
                                             "P3": "not_evaluated", "P4": "inactive"})
            self.assertEqual(self.payload()["checks"][0]["reasons"][0]["code"], "input")
            self.assertIsNone(self.record(), "no spawn after a failed read")
            self.reset()

        with self.subTest(case="a read error is escaped to one line and ordered before later input reasons"):
            with mock.patch.object(preflight, "read_brief",
                                   side_effect=PermissionError("brief read denied\nsecond line")):
                rc, out, err = self.launch(pf_inputs=self.inputs(head=None, estimate="bogus"))
            self.assertEqual(rc, 2, err)
            lines = err.splitlines()
            self.assertEqual(lines, [
                f"anjir: seat-run: pf: input: --brief {self.brief} cannot be read: brief read denied\\nsecond "
                "line",
                "anjir: seat-run: pf: input: --head is required",
                "anjir: seat-run: pf: input: estimate bogus is not Npct or Nrp"])
            self.assertEqual(self.last()["verdict_line"], lines[0][:200])
            self.assertEqual(self.log_text(), err)
            self.assertEqual(self.states()["P3"], "not_evaluated")
            self.assertIsNone(self.record())
            self.reset()

        with self.subTest(case="an absent, repeated or malformed HEAD marks P3 not_evaluated (cr-2 finding 5)"):
            # R2/R3: an unavailable P3 prerequisite is `not_evaluated` even when the input check already failed.
            # A completed pass would falsely claim HEAD/stored-root binding ran.
            bad_heads = [
                ("absent", seat_recorder.PFInput((self.brief,), (), ("0pct",), ("first-of-kind",))),
                ("repeated", seat_recorder.PFInput((self.brief,), (self.head, self.head), ("0pct",),
                                                   ("first-of-kind",))),
                ("too short", self.inputs(head="abc123")),
                ("not hexadecimal", self.inputs(head="g" * 7)),
                ("too long", self.inputs(head="a" * 41)),
                ("empty token", self.inputs(head="")),
            ]
            for name, inputs in bad_heads:
                rc, out, err = self.launch(pf_inputs=inputs)
                with self.subTest(case="bad HEAD", detail=name):
                    self.assertEqual(rc, 2, err)
                    states = self.states()
                    self.assertEqual(states["input"], "fail", name)
                    self.assertEqual(states["P3"], "not_evaluated",
                                     f"{name}: P3 must not claim a completed binding")
                    self.assertEqual(self.last()["kind"], "refusal")
                    self.assertIsNone(self.record(), f"{name}: no spawn")
                self.reset()

        with self.subTest(case="an independently evaluable handoff failure still fails P3 with a bad HEAD"):
            # The finding keeps independently evaluable failures: an unsupported harness is a real P3 reason,
            # so the state is `fail`, not `not_evaluated`.
            # PX8 section 6 recognizes `opencode` as a harness, so it reaches PF, which refuses it (R7).
            rc, out, err = self.launch(argv=[os.path.join(self.bin, "opencode"), "-p"],
                                       pf_inputs=self.inputs(head=None))
            self.assertEqual(rc, 2, err)
            self.assertEqual(self.states()["P3"], "fail")
            self.assertEqual(err.splitlines()[-1], "anjir: seat-run: pf: harness not supported")
            self.assertIsNone(self.record())
            self.reset()

        with self.subTest(case="an unresolved basis skips the reader and leaves capacity null (cr-2 finding 2)"):
            # R2/plan Task 6: capacity must not run when the basis cannot resolve. Every case keeps its own
            # independent basis diagnostic, runs no reader and records no capacity metadata.
            missing = "r-0000000000ff"
            cases = [
                ("missing basis row", dict(basis=missing),
                 f"P2: basis {missing} is not an ended executed run of model {CLAUDE_MODEL} in this project"),
                ("incompatible basis model", dict(basis="r-0000000000a2"),
                 "P2: basis r-0000000000a2 is not an ended executed run of model "
                 f"{CLAUDE_MODEL} in this project"),
                ("sentinel conflict", dict(basis="first-of-kind"),
                 "P2: first-of-kind conflicts with run r-0000000000a3"),
            ]
            for name, over, want in cases:
                # Each case starts from its own ledger: the other-model row and the same-model row are the
                # incompatible-basis and sentinel-conflict fixtures, and neither may leak into the next case.
                self.conn.execute("DELETE FROM seat_runs")
                self.conn.commit()
                self.insert_ended("r-0000000000a2", start=T0 + 10, model=OPENAI_MODEL)
                self.insert_ended("r-0000000000a3", start=T0 + 20)
                self.reader_mock.reset_mock()
                rc, out, err = self.launch(pf_inputs=self.inputs(**over))
                with self.subTest(case="basis", detail=name):
                    self.assertEqual(rc, 2, err)
                    self.assertEqual(err.splitlines(), ["anjir: seat-run: pf: " + want])
                    self.assertEqual(self.reader_mock.call_count, 0, f"{name} ran the reader")
                    self.assertEqual(self.states()["P2"], "fail")
                    payload = self.payload()
                    self.assertIsNone(payload["capacity_returncode"], "skipped capacity leaves it null")
                    self.assertIsNone(payload["capacity_windows"])
                    self.assertEqual([reason["code"] for reason in payload["checks"][2]["reasons"]], ["basis"])
                    self.assertIsNone(self.record())
                self.conn.execute("DELETE FROM seat_runs")
                self.conn.commit()
                if os.path.exists(self.log):
                    os.remove(self.log)

        with self.subTest(case="a failed basis-ledger read fails closed and skips the reader (cr-2 finding 2)"):
            self.reader_mock.reset_mock()
            with mock.patch.object(seat_recorder.seat_runs, "pf_basis_reasons",
                                   side_effect=sqlite3.OperationalError("ledger unavailable")):
                rc, out, err = self.launch(pf_inputs=self.inputs(basis="r-0000000000a4"))
            self.assertEqual(rc, 2, err)
            self.assertEqual(err.splitlines(), ["anjir: seat-run: pf: P2: basis r-0000000000a4 cannot be read: "
                                                "ledger unavailable"])
            self.assertEqual(self.reader_mock.call_count, 0, "a failed basis read ran the reader")
            self.assertEqual(self.states()["P2"], "fail")
            self.assertIsNone(self.payload()["capacity_returncode"])
            self.assertIsNone(self.payload()["capacity_windows"])
            self.assertIsNone(self.record())
            self.reset()

        with self.subTest(case="a resolved basis still runs the reader exactly once"):
            self.insert_ended("r-0000000000a5", start=T0 + 10)
            self.reader_mock.reset_mock()
            rc, out, err = self.launch(pf_inputs=self.inputs(basis="r-0000000000a5"))
            self.assertEqual(rc, 0, err)
            self.assertEqual(self.reader_mock.call_count, 1, "a resolved basis reads the reader once")
            self.assertEqual(self.payload()["basis"], "r-0000000000a5")
            self.assertIsNotNone(self.payload()["capacity_returncode"])
            self.assertIsNotNone(self.record())
            self.reset()

        with self.subTest(case="one stored-brief failure refuses with its exact message (PX8 section 4)"):
            # Overlap with PX8 section 4: the runner's launch validation owns the byte-equal stored copy and
            # refuses first, with one ended refusal row and no PF payload; PF's `stored-brief` reason stays
            # covered at the adapter level (`bind_brief_head`, test_p3_stored_bytes_cwd_head_vs_flag_and_root).
            with open(self.brief, "wb") as handle:
                handle.write(self.writable_root + b"another brief\n")
            rc, out, err = self.launch()
            self.assertEqual(rc, 2, err)
            self.assertEqual(err, f"anjir: seat-run: brief {self.brief} has no byte-equal stored copy "
                                  f"under {os.path.join(self.repo, '.devrun', self.SLICE, 'briefs')}/; the "
                                  "operator stores the exact bytes it launches\n")
            (row,) = self.rows()
            self.assertEqual((row["kind"], row["pf_json"]), ("refusal", None))
            self.assertIsNone(self.record())
            with open(self.brief, "wb") as handle:
                handle.write(self.brief_data)
            self.reset()

        with self.subTest(case="P4 capable code refuses an unpassed post-cutoff run"):
            self.insert_ended("r-0000000000a1", start=T0 + 10)
            with mock.patch.object(preflight, "PX8_PF_CONTAINMENT_V1", True):
                self.conn.execute("INSERT INTO pf_metadata(singleton, p4_active_since) VALUES(1, ?)", (T0,))
                self.conn.commit()
                rc, out, err = self.launch(pf_inputs=self.inputs(basis="r-0000000000a1"))
            self.assertEqual(rc, 2, err)
            self.assertEqual(err.splitlines()[-1],
                             "anjir: seat-run: pf: P4: run r-0000000000a1 containment is missing; "
                             "run anjir seat-run-check r-0000000000a1")
            self.assertEqual(self.states(), {"input": "pass", "P1": "pass", "P2": "pass", "P3": "pass",
                                             "P4": "fail"})
            self.assertIsNone(self.record())
            self.reset()

        with self.subTest(case="a combined P1/P2/P3/P4 failure retains every ordered reason"):
            inside = os.path.join(self.repo, "tmp")
            os.makedirs(inside, exist_ok=True)
            self.capacity_for("claude", "a", used_pct=96)
            self.insert_ended("r-0000000000b1", start=T0 + 10)
            with mock.patch.object(preflight, "PX8_PF_CONTAINMENT_V1", True):
                self.conn.execute("INSERT INTO pf_metadata(singleton, p4_active_since) VALUES(1, ?)", (T0,))
                self.conn.commit()
                # The P3 failure is a HEAD mismatch: PX8 section 4's launch validation owns the stored copy.
                with self.in_tree_tmpdir(inside):
                    rc, out, err = self.launch(pf_inputs=self.inputs(basis="r-0000000000b1", head="0000000"))
            self.assertEqual(rc, 2)
            lines = err.splitlines()
            self.assertTrue(lines[0].startswith("anjir: seat-run: pf: P1: TMPDIR " + inside), lines)
            self.assertEqual(lines[1:3], ["anjir: seat-run: pf: P2: estimate 0pct does not fit claude/a/1wk",
                                          "anjir: seat-run: pf: P2: estimate 0pct does not fit claude/a/5h"])
            self.assertTrue(lines[3].startswith("anjir: seat-run: pf: P3: HEAD "), lines)
            self.assertEqual(lines[4], "anjir: seat-run: pf: P4: run r-0000000000b1 containment is missing; "
                                       "run anjir seat-run-check r-0000000000b1")
            self.assertEqual(len(lines), 5, lines)
            self.assertEqual(self.states(), {"input": "pass", "P1": "fail", "P2": "fail", "P3": "fail",
                                             "P4": "fail"})
            self.assertEqual([check["id"] for check in self.payload()["checks"]],
                             ["input", "P1", "P2", "P3", "P4"])
            self.assertEqual(self.log_text(), err, "the refusal log holds the full ordered messages")
            self.assertIsNone(self.record())
            self.reset()

        with self.subTest(case="--override cannot bypass a PF failure"):
            inside = os.path.join(self.repo, "tmp2")
            os.makedirs(inside, exist_ok=True)
            with self.in_tree_tmpdir(inside):
                rc, out, err = self.launch(override="why")
            self.assertEqual(rc, 2)
            self.assertIn("P1: TMPDIR " + inside + " is inside a git tree", err)
            self.assertNotIn("--override REASON starts it", err)
            (row,) = self.rows()
            self.assertEqual(row["kind"], "refusal")
            self.assertIsNone(self.record())
            self.reset()

        self.reset()
        with self.subTest(case="a DB failure claims no refusal and spawns nothing"):
            with mock.patch.object(seat_recorder.seat_runs, "record_pf_attempt",
                                   side_effect=sqlite3.OperationalError("disk I/O error")):
                rc, out, err = self.launch(pf_inputs=self.inputs(head=None))
            self.assertEqual(rc, 2)
            self.assertEqual(err, "anjir: seat-run: pf: record error: disk I/O error\n")
            self.assertEqual(out, "", "a failed commit never prints a refused id")
            self.assertEqual(self.rows(), [])
            self.assertIsNone(self.record())
            self.assertEqual(self.log_text(), "anjir: seat-run: pf: input: --head is required\n",
                             "the partial log stays as failure evidence")
            self.reset()

        with self.subTest(case="a log write failure claims no refusal and spawns nothing"):
            with mock.patch.object(seat_runner, "_write_log", side_effect=OSError("disk full")):
                rc, out, err = self.launch(pf_inputs=self.inputs(head=None))
            self.assertEqual(rc, 2)
            self.assertEqual(err, "anjir: seat-run: pf: record error: disk full\n")
            self.assertEqual(out, "")
            self.assertEqual(self.rows(), [])
            self.assertIsNone(self.record())
            self.reset()

        with self.subTest(case="record_pf_attempt serializes an exact Decimal estimate as a JSON number"):
            payload = {"version": 1, "estimate": Decimal("12.34"),
                       "checks": [{"id": "P1", "state": "fail", "reasons": []}]}
            identity = dict(slice=self.SLICE, phase="develop", seat="developer", model=self.MODEL,
                            project_id=self.project(), command="claude", cwd=self.repo,
                            log=os.path.join(self.repo, ".devrun", self.SLICE, "decimal.log"), now=T0)
            with db.tx(self.conn):
                rid = seat_runs.record_pf_attempt(self.conn, identity, payload, refused=True,
                                                  ended_at=T0 + 1, messages=["anjir: seat-run: pf: x"])
            text = self.conn.execute("SELECT pf_json FROM seat_runs WHERE id=?", (rid,)).fetchone()[0]
            self.assertIn('"estimate": 12.34', text, "an exact JSON number, not a quoted string")
            self.assertNotIn('"12.34"', text)
            self.assertEqual(json.loads(text, parse_float=Decimal)["estimate"], Decimal("12.34"))
            self.assertEqual(json.loads(text)["estimate"], 12.34)
            self.reset()

        with self.subTest(case="the decimal text is fixed-point, non-ASCII is kept and non-finite refuses"):
            payload = {"version": 1, "estimate": Decimal("1E+2"), "é": "é"}
            with db.tx(self.conn):
                rid = seat_runs.record_pf_attempt(self.conn, identity, payload, refused=True,
                                                  ended_at=T0 + 1, messages=["anjir: seat-run: pf: x"])
            text = self.conn.execute("SELECT pf_json FROM seat_runs WHERE id=?", (rid,)).fetchone()[0]
            self.assertEqual(text, '{"estimate": 100, "version": 1, "é": "é"}',
                             "fixed-point decimal text, sorted keys, non-ASCII kept as characters")
            bad = {"version": 1, "estimate": Decimal("NaN")}
            with self.assertRaises(ValueError) as caught:
                with db.tx(self.conn):
                    seat_runs.record_pf_attempt(self.conn, identity, bad, refused=True, ended_at=T0,
                                                messages=["anjir: seat-run: pf: x"])
            self.assertEqual(str(caught.exception),
                             "pf_json carries a non-finite decimal: Decimal('NaN')")
            self.reset()

    # ---------- AC8 ----------
    def test_p2_model_and_child_account_binding(self):
        """AC8: lane prefixes, unknown alias, config-dir cases, HOME and the captured capacity invocation."""
        with self.subTest(case="each model prefix selects its lane and account"):
            for model, lane, account, estimate in ((CLAUDE_MODEL, "claude", "a", "0pct"),
                                                   (OPENAI_MODEL, "codex", "-", "0pct"),
                                                   (KENARI_MODEL, "kenari", "-", "0rp"),
                                                   (ZAI_MODEL, "zai", "-", "0pct")):
                harness = self.harness if lane == "claude" else self.codex_harness
                argv = ([harness, "-p", "--model", model] if lane == "claude"
                        else [harness, "exec", "-m", model])
                self.capacity_for(lane, account)
                rc, out, err = self.launch(argv=argv, model=model, pf_inputs=self.inputs(estimate=estimate))
                self.assertEqual(rc, 0, (model, err))
                payload = self.payload()
                self.assertEqual((payload["lane"], payload["account"], payload["model"]), (lane, account, model))
                self.assertEqual(self.reader_mock.call_args.args[:2], (lane, account))
                self.reset()

        with self.subTest(case="an unknown bare model alias has no lane and runs no reader"):
            self.reader_mock.reset_mock()
            rc, out, err = self.launch(model="m1", argv=[self.codex_harness, "exec", "-m", "m1"])
            self.assertEqual(rc, 2)
            self.assertEqual(err, "anjir: seat-run: pf: P2: no quota lane for model m1\n")
            self.assertEqual(self.reader_mock.call_count, 0, "no capacity call without a resolved lane")
            self.assertIsNone(self.payload()["capacity_windows"])
            self.assertIsNone(self.payload()["capacity_returncode"])
            self.assertIsNone(self.record())
            self.reset()

        with self.subTest(case="Claude account a through the runner: an empty override clears the variable"):
            os.makedirs(os.path.join(self.home, ".claude"), exist_ok=True)
            self.capacity_for("claude", "a")
            rc, out, err = self.launch(env_pairs=("CLAUDE_CONFIG_DIR=",))
            self.assertEqual(rc, 0, err)
            self.assertEqual(self.payload()["account"], "a")
            captured = self.reader_mock.call_args.args[2]
            self.assertEqual(captured.get("HOME"), self.home, "the child HOME is retained")
            self.assertNotIn("ANTHROPIC_API_KEY", captured, "the endpoint scrub still applies")
            self.assertNotIn("ANTHROPIC_BASE_URL", captured)
            self.assertNotIn("CLAUDE_CONFIG_DIR", captured, "account a removes the variable")
            self.reset()

        with self.subTest(case="Claude account a, b and a custom directory (PF's lane/account evaluation)"):
            for name, value, expected in (
                    ("inherited default path", os.path.join(self.home, ".claude"), "a"),
                    ("explicit second account", os.path.join(self.home, ".claude-b"), "b"),
                    ("empty override clears the variable", "", "a")):
                directory = value or os.path.join(self.home, ".claude")
                os.makedirs(directory, exist_ok=True)
                self.capacity_for("claude", expected)
                self.reader_mock.reset_mock()
                result, context = self.evaluate_account(("CLAUDE_CONFIG_DIR=" + value,))
                self.assertTrue(result.authorized, (name, [check.as_dict() for check in result.checks]))
                self.assertEqual(result.payload["account"], expected, name)
                captured = self.reader_mock.call_args.args[2]
                self.assertEqual(captured.get("HOME"), self.home, "the child HOME is retained")
                self.assertNotIn("ANTHROPIC_API_KEY", captured, "the endpoint scrub still applies")
                self.assertNotIn("ANTHROPIC_BASE_URL", captured)
                if expected == "a":
                    self.assertNotIn("CLAUDE_CONFIG_DIR", captured, "account a removes the variable")
                else:
                    self.assertEqual(captured["CLAUDE_CONFIG_DIR"], os.path.realpath(directory))
                self.reset()

        with self.subTest(case="PX8 refuses a non-empty CLAUDE_CONFIG_DIR before PF (documented clash)"):
            # PF R5 reads Claude account `b` from `CLAUDE_CONFIG_DIR=<HOME>/.claude-b`, but PX8 section 5 refuses
            # any non-empty harness-home variable (the seat write list grants `~/.claude` only), so no seat-run can
            # carry account `b` today. The refusal is the runner's, recorded without a PF payload.
            directory = os.path.join(self.home, ".claude-b")
            os.makedirs(directory, exist_ok=True)
            self.reader_mock.reset_mock()
            rc, out, err = self.launch(env_pairs=("CLAUDE_CONFIG_DIR=" + directory,))
            self.assertEqual(rc, 2, err)
            self.assertEqual(err, "anjir: seat-run: CLAUDE_CONFIG_DIR redirects a harness home outside the "
                                  "repository write list; the list is repaired by the operator, never widened "
                                  "by a seat\n")
            self.assertEqual((self.last()["kind"], self.last()["pf_json"]), ("refusal", None))
            self.assertEqual(self.reader_mock.call_count, 0)
            self.assertIsNone(self.record())
            self.reset()

        with self.subTest(case="account resolution uses the final child HOME, not the process HOME"):
            other_home = os.path.join(self.tmp.name, "other-home")
            os.makedirs(os.path.join(other_home, ".claude-b"))
            child_env = dict(os.environ, HOME=other_home,
                             CLAUDE_CONFIG_DIR=os.path.join(other_home, ".claude-b"))
            lane, account, normalized, reasons = preflight.resolve_lane_account(
                CLAUDE_MODEL, child_env, self.repo)
            self.assertEqual((lane, account, reasons), ("claude", "b", ()))
            self.assertEqual(normalized["CLAUDE_CONFIG_DIR"],
                             os.path.realpath(os.path.join(other_home, ".claude-b")))
            self.assertNotEqual(os.environ.get("HOME"), other_home,
                                "the process HOME is a different directory in this case")

        with self.subTest(case="a custom Claude directory refuses rather than choosing another account"):
            custom = os.path.join(self.tmp.name, "other-claude")
            os.makedirs(custom)
            self.reader_mock.reset_mock()
            result, context = self.evaluate_account(("CLAUDE_CONFIG_DIR=" + custom,))
            self.assertFalse(result.authorized)
            self.assertEqual(seat_recorder.refusal_messages(result),
                             [f"anjir: seat-run: pf: P2: unsupported Claude account directory {custom}"])
            self.assertEqual(self.reader_mock.call_count, 0)
            self.reset()

        with self.subTest(case="an unresolvable child HOME refuses instead of another configured account"):
            os.makedirs(os.path.join(self.home, ".claude"), exist_ok=True)
            with mock.patch.dict(os.environ, {"HOME": ""}):
                result, _context = self.evaluate_account(
                    ("CLAUDE_CONFIG_DIR=" + os.path.join(self.home, ".claude"),))
            self.assertFalse(result.authorized)
            self.assertIn("P2: cannot resolve Claude child HOME <empty>",
                          "\n".join(seat_recorder.refusal_messages(result)))
            self.reset()

        with self.subTest(case="an invalid child HOME fails closed for unset, cleared and default config-dir"):
            # cr-2 finding 3: HOME resolution precedes either account branch, so account `a` (unset or an
            # explicitly cleared/default config-dir) cannot launch on an invalid HOME either. No reader, no spawn.
            for name, home in (("unset", None), ("empty", ""), ("relative", "relative-home")):
                for config in (None, "", os.path.join(self.home, ".claude")):
                    pairs = () if config is None else ("CLAUDE_CONFIG_DIR=" + config,)
                    environ = {"HOME": home} if home is not None else {}
                    self.reader_mock.reset_mock()
                    with mock.patch.dict(os.environ, environ):
                        if home is None:
                            os.environ.pop("HOME", None)
                        if config:
                            # a non-empty CLAUDE_CONFIG_DIR is PX8's refusal before PF, so PF's own evaluation
                            # of the same final environment is exercised directly
                            result, _context = self.evaluate_account(pairs)
                            rc, err = 2, "\n".join(seat_recorder.refusal_messages(result)) + "\n"
                            payload, states = result.payload, {c.id: c.state for c in result.checks}
                        else:
                            rc, out, err = self.launch(env_pairs=pairs)
                            payload, states = self.payload(), self.states()
                    with self.subTest(case="invalid HOME", home=name, config=repr(config)):
                        self.assertEqual(rc, 2, err)
                        shown = {"unset": "<unset>", "empty": "<empty>"}.get(name, home)
                        self.assertEqual(err, f"anjir: seat-run: pf: P2: cannot resolve Claude child HOME "
                                              f"{shown}\n")
                        self.assertEqual(self.reader_mock.call_count, 0, "no reader for an invalid HOME")
                        self.assertIsNone(payload["capacity_returncode"])
                        self.assertIsNone(payload["capacity_windows"])
                        self.assertEqual(states["P2"], "fail")
                        self.assertIsNone(self.record(), "no spawn for an invalid HOME")
                        if not config:
                            self.assertEqual(self.last()["kind"], "refusal")
                    self.reset()

        with self.subTest(case="the real adapter's invocation: script, argv, env and stdin"):
            captured = {}

            def fake_run(argv, **kwargs):
                captured.update({"argv": argv, **kwargs})
                return mock.Mock(returncode=0, stdout=pf_helpers.capacity_output("codex", "-"), stderr="")

            child_env = {name: value for name, value in os.environ.items()
                         if name not in ("ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL")}
            child_env.update({"HOME": self.home, "CAPACITY_SECTIONS": "kenari"})
            with mock.patch.object(preflight.subprocess, "run", side_effect=fake_run), \
                    mock.patch.object(preflight, "CAPACITY_SCRIPT", self.product_capacity):
                raw = self.real_read_capacity("codex", "-", child_env)
            self.assertEqual(raw.returncode, 0)
            self.assertEqual(captured["argv"], ["sh", str(self.product_capacity), "--machine"])
            self.assertEqual(str(self.product_capacity),
                             os.path.join(pf_helpers.PRODUCT, "scripts", "capacity.sh"),
                             "the product-relative reader, never the seat cwd")
            self.assertEqual(captured["env"]["CAPACITY_SECTIONS"], "codex", "one forced lane")
            self.assertEqual(captured["env"]["HOME"], self.home)
            self.assertIs(captured["stdin"], preflight.subprocess.DEVNULL)
            self.assertEqual(captured["timeout"], preflight.CAPACITY_DEADLINE)

        with self.subTest(case="the spawned child keeps the eleven-variable scrub plus the override"):
            scrubbed = ("ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL",
                        "ANTHROPIC_DEFAULT_HAIKU_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL",
                        "ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_MODEL",
                        "CLAUDE_CODE_SUBAGENT_MODEL", "CLAUDE_CODE_MAX_CONTEXT_TOKENS",
                        "DISABLE_AUTO_COMPACT", "ANJIR_CLAUDE_COMMAND")
            hostile = {name: "secret" for name in scrubbed}
            with mock.patch.dict(os.environ, hostile):
                rc, out, err = self.launch(env_pairs=("ANTHROPIC_MODEL=distinct",))
            self.assertEqual(rc, 0, err)
            env = self.record()["env"]
            for name in scrubbed:
                if name == "ANTHROPIC_MODEL":
                    self.assertEqual(env.get(name), "distinct")
                else:
                    self.assertNotIn(name, env, name)
            self.assertNotIn("secret", json.dumps(self.record()))
            # Overlap with PX8 section 3: the runner assigns the child's `TMPDIR` (its run area), the very value
            # P1 checked and `pf_json` recorded; the caller's own root never reaches the child.
            self.assertEqual(env["TMPDIR"], self.payload()["tmpdir"], "the checked root reaches the child")
            self.assertNotEqual(os.path.realpath(env["TMPDIR"]), os.path.realpath(self.ext))
            self.reset()
            # An empty config-dir override clears the variable in the final child environment as well.
            os.makedirs(os.path.join(self.home, ".claude"), exist_ok=True)
            with mock.patch.dict(os.environ, {"CLAUDE_CONFIG_DIR": os.path.join(self.home, ".claude")}):
                rc, out, err = self.launch(env_pairs=("CLAUDE_CONFIG_DIR=",))
            self.assertEqual(rc, 0, err)
            self.assertNotIn("CLAUDE_CONFIG_DIR", self.record()["env"],
                             "an empty override clears the child variable")
            self.assertEqual(self.payload()["account"], "a")
            self.reset()

    # ---------- AC12 ----------
    def test_p3_owned_stdin_and_prompt(self):
        """AC12: Claude receives the checked bytes and EOF; Pi/Codex the fixed prompt; caller stdin is unused."""
        with self.subTest(case="Claude receives exactly the checked bytes for every caller stdin"):
            for name, make in (("a pipe with wrong content", lambda: _pipe_stdin("wrong content")),
                               ("a pseudo-terminal", _pty_stdin),
                               ("/dev/null", lambda: open(os.devnull, "rb")),
                               ("no stdin at all", lambda: None)):
                stream = make()
                if stream is not None:
                    self.addCleanup(stream.close)
                rc, out, err = self.launch(stdin=stream)
                self.assertEqual(rc, 0, (name, err))
                record = self.record()
                self.assertEqual(bytes.fromhex(record["stdin_hex"]), self.brief_data, name)
                self.assertEqual(record["argv"], px8_argv([self.harness, "-p", "--model", self.MODEL])[1:],
                                 "no appended prompt")
                self.reset()

        with self.subTest(case="final-newline presence and absence are both delivered byte-exactly"):
            for data in (b"no trailing newline", b"trailing newline\n", b"crlf line\r\n"):
                self.write_brief(data)
                rc, out, err = self.launch()
                self.assertEqual(rc, 0, err)
                self.assertEqual(bytes.fromhex(self.record()["stdin_hex"]), self.writable_root + data)
                self.reset()
            self.write_brief(self.brief_data)

        with self.subTest(case="a brief with only PX8's writable-root line proceeds and delivers EOF"):
            # PX8 section 4 makes the `writable-root:` line mandatory, so the smallest readable brief is that
            # one line; it passes P1/P3 and is delivered byte-exactly followed by EOF.
            self.write_brief(b"")
            rc, out, err = self.launch()
            self.assertEqual(rc, 0, err)
            self.assertEqual(bytes.fromhex(self.record()["stdin_hex"]), self.writable_root)
            self.reset()
            self.write_brief(self.brief_data)

        with self.subTest(case="a large brief avoids a pipe deadlock"):
            data = b"x" * (1 << 20)
            self.write_brief(data)
            rc, out, err = self.launch()
            self.assertEqual(rc, 0, err)
            self.assertEqual(len(bytes.fromhex(self.record()["stdin_hex"])), len(self.writable_root) + len(data))
            self.reset()
            self.write_brief(self.brief_data)

        with self.subTest(case="Pi and Codex receive EOF and exactly one fixed prompt"):
            spaced = os.path.join(self.tmp.name, "space dir")
            os.makedirs(spaced)
            spaced_repo = pf_helpers.git_fixture(spaced)
            spaced_head = pf_helpers.git(spaced_repo, "rev-parse", "HEAD").strip()
            brief = pf_helpers.stored_brief(spaced_repo, self.SLICE)
            with open(brief, "wb") as handle:
                handle.write(f"writable-root: {os.path.realpath(spaced_repo)}\n".encode() + b"the brief\n")
            spaced_log = os.path.join(spaced_repo, ".devrun", self.SLICE, "run.log")
            os.makedirs(os.path.dirname(spaced_log), exist_ok=True)
            self.capacity_for("codex", "-")
            for harness, argv in ((self.pi_harness, [self.pi_harness, "-p", "--model", OPENAI_MODEL]),
                                  (self.codex_harness, [self.codex_harness, "exec", "-m", OPENAI_MODEL])):
                # The form follows the fixture's basename, never a substring of its absolute path: a temporary
                # directory whose name happens to contain "pi" must not send Codex through Pi's argv.
                stream = _pipe_stdin("wrong")
                self.addCleanup(stream.close)
                self.seat_number += 1
                with mock.patch("os.getcwd", return_value=spaced_repo), \
                        open(os.path.join(self.tmp.name, "spaced-out.txt"), "w+", encoding="utf-8") as out, \
                        open(os.path.join(self.tmp.name, "spaced-err.txt"), "w+", encoding="utf-8") as err:
                    rc = seat_recorder.run_seat(
                        px8_argv(argv), self.SLICE, "develop", f"dev{self.seat_number}", OPENAI_MODEL,
                        spaced_log, None, (), stdin=stream, stdout=out, stderr=err, brief=brief,
                        pf_inputs=seat_recorder.PFInput((brief,), (spaced_head,), ("0pct",),
                                                       ("first-of-kind",)),
                        competence=dict(FIXTURE_LABELS))  # COMPETENCE R6: a `develop` launch is labelled
                with open(err.name, encoding="utf-8") as handle:
                    err_text = handle.read()
                self.assertEqual(rc, 0, (harness, err_text))
                record = self.record()
                self.assertEqual(bytes.fromhex(record["stdin_hex"]), b"", "DEVNULL, never caller stdin")
                prompt = record["argv"][-1]
                self.assertEqual(prompt, f"Read {brief} and do exactly what it says. Work only in "
                                        f"{os.path.abspath(spaced_repo)}.")
                self.assertEqual(len(record["argv"]), len(px8_argv(argv)[1:]) + 1, "exactly one appended prompt")
                self.assertIn(" ", prompt, "spaces are ordinary characters in one argument")
                # PX8 section 5: a fresh Pi run's session directory is the runner's own; PF records that very
                # directory (and none for Codex), so the row column and `pf_json` never disagree.
                row = self.last()
                if harness == self.pi_harness:
                    self.assertTrue(row["pi_session_dir"].endswith("/pi-session"), row["pi_session_dir"])
                    self.assertEqual(json.loads(row["pf_json"])["pi_session_dir"], row["pi_session_dir"])
                else:
                    self.assertIsNone(json.loads(row["pf_json"])["pi_session_dir"])
                if os.path.exists(spaced_log):
                    os.remove(spaced_log)
                self.clear_capture()
                self.conn.execute("DELETE FROM seat_runs")
                self.conn.commit()
            self.capacity_for("claude", "a")

        with self.subTest(case="log capture merges the child's stdout and stderr"):
            code = pf_helpers.write_code(os.path.join(self.tmp.name, "code"),
                                        "import sys\nprint('out')\nsys.stderr.write('err\\n')\n")
            with mock.patch.dict(os.environ, {"PF_FAKE_CODE": code}):
                rc, out, err = self.launch()
            self.assertEqual(rc, 0, err)
            # stdout and stderr share the log fd, so their order follows the child's flush order.
            self.assertEqual(sorted(self.log_text().splitlines()), ["err", "out"])
            self.assertRegex(out, r"^seat-run r-[0-9a-f]{12} start ")
            # No `OK` line was printed, so the existing verdict rule records `none` for a zero exit.
            self.assertRegex(out.splitlines()[-1], r"^seat-run r-[0-9a-f]{12} end exit=0 verdict=none "
                                                   r"minutes=\d+\.\d$")
            self.reset()

        with self.subTest(case="signal handlers are installed before the start line and restored after"):
            def observe():
                """One launch, with the recorder's installs/restores and its start line appended to `order`."""
                order = []
                real_signal = seat_recorder.signal.signal
                real_say = seat_runner.Connection.say

                def spy_signal(signum, handler):
                    order.append(("restore" if handler in order_restore else "install", signum))
                    return real_signal(signum, handler)

                def spy_say(connection, text):
                    # PX8 section 3: only the runner writes the start line, to the caller's own descriptor.
                    if text.startswith("seat-run r-") and " start " in text:
                        order.append(("start", None))
                    return real_say(connection, text)

                order_restore = []
                original = {s: seat_recorder.signal.getsignal(s) for s in seat_recorder._SIGNALS}
                order_restore.extend(original.values())
                # The recorder never installs a handler over a signal the caller already ignores (a background
                # job of a non-interactive shell starts with SIGINT ignored), so the expected set is the
                # non-ignored ones. Hard-coding all three made the case fail on such a host.
                expected = [s for s in seat_recorder._SIGNALS
                            if original[s] is not seat_recorder.signal.SIG_IGN]
                with mock.patch.object(seat_recorder.signal, "signal", side_effect=spy_signal), \
                        mock.patch.object(seat_runner.Connection, "say", spy_say):
                    rc, out, err = self.launch()
                return order, expected, rc, err

            def verify(order, expected):
                self.assertEqual([entry for entry in order if entry[0] == "install"],
                                 [("install", signum) for signum in expected],
                                 "every forwarded signal that is not already ignored is installed")
                # cr-3 finding 8: when every forwarded signal is inherited ignored the expected set is empty,
                # so there is no last install to order against the start line; the start line still prints.
                self.assertIn(("start", None), order, "the start line is printed")
                if expected:
                    self.assertLess(order.index(("install", expected[-1])),
                                    order.index(("start", None)),
                                    "handlers are installed before the start line")
                self.assertEqual([signum for kind, signum in order if kind == "restore"],
                                 expected, "and each is restored afterwards")

            order, expected, rc, err = observe()
            with self.subTest(case="non-ignored forwarded signals are installed before the start line"):
                self.assertEqual(rc, 0, err)
                verify(order, expected)
            self.reset()

            # cr-3 finding 8 control: every forwarded signal inherited as ignored, so nothing is installed.
            inherited = {s: seat_recorder.signal.getsignal(s) for s in seat_recorder._SIGNALS}
            try:
                for signum in seat_recorder._SIGNALS:
                    seat_recorder.signal.signal(signum, seat_recorder.signal.SIG_IGN)
                order, expected, rc, err = observe()
            finally:
                for signum, handler in inherited.items():
                    seat_recorder.signal.signal(signum, handler)
            with self.subTest(case="every forwarded signal inherited as ignored installs and restores none"):
                self.assertEqual(rc, 0, err)
                self.assertEqual(expected, [], "the control inherits every forwarded signal as ignored")
                verify(order, expected)
                self.assertIsNotNone(self.record(), "the child spawns with no forwarding handler installed")
            self.reset()

    # ---------- AC20 ----------
    def test_p3_changed_before_spawn_hook(self):
        """AC20: the two identity rereads bracket the hook; a change anywhere refuses without a spawn."""
        with self.subTest(case="the hook order is snapshot, first reread, hook, second reread, then spawn"):
            order = []
            real_recheck = preflight.recheck_identity

            def spy_recheck(*args, **kwargs):
                order.append("reread")
                return real_recheck(*args, **kwargs)

            def hook():
                order.append("hook")

            with mock.patch.object(preflight, "recheck_identity", side_effect=spy_recheck), \
                    mock.patch.object(seat_recorder, "pf_before_spawn_hook", side_effect=hook):
                rc, out, err = self.launch()
            self.assertEqual(rc, 0, err)
            self.assertEqual(order, ["reread", "hook", "reread"])
            self.assertIsNotNone(self.record(), "the child spawned only after both rereads")
            self.reset()

        with self.subTest(case="a post-reread hook that changes the brief refuses"):
            def hook():
                with open(self.brief, "wb") as handle:
                    handle.write(b"changed by the hook\n")

            with mock.patch.object(seat_recorder, "pf_before_spawn_hook", side_effect=hook):
                rc, out, err = self.launch()
            self.assertEqual(rc, 2)
            self.assertEqual(err, "anjir: seat-run: pf: P3: checked input changed before spawn: brief\n")
            row = self.last()
            self.assertEqual((row["kind"], row["exit_code"], row["verdict"]), ("refusal", 2, "blocked"))
            self.assertEqual(self.states()["P3"], "fail")
            self.assertIsNone(self.record(), "no spawn after a changed input")
            self.assertEqual(self.log_text(), err)
            with open(self.brief, "wb") as handle:
                handle.write(self.brief_data)
            self.reset()

        with self.subTest(case="a post-reread hook that moves cwd HEAD refuses"):
            def hook():
                pf_helpers.git_commit(self.repo, "moved by the hook")

            with mock.patch.object(seat_recorder, "pf_before_spawn_hook", side_effect=hook):
                rc, out, err = self.launch()
            self.assertEqual(rc, 2)
            self.assertEqual(err, "anjir: seat-run: pf: P3: checked input changed before spawn: HEAD\n")
            self.assertIsNone(self.record())
            self.head = pf_helpers.git(self.repo, "rev-parse", "HEAD").strip()
            self.reset()

        with self.subTest(case="a change before the first reread is caught independently of the hook"):
            context = seat_recorder.PFContext(cwd=self.repo, log=self.log, slice=self.SLICE,
                                              phase="develop", seat="developer", model=self.MODEL,
                                              project_id=self.project(), child_env=dict(os.environ))
            result = seat_recorder.evaluate(self.inputs(), context, conn=self.conn, now=T0,
                                            argv=[self.harness, "-p", "--model", self.MODEL])
            self.assertTrue(result.authorized, [check.as_dict() for check in result.checks])
            with open(self.brief, "wb") as handle:
                handle.write(b"changed before the first reread\n")
            hook = mock.Mock()
            result = seat_recorder.finalize(result, context, conn=self.conn, before_spawn_hook=hook)
            self.assertFalse(result.authorized)
            self.assertEqual(hook.call_count, 0, "the first reread refuses before the hook runs")
            p3 = next(check for check in result.checks if check.id == "P3")
            self.assertEqual([reason.message for reason in p3.reasons],
                             ["P3: checked input changed before spawn: brief"])
            with open(self.brief, "wb") as handle:
                handle.write(self.brief_data)

        with self.subTest(case="a completion committed before the final history read refuses"):
            # M24: the final P4 read is fresh, not the evaluation-time read. An open row that ends (and stays
            # unpassed) between `evaluate` and `finalize` must refuse at the action point.
            self.conn.execute(
                "INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,"
                "exit_code,verdict,kind) VALUES('r-0000000000c9',?,?,?,?,?,?,?,?,?,NULL,NULL,NULL,'seat')",
                (self.SLICE, "develop", "developer", self.MODEL, self.project(), "claude", "/w",
                 os.path.join(self.repo, ".devrun", self.SLICE, "late.log"), T0 + 10))
            self.conn.commit()
            context = seat_recorder.PFContext(cwd=self.repo, log=self.log, slice=self.SLICE,
                                              phase="develop", seat="developer", model=self.MODEL,
                                              project_id=self.project(), child_env=dict(os.environ))
            with mock.patch.object(preflight, "PX8_PF_CONTAINMENT_V1", True):
                self.conn.execute("INSERT INTO pf_metadata(singleton, p4_active_since) VALUES(1, ?)", (T0,))
                self.conn.commit()
                result = seat_recorder.evaluate(self.inputs(), context, conn=self.conn, now=T0 + 20,
                                                argv=[self.harness, "-p", "--model", self.MODEL])
                self.assertTrue(result.authorized, "the open row is exempt at evaluation time")
                self.conn.execute("UPDATE seat_runs SET ended_at=?, exit_code=0, verdict='ok'"
                                  " WHERE id='r-0000000000c9'", (T0 + 30,))
                self.conn.commit()
                result = seat_recorder.finalize(result, context, conn=self.conn,
                                                before_spawn_hook=lambda: None)
            self.assertFalse(result.authorized, "the fresh read sees the completion committed before it")
            p4 = next(check for check in result.checks if check.id == "P4")
            self.assertEqual(p4.state, "fail")
            self.assertEqual([reason.message for reason in p4.reasons],
                             ["P4: run r-0000000000c9 containment is missing; "
                              "run anjir seat-run-check r-0000000000c9"])
            self.conn.execute("DELETE FROM pf_metadata")
            self.conn.commit()
            self.reset()

        with self.subTest(case="basis and history come from the served ledger, never the default path"):
            # The client sends the absolute path of the ledger it resolved (`ANJIR_DB` here) and the runner opens
            # exactly that file for the basis and P4 history reads (PX8 section 3, PF R6). A basis row and a
            # post-cutoff unpassed row exist only in the served database; the default path holds none.
            other = os.path.join(self.tmp.name, "default.db")
            other_conn = db.connect(other)
            self.addCleanup(other_conn.close)
            self.insert_ended("r-0000000000d1", start=T0 + 10)
            rc, out, err = self.launch(pf_inputs=self.inputs(basis="r-0000000000d1"))
            self.assertEqual(rc, 0, err)
            self.assertEqual(self.payload()["basis"], "r-0000000000d1")
            self.reset()
            self.insert_ended("r-0000000000d2", start=T0 + 10)
            with mock.patch.object(preflight, "PX8_PF_CONTAINMENT_V1", True):
                self.conn.execute("INSERT INTO pf_metadata(singleton, p4_active_since) VALUES(1, ?)", (T0,))
                self.conn.commit()
                rc, out, err = self.launch(pf_inputs=self.inputs(basis="r-0000000000d2"))
            self.assertEqual(rc, 2, err)
            self.assertIn("P4: run r-0000000000d2 containment is missing", err)
            self.assertEqual(other_conn.execute("SELECT COUNT(*) FROM seat_runs").fetchone()[0], 0,
                             "the default database was never consulted")
            self.reset()

        self.reset()
        with self.subTest(case="a concurrent executed row refuses under the final write transaction"):
            # The first guard read sees nothing; a competing recorder commits an `ok` Claude row for this seat
            # and phase between that read and the final transaction. The recheck inside the transaction must
            # refuse with the existing rule and spawn nothing (no capacity is rerun, no second PF result).
            seat = f"dev{self.seat_number + 1}"
            real_connect = db.connect

            def hook():
                other = real_connect(self.db)
                try:
                    other.execute(
                        "INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                        "ended_at,exit_code,verdict,kind) VALUES('r-0000000000e1',?,?,?,?,?,'claude','/w',"
                        "'/w/e1.log',?,?,0,'ok','seat')",
                        (self.SLICE, "develop", seat, self.MODEL, self.project(), T0, T0 + 60))
                    other.commit()
                finally:
                    other.close()

            with mock.patch.object(seat_recorder, "pf_before_spawn_hook", side_effect=hook):
                rc, out, err = self.launch(seat=seat)
            self.assertEqual(rc, 2, err)
            self.assertIn("refused: claude-after-ok:", err)
            self.assertIn("not started; --override REASON starts it", err)
            self.assertNotIn("seat-run r-", out, "no start line for a refused launch")
            self.assertIsNone(self.record(), "no child after a concurrent-row refusal")
            # PX8 records every routable refusal as one ended refusal row (no PF payload), so the competing row
            # plus the loser's refusal exist; no PF evaluation row was written.
            rows = self.rows()
            self.assertEqual([row["kind"] for row in rows], ["seat", "refusal"])
            self.assertIsNone(rows[1]["pf_json"], "the guard refusal carries no PF payload")
            self.assertEqual(self.reader_mock.call_count, 1,
                             "capacity ran once, in the single evaluation; the final refusal never reruns it")
            self.reset()

        with self.subTest(case="every ledger connection of a launch names the served ledger explicitly"):
            # Basis and history must be read on the served ledger, not a default-path one: a path-less
            # `db.connect()` anywhere in the client or the runner is an error here.
            real_connect = db.connect
            calls = []

            def served_only(*args, **kwargs):
                calls.append(args)
                if not args or args[0] != self.db:
                    raise AssertionError(f"a connection other than the served ledger was opened: {args}")
                return real_connect(*args, **kwargs)

            with mock.patch.object(db, "connect", side_effect=served_only):
                rc, out, err = self.launch()
            self.assertEqual(rc, 0, err)
            self.assertTrue(calls, "the launch used the served ledger")
            self.assertEqual(self.states()["P2"], "pass")
            self.assertEqual(self.states()["P4"], "inactive")
            self.reset()

        with self.subTest(case="the P4 history read also uses the served ledger"):
            real_connect = db.connect
            calls = []

            def served_only(*args, **kwargs):
                calls.append(args)
                if not args or args[0] != self.db:
                    raise AssertionError(f"a connection other than the served ledger was opened: {args}")
                return real_connect(*args, **kwargs)

            self.insert_ended("r-0000000000f5", start=T0 + 10)
            with mock.patch.object(preflight, "PX8_PF_CONTAINMENT_V1", True):
                self.conn.execute("INSERT INTO pf_metadata(singleton, p4_active_since) VALUES(1, ?)", (T0,))
                self.conn.commit()
                with mock.patch.object(db, "connect", side_effect=served_only):
                    rc, out, err = self.launch(pf_inputs=self.inputs(basis="r-0000000000f5"))
            self.assertEqual(rc, 2, err)
            self.assertTrue(calls)
            self.assertEqual(self.states()["P4"], "fail")
            self.assertIn("P4: run r-0000000000f5 containment is missing", err)
            self.assertNotIn("cannot read containment history", err,
                             "the served ledger carried the history read")
            self.reset()

        with self.subTest(case="an unchanged no-op hook permits a normal authorization"):
            rc, out, err = self.launch()
            self.assertEqual(rc, 0, err)
            row = self.last()
            self.assertEqual((row["kind"], row["verdict"]), ("seat", "ok"))
            self.assertIsNone(row["containment"], "an executed row carries no containment state")
            self.assertIsNotNone(self.record())
            payload = self.payload(row)
            self.assertEqual(self.states(payload),
                             {"input": "pass", "P1": "pass", "P2": "pass", "P3": "pass", "P4": "inactive"})
            self.assertEqual(sorted(payload), sorted([
                "brief_path", "brief_sha256", "expected_head", "observed_head", "cwd", "tmpdir", "harness",
                "model", "lane", "account", "estimate", "unit", "basis", "p4_active_since", "pi_session_dir",
                "capacity_returncode", "capacity_windows", "checks", "version", "evaluated_at"]))
            self.assertEqual(payload["brief_path"], self.brief)
            self.assertEqual(payload["brief_sha256"], hashlib.sha256(self.brief_data).hexdigest())
            self.assertEqual((payload["expected_head"], payload["observed_head"]), (self.head, self.head))
            # the final child's TMPDIR is the runner's run area (PX8 section 3), recorded as P1 checked it
            self.assertRegex(payload["tmpdir"], r"/px8/run/anjir/[^/]+/r-[0-9a-f]{12}/$")
            self.assertEqual((payload["harness"], payload["lane"], payload["account"]),
                             ("claude", "claude", "a"))
            self.assertEqual((str(payload["estimate"]), payload["unit"], payload["basis"]),
                             ("0", "pct", "first-of-kind"))
            self.assertIsNone(payload["p4_active_since"])
            self.assertIsNone(payload["pi_session_dir"])
            self.assertEqual(payload["capacity_returncode"], 0)
            self.assertEqual(len(payload["capacity_windows"]), 2)
            self.assertEqual([window["window"] for window in payload["capacity_windows"]], ["1wk", "5h"])
            self.assertRegex(payload["evaluated_at"], r"^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$")
            self.assertNotIn("the brief", json.dumps(payload), "no brief contents in pf_json")
            self.assertNotIn("secret", json.dumps(payload), "no env values or secrets in pf_json")
            self.reset()


def _pipe_stdin(content):
    """A caller stdin pipe that already holds `content`: the recorder must never read it."""
    read, write = os.pipe()
    os.write(write, content.encode())
    os.close(write)
    return os.fdopen(read, "rb")


def _pty_stdin():
    """A caller stdin pseudo-terminal pair: a recorder that read it would block or consume the content."""
    master, slave = pty.openpty()
    os.write(master, b"terminal content\n")
    return os.fdopen(slave, "rb")
