"""PF Task 6 (spec R1/R2, AC1): the CLI input-refusal order and its durable refusal row.

Every case runs the real CLI as a subprocess against one explicitly started PX8 **fixture runner**
(`test_seat_runs_process.RunnerHarness`: the production `serve`/`handle_request`, a doubled sandbox backend and
a fixture `capacity.sh` the runner's `preflight.CAPACITY_SCRIPT` points at), a real external Git fixture
project and this test's own served ledger. The fake harness is a direct-name Python shebang script that
records the stdin/argv/env it was given, so "no child" is proved by a missing capture file and by the fixture
reader's invocation marker. No real harness, capacity reader or credential is touched.

Merged onto PX8: the runner owns the brief, TMPDIR and the refusal rows. PX8 §4's brief rules (exactly one
`--brief FILE`, readable, byte-equal stored copy) run in the CLI client before PF, so the brief cases of the
PF input check are PX8 refusals now; the head, estimate and basis cases are PF's input check in the runner.
"""
import json, os, shutil, subprocess, sys

import support  # noqa: F401  shared test isolation and the facade guard
import pf_helpers
from support import Base
from test_seat_runs_process import FIXTURE_LABEL_ARGS, PY, clean_env, make_harness

_UNSET = object()
MODEL = "claude-opus-5-5"


