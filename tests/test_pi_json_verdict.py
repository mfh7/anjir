"""PI-N1 Task 4 (R3, R5, R11) + AC4/AC10: one managed Pi `--mode json` run's run-bound verdict evidence.

Every case drives the real `anjir seat-run` CLI against the fixture runner of `tests/test_seat_runs_process.py`
(`RunnerHarness`/`make_harness`/`LocalRunner`), so the transport, framing, launch validation, guard transaction
and row writes are the production ones; only the sandbox backend, completion, marker, ingestion and spawn edges
are doubles. The harness double is a direct-name `pi` in PF's closed headless form (`pi -p --mode json --model
M` / `pi -p --mode=json --model M`), and it takes its JSONL bytes, stderr bytes, exit code and result-file
writes from a fixture-owned code file, never from argv (PF R7).

The three methods are the plan's three: `test_managed_stdout` (the raw stdout log, the separate `<log>.stderr`
artifact, the normalized row, both Pi argv spellings, the recorded AC10 shape, missing result flags and every
shared `pi_result_fixtures.V3_CASES` row end to end), `test_result_files` (the §4 fresh-file rule and each
containment/regular/UTF-8/writable-root/hash condition separately) and `test_compatibility` (spawn failure,
cancel frames, ordinary Claude/Codex/JSON-shaped runs, historical rows, a PF refusal, and the new `seat-run`
flag parse/dispatch including the twice-given refusals).

No test starts sandbox-exec, bwrap, strace, the real daemon or the production endpoint, and every endpoint,
home, ledger, area, log, brief and result file lives below the brief's TMPDIR.
"""
import json, os, shutil, signal, subprocess, sys, time
from contextlib import ExitStack
from unittest import mock

import support  # noqa: F401  the whole-suite import rule: repo root plus the per-test environment wrapper
import anjirlib.core.seat_runner as seat_runner
import anjirlib.core.seat_runs as seat_runs
from pi_result_fixtures import V3_CASES
from support import Base
from test_seat_runs_process import MODEL, LocalRunner, clean_env, ledger_rows, make_harness

NOTE = b"note: a diagnostic\n"
SETTLED = '{"type": "agent_settled", "aborted": false}\n'
# The exact request keys an ordinary (non-Pi) `develop` launch carries: Task 4 adds nothing to it. COMPETENCE R6
# makes a `develop` launch carry its `competence` labels (the fixture `cli_argv` sends both), so that key
# belongs to the ordinary shape.
ORDINARY_KEYS = frozenset({
    "kind", "mode", "slice", "phase", "seat", "model", "argv", "cwd", "project_id", "db_path", "log",
    "brief_path", "brief_sha256", "env", "env_names", "override", "harness_ref", "resume_run", "guard_rules",
    "actor", "seat_address", "gap_line", "pf_inputs", "competence",
})
NEW_KEYS = frozenset({"pi_json", "result_root", "result_file"})
ENV = shutil.which("env") or "/usr/bin/env"


# ---------------------------------------------------------------------------------------------------------
# Fixture-owned data: the double's code file, never its argv.
# ---------------------------------------------------------------------------------------------------------
def _message(text, *, reason="stop", role="assistant", blocks=()):
    content = [{"type": "text", "text": text}] + list(blocks)
    return json.dumps({"type": "message_end",
                       "message": {"role": role, "stopReason": reason, "content": content}}) + "\n"


def _log(*texts, aborted=False, reason="stop", blocks=()):
    """A settled Pi JSONL log whose final assistant message carries `texts[-1]`."""
    body = '{"type": "agent_start"}\n{"type": "turn_start"}\n'
    for index, text in enumerate(texts):
        body += _message(text, reason=reason, blocks=blocks if index == len(texts) - 1 else ())
    body += json.dumps({"type": "agent_settled", "aborted": aborted}) + "\n"
    return body.encode("utf-8")


OK_LOG = _log("done\n\nOK")
BLOCKING_LOG = _log("blocking: the change is not safe")
PROSE_LOG = _log("still working on the cleanup")
# A valid JSONL log whose assistant text holds a byte that is not UTF-8: only the raw-bytes read can see it.
INVALID_UTF8_LOG = (b'{"type": "message_end", "message": {"role": "assistant", "stopReason": "stop", '
                    b'"content": [{"type": "text", "text": "done\\n\\nOK \xff"}]}}\n' + SETTLED.encode())


def _restore_mode(path, mode):
    """Restore a fixture directory's mode; `Base.tearDown` may already have removed it."""
    try:
        os.chmod(path, mode)
    except OSError:
        pass


def _write_result(path, data):
    """Fixture-owned Python that creates/overwrites the result file with `data`."""
    return (f"p = {path!r}\n"
            "os.makedirs(os.path.dirname(p), exist_ok=True)\n"
            f"open(p, 'wb').write({data!r})\n")


def _double(*, raw=None, exit_code=0, stderr=NOTE, result="", tail=""):
    """The `pi` double's code file: fixture-owned stdout bytes, stderr bytes, result write and exit code."""
    lines = ["import os, sys"]
    if raw is not None:
        lines += [f"sys.stdout.buffer.write({raw!r})", "sys.stdout.buffer.flush()"]
    if stderr:
        lines += [f"sys.stderr.buffer.write({stderr!r})", "sys.stderr.buffer.flush()"]
    lines += [line for line in (result or "").splitlines() if line.strip()]
    lines += [line for line in tail.splitlines() if line.strip()]
    lines.append(f"sys.exit({exit_code})")
    return "\n".join(lines) + "\n"


class PiJsonBase(Base):
    """One fixture runner plus the small helpers every case shares."""

    n = 0

    def setUp(self):
        super().setUp()
        self.harness = make_harness(self, ledger=self.db)
        self.results = os.path.join(self.tmp.name, "results")
        os.makedirs(self.results, exist_ok=True)

    # -- fixture harness doubles ---------------------------------------------------------------------
    def pi(self, code, *, form="separate", extra=()):
        """A direct-name `pi` double in PF's closed headless form, with PF's own prompt appended last."""
        path = self.harness.double("pi", code)
        mode = ["--mode", "json"] if form == "separate" else ["--mode=json"]
        return [path, "-p", *mode, "--model", MODEL, *extra]

    # -- the real CLI --------------------------------------------------------------------------------
    def argv_for(self, cmd, log=None, *, flags=(), **over):
        PiJsonBase.n += 1
        argv, log = self.harness.cli_argv(cmd, log, serial=PiJsonBase.n, **over)
        if flags:
            at = argv.index("--")
            argv = argv[:at] + list(flags) + argv[at:]
        return argv, log

    def seat(self, cmd, log=None, *, flags=(), input="", cwd=None, child_env=None, **over):
        argv, log = self.argv_for(cmd, log, flags=flags, **over)
        run = subprocess.run(argv, input=input, capture_output=True, text=True, cwd=cwd or self.harness.repo,
                             env=self.harness.cli_env(child_env), timeout=120)
        return run, log

    def in_process(self, argv, *, cwd=None, child_env=None, spawn=None, inner=()):
        """`anjir.main` in this process against an in-process fixture runner (real streams, no StringIO).

        `inner` context managers are entered after the runner's own doubles, so a case can replace one seam
        (the backend argv, the spawn) on top of them instead of being shadowed by them.
        """
        import anjir
        PiJsonBase.n += 1
        out_path = os.path.join(self.tmp.name, f"out-{PiJsonBase.n}.txt")
        err_path = os.path.join(self.tmp.name, f"err-{PiJsonBase.n}.txt")
        with ExitStack() as stack:
            stdin = stack.enter_context(open(os.devnull))
            out = stack.enter_context(open(out_path, "w", encoding="utf-8"))
            err = stack.enter_context(open(err_path, "w", encoding="utf-8"))
            stack.enter_context(mock.patch.dict(os.environ, {**clean_env(), "ANJIR_DB": self.db,
                                                             **(child_env or {})}, clear=True))
            stack.enter_context(mock.patch("os.getcwd", return_value=cwd or self.harness.repo))
            stack.enter_context(mock.patch.object(sys, "stdin", stdin))
            stack.enter_context(mock.patch.object(sys, "stdout", out))
            stack.enter_context(mock.patch.object(sys, "stderr", err))
            stack.enter_context(LocalRunner(self, self.harness, spawn=spawn))
            for context in inner:
                stack.enter_context(context)
            rc = anjir.main(argv)
        return rc, self.read_text(out_path), self.read_text(err_path)

    # -- observations ---------------------------------------------------------------------------------
    def row_for(self, log):
        found = [row for row in self.harness.rows() if row["log"] == log]
        self.assertEqual(len(found), 1, found)
        return found[0]

    @staticmethod
    def read_text(path):
        with open(path, encoding="utf-8", errors="replace") as handle:
            return handle.read()

    @staticmethod
    def read_bytes(path):
        with open(path, "rb") as handle:
            return handle.read()

    def artifact(self, log):
        return self.read_bytes(log + ".stderr")

    def payloads(self):
        """Only the fixture runner's own spawn records, never an in-process runner's list."""
        try:
            with open(self.harness.payloads, encoding="utf-8") as handle:
                return [json.loads(line) for line in handle.read().splitlines() if line.strip()]
        except FileNotFoundError:
            return []

    def verdict_of(self, log):
        row = self.row_for(log)
        self.assertEqual(row["kind"], "seat")
        return row["verdict"], row["verdict_line"]

    def result_path(self, name):
        return os.path.join(self.results, name)