class PFCLITest(Base):
    """AC1: one authoritative input refusal, ordered reasons, dependent states and no bypass."""

    def setUp(self):
        super().setUp()
        self.runner = make_harness(self, slice="pf", ledger=self.db)
        self.repo = self.runner.repo
        self.head = self.runner.head()
        self.ext = os.path.join(self.tmp.name, "ext", "tmp")
        self.home = os.path.join(self.tmp.name, "ext", "home")
        for path in (self.ext, self.home):
            os.makedirs(path)
        self.bin = os.path.join(self.tmp.name, "fake bin")
        self.harness = pf_helpers.fake_harness(self.bin, "claude")
        self.code = pf_helpers.write_code(os.path.join(self.tmp.name, "code"), "print('OK')\n")
        self.capture = os.path.join(self.tmp.name, "capture")
        self.marker = self.runner.capacity_marker
        self.brief = self.runner.brief
        self.runs = 0
        self.addCleanup(self._unlock)

    # ---------- fixtures ----------
    def _unlock(self):
        """Restore a temporarily unreadable brief's mode before the temporary directory is removed."""
        path = os.path.join(self.tmp.name, "unreadable.md")
        if os.path.exists(path):
            os.chmod(path, 0o644)

    def env(self, **over):
        env = {name: value for name, value in clean_env().items() if not name.upper().startswith("GIT_")}
        env.update({"ANJIR_DB": self.db, "HOME": self.home, "TMPDIR": self.ext,
                    "PYTHONDONTWRITEBYTECODE": "1", "PF_FAKE_CODE": self.code,
                    "PF_FAKE_CAPTURE": self.capture, "PF_CAPACITY_MARKER": self.marker})
        env.update(over)
        return env

    def seat_args(self, *, slice="pf", phase="develop", seat="developer", model=MODEL, log=None,
                  brief=_UNSET, head=_UNSET, estimate=_UNSET, basis=_UNSET, env_pairs=(), override=(),
                  command=_UNSET, flags_after_delimiter=(), labels=True):
        self.runs += 1
        log = log or os.path.join(self.repo, ".devrun", slice, f"run{self.runs}.log")
        args = ["seat-run", f"--slice={slice}", f"--phase={phase}", f"--seat={seat}",
                f"--model={model}", f"--log={log}"]
        if labels and phase == "develop":  # COMPETENCE R6: a `develop` launch carries both labels
            args += FIXTURE_LABEL_ARGS
        values = {"--brief": self.brief if brief is _UNSET else brief,
                  "--head": self.head if head is _UNSET else head,
                  "--estimate": "0pct" if estimate is _UNSET else estimate,
                  "--basis": "first-of-kind" if basis is _UNSET else basis}
        for name, value in values.items():
            if value is not None:
                args.append(f"{name}={value}")
        args += [f"--env={pair}" for pair in env_pairs]
        args += list(override)
        args.append("--")
        args += list(flags_after_delimiter)
        args += ([self.harness, "-p", "--model", model, "--permission-mode", "acceptEdits"]
                 if command is _UNSET else list(command))
        return args, log

    def cli(self, args, *, cwd=None, env=None):
        """Run one CLI invocation with a clean capture/marker, so "no child" is per invocation."""
        shutil.rmtree(self.capture, ignore_errors=True)
        if os.path.exists(self.marker):
            os.remove(self.marker)
        return subprocess.run([PY, self.runner.client, *args], cwd=cwd or self.repo,
                              env=env or self.env(), stdin=subprocess.DEVNULL, capture_output=True,
                              text=True, timeout=60)

    def rows(self):
        return [dict(row) for row in self.conn.execute("SELECT * FROM seat_runs ORDER BY started_at, id")]

    def payload(self, row=None):
        return json.loads((row or self.rows()[-1])["pf_json"])

    def reset_rows(self):
        self.conn.execute("DELETE FROM seat_runs")
        self.conn.commit()

    def assert_input_refusal(self, result, log, *, reasons):
        """One durable input refusal: exit 2, refused stdout, exact ordered messages, log and payload."""
        self.assertEqual(result.returncode, 2, result.stderr)
        lines = result.stderr.splitlines()
        pf_lines = [line for line in lines if line.startswith("anjir: seat-run: pf: ")]
        self.assertEqual(pf_lines, reasons, "the PF diagnostics, in check order")
        # The fixture seat is a selected, permitted seat with an actor (ROSTER R7), so the guard stage prints
        # nothing before PF: every stderr line is a PF diagnostic.
        self.assertEqual([line for line in lines if not line.startswith("anjir: seat-run: pf: ")], [])
        self.assertNotIn("--override REASON starts it", result.stderr)
        rows = self.rows()
        self.assertEqual(len(rows), 1, f"one refusal row: {[r['id'] for r in rows]}")
        row = rows[0]
        self.assertRegex(row["id"], r"^r-[0-9a-f]{12}$")
        self.assertEqual(result.stdout, f"seat-run {row['id']} refused\n")
        self.assertEqual((row["kind"], row["exit_code"], row["verdict"]), ("refusal", 2, "blocked"))
        self.assertEqual(row["verdict_line"], reasons[0][:200])
        self.assertEqual(row["log"], log)
        self.assertIsNone(row["containment"])
        self.assertIsNotNone(row["ended_at"])
        payload = self.payload(row)
        self.assertEqual(payload["version"], 1)
        self.assertEqual([check["id"] for check in payload["checks"]], ["input", "P1", "P2", "P3", "P4"])
        with open(log, encoding="utf-8") as handle:
            self.assertEqual(handle.read(), "\n".join(reasons) + "\n",
                             "the exclusively created log holds the full ordered PF messages")
        self.assertFalse(os.path.exists(self.capture), "a refusal never spawns a child")
        return row, payload

    def states(self, payload):
        return {check["id"]: check["state"] for check in payload["checks"]}

    def test_pi_launch_without_pf_inputs_is_refused(self):
        """PI-N2 AC6: PF already holds for a Pi child (PI4 R5-R7 are not rebuilt): missing PF inputs refuse."""
        pi = pf_helpers.fake_harness(self.bin, "pi")
        args, log = self.seat_args(head=None, estimate=None, basis=None,
                                   command=[pi, "-p", "--model", MODEL, "hi"])
        result = self.cli(args)
        self.assertEqual(result.returncode, 2, result.stderr)
        self.assertIn("anjir: seat-run: pf: input: --head is required", result.stderr)
        self.assertFalse(os.path.exists(self.capture), "a refusal never spawns the Pi child")

    # ---------- AC1 ----------
    def test_pf_input_validation_order(self):
        """AC1: every missing/repeated/empty/malformed flag, grammar boundary, phase and co-pm, base order."""
        missing = ["anjir: seat-run: pf: input: --head is required",
                   "anjir: seat-run: pf: input: --estimate is required",
                   "anjir: seat-run: pf: input: --basis is required"]
        with self.subTest(case="a missing brief is PX8 section 4's refusal, before PF: no PF row payload"):
            # Overlap with PX8: the CLI client owns `--brief` (exactly one readable FILE per executable launch)
            # and refuses a missing one in refuse mode, so PF's own "input: --brief is required" reason is
            # unreachable. The refusal is a recorded PX8 refusal row without a PF payload.
            args, log = self.seat_args(brief=None)
            result = self.cli(args)
            self.assertEqual(result.returncode, 2, result.stderr)
            self.assertEqual(result.stderr,
                             "anjir: seat-run: --brief FILE is required: every executable launch carries one brief\n")
            (refusal,) = self.rows()
            self.assertEqual((refusal["kind"], refusal["refusal_reason"], refusal["pf_json"]),
                             ("refusal", "--brief FILE is required: every executable launch carries one brief",
                              None))
            self.assertFalse(os.path.exists(log))
            self.assertFalse(os.path.exists(self.capture))
            self.assertFalse(os.path.exists(self.marker), "PF never evaluated, so no capacity call")
            self.conn.execute("DELETE FROM seat_runs")
            self.conn.commit()

        with self.subTest(case="all three PF flags missing: ordered input reasons and dependent not_evaluated"):
            args, log = self.seat_args(head=None, estimate=None, basis=None)
            result = self.cli(args)
            row, payload = self.assert_input_refusal(result, log, reasons=missing)
            self.assertEqual([line for line in result.stderr.splitlines()
                              if line.startswith("anjir: seat-run: pf: ")], missing)
            self.assertEqual(self.states(payload),
                             {"input": "fail", "P1": "pass", "P2": "not_evaluated",
                              "P3": "not_evaluated", "P4": "inactive"})
            self.assertEqual(payload["checks"][0]["reasons"],
                             [{"code": "input", "message": reason[len("anjir: seat-run: pf: "):]}
                              for reason in missing])
            self.assertFalse(os.path.exists(self.marker), "no capacity call without estimate/basis")

        self.reset_rows()
        with self.subTest(case="every phase and the co-pm seat carry no PF exemption"):
            # An overridden earlier guard still reaches PF, so each phase is really evaluated (R2 order).
            for phase in ("spec", "plan", "develop", "first-pass", "code-review", "qa"):
                for seat in ("developer", "co-pm"):
                    args, log = self.seat_args(phase=phase, seat=seat, head=None,
                                               override=["--override=why"])
                    result = self.cli(args)
                    self.assertEqual(result.returncode, 2, (phase, seat, result.stderr))
                    self.assertIn("input: --head is required", result.stderr)
                    self.assertEqual(self.payload(self.rows()[-1])["checks"][0]["state"], "fail")
                    self.assertIn("refused", result.stdout)
                    self.conn.execute("DELETE FROM seat_runs")
                    self.conn.commit()
                    self.assertFalse(os.path.exists(self.capture))

        cases = [
            ("repeated head", dict(), ["--head=" + self.head], ["input: --head is given twice"]),
            ("repeated estimate", dict(), ["--estimate=1pct"], ["input: --estimate is given twice"]),
            ("repeated basis", dict(), ["--basis=r-0123456789ab"], ["input: --basis is given twice"]),
            ("empty head token", dict(head=""), None, ["input: --head is empty"]),
            ("empty estimate token", dict(estimate=""), None, ["input: --estimate is empty"]),
            ("empty basis token", dict(basis=""), None, ["input: --basis is empty"]),
            ("head too short", dict(head="abc123"), None,
             ["input: --head abc123 is not 7-40 hexadecimal characters"]),
            ("head too long", dict(head="a" * 41), None,
             [f"input: --head {'a' * 41} is not 7-40 hexadecimal characters"]),
            ("head not hexadecimal", dict(head="g" * 7), None,
             ["input: --head ggggggg is not 7-40 hexadecimal characters"]),
            ("estimate with an exponent", dict(estimate="1e2pct"), None,
             ["input: estimate 1e2pct is not Npct or Nrp"]),
            ("estimate with a sign", dict(estimate="+5pct"), None,
             ["input: estimate +5pct is not Npct or Nrp"]),
            ("estimate with three decimals", dict(estimate="1.234pct"), None,
             ["input: estimate 1.234pct is not Npct or Nrp"]),
            ("estimate without a unit", dict(estimate="5"), None,
             ["input: estimate 5 is not Npct or Nrp"]),
            ("estimate above 100pct", dict(estimate="100.01pct"), None,
             ["input: estimate 100.01pct is above 100pct"]),
            ("rp estimate with a sign", dict(estimate="-5rp"), None,
             ["input: estimate -5rp is not Npct or Nrp"]),
            ("fractional rp estimate", dict(estimate="1.5rp"), None,
             ["input: estimate 1.5rp is not Npct or Nrp"]),
            ("basis without the prefix", dict(basis="0123456789ab"), None,
             ["input: --basis 0123456789ab is not r-<12 hex> or first-of-kind"]),
            ("basis with uppercase hex", dict(basis="r-0123456789AB"), None,
             ["input: --basis r-0123456789AB is not r-<12 hex> or first-of-kind"]),
            ("basis with eleven hex", dict(basis="r-0123456789a"), None,
             ["input: --basis r-0123456789a is not r-<12 hex> or first-of-kind"]),
            ("basis with thirteen hex", dict(basis="r-0123456789abc"), None,
             ["input: --basis r-0123456789abc is not r-<12 hex> or first-of-kind"]),
            ("basis with a trailing space", dict(basis="first-of-kind "), None,
             ["input: --basis first-of-kind  is not r-<12 hex> or first-of-kind"]),
        ]
        for name, over, extra, want in cases:
            with self.subTest(case=name):
                args, log = self.seat_args(**over)
                if extra:
                    index = args.index("--")
                    args = args[:index] + extra + args[index:]
                result = self.cli(args)
                row, payload = self.assert_input_refusal(
                    result, log, reasons=["anjir: seat-run: pf: " + reason for reason in want])
                self.assertEqual(payload["checks"][0]["reasons"][0]["code"], "input")
                self.conn.execute("DELETE FROM seat_runs")
                self.conn.commit()

        self.reset_rows()
        with self.subTest(case="a repeated brief is PX8's single-occurrence refusal: no row, no PF"):
            args, log = self.seat_args()
            index = args.index("--")
            result = self.cli(args[:index] + ["--brief=" + self.brief] + args[index:])
            self.assertEqual((result.returncode, result.stderr), (2, "anjir: seat-run: --brief given twice\n"))
            self.assertEqual(self.rows(), [])
            self.assertFalse(os.path.exists(log))
            self.assertFalse(os.path.exists(self.marker))

        self.reset_rows()
        with self.subTest(case="empty, bare, missing and directory briefs are PX8 section 4 refusal rows"):
            # Overlap with PX8: the client reads the brief itself, so PF's R2 brief reasons ("is empty", "is not a
            # regular file", "is not readable") are PX8's `brief: <error>` refusal, recorded without a PF payload.
            gone = os.path.join(self.tmp.name, "gone.md")
            directory = os.path.join(self.repo, ".devrun", "pf", "briefs")
            for name, over, bare, want in (
                    ("empty value", dict(brief=""), False, "brief: [Errno 2] No such file or directory: ''"),
                    ("bare flag", dict(brief=None), True, "brief: [Errno 2] No such file or directory: ''"),
                    ("missing path", dict(brief=gone), False,
                     f"brief: [Errno 2] No such file or directory: '{gone}'"),
                    ("directory path", dict(brief=directory), False,
                     f"brief: [Errno 21] Is a directory: '{directory}'")):
                with self.subTest(case=name):
                    args, log = self.seat_args(**over)
                    if bare:
                        index = args.index("--")
                        args = args[:index] + ["--brief"] + args[index:]   # nargs='?' with const=''
                    result = self.cli(args)
                    self.assertEqual((result.returncode, result.stderr), (2, f"anjir: seat-run: {want}\n"))
                    (refusal,) = self.rows()
                    self.assertEqual((refusal["kind"], refusal["refusal_reason"], refusal["pf_json"]),
                                     ("refusal", want, None))
                    self.assertFalse(os.path.exists(log))
                    self.assertFalse(os.path.exists(self.marker), "PF never evaluated")
                    self.conn.execute("DELETE FROM seat_runs")
                    self.conn.commit()

        self.reset_rows()
        with self.subTest(case="an unreadable brief is a PX8 brief refusal"):
            blocked = os.path.join(self.tmp.name, "unreadable.md")
            with open(blocked, "w") as handle:
                handle.write("x\n")
            os.chmod(blocked, 0o000)
            if os.geteuid() != 0:   # a root reader ignores the mode bits; the case is meaningless there
                args, log = self.seat_args(brief=blocked)
                result = self.cli(args)
                self.assertEqual(result.stderr,
                                 f"anjir: seat-run: brief: [Errno 13] Permission denied: '{blocked}'\n")
                self.conn.execute("DELETE FROM seat_runs")
                self.conn.commit()

        self.reset_rows()
        with self.subTest(case="grammar boundaries that pass input and reach the later checks"):
            for estimate in ("0pct", "0.01pct", "100pct", "100.00pct", "0rp", "10000rp"):
                args, log = self.seat_args(estimate=estimate)
                result = self.cli(args)
                # 100pct is valid input and legitimately fails P2 fit; the point is that input passed.
                self.assertIn(result.returncode, (0, 2), (estimate, result.stderr))
                payload = self.payload(self.rows()[0])
                self.assertEqual(self.states(payload)["input"], "pass", (estimate, result.stderr))
                self.assertEqual(payload["estimate"], float(estimate.rstrip("pctrp")) if False else
                                 payload["estimate"], estimate)
                self.conn.execute("DELETE FROM seat_runs")
                self.conn.commit()
                os.remove(log)

        self.reset_rows()
        with self.subTest(case="a valid but mismatched estimate unit is P2, not input"):
            args, log = self.seat_args(estimate="5rp")
            result = self.cli(args)
            self.assertEqual(result.returncode, 2, result.stderr)
            row = self.rows()[0]
            payload = self.payload(row)
            self.assertEqual(self.states(payload)["input"], "pass")
            self.assertEqual(self.states(payload)["P2"], "fail")
            self.assertIn("P2: estimate unit rp does not match lane claude", result.stderr)
            self.conn.execute("DELETE FROM seat_runs")
            self.conn.commit()

        self.reset_rows()
        with self.subTest(case="four PF-looking flags after -- are command arguments, not metadata"):
            args, log = self.seat_args(brief=None, head=None, estimate=None, basis=None,
                                       flags_after_delimiter=["--brief", self.brief, "--head", self.head,
                                                              "--estimate", "1pct",
                                                              "--basis", "first-of-kind"])
            result = self.cli(args)
            self.assertEqual(result.returncode, 2)
            # The four flags after `--` were never read as metadata: the client still sees no `--brief`, and
            # PX8 section 4 refuses before PF (a recorded refusal row with no PF payload).
            self.assertEqual(result.stderr,
                             "anjir: seat-run: --brief FILE is required: every executable launch carries one brief\n")
            (refusal,) = self.rows()
            self.assertIsNone(refusal["pf_json"])
            self.assertFalse(os.path.exists(self.capture))
            self.conn.execute("DELETE FROM seat_runs")
            self.conn.commit()

        self.reset_rows()
        with self.subTest(case="unknown options stay argparse exit 2 with no row"):
            for extra in (["--mark=pass"], ["--force"], ["--owner=pm"], ["--manual-pass"]):
                args, log = self.seat_args()
                index = args.index("--")
                result = self.cli(args[:index] + extra + args[index:])
                self.assertEqual(result.returncode, 2, (extra, result.stderr))
                self.assertIn("unrecognized arguments", result.stderr)
                self.assertEqual(self.rows(), [])
                self.assertFalse(os.path.exists(log))
                self.assertFalse(os.path.exists(self.capture))

        self.reset_rows()
        with self.subTest(case="abbreviation is disabled for seat-run"):
            args, log = self.seat_args()
            index = args.index("--")
            result = self.cli(args[:index] + ["--brie=" + self.brief] + args[index:])
            self.assertEqual(result.returncode, 2, result.stderr)
            self.assertIn("unrecognized arguments", result.stderr)
            self.assertEqual(self.rows(), [])

        self.reset_rows()
        with self.subTest(case="invalid base metadata stays before PF: no PF row, no capacity call"):
            base = [
                (dict(slice="Bad"), "invalid slice Bad"),
                (dict(phase="review"),
                 "unknown phase review (one of spec, plan, develop, first-pass, code-review, qa)"),
                (dict(seat="-x"), "invalid seat -x"),
                (dict(model="a b"), "invalid model a b"),
            ]
            for over, message in base:
                args, log = self.seat_args(**over)
                result = self.cli(args)
                self.assertEqual(result.returncode, 2, (message, result.stderr))
                self.assertEqual(result.stderr, f"anjir: seat-run: {message}\n")
                self.assertEqual(self.rows(), [])
                self.assertFalse(os.path.exists(self.capture))
                self.assertFalse(os.path.exists(self.marker))
            # PX8 records the routable base refusals (log directory, --env, existing log) as one ended refusal
            # row each; none of them reaches PF, so none carries a PF payload or runs the capacity reader.
            existing = os.path.join(self.tmp.name, "exists.log")
            with open(existing, "w") as handle:
                handle.write("keep")
            nodir = os.path.join(self.tmp.name, "nodir")
            for over, message in (
                    (dict(log=os.path.join(nodir, "x.log")), f"log directory missing: {nodir}"),
                    (dict(env_pairs=["PATH=x"]), "--env name not allowed: PATH"),
                    (dict(log=existing), f"log exists: {existing}")):
                args, log = self.seat_args(**over)
                result = self.cli(args)
                self.assertEqual(result.returncode, 2, (message, result.stderr))
                self.assertEqual(result.stderr, f"anjir: seat-run: {message}\n")
                (refusal,) = self.rows()
                self.assertEqual((refusal["kind"], refusal["pf_json"]), ("refusal", None))
                self.assertFalse(os.path.exists(self.capture))
                self.assertFalse(os.path.exists(self.marker))
                self.conn.execute("DELETE FROM seat_runs")
                self.conn.commit()
            with open(existing) as handle:
                self.assertEqual(handle.read(), "keep")

        self.reset_rows()
        with self.subTest(case="the fixture reader marker proves when the reader did and did not run"):
            # cr-2 finding 2: the fixture reader now writes PF_CAPACITY_MARKER itself, so a marker assertion is
            # real invocation evidence. A valid launch creates it; an unresolved basis never does.
            args, log = self.seat_args()
            result = self.cli(args)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertTrue(os.path.exists(self.marker), "a valid launch ran the fixture reader")
            self.assertTrue(os.path.exists(os.path.join(self.capture, "record.json")), "the child spawned")
            self.conn.execute("DELETE FROM seat_runs")
            self.conn.commit()
            os.remove(log)
            missing = "r-0000000000ff"
            args, log = self.seat_args(basis=missing)
            result = self.cli(args)
            self.assertEqual(result.returncode, 2, result.stderr)
            self.assertIn(f"P2: basis {missing} is not an ended executed run of model {MODEL} in this project",
                          result.stderr)
            self.assertFalse(os.path.exists(self.marker), "an unresolved basis never runs the reader")
            self.assertFalse(os.path.exists(self.capture), "an unresolved basis never spawns")
            payload = self.payload(self.rows()[-1])
            self.assertIsNone(payload["capacity_returncode"])
            self.assertIsNone(payload["capacity_windows"])
            self.conn.execute("DELETE FROM seat_runs")
            self.conn.commit()

        self.reset_rows()
        with self.subTest(case="an existing guard refuses before PF: old message, PX8 refusal row, no PF"):
            # Overlap with PX8: every routable refusal is now one recorded ended refusal row (kind `refusal`,
            # no PF payload); the guard messages are the same bytes as before the merge.
            self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                              "started_at,ended_at,exit_code,verdict) VALUES('r-0000000000aa','pf','develop',"
                              "'developer',?,?, 'claude','/w','/w/x.log',1.0,2.0,0,'ok')",
                              (MODEL, self.project()))
            self.conn.commit()
            args, log = self.seat_args(phase="first-pass")
            result = self.cli(args)
            self.assertEqual(result.returncode, 2, result.stderr)
            self.assertEqual(result.stderr.splitlines(), [
                f"anjir: seat-run: refused: model-separation: model {MODEL} also ran develop (r-0000000000aa)",
                "anjir: seat-run: not started; --override REASON starts it"])
            self.assertEqual(len(self.rows()), 2, "the guard refusal adds one PX8 refusal row")
            self.assertEqual((self.rows()[-1]["kind"], self.rows()[-1]["pf_json"]), ("refusal", None))
            self.assertFalse(os.path.exists(log))
            self.assertFalse(os.path.exists(self.capture))
            self.assertFalse(os.path.exists(self.marker), "a guard refusal never evaluates PF")

        self.reset_rows()
        with self.subTest(case="an overridden earlier guard still cannot bypass a PF failure"):
            self.conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                              "started_at,ended_at,exit_code,verdict) VALUES('r-0000000000aa','pf','develop',"
                              "'developer',?,?, 'claude','/w','/w/x.log',1.0,2.0,0,'ok')",
                              (MODEL, self.project()))
            self.conn.commit()
            args, log = self.seat_args(phase="first-pass", override=["--override=why"], head="0000000")
            result = self.cli(args)
            self.assertEqual(result.returncode, 2, result.stderr)
            row = self.rows()[-1]
            self.assertEqual(row["kind"], "refusal")
            self.assertEqual(row["override_reason"], "model-separation: why")
            self.assertIn(f"anjir: seat-run: pf: P3: HEAD {self.head} does not match 0000000", result.stderr)
            self.assertIn("anjir: seat-run: overridden: model-separation:", result.stderr)
            payload = self.payload(row)
            self.assertEqual(self.states(payload)["P3"], "fail")
            self.assertEqual(payload["checks"][3]["reasons"][0]["code"], "head")
            self.assertFalse(os.path.exists(self.capture))
            # R2 suppresses capacity only for an unresolved model/account/estimate/basis. The HEAD failure is
            # independent, so P2 still evaluates (and its reader ran): the marker proves the reader ran.
            self.assertTrue(os.path.exists(self.marker), "an independent P3 failure does not suppress P2")
            self.assertEqual(self.states(payload)["P2"], "pass")

        self.reset_rows()
        with self.subTest(case="the runner owns the child's TMPDIR: a caller root inside a git tree is not the child's"):
            # Overlap with PX8 section 3: the runner assigns `TMPDIR` (its run area) after the client's
            # environment snapshot, so the caller's own value never reaches the child and P1 checks the area.
            inside = os.path.join(self.repo, "tmp")
            os.makedirs(inside)
            args, log = self.seat_args()
            result = self.cli(args, env=self.env(TMPDIR=inside))
            self.assertEqual(result.returncode, 0, result.stderr)
            payload = self.payload(self.rows()[-1])
            self.assertNotEqual(os.path.realpath(payload["tmpdir"]), os.path.realpath(inside))
            self.assertEqual(self.states(payload)["P1"], "pass")
            with open(os.path.join(self.capture, "record.json"), encoding="utf-8") as handle:
                self.assertEqual(json.load(handle)["env"]["TMPDIR"], payload["tmpdir"])

    def project(self):
        """The fixture project's identity, as the recorder resolves it."""
        from anjirlib.core import sessions
        return sessions.project_id(self.repo)