class TestPiJsonVerdict(PiJsonBase):
    """The plan's three methods: managed stdout, the fresh result file, and compatibility."""

    def test_managed_stdout(self):
        """Spec §4: the raw JSONL log is the evidence, stderr is its own artifact, the row is normalized."""
        with self.subTest(case="pf inputs, stored brief, git-root cwd and an operator-tree log"):
            run, log = self.seat(self.pi(_double(raw=OK_LOG)))
            self.assertEqual(run.returncode, 0, run.stderr)
            payload = self.payloads()[-1]
            self.assertEqual(payload["brief_path"], self.harness.brief)
            self.assertTrue(payload["brief_path"].startswith(self.harness.briefs + os.sep), payload["brief_path"])
            self.assertEqual(payload["brief_sha256"], self.harness.sha())
            self.assertEqual(payload["cwd"], self.harness.repo)
            self.assertEqual(payload["project_id"], self.harness.project)
            self.assertEqual(payload["pf_inputs"]["head"], [self.harness.head()])
            self.assertEqual(payload["pf_inputs"]["estimate"], ["0pct"])
            self.assertTrue(log.startswith(self.harness.ops + os.sep), log)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"))
            self.assertEqual(self.read_bytes(log), OK_LOG, "the evaluated log is the child's raw stdout")
            self.assertEqual(self.artifact(log), NOTE, "Pi JSON stderr is its own artifact")
            self.assertNotIn(NOTE, self.read_bytes(log), "stderr is never merged into the evaluated log")

        with self.subTest(case="the --mode=json spelling is Pi JSON too"):
            run, log = self.seat(self.pi(_double(raw=OK_LOG), form="inline"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"))
            self.assertEqual(self.artifact(log), NOTE)

        with self.subTest(case="the recorded AC10 shape with --exclude-tools mcp__*"):
            run, log = self.seat(self.pi(_double(raw=OK_LOG), extra=["--exclude-tools", "mcp__*"]))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"))
            self.assertEqual(self.artifact(log), NOTE)
            argv = self.payloads()[-1]["argv"]
            self.assertEqual(os.path.basename(argv[0]), "pi")
            self.assertEqual(argv[1:6], ["-p", "--mode", "json", "--model", MODEL])
            self.assertEqual(argv[6:8], ["--exclude-tools", "mcp__*"])
            spawned = self.harness.seen_backend_argv()[-1]
            self.assertEqual(spawned[3:5], ["--", argv[0]], "the sandbox prefix wraps the same harness argv")
            self.assertTrue(spawned[-1].startswith("Read "), "PF appends its own fixed prompt last")

        with self.subTest(case="missing result-file flags add no refusal and use the final text alone"):
            run, log = self.seat(self.pi(_double(raw=OK_LOG)))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"))
            self.assertEqual(self.artifact(log), NOTE, "the stderr artifact never depends on the flags")
            self.assertEqual(set(self.payloads()[-1]) - ORDINARY_KEYS, set())

        with self.subTest(case="only one result flag still uses the final text alone"):
            run, log = self.seat(self.pi(_double(raw=OK_LOG)), flags=[f"--result-root={self.results}"])
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"))
            self.assertEqual(self.payloads()[-1]["result_root"], self.results)
            self.assertIsNone(self.payloads()[-1]["result_file"])

        with self.subTest(case="invalid UTF-8 in the log is not evidence"):
            run, log = self.seat(self.pi(_double(raw=INVALID_UTF8_LOG)))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", "unevaluable"),
                             "the log is read as raw bytes, never through a replacing decode")
            self.assertEqual(self.read_bytes(log), INVALID_UTF8_LOG)

        with self.subTest(case="final prose after an earlier OK text"):
            run, log = self.seat(self.pi(_double(raw=_log("done\n\nOK", "still working on the cleanup"))))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None),
                             "only the final assistant text is evaluated, never an earlier verdict")

        with self.subTest(case="a nonzero exit fails even when the fresh result file says OK"):
            path = self.result_path("exit/result.txt")
            run, log = self.seat(self.pi(_double(raw=OK_LOG, exit_code=1, result=_write_result(path, b"OK\n"))),
                                 flags=[f"--result-root={self.results}", "--result-file=exit/result.txt"])
            self.assertEqual(run.returncode, 1, run.stderr)
            self.assertEqual(self.verdict_of(log), ("error", "error(exit 1)"))
            self.assertTrue(os.path.isfile(path))

        with self.subTest(case="an aborted run fails even when the fresh result file says OK"):
            path = self.result_path("abort/result.txt")
            run, log = self.seat(self.pi(_double(raw=_log("done\n\nOK", aborted=True),
                                                 result=_write_result(path, b"OK\n"))),
                                 flags=[f"--result-root={self.results}", "--result-file=abort/result.txt"])
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", "aborted"))
            self.assertTrue(os.path.isfile(path))

        for case in V3_CASES:
            with self.subTest(case=f"v3 row: {case['name']}"):
                run, log = self.seat(self.pi(_double(raw=case["raw"], exit_code=case["exit_code"])))
                self.assertEqual(run.returncode, case["exit_code"], run.stderr)
                self.assertEqual(self.verdict_of(log), (case["verdict"], case["line"]))
                self.assertEqual(self.read_bytes(log), case["raw"])
                self.assertEqual(self.artifact(log), NOTE, "the stderr artifact exists for every Pi JSON run")

    def test_result_files(self):
        """Spec §4: only a fresh, contained, regular, UTF-8 file supplies its last nonempty line.

        With a complete result-file pair the file is the only evidence: an unusable or stale file records
        `none`, never the final text (R1). A relative ROOT belongs to the authorized run cwd, never the
        runner daemon's own cwd (R2).
        """
        def run_case(name, *, raw=OK_LOG, result="", root=None):
            root = self.results if root is None else root
            return self.seat(self.pi(_double(raw=raw, result=result)),
                             flags=["--pi-json", f"--result-root={root}", f"--result-file={name}"])

        with self.subTest(case="absent then created supplies the file verdict"):
            path = self.result_path("created/result.txt")
            run, log = run_case("created/result.txt", raw=PROSE_LOG,
                                result=_write_result(path, b"some prose\n\nOK\n"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"), "a text none and a fresh file OK records OK")

        with self.subTest(case="a changed hash is fresh and supplies the file verdict"):
            path = self.result_path("changed/result.txt")
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "wb") as handle:
                handle.write(b"stale\n")
            run, log = run_case("changed/result.txt", raw=PROSE_LOG, result=_write_result(path, b"OK\n"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"))

        # R1: a supplied pair whose evidence is unusable records none, never the final text.
        with self.subTest(case="an unchanged file is stale and supplies nothing"):
            path = self.result_path("stale/result.txt")
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "wb") as handle:
                handle.write(b"OK\n")
            run, log = run_case("stale/result.txt", raw=BLOCKING_LOG)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None), "the text verdict never rescues a stale file")
            self.assertIn("result file evidence unavailable", run.stderr)

        with self.subTest(case="a never-created file supplies nothing"):
            run, log = run_case("missing/result.txt", raw=BLOCKING_LOG)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("result file evidence unavailable", run.stderr)

        with self.subTest(case="an empty file supplies nothing"):
            path = self.result_path("empty/result.txt")
            run, log = run_case("empty/result.txt", raw=BLOCKING_LOG, result=_write_result(path, b""))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))

        with self.subTest(case="a blank-lines-only file supplies nothing"):
            path = self.result_path("blank/result.txt")
            run, log = run_case("blank/result.txt", raw=BLOCKING_LOG, result=_write_result(path, b"\n\n \n\t\n"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))

        with self.subTest(case="an initially non-regular result path is invalid evidence"):
            path = self.result_path("nonregular/result.txt")
            os.makedirs(path, exist_ok=True)
            run, log = run_case("nonregular/result.txt", raw=BLOCKING_LOG)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("is not a regular file", run.stderr)

        with self.subTest(case="a finally non-regular result path is invalid evidence"):
            path = self.result_path("nonregular-final/result.txt")
            make_dir = f"p = {path!r}\nos.makedirs(os.path.dirname(p), exist_ok=True)\nos.mkdir(p)\n"
            run, log = run_case("nonregular-final/result.txt", raw=BLOCKING_LOG, result=make_dir)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("is not a regular file", run.stderr)

        with self.subTest(case="an unreadable result file is invalid evidence"):
            path = self.result_path("unreadable/result.txt")
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "wb") as handle:
                handle.write(b"OK\n")
            os.chmod(path, 0o000)
            self.addCleanup(_restore_mode, path, 0o600)
            run, log = run_case("unreadable/result.txt", raw=BLOCKING_LOG)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("is unreadable", run.stderr)

        with self.subTest(case="an initially non-UTF-8 result file is invalid evidence"):
            # The child rewrites the invalid initial file with a fresh OK: only the initial UTF-8 check can
            # reject it, so a replacing decode there would record ok instead of none.
            path = self.result_path("utf8-initial/result.txt")
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "wb") as handle:
                handle.write(b"\xff\xfeOK\n")
            run, log = run_case("utf8-initial/result.txt", raw=OK_LOG, result=_write_result(path, b"OK\n"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("is not UTF-8", run.stderr)

        with self.subTest(case="a finally non-UTF-8 result file supplies nothing"):
            path = self.result_path("utf8-final/result.txt")
            # The invalid bytes precede a verdict line: a replacing decode would read "OK" and record ok.
            run, log = run_case("utf8-final/result.txt", raw=OK_LOG,
                                result=_write_result(path, b"\xff\xfe\nOK\n"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("result file evidence unavailable", run.stderr)

        with self.subTest(case="a symlinked directory outside the root is refused"):
            outside = os.path.join(self.tmp.name, "outside")
            os.makedirs(outside, exist_ok=True)
            os.symlink(outside, os.path.join(self.results, "link"))
            run, log = run_case("link/escape.txt", raw=BLOCKING_LOG,
                                result=_write_result(os.path.join(outside, "escape.txt"), b"OK\n"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None), "an outside file is never evidence")
            self.assertIn("result file link/escape.txt resolves outside", run.stderr)

        with self.subTest(case="a missing root is refused"):
            missing = os.path.join(self.tmp.name, "no-such-root")
            run, log = run_case("noroot/result.txt", raw=BLOCKING_LOG, root=missing)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("is not an existing directory", run.stderr)

        with self.subTest(case="a non-writable root is refused"):
            locked = os.path.join(self.tmp.name, "locked")
            os.makedirs(locked, exist_ok=True)
            os.chmod(locked, 0o500)
            self.addCleanup(_restore_mode, locked, 0o700)
            run, log = run_case("locked/result.txt", raw=BLOCKING_LOG, root=locked)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("is not writable", run.stderr)

        with self.subTest(case="a relative path escape is refused"):
            run, log = run_case("../escape.txt", raw=BLOCKING_LOG,
                                result=_write_result(os.path.join(self.tmp.name, "escape.txt"), b"OK\n"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("resolves outside", run.stderr)

        with self.subTest(case="an absolute result path is refused"):
            run, log = run_case(self.result_path("absolute.txt"), raw=BLOCKING_LOG)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("must be relative to the root", run.stderr)

        with self.subTest(case="a final symlink swap outside the root is refused after the child ends"):
            outside = os.path.join(self.tmp.name, "swapped.txt")
            with open(outside, "wb") as handle:
                handle.write(b"blocking: from outside\n")
            path = self.result_path("swap/result.txt")
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "wb") as handle:
                handle.write(b"OK\n")
            swap = f"p = {path!r}\nos.unlink(p)\nos.symlink({outside!r}, p)\n"
            run, log = run_case("swap/result.txt", raw=OK_LOG, result=swap)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None), "the swapped-in outside file is never read")
            self.assertIn("unavailable: the result file", run.stderr)
            self.assertIn("resolves outside", run.stderr)
            self.assertNotIn("disagrees", run.stderr, "the outside content is never compared as evidence")

        # R1 false-success cases: a final text OK must never stand in for a supplied, unusable file pair.
        with self.subTest(case="a final text OK never rescues a never-created result file"):
            run, log = run_case("r1-missing/result.txt", raw=OK_LOG)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("result file evidence unavailable", run.stderr)

        with self.subTest(case="a final text OK never rescues an empty result file"):
            path = self.result_path("r1-empty/result.txt")
            run, log = run_case("r1-empty/result.txt", raw=OK_LOG, result=_write_result(path, b""))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))

        with self.subTest(case="a final text OK never rescues a fresh prose-only result file"):
            path = self.result_path("r1-prose/result.txt")
            run, log = run_case("r1-prose/result.txt", raw=OK_LOG,
                                result=_write_result(path, b"still working on the cleanup\n"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None), "a fresh line without a verdict is none")
            self.assertIn("no verdict", run.stderr)

        with self.subTest(case="a final text OK never rescues an unchanged stale result file"):
            path = self.result_path("r1-stale/result.txt")
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "wb") as handle:
                handle.write(b"OK\n")
            run, log = run_case("r1-stale/result.txt", raw=OK_LOG)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))

        # R2: a relative ROOT is anchored to the authorized run cwd, never the runner daemon's cwd.
        with self.subTest(case="a relative root is anchored to the authorized run cwd"):
            self.assertNotEqual(os.path.realpath(os.getcwd()), self.harness.repo,
                                "the fixture runner daemon cwd differs from the run cwd")
            root = os.path.join(self.harness.repo, "results")
            os.makedirs(root, exist_ok=True)
            run, log = self.seat(self.pi(_double(raw=PROSE_LOG, result=_write_result(
                os.path.join(root, "result.txt"), b"OK\n"))),
                flags=["--pi-json", "--result-root=results", "--result-file=result.txt"])
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"))
            self.assertNotIn("is not an existing directory", run.stderr)

        with self.subTest(case="a relative root still refuses a relative escape"):
            root = os.path.join(self.harness.repo, "results")
            os.makedirs(root, exist_ok=True)
            outside = os.path.join(self.harness.repo, "rel-escape.txt")
            run, log = self.seat(self.pi(_double(raw=OK_LOG, result=_write_result(outside, b"OK\n"))),
                                 flags=["--pi-json", "--result-root=results",
                                        "--result-file=../rel-escape.txt"])
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("resolves outside", run.stderr)

        with self.subTest(case="a symlink under a relative root is still refused"):
            root = os.path.join(self.harness.repo, "results")
            outside = os.path.join(self.tmp.name, "rel-outside")
            os.makedirs(root, exist_ok=True)
            os.makedirs(outside, exist_ok=True)
            os.symlink(outside, os.path.join(root, "link"))
            run, log = self.seat(self.pi(_double(raw=OK_LOG, result=_write_result(
                os.path.join(outside, "escape.txt"), b"OK\n"))),
                flags=["--pi-json", "--result-root=results", "--result-file=link/escape.txt"])
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("resolves outside", run.stderr)

        with self.subTest(case="a final symlink swap under a relative root is refused after the child ends"):
            root = os.path.join(self.harness.repo, "results")
            outside = os.path.join(self.harness.repo, "rel-swapped.txt")
            os.makedirs(root, exist_ok=True)
            with open(outside, "wb") as handle:
                handle.write(b"blocking: from outside\n")
            path = os.path.join(root, "swap.txt")
            with open(path, "wb") as handle:
                handle.write(b"OK\n")
            swap = f"p = {path!r}\nos.unlink(p)\nos.symlink({outside!r}, p)\n"
            run, log = self.seat(self.pi(_double(raw=OK_LOG, result=swap)),
                                 flags=["--pi-json", "--result-root=results", "--result-file=swap.txt"])
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("resolves outside", run.stderr)
            self.assertNotIn("disagrees", run.stderr, "the outside content is never compared as evidence")

        with self.subTest(case="both verdicts non-none and different records none with a diagnostic"):
            path = self.result_path("disagree/result.txt")
            run, log = run_case("disagree/result.txt", raw=BLOCKING_LOG, result=_write_result(path, b"OK\n"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("none", None))
            self.assertIn("disagrees", run.stderr)

        with self.subTest(case="both verdicts non-none and equal record that verdict"):
            path = self.result_path("agree/result.txt")
            run, log = run_case("agree/result.txt", raw=OK_LOG, result=_write_result(path, b"OK\n"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"))
            self.assertNotIn("disagrees", run.stderr)

    def test_compatibility(self):
        """Spec §4/R11: spawn failure, cancel frames, ordinary runs, historical rows, refusals and the flags."""
        with self.subTest(case="the seat-run flags parse and reach the request"):
            path = self.result_path("flags/result.txt")
            run, log = self.seat(self.pi(_double(raw=OK_LOG, result=_write_result(path, b"OK\n"))),
                                 flags=["--pi-json", f"--result-root={self.results}",
                                        "--result-file=flags/result.txt"])
            self.assertEqual(run.returncode, 0, run.stderr)
            payload = self.payloads()[-1]
            self.assertEqual(set(payload) - ORDINARY_KEYS, NEW_KEYS)
            self.assertIs(payload["pi_json"], True)
            self.assertEqual(payload["result_root"], self.results)
            self.assertEqual(payload["result_file"], "flags/result.txt")
            self.assertEqual(self.verdict_of(log), ("ok", "OK"))

        with self.subTest(case="a twice-given --result-root is refused like --brief"):
            run, log = self.seat(self.pi(_double(raw=OK_LOG)),
                                 flags=[f"--result-root={self.results}", f"--result-root={self.results}"])
            self.assertEqual(run.returncode, 2, run.stderr)
            self.assertIn("--result-root given twice", run.stderr)
            self.assertFalse(os.path.exists(log))

        with self.subTest(case="a twice-given --result-file is refused like --brief"):
            run, log = self.seat(self.pi(_double(raw=OK_LOG)),
                                 flags=[f"--result-root={self.results}", "--result-file=a.txt",
                                        "--result-file=b.txt"])
            self.assertEqual(run.returncode, 2, run.stderr)
            self.assertIn("--result-file given twice", run.stderr)
            self.assertFalse(os.path.exists(log))

        with self.subTest(case="a spawn failure keeps 127 and the Pi classification"):
            def missing(argv, **kwargs):
                raise FileNotFoundError(2, "No such file or directory", argv[0])

            argv, log = self.argv_for(self.pi(_double(raw=OK_LOG)))
            rc, out, err = self.in_process(argv[2:], spawn=missing)
            self.assertEqual(rc, 127, err)
            self.assertEqual(self.verdict_of(log), ("error", "error(exit 127)"))
            self.assertIn("seat-run: ", self.read_text(log))
            self.assertTrue(os.path.isfile(log + ".stderr"), "the artifact is opened before the spawn")

        with self.subTest(case="a spawn failure that is not a missing file keeps 126"):
            def broken(argv, **kwargs):
                raise OSError(8, "Exec format error", argv[0])

            argv, log = self.argv_for(self.pi(_double(raw=OK_LOG)))
            rc, out, err = self.in_process(argv[2:], spawn=broken)
            self.assertEqual(rc, 126, err)
            self.assertEqual(self.verdict_of(log), ("error", "error(exit 126)"))

        with self.subTest(case="detection happens on the pre-prefix argv, never on the backend argv"):
            def prefixed(expanded, backend, run_id, argv, project, capabilities=None):
                # A backend wrapper whose own basename is not `pi`: only the pre-prefix argv is Pi JSON.
                return [ENV, "--", *argv], None

            argv, log = self.argv_for(self.pi(_double(raw=OK_LOG)))
            rc, out, err = self.in_process(
                argv[2:], inner=[mock.patch.object(seat_runner, "_backend_argv", prefixed)])
            self.assertEqual(rc, 0, err)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"))
            self.assertEqual(self.artifact(log), NOTE, "a backend prefix never changes the classification")

        with self.subTest(case="a client signal reaches the child through the runner's cancel path"):
            code = _double(raw=None, stderr=b"", tail="print('ready', flush=True)\nimport time\ntime.sleep(30)\n")
            trace = os.path.join(self.tmp.name, "cancel.trace")
            argv, log = self.argv_for(self.pi(code), env=[f"ANJIR_CLAUDE_COMMAND=1:{trace}"])

            def dispositions():  # the client's starting dispositions, set before exec
                for signum in (signal.SIGTERM, signal.SIGINT, signal.SIGHUP):
                    signal.signal(signum, signal.SIG_DFL)

            proc = subprocess.Popen(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
                                    cwd=self.harness.repo,
                                    env=self.harness.cli_env({"PX8T_DELAY_ACCEPTED": "1"}),
                                    preexec_fn=dispositions)
            self.addCleanup(proc.kill)
            self.assertTrue(proc.stdout.readline().startswith("seat-run r-"), "the runner's start line")
            deadline = time.time() + 10
            while time.time() < deadline:
                if os.path.exists(log) and "ready" in self.read_text(log):
                    break
                time.sleep(0.05)
            else:
                self.fail("the double never printed ready")
            proc.send_signal(signal.SIGTERM)
            proc.communicate(timeout=60)
            self.assertEqual(proc.returncode, 143, proc.stderr)
            self.assertEqual(self.harness.cancel_signals(), [int(signal.SIGTERM)])
            row = self.row_for(log)
            self.assertEqual((row["exit_code"], row["verdict"]), (-15, "error"))
            self.assertEqual(row["verdict_line"], "error(exit 143)")
            self.assertTrue(os.path.isfile(log + ".stderr"))

        with self.subTest(case="an ordinary Claude run keeps merged stderr and an unchanged request"):
            run, log = self.seat(self.harness.command(_double(raw=b"working\nOK\n"), harness="claude"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"))
            log_bytes = self.read_bytes(log)
            self.assertIn(b"working\n", log_bytes)
            self.assertIn(NOTE, log_bytes, "an ordinary run keeps the merged stderr")
            self.assertFalse(os.path.exists(log + ".stderr"), "no Pi JSON artifact for an ordinary run")
            self.assertEqual(set(self.payloads()[-1]), ORDINARY_KEYS)

        with self.subTest(case="an ordinary Codex --json run keeps the whole-log verdict scan"):
            code = _double(raw=OK_LOG + b"OK\n", stderr=b"codex note\n")
            run, log = self.seat(self.harness.command(code, harness="codex"))
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"),
                             "a JSON-shaped non-Pi run is never given the Pi classifier")
            self.assertFalse(os.path.exists(log + ".stderr"))
            self.assertIn(b"codex note\n", self.read_bytes(log))

        with self.subTest(case="an ordinary nonzero run keeps its exit error"):
            run, log = self.seat(self.harness.command(_double(raw=b"working\nOK\n", exit_code=1),
                                                      harness="claude"))
            self.assertEqual(run.returncode, 1, run.stderr)
            self.assertEqual(self.verdict_of(log), ("error", "OK"),
                             "the whole-log verdict keeps the last matching line and the exit error")
            self.assertIn(NOTE, self.read_bytes(log))

        with self.subTest(case="an ordinary run keeps the runner's child env"):
            code = _double(raw=None, stderr=b"", tail=(
                "sys.stdout.write('env %s %s %s\\n' % (os.environ.get('ANJIR_SEAT_RUN'),"
                " os.environ.get('TMPDIR'), os.environ.get('PI_CODING_AGENT_SESSION_DIR')))\n"
                "sys.stdout.write('OK\\n')\n"))
            run, log = self.seat(self.harness.command(code, harness="claude"))
            self.assertEqual(run.returncode, 0, run.stderr)
            row = self.row_for(log)
            self.assertEqual((row["verdict"], row["verdict_line"]), ("ok", "OK"))
            fields = self.read_text(log).splitlines()[0].split(" ")
            self.assertEqual(fields[0], "env")
            self.assertEqual(fields[1], row["id"], "the runner's own seat tag is in the child env")
            self.assertTrue(fields[2].endswith("/"), fields[2])
            self.assertNotEqual(os.path.realpath(fields[2]), os.path.realpath(os.environ["TMPDIR"]),
                                "the child's TMPDIR is the run area, not the caller's")
            self.assertEqual(fields[3], "None", "an ordinary run gets no Pi session directory")

        with self.subTest(case="--pi-json alone never classifies a non-Pi argv"):
            run, log = self.seat(self.harness.command(_double(raw=OK_LOG + b"OK\n", stderr=b"claude note\n"),
                                                      harness="claude"), flags=["--pi-json"])
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertIs(self.payloads()[-1]["pi_json"], True)
            self.assertEqual(self.verdict_of(log), ("ok", "OK"))
            self.assertIn(b"claude note\n", self.read_bytes(log))
            self.assertFalse(os.path.exists(log + ".stderr"))

        with self.subTest(case="an unrelated historical seat row is byte-equal and only this run finishes"):
            old_log = os.path.join(self.harness.ops, "old.log")
            old_id = seat_runs.start(self.conn, self.harness.slice, "develop", "developer", MODEL,
                                     self.harness.project, "claude", self.harness.repo, old_log, 900.0)
            seat_runs.finish(self.conn, old_id, 901.0, 0, "ok", "OK")
            before = {row["id"]: row for row in ledger_rows(self.db)}
            run, log = self.seat(self.pi(_double(raw=OK_LOG)))
            self.assertEqual(run.returncode, 0, run.stderr)
            after = {row["id"]: row for row in ledger_rows(self.db)}
            self.assertEqual(after[old_id], before[old_id], "a historical row is never rewritten")
            added = set(after) - set(before)
            self.assertEqual(len(added), 1, added)
            new_id = added.pop()
            self.assertEqual(after[new_id]["log"], log)
            self.assertIsNotNone(after[new_id]["ended_at"])
            self.assertEqual((after[new_id]["verdict"], after[new_id]["verdict_line"]), ("ok", "OK"))

        with self.subTest(case="a PF refusal is one refusal row that never reaches the evaluator"):
            before = ledger_rows(self.db)
            run, log = self.seat(self.pi(_double(raw=OK_LOG)), head="deadbeef")
            self.assertEqual(run.returncode, 2, run.stderr)
            rows = ledger_rows(self.db)
            known = {row["id"] for row in before}
            added = [row for row in rows if row["id"] not in known]
            self.assertEqual(len(added), 1, added)
            refusal = added[0]
            self.assertEqual(refusal["kind"], "refusal")
            self.assertEqual((refusal["exit_code"], refusal["verdict"]), (2, "blocked"))
            self.assertFalse(os.path.exists(log + ".stderr"), "a PF refusal never reaches the evaluator")
            self.assertEqual([row for row in rows if row["kind"] in (None, "seat")],
                             [row for row in before if row["kind"] in (None, "seat")],
                             "a refusal is never counted as this run")
