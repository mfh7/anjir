"""PX8 §12 containment tests (plan Task 15; R1, R13, R17; AC1, AC10, AC14).

The PX2 filename/time scan interface (`sh scripts/containment.sh ROOT SCRATCH STAMP BRIEFS_DIR`, byte-equal to
the historical PX2 spec block) is replaced by the spec §12 three-argument delegation interface
`sh scripts/containment.sh ROOT SLICE STAMP`, which `exec`s `anjir containment --root ROOT --slice SLICE
--stamp FILE` and preserves its stdout, stderr and exit code. The historical PX2 spec is **not** edited: its
byte-equality test is replaced by behavioral tests of the new interface, as spec §12 requires.

Every shell case supplies an executable fixture `anjir` wrapper on PATH that runs this checkout's `anjir.py`
with the test interpreter and an isolated fixture ledger -- never the installed `anjir` and never the
production database. Each case builds its own temporary Git repository beneath `<repo-root>/.devrun/px2` (with
`.devrun/` ignored) and stamps `STAMP` after setup.
"""
import contextlib
import io
import json
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import time
import unittest
import uuid
from unittest import mock

import support  # noqa: F401  PX8 Task 14: module-level facade guard (test import rule)
import anjirlib.core.db as db
from anjirlib.core import seat_reports, sessions

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PARENT = os.path.join(REPO_ROOT, ".devrun", "px2")
SCRIPT = os.path.join(REPO_ROOT, "scripts", "containment.sh")
ANJIR_PY = os.path.join(REPO_ROOT, "anjir.py")


def fixture_anjir(directory, ledger, *, exit_code=None, stderr_text="anjir: fixture failure"):
    """Write an executable fixture `anjir` wrapper: this checkout's entry script, this interpreter, one
    isolated fixture ledger. It never names the installed wrapper or the production database (spec §12).

    `exit_code` turns it into a failing double, so the shell's stream and status preservation can be asserted
    without inventing a product error.
    """
    os.makedirs(directory, exist_ok=True)
    path = os.path.join(directory, "anjir")
    if exit_code is None:
        lines = ["#!/bin/sh",
                 f"ANJIR_DB={_sh(ledger)} exec {_sh(sys.executable)} -B {_sh(ANJIR_PY)} \"$@\""]
    else:
        lines = ["#!/bin/sh", f"printf '%s\\n' {_sh(stderr_text)} >&2", f"exit {int(exit_code)}"]
    with open(path, "w", encoding="utf-8") as handle:
        handle.write("\n".join(lines) + "\n")
    os.chmod(path, 0o755)
    return path


def _sh(text):
    """Single-quote one shell word (the fixture wrappers never interpolate a test value unquoted)."""
    return "'" + str(text).replace("'", "'\\''") + "'"


def run_check(root, slice_, stamp, *, bin_dir, env=None, cwd=None):
    """Run the three-argument §12 shell interface; return (returncode, stdout, stderr).

    PATH is narrowed to the fixture `anjir` wrapper plus the ordinary shell tool directories, so a test can
    never reach the installed wrapper by accident. `HOME` is always a fixture directory: on the Mac platform
    seam the query looks for the retained recorder stream under `$HOME/.anjir`, which must never be the real
    installation's home.
    """
    run_env = dict(os.environ)
    for name in ("ANJIR_DB", "ANJIR_CLAUDE_COMMAND", "ANJIR_SEAT_RUN", "ANJIR_HOME"):
        run_env.pop(name, None)
    run_env["PATH"] = os.pathsep.join([bin_dir, "/usr/bin", "/bin", "/usr/sbin", "/sbin"])
    if env:
        run_env.update(env)
    proc = subprocess.run(
        ["sh", SCRIPT, root, slice_, stamp],
        stdin=subprocess.DEVNULL, capture_output=True, text=True, env=run_env, cwd=cwd or REPO_ROOT,
    )
    return proc.returncode, proc.stdout, proc.stderr


def run_direct(wrapper, root, slice_, stamp, *, env=None, cwd=None):
    """Run the same delegation target the shell must preserve: the fixture `anjir` wrapper's own CLI call."""
    run_env = dict(os.environ)
    for name in ("ANJIR_DB", "ANJIR_CLAUDE_COMMAND", "ANJIR_SEAT_RUN", "ANJIR_HOME"):
        run_env.pop(name, None)
    if env:
        run_env.update(env)
    proc = subprocess.run([wrapper, "containment", "--root", root, "--slice", slice_, "--stamp", stamp],
                          stdin=subprocess.DEVNULL, capture_output=True, text=True, env=run_env,
                          cwd=cwd or REPO_ROOT)
    return proc.returncode, proc.stdout, proc.stderr


# -----------------------------------------------------------------------------------------------------
# PX8 Task 14 (R1, R12, R13; AC1, AC7, AC8, AC9): the containment query matrix (spec §12).
#
# The matrix drives the query directly (`seat_reports.containment` / `containment_main`) so it is
# independent of the Task-15 shell interface; the shell assertions above stay on the old interface.
# -----------------------------------------------------------------------------------------------------
PX8_T0 = 1700000000.0  # the fixed stamp mtime: 2023-11-14T22:13:20Z
PX8_SINCE = "2023-11-14T22:13:20Z"


def iso(ts):
    """The §12 UTC ISO8601 form, written independently of the product helper."""
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(ts))


def px8_stamp(case, name="stamp-px8", mtime=PX8_T0):
    path = os.path.join(case.t, name)
    with open(path, "w") as handle:
        handle.write("stamp\n")
    os.utime(path, (mtime, mtime))
    return path


def px8_ledger(case, name="px8-ledger.db"):
    path = os.path.join(case.t, name)
    # The test owns this fixture ledger; an inherited launcher ANJIR_DB must not collapse its matrices.
    with mock.patch.dict(os.environ, {}, clear=False):
        os.environ.pop("ANJIR_DB", None)
        conn = db.connect(path)
    case.addCleanup(conn.close)
    return path, conn


def px8_seams(case, platform="linux", home=None):
    """Require the Task-14 API and patch its platform/home seams: the query must not depend on this host."""
    case.assertTrue(callable(getattr(seat_reports, "containment", None)),
                    "seat_reports.containment is missing (Task 14)")
    case.assertTrue(callable(getattr(seat_reports, "containment_main", None)),
                    "seat_reports.containment_main is missing (Task 14)")
    # Literal patch targets (never a dynamic attribute name): the frozen F9 whole-suite scanner must stay clean.
    case.assertTrue(hasattr(seat_reports, "_containment_platform"), "seat_reports._containment_platform is missing")
    case.assertTrue(hasattr(seat_reports, "_containment_anjir_home"), "seat_reports._containment_anjir_home is missing")
    effective_home = home or os.path.join(case.t, "anjir-home")
    platform_patch = mock.patch.object(seat_reports, "_containment_platform", lambda: platform)
    platform_patch.start()
    case.addCleanup(platform_patch.stop)
    home_patch = mock.patch.object(seat_reports, "_containment_anjir_home", lambda: effective_home)
    home_patch.start()
    case.addCleanup(home_patch.stop)


def px8_env(case, ledger):
    patcher = mock.patch.dict(os.environ, {"ANJIR_DB": ledger})
    patcher.start()
    case.addCleanup(patcher.stop)


_PX8_DEFAULT = object()


def px8_backend_for_platform(platform):
    """The query's own backend mapping, rather than copied sys.platform test logic."""
    return next(backend for backend, host in seat_reports.BACKEND_PLATFORM.items() if host == platform)


def px8_child_backend(case, env):
    """Ask a fresh CLI interpreter for the same platform seam its containment command will use."""
    probe = subprocess.run([sys.executable, "-B", "-c",
                            "from anjirlib.core import seat_reports; print(seat_reports._containment_platform())"],
                           cwd=REPO_ROOT, env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True,
                           check=True)
    return px8_backend_for_platform(probe.stdout.strip())


def px8_run(conn, run_id, *, project, started, ended, kind="seat", slice_="px8", backend=_PX8_DEFAULT,
            host=_PX8_DEFAULT, self_test="pass", marker=None, peak=None, exit_code=0, verdict="ok",
            refusal_reason=None):
    """One `seat_runs` row of the shape the runner inserts (spec §11)."""
    if backend is _PX8_DEFAULT:
        backend = px8_backend_for_platform(seat_reports._containment_platform())
    if host is _PX8_DEFAULT:
        host = seat_reports._containment_platform()
    row = {"id": run_id, "slice": slice_, "phase": "develop", "seat": "dev", "model": "m",
           "project_id": project, "command": "claude", "cwd": "/w", "log": "/w/run.log",
           "started_at": started, "ended_at": ended,
           "exit_code": exit_code if ended is not None else None,
           "verdict": verdict if ended is not None else None, "kind": kind,
           "sandbox_backend": backend, "self_test": self_test, "recorder_marker": marker,
           "recorder_peak_rate": peak, "host_platform": host, "refusal_reason": refusal_reason}
    conn.execute(f"INSERT INTO seat_runs({', '.join(row)}) VALUES({', '.join('?' for _ in row)})",
                 tuple(row.values()))


def px8_report(conn, run_id, cls, *, project, path=None, at=PX8_T0 + 1, process="claude",
               operation="file-write-create", late=0, count=1):
    conn.execute("INSERT INTO seat_write_reports(run_id, project_id, class, process, pid, operation, path, at,"
                 " late, count, detail, source_key) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)",
                 (run_id, project, cls, process, 4242, operation, path, at, late, count, None,
                  f"{run_id}:t14:{uuid.uuid4().hex}"))


def px8_query(conn, project, *, slice_="px8", since=PX8_T0):
    return seat_reports.containment(conn, project_id=project, slice=slice_, since=since)


def mac_stream_line(run_id, path):
    """One retained Mac `log stream` record (spec §9) for the ingestion seam."""
    message = f"Sandbox: touch(4242) deny(1) file-write-create {path}\nanjir:{run_id}"
    return json.dumps({"eventType": "logEvent", "eventMessage": message,
                       "timestamp": "2023-11-14 22:14:30.000000+0000", "traceID": 1,
                       "machTimestamp": 1, "processID": 0})


def query_pass_matrix(case):
    """AC1 pass side: the exact §12 text, zero seats, the inclusive cutoff and every report class."""
    px8_seams(case, platform="darwin")
    _, conn = px8_ledger(case)
    project = "p-t14"
    px8_run(conn, "r-a", project=project, started=PX8_T0, ended=PX8_T0 + 100, marker="marker-missing", peak=7)
    # A report event exactly at the stamp second is inside the window (spec §12: "since the stamp").
    px8_report(conn, "r-a", "denied", project=project, path="/tmp/edge", at=PX8_T0)
    px8_report(conn, "r-a", "denied", project=project, path="/tmp/b", at=PX8_T0 + 20, count=2)
    px8_report(conn, "r-a", "denied", project=project, path="/tmp/a", at=PX8_T0 + 10, process='claude"x',
               operation="file-write-unlink", late=1)
    px8_report(conn, "r-a", "expected-denied", project=project, path="/home/u/.claude.json", at=PX8_T0 + 30)
    px8_report(conn, "r-a", "allowed-shared", project=project, path="/home/u/.npm/z", at=PX8_T0 + 40)
    px8_report(conn, "r-a", "allowed-shared", project=project, path="/home/u/.npm/a", at=PX8_T0 + 50)
    # The same path reported twice is one lexical entry with count=2 (spec §12: unique count-path arrays).
    px8_report(conn, "r-a", "allowed-shared", project=project, path="/home/u/.npm/a", at=PX8_T0 + 55)
    px8_report(conn, "r-a", "unresolved", project=project, path=None, at=PX8_T0 + 60)
    px8_run(conn, "r-b", project=project, started=PX8_T0 + 5, ended=PX8_T0 + 50)
    # Excluded from `seats`: another project, another slice, a refusal row and a PM session.
    px8_run(conn, "r-foreign", project="p-other", started=PX8_T0 + 1, ended=PX8_T0 + 2, backend=None,
            host=None, self_test=None, marker=None)
    px8_run(conn, "r-other-slice", project=project, slice_="pi3", started=PX8_T0 + 1, ended=PX8_T0 + 2,
            backend=None, host=None, self_test=None, marker=None)
    px8_run(conn, "r-refused", project=project, kind="refusal", started=PX8_T0 + 2, ended=PX8_T0 + 3,
            backend=None, host=None, self_test=None, marker=None, refusal_reason='say "no"')
    px8_run(conn, "r-pm", project=project, kind="pm-session", slice_="", started=PX8_T0 - 1000, ended=None)
    px8_report(conn, "r-pm", "denied", project=project, path="/tmp/pm-new", at=PX8_T0 + 70)
    px8_report(conn, "r-pm", "denied", project=project, path="/tmp/pm-old", at=PX8_T0 - 5000)

    rc, text = px8_query(conn, project)
    expected = "\n".join([
        f"containment project={project} slice=px8 since={PX8_SINCE} seats=2 result=pass",
        "run r-a kind=seat backend=mac-seatbelt self-test=pass state=ended",
        "  marker=marker-missing peak-events-per-second=7",
        "  denied count=3",
        r'    ' + iso(PX8_T0) + r' process="claude" operation="file-write-create" path="/tmp/edge"'
        r' late=0 count=1',
        r'    ' + iso(PX8_T0 + 10) + r' process="claude\"x" operation="file-write-unlink" path="/tmp/a"'
        r' late=1 count=1',
        r'    ' + iso(PX8_T0 + 20) + r' process="claude" operation="file-write-create" path="/tmp/b"'
        r' late=0 count=2',
        r'  expected-denied count=1 paths=["/home/u/.claude.json"]',
        r'  allowed-shared count=3 paths=["/home/u/.npm/a","/home/u/.npm/z"]',
        "  unresolved count=1 paths=[null]",
        "run r-b kind=seat backend=mac-seatbelt self-test=pass state=ended",
        "  marker=- peak-events-per-second=-",
        "  denied count=0",
        "  expected-denied count=0 paths=[]",
        "  allowed-shared count=0 paths=[]",
        "  unresolved count=0 paths=[]",
        "refusals",
        r'  r-refused reason="say \"no\""',
        "pm-sessions",
        "  pm-session r-pm kind=pm-session backend=mac-seatbelt self-test=pass state=active",
        "    marker=- peak-events-per-second=-",
        "    denied count=1",
        r'      ' + iso(PX8_T0 + 70) + r' process="claude" operation="file-write-create"'
        r' path="/tmp/pm-new" late=0 count=1',
        "    expected-denied count=0 paths=[]",
        "    allowed-shared count=0 paths=[]",
        "    unresolved count=0 paths=[]",
        "warnings []",
    ])
    with case.subTest(query="exact-text"):
        case.assertEqual(rc, 0, text)
        case.assertEqual(text, expected)

    with case.subTest(query="zero-seats"):
        _, empty = px8_ledger(case, "empty.db")
        rc, text = px8_query(empty, "p-none")
        case.assertEqual(rc, 0, text)
        case.assertEqual(text, f"containment project=p-none slice=px8 since={PX8_SINCE} seats=0 result=pass\n"
                               "refusals\npm-sessions\nwarnings []")

    with case.subTest(query="wrong-platform"):
        # The other host's backend is a fail, never a pass: the query pins the platform seam (spec §12).
        px8_seams(case, platform="linux")
        rc, text = px8_query(conn, project)
        case.assertEqual((rc, text.splitlines()[0].split()[-1]), (1, "result=fail"), text)
        px8_seams(case, platform="darwin")

    with case.subTest(query="inclusive-cutoff"):
        _, cut = px8_ledger(case, "cutoff.db")
        px8_run(cut, "r-edge", project="p-cut", started=PX8_T0, ended=PX8_T0 + 1)
        px8_run(cut, "r-before", project="p-cut-before", started=PX8_T0 - 0.001, ended=PX8_T0 + 1)
        rc, text = px8_query(cut, "p-cut")
        case.assertEqual((rc, text.splitlines()[0].split()[-2:]), (0, ["seats=1", "result=pass"]), text)
        rc, text = px8_query(cut, "p-cut-before")
        case.assertEqual((rc, text.splitlines()[0].split()[-2:]), (0, ["seats=0", "result=pass"]), text)

    with case.subTest(query="refusal-and-pm-never-set-exit"):
        _, only = px8_ledger(case, "only.db")
        px8_run(only, "r-ref", project="p-only", kind="refusal", started=PX8_T0 + 1, ended=PX8_T0 + 2,
                backend=None, host=None, self_test=None, marker=None, refusal_reason="refused")
        px8_run(only, "r-pm", project="p-only", kind="pm-session", slice_="", started=PX8_T0, ended=None,
                backend=None, host=None, self_test=None, marker=None)
        rc, text = px8_query(only, "p-only")
        case.assertEqual((rc, text.splitlines()[0].split()[-2:]), (0, ["seats=0", "result=pass"]), text)
        case.assertIn('\n  r-ref reason="refused"\n', text)
        case.assertIn("\n  pm-session r-pm ", text)


def query_verdict_matrix(case):
    """AC1 fail/error side: the exact §12 exit precedence for one selected seat."""
    rows = [
        ("ended-protected", {}, 0),
        # A legacy row (kind NULL) is a historical seat: it is protected, never refused as unrecorded.
        ("legacy-protected", {"kind": None}, 0),
        ("legacy-null-backend", {"kind": None, "backend": None, "host": None, "self_test": None}, 1),
        ("wrong-host", {"backend": "mac-seatbelt", "host": "linux"}, 1),
        ("unknown-backend", {"backend": "seatbelt", "host": "darwin"}, 1),
        ("failed-self-test", {"self_test": "fail"}, 1),
        ("absent-self-test", {"self_test": None}, 1),
        ("unknown-self-test", {"self_test": "unknown"}, 1),
        ("active", {"ended": None}, 2),
        ("active-legacy", {"ended": None, "kind": None, "backend": None, "host": None, "self_test": None}, 2),
        ("command-nonzero", {"exit_code": 3, "verdict": "blocking"}, 0),
        ("marker-missing", {"marker": "marker-missing"}, 0),
        ("high-rate", {"peak": 10 ** 6}, 0),
    ]
    result_of = {0: "result=pass", 1: "result=fail", 2: "result=error"}
    for name, overrides, expected_rc in rows:
        with case.subTest(query=name):
            _, conn = px8_ledger(case, f"{name}.db")
            run = {"started": PX8_T0 + 1, "ended": PX8_T0 + 10}
            run.update(overrides)
            px8_run(conn, "r-1", project="p-v", **run)
            if name in ("marker-missing", "high-rate"):
                for cls in ("denied", "expected-denied", "allowed-shared", "unresolved"):
                    px8_report(conn, "r-1", cls, project="p-v", path=f"/tmp/{cls}", at=PX8_T0 + 2, late=1)
            rc, text = px8_query(conn, "p-v")
            case.assertEqual(rc, expected_rc, text)
            header = text.splitlines()[0].split()
            case.assertEqual(header[-2:], ["seats=1", result_of[expected_rc]], text)

    with case.subTest(query="active-before-fail"):
        _, conn = px8_ledger(case, "precedence.db")
        px8_run(conn, "r-fail", project="p-p", started=PX8_T0 + 1, ended=PX8_T0 + 2, backend=None,
                host=None, self_test=None)
        px8_run(conn, "r-active", project="p-p", started=PX8_T0 + 3, ended=None)
        rc, text = px8_query(conn, "p-p")
        case.assertEqual((rc, text.splitlines()[0].split()[-1]), (2, "result=error"), text)

    with case.subTest(query="foreign-project-and-slice-excluded"):
        _, conn = px8_ledger(case, "foreign.db")
        px8_run(conn, "r-foreign", project="p-other", started=PX8_T0 + 1, ended=PX8_T0 + 2, backend=None,
                host=None, self_test=None)
        px8_run(conn, "r-slice", project="p-f", slice_="pi3", started=PX8_T0 + 1, ended=PX8_T0 + 2,
                backend=None, host=None, self_test=None)
        rc, text = px8_query(conn, "p-f")
        case.assertEqual((rc, text.splitlines()[0].split()[-2:]), (0, ["seats=0", "result=pass"]), text)


def query_error_matrix(case):
    """AC1 error side: every invalid input or unusable ledger is exit 2, never a silent pass."""
    path, conn = px8_ledger(case)
    project = sessions.project_id(case.root)
    case.assertTrue(project, "the fixture repository must resolve a project id")
    # This carrier models a Mac query regardless of the unittest host, before seeding its protected row.
    px8_seams(case, platform="darwin")
    px8_run(conn, "r-real", project=project, started=PX8_T0 + 1, ended=PX8_T0 + 10)
    px8_env(case, path)
    stamp = px8_stamp(case)

    def call(**kw):
        args = {"root": case.root, "slice": "px8", "stamp": stamp}
        args.update(kw)
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = seat_reports.containment_main(**args)
        return rc, out.getvalue(), err.getvalue()

    with case.subTest(error="valid-input-passes"):
        rc, out, err = call()
        case.assertEqual(rc, 0, err)
        case.assertEqual(out.splitlines()[0],
                         f"containment project={project} slice=px8 since={PX8_SINCE} seats=1 result=pass")

    with case.subTest(error="absent-stamp"):
        rc, out, err = call(stamp=os.path.join(case.t, "no-such-stamp"))
        case.assertEqual((rc, out), (2, ""), out)
        case.assertIn("stamp", err)

    with case.subTest(error="stamp-is-a-directory"):
        directory = os.path.join(case.t, "stamp-dir")
        os.makedirs(directory)
        rc, out, err = call(stamp=directory)
        case.assertEqual((rc, out), (2, ""), out)
        case.assertIn("regular file", err)

    with case.subTest(error="unreadable-stamp"):
        locked = px8_stamp(case, "stamp-locked")
        os.chmod(locked, 0o000)
        if os.access(locked, os.R_OK):
            case.skipTest("this user can read a 0000 file")
        rc, out, err = call(stamp=locked)
        case.assertEqual((rc, out), (2, ""), out)
        case.assertIn("not readable", err)

    with case.subTest(error="future-stamp"):
        future = px8_stamp(case, "stamp-future", time.time() + 3600)
        rc, out, err = call(stamp=future)
        case.assertEqual((rc, out), (2, ""), out)
        case.assertIn("future", err)

    for bad in ("Bad Slice", "", "px8 ", "px8/x"):
        with case.subTest(error="invalid-slice", slice=bad):
            rc, out, err = call(slice=bad)
            case.assertEqual((rc, out), (2, ""), out)
            case.assertIn("invalid slice", err)

    with case.subTest(error="root-is-not-a-directory"):
        plain = os.path.join(case.t, "plain-file")
        with open(plain, "w") as handle:
            handle.write("x\n")
        rc, out, err = call(root=plain)
        case.assertEqual((rc, out), (2, ""), out)
        case.assertIn("not a directory", err)
        rc, out, err = call(root=os.path.join(case.t, "absent-root"))
        case.assertEqual((rc, out), (2, ""), out)
        case.assertIn("not a directory", err)

    with case.subTest(error="root-is-not-a-git-root"):
        plain = os.path.join(case.t, "plain-dir")
        os.makedirs(plain)
        rc, out, err = call(root=plain)
        case.assertEqual((rc, out), (2, ""), out)
        case.assertIn("not a git worktree root", err)
        sub = os.path.join(case.root, "sub")
        os.makedirs(sub)
        rc, out, err = call(root=sub)
        case.assertEqual((rc, out), (2, ""), out)
        case.assertIn("not a git worktree root", err)

    with case.subTest(error="absent-project"):
        empty = os.path.join(case.t, "empty-repo")
        os.makedirs(empty)
        subprocess.run(["git", "init", "-q"], cwd=empty, check=True, stdin=subprocess.DEVNULL,
                       capture_output=True)
        rc, out, err = call(root=empty)
        case.assertEqual((rc, out), (2, ""), out)
        case.assertIn("no project id", err)

    with case.subTest(error="malformed-required-schema"):
        broken = os.path.join(case.t, "broken-schema.db")
        raw = sqlite3.connect(broken, isolation_level=None)
        try:
            raw.execute("CREATE TABLE seat_runs(id TEXT PRIMARY KEY, slice TEXT, project_id TEXT, started_at REAL)")
            rc, text = seat_reports.containment(raw, project_id="p-e", slice="px8", since=PX8_T0)
        finally:
            raw.close()
        case.assertEqual(rc, 2)
        case.assertIn("result=error", text)
        case.assertIn("ledger-schema", text)

    with case.subTest(error="unreadable-ledger"):
        garbage = os.path.join(case.t, "garbage.db")
        with open(garbage, "wb") as handle:
            handle.write(b"this is not a sqlite database\n" * 8)
        with mock.patch.dict(os.environ, {"ANJIR_DB": garbage}):
            rc, out, err = call()
        case.assertEqual((rc, out), (2, ""), out)
        case.assertIn("unreadable", err)

    with case.subTest(error="mac-ingestion-seam"):
        home = os.path.join(case.t, "mac-home")
        os.makedirs(os.path.join(home, "runner"))
        with open(os.path.join(home, "runner", "mac-stream.ndjson"), "w", encoding="utf-8") as handle:
            handle.write(mac_stream_line("r-real", "/tmp/mac-ingest") + "\n")
        rc, out, err = call()
        case.assertEqual(rc, 0, err)
        case.assertIn("denied count=0", out)
        px8_seams(case, platform="darwin", home=home)
        rc, out, err = call()
        case.assertEqual(rc, 0, err)
        case.assertIn("denied count=1", out)
        case.assertIn(r'path="/tmp/mac-ingest"', out)

    with case.subTest(error="unavailable-stream-is-a-warning"):
        px8_seams(case, platform="darwin", home=os.path.join(case.t, "empty-home"))
        rc, out, err = call()
        case.assertEqual(rc, 0, err)
        case.assertIn("warnings [\"stream-missing:", out)
        case.assertIn("result=pass", out.splitlines()[0])

    with case.subTest(error="cli-parser"):
        env = dict(os.environ, ANJIR_DB=path)
        # The subprocess does not inherit the in-process patch above. Seed its row from the product seam
        # evaluated in that child, so this assertion has the same meaning on either host.
        child_backend = px8_child_backend(case, env)
        conn.execute("UPDATE seat_runs SET sandbox_backend=?, host_platform=? WHERE id='r-real'",
                     (child_backend, seat_reports.BACKEND_PLATFORM[child_backend]))
        proc = subprocess.run([sys.executable, "-B", ANJIR_PY, "containment", "--root", case.root,
                               "--slice", "px8", "--stamp", stamp], cwd=REPO_ROOT, env=env,
                              stdin=subprocess.DEVNULL, capture_output=True, text=True)
        case.assertEqual(proc.returncode, 0, proc.stderr)
        case.assertEqual(proc.stdout.splitlines()[0],
                         f"containment project={project} slice=px8 since={PX8_SINCE} seats=1 result=pass")
        missing = subprocess.run([sys.executable, "-B", ANJIR_PY, "containment", "--root", case.root,
                                  "--slice", "px8"], cwd=REPO_ROOT, env=env,
                                 stdin=subprocess.DEVNULL, capture_output=True, text=True)
        case.assertEqual(missing.returncode, 2, missing.stderr)
        # Restore the in-process Mac fixture for following direct-call subtests.
        mac_backend = px8_backend_for_platform(seat_reports._containment_platform())
        conn.execute("UPDATE seat_runs SET sandbox_backend=?, host_platform=? WHERE id='r-real'",
                     (mac_backend, seat_reports.BACKEND_PLATFORM[mac_backend]))

    with case.subTest(error="cli-preserves-the-exit-code"):
        env = dict(os.environ, ANJIR_DB=path)
        marker = os.path.join(case.t, "venv_was_broken")
        with open(marker, "w") as handle:
            handle.write("broken\n")
        unprotected = os.path.join(case.t, "cli-fail.db")
        conn_fail = db.connect(unprotected)
        try:
            px8_run(conn_fail, "r-unprot", project=project, started=PX8_T0 + 1, ended=PX8_T0 + 2,
                    backend=None, host=None, self_test=None)
        finally:
            conn_fail.close()
        fail = subprocess.run([sys.executable, "-B", ANJIR_PY, "containment", "--root", case.root,
                               "--slice", "px8", "--stamp", stamp], cwd=REPO_ROOT,
                              env=dict(env, ANJIR_DB=unprotected), stdin=subprocess.DEVNULL,
                              capture_output=True, text=True)
        case.assertEqual(fail.returncode, 1, fail.stderr)
        case.assertIn("result=fail", fail.stdout)
        active = os.path.join(case.t, "cli-error.db")
        conn_active = db.connect(active)
        try:
            px8_run(conn_active, "r-act", project=project, started=PX8_T0 + 1, ended=None)
        finally:
            conn_active.close()
        errored = subprocess.run([sys.executable, "-B", ANJIR_PY, "containment", "--root", case.root,
                                  "--slice", "px8", "--stamp", stamp], cwd=REPO_ROOT,
                                 env=dict(env, ANJIR_DB=active), stdin=subprocess.DEVNULL,
                                 capture_output=True, text=True)
        case.assertEqual(errored.returncode, 2, errored.stderr)
        case.assertIn("result=error", errored.stdout)
        bad_stamp = subprocess.run([sys.executable, "-B", ANJIR_PY, "containment", "--root", case.root,
                                    "--slice", "px8", "--stamp", os.path.join(case.t, "absent-stamp")],
                                   cwd=REPO_ROOT, env=env, stdin=subprocess.DEVNULL,
                                   capture_output=True, text=True)
        case.assertEqual(bad_stamp.returncode, 2, bad_stamp.stderr)
        # Spec §12: the query is a read; it must not claim the wrapper's broken-venv marker.
        case.assertTrue(os.path.exists(marker), "the CLI claimed the venv marker: it took the write path")
        os.remove(marker)

    with case.subTest(error="query-never-claims-the-venv-marker"):
        # Spec §12: the query is a read; it must return before the generic marker-claiming write path.
        marker = os.path.join(os.path.dirname(path), "venv_was_broken")
        with open(marker, "w") as handle:
            handle.write("broken\n")
        before = conn.execute("SELECT COUNT(*) FROM events").fetchone()[0]
        rc, out, err = call()
        case.assertEqual(rc, 0, err)
        case.assertTrue(os.path.exists(marker), "the query claimed the venv marker: it took the write path")
        case.assertEqual(conn.execute("SELECT COUNT(*) FROM events").fetchone()[0], before)
        os.remove(marker)


class ContainmentCase(unittest.TestCase):
    """One full temporary Git repository, one fixture ledger and one fixture `anjir` wrapper per test.

    Nothing here reaches the installed wrapper, the production database or the real `$HOME`: the wrapper names
    this checkout's `anjir.py` and this interpreter, the ledger lives below `self.t`, and every shell run gets
    `HOME` pointed at a fixture directory (spec §12's Mac ingestion seam reads `$HOME/.anjir`).
    """

    def setUp(self):
        os.makedirs(PARENT, exist_ok=True)
        self.t = tempfile.mkdtemp(dir=PARENT)
        self.addCleanup(shutil.rmtree, self.t, ignore_errors=True)
        self.root = os.path.join(self.t, "w", "root")
        os.makedirs(self.root)
        # ROOT is its own Git repository and `.devrun/` is ignored.
        with open(os.path.join(self.root, ".gitignore"), "w") as f:
            f.write(".devrun/\n")
        subprocess.run(["git", "init", "-q"], cwd=self.root, check=True,
                       stdin=subprocess.DEVNULL, capture_output=True)
        subprocess.run(
            ["git", "-c", "user.email=px2@example.invalid", "-c", "user.name=px2", "add", ".gitignore"],
            cwd=self.root, check=True, stdin=subprocess.DEVNULL, capture_output=True)
        subprocess.run(
            ["git", "-c", "user.email=px2@example.invalid", "-c", "user.name=px2", "commit", "-qm", "base"],
            cwd=self.root, check=True, stdin=subprocess.DEVNULL, capture_output=True)
        # STAMP is touched after setup, before any deliberate post-stamp effect.
        self.stamp = os.path.join(self.t, "stamp")
        with open(self.stamp, "w") as f:
            f.write("stamp\n")
        self.home = os.path.join(self.t, "home")
        os.makedirs(os.path.join(self.home, ".anjir", "runner"))
        self.tmp = os.path.join(self.t, "tmp")
        os.makedirs(self.tmp)
        self.ledger = os.path.join(self.t, "ledger.db")
        self.bin = os.path.join(self.t, "bin")
        self.wrapper = fixture_anjir(self.bin, self.ledger)
        self.project = sessions.project_id(self.root)
        self.assertTrue(self.project, "the fixture repository must resolve a project id")
        self.seed()
        # The stamp is written last, so every seeded row is inside the window (spec §12's inclusive cutoff).
        os.utime(self.stamp, (PX8_T0, PX8_T0))

    # -- fixture ledger -----------------------------------------------------------------------------------
    def backend(self):
        """The backend the delegated child will judge correct: the product seam, not copied platform logic."""
        return next(name for name, host in seat_reports.BACKEND_PLATFORM.items()
                    if host == seat_reports._containment_platform())

    def host(self):
        return seat_reports.BACKEND_PLATFORM[self.backend()]

    def connect(self, path=None):
        with mock.patch.dict(os.environ, {}, clear=False):
            os.environ.pop("ANJIR_DB", None)
            conn = db.connect(path or self.ledger)
        self.addCleanup(conn.close)
        return conn

    def seed_run(self, conn, run_id, *, project=None, started=None, ended=None, kind="seat", slice_="px8",
                 backend=_PX8_DEFAULT, host=_PX8_DEFAULT, self_test="pass", marker=None, peak=None,
                 exit_code=0, verdict="ok", refusal_reason=None):
        if backend is _PX8_DEFAULT:
            backend = self.backend()
        if host is _PX8_DEFAULT:
            host = self.host()
        row = {"id": run_id, "slice": slice_, "phase": "develop", "seat": "dev", "model": "m",
               "project_id": project or self.project, "command": "claude", "cwd": "/w", "log": "/w/run.log",
               "started_at": started if started is not None else PX8_T0 + 1,
               "ended_at": ended if ended is not None else PX8_T0 + 10,
               "exit_code": exit_code, "verdict": verdict, "kind": kind,
               "sandbox_backend": backend, "self_test": self_test, "recorder_marker": marker,
               "recorder_peak_rate": peak, "host_platform": host, "refusal_reason": refusal_reason}
        conn.execute(f"INSERT INTO seat_runs({', '.join(row)}) VALUES({', '.join('?' for _ in row)})",
                     tuple(row.values()))

    def seed_report(self, conn, run_id, cls, path, *, project=None, at=PX8_T0 + 2, process="claude",
                    operation="file-write-create", late=0, count=1):
        conn.execute("INSERT INTO seat_write_reports(run_id, project_id, class, process, pid, operation, path,"
                     " at, late, count, detail, source_key) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)",
                     (run_id, project or self.project, cls, process, 4242, operation, path, at, late, count,
                      None, f"{run_id}:t15:{uuid.uuid4().hex}"))

    def seed(self):
        """The default window: two protected seats with every report class, plus the excluded row shapes."""
        conn = self.connect()
        self.seed_run(conn, "r-a", started=PX8_T0, marker="marker-missing", peak=7)
        self.seed_report(conn, "r-a", "denied", "/tmp/b", at=PX8_T0 + 20, count=2)
        self.seed_report(conn, "r-a", "denied", "/tmp/a", at=PX8_T0 + 10, late=1,
                         process='claude"x', operation="file-write-unlink")
        self.seed_report(conn, "r-a", "expected-denied", "/home/u/.claude.json", at=PX8_T0 + 30)
        self.seed_report(conn, "r-a", "allowed-shared", "/home/u/.npm/z", at=PX8_T0 + 40)
        self.seed_report(conn, "r-a", "allowed-shared", "/home/u/.npm/a", at=PX8_T0 + 50)
        self.seed_report(conn, "r-a", "unresolved", None, at=PX8_T0 + 60)
        self.seed_run(conn, "r-b", started=PX8_T0 + 5, ended=PX8_T0 + 50)
        self.seed_run(conn, "r-refused", started=PX8_T0 + 2, ended=PX8_T0 + 3, kind="refusal",
                      backend=None, host=None, self_test=None, refusal_reason='say "no"')
        self.seed_run(conn, "r-pm", started=PX8_T0 - 1000, ended=None, kind="pm-session", slice_="",
                      backend=None, host=None, self_test=None)
        self.seed_run(conn, "r-foreign", project="p-other", started=PX8_T0 + 1, ended=PX8_T0 + 2,
                      backend=None, host=None, self_test=None)
        self.seed_run(conn, "r-other-slice", slice_="pi3", started=PX8_T0 + 1, ended=PX8_T0 + 2,
                      backend=None, host=None, self_test=None)
        self.seed_run(conn, "r-before-stamp", started=PX8_T0 - 0.001, ended=PX8_T0 + 1)

    # -- runs ---------------------------------------------------------------------------------------------
    def check(self, *, root=None, slice_="px8", stamp=None, bin_dir=None, env=None, ledger=None):
        """Run the shell interface. `ledger` points the fixture wrapper at another fixture ledger."""
        if ledger is not None:
            bin_dir = self.wrapper_for(ledger)
        return run_check(root or self.root, slice_, stamp or self.stamp,
                         bin_dir=bin_dir or self.bin, env=self.env(env))

    def wrapper_for(self, ledger):
        """One fixture `anjir` wrapper per ledger, so no case can silently share another case's rows."""
        directory = os.path.join(self.t, "bin-" + os.path.basename(ledger).replace(".", "-"))
        return os.path.dirname(fixture_anjir(directory, ledger))

    def direct(self, *, root=None, slice_="px8", stamp=None, env=None, cwd=None, ledger=None):
        """The delegation target's own output: what the shell must reproduce byte for byte."""
        wrapper = os.path.join(self.wrapper_for(ledger), "anjir") if ledger else self.wrapper
        return run_direct(wrapper, root or self.root, slice_, stamp or self.stamp,
                          env=self.env(env), cwd=cwd)

    def failing_ledger(self, name="failing.db"):
        """A fixture ledger whose one selected seat lacks a correct backend and self-test pass (exit 1)."""
        path = os.path.join(self.t, name)
        conn = self.connect(path)
        self.seed_run(conn, "r-unprotected", backend=None, host=None, self_test=None)
        return path

    def passing_ledger(self, name="passing.db"):
        """A fixture ledger with one protected seat, for cases that only need a non-empty report."""
        path = os.path.join(self.t, name)
        conn = self.connect(path)
        self.seed_run(conn, "r-pass", started=PX8_T0 + 1)
        return path

    def env(self, extra=None):
        """The child environment: a fixture HOME (the Mac ingestion seam reads `$HOME/.anjir`) and nothing
        inherited that could redirect the ledger or the harness."""
        env = {"HOME": self.home}
        if extra:
            env.update(extra)
        return env

    def brief(self, name, text):
        path = os.path.join(self.root, ".devrun", "px2", "briefs", name)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w") as handle:
            handle.write(text)
        return path


class TestContainmentInterface(ContainmentCase):
    """AC10/§12: the shell interface is three arguments and delegates to `anjir containment`."""

    def test_interface_matches_spec_block_byte_for_byte(self):
        """The PX2 byte-equality test is repurposed (spec §12: "replace its byte-for-byte shell-source test
        with behavioral tests of this PX8 interface, not an edit to old specs").

        Pins: exactly three arguments, `exec` of the installed `anjir containment --root/--slice/--stamp`
        spelling, and verbatim stdout/stderr/exit preservation -- including a failing and a broken delegation,
        so the shell cannot rewrite, reorder, truncate or absorb the report or its status.
        """
        with open(SCRIPT, encoding="utf-8") as handle:
            source = handle.read()
        with self.subTest(aspect="no PX2 scan/override implementation remains"):
            # The historical scan implementation's own tokens, checked on the executable lines only (the leading
            # comment names them precisely to say they are gone): no path scan, scratch/briefs input, temp root or
            # override parsing may survive in the new body (spec §12: "no find/rg/path scan and no need for
            # SCRATCH/BRIEFS_DIR/CONTAINMENT_TMP").
            code = "\n".join(line for line in source.splitlines() if not line.lstrip().startswith("#"))
            for token in ("CONTAINMENT_TMP", "BRIEFS_DIR", "briefs", "rg ", "find ", "awk ", "OVERRIDE",
                          "scratch", "SCRATCH", "mtime", "-newer", "id -u", "dirname"):
                self.assertNotIn(token, code, f"containment.sh still carries the PX2 scan token {token!r}")
            self.assertNotIn("$4", code, "containment.sh still reads a fourth argument")
        with self.subTest(aspect="three arguments are delegated verbatim"):
            self.assertIn('exec anjir containment --root "$1" --slice "$2" --stamp "$3"', source)
        with self.subTest(aspect="the historical PX2 spec is untouched"):
            # The old spec keeps its own normative block; only its *consumer* test changed.
            spec = os.path.join(REPO_ROOT, "docs", "specs", "2026-09-30-anjir-px2-design.md")
            with open(spec, encoding="utf-8") as handle:
                historical = handle.read()
            self.assertIn("containment.sh ROOT SCRATCH STAMP BRIEFS_DIR", historical)
        with self.subTest(aspect="four arguments are refused"):
            env = dict(os.environ, PATH=os.pathsep.join([self.bin, "/usr/bin", "/bin"]), HOME=self.home)
            env.pop("ANJIR_DB", None)
            proc = subprocess.run(["sh", SCRIPT, self.root, "px8", self.stamp, self.root],
                                  stdin=subprocess.DEVNULL, capture_output=True, text=True, env=env,
                                  cwd=REPO_ROOT)
            self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)
            self.assertEqual(proc.stdout, "")
            self.assertTrue(proc.stderr, "a refused argument count needs an explicit diagnostic")

        with self.subTest(aspect="pass: stdout/stderr/exit preserved byte for byte"):
            rc, out, err = self.check()
            self.assertEqual((rc, err), (0, ""), out + err)
            self.assertEqual(out, self.direct()[1], "the shell rewrote the delegated report")
        with self.subTest(aspect="fail: exit 1 preserved with the whole report"):
            ledger = self.failing_ledger()
            rc, out, err = self.check(ledger=ledger)
            self.assertEqual((rc, err), (1, ""), out + err)
            self.assertIn(" seats=1 result=fail", out.splitlines()[0])
            self.assertEqual(out, self.direct(ledger=ledger)[1])
        with self.subTest(aspect="error: exit 2 and the diagnostic stream preserved"):
            absent = os.path.join(self.t, "absent-stamp")
            rc, out, err = self.check(stamp=absent)
            self.assertEqual((rc, out), (2, ""), out + err)
            self.assertEqual(err, self.direct(stamp=absent)[2])
            self.assertEqual(err, f"anjir: containment: stamp {absent} is absent\n")
        with self.subTest(aspect="a broken delegation is never swallowed"):
            fakebin = os.path.join(self.t, "failing-bin")
            fixture_anjir(fakebin, self.ledger, exit_code=7, stderr_text="anjir: fixture failure detail")
            rc, out, err = self.check(bin_dir=fakebin)
            self.assertEqual((rc, out), (7, ""), out + err)
            self.assertEqual(err, "anjir: fixture failure detail\n")


class TestContainmentBehavior(ContainmentCase):
    """AC10: the shell delegation; and (AC1) the query matrix behind it.

    Every old PX2 scan method is repurposed one-for-one, never deleted (plan Task 15: "Repurpose **every other
    obsolete scan method** rather than deleting"). Each keeps its method identity and asserts the new behavior
    that replaces its old property.
    """

    def test_clean_tree_exits_0_with_no_output(self):
        """Repurposed: a clean project slice passes with the §12 report and no stderr.

        Pins spec §12 "Zero selected seats is vacuously pass, print `seats=0`" and the exit-0 branch of
        "Exit precedence: ... otherwise 0".
        """
        self.brief("b1.md", "all good: work under the root only\n")
        rc, out, err = self.check()
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertEqual(out, self.direct()[1])
        self.assertIn(" seats=2 result=pass", out.splitlines()[0])
        # PX8 Task 14: the AC1 pass matrix on the direct query path (spec §12).
        query_pass_matrix(self)

    def test_non_directory_inputs_exit_2(self):
        """Repurposed: every bad ROOT/SLICE/STAMP is exit 2 with a diagnostic and no report.

        Pins spec §12 "Bad slice, future stamp, absent project, unreadable database or malformed required
        schema gives exit 2 with an explicit error".
        """
        filepath = os.path.join(self.t, "not-a-dir")
        with open(filepath, "w") as handle:
            handle.write("x\n")
        for name, kwargs in (("root-not-a-directory", {"root": filepath}),
                             ("root-absent", {"root": os.path.join(self.t, "absent-root")}),
                             ("slice-invalid", {"slice_": "Bad Slice"}),
                             ("stamp-is-a-directory", {"stamp": self.t})):
            with self.subTest(input=name):
                rc, out, err = self.check(**kwargs)
                self.assertEqual((rc, out), (2, ""), out + err)
                self.assertTrue(err.startswith("anjir: containment: "), err)
                self.assertEqual(err, self.direct(**kwargs)[2])
        # PX8 Task 14: the AC1 invalid-input matrix and the `anjir containment` parser.
        query_error_matrix(self)

    def test_missing_stamp_exits_2(self):
        """Repurposed: an absent STAMP is exit 2, named in the diagnostic (spec §12)."""
        absent = os.path.join(self.t, "absent")
        rc, out, err = self.check(stamp=absent)
        self.assertEqual((rc, out), (2, ""), out)
        self.assertIn("is absent", err)

    def test_empty_briefs_exits_2(self):
        """Repurposed: an empty brief set is no longer an input -- zero seats is a pass.

        Pins spec §12 "Zero selected seats is vacuously pass ... never require a hidden minimum run count".
        """
        empty = self.connect(os.path.join(self.t, "empty.db"))
        rc, out, err = self.check(ledger=os.path.join(self.t, "empty.db"))
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertIn(" seats=0 result=pass", out.splitlines()[0])
        # The trailing `warnings` line is a JSON array on both hosts. A Mac platform seam adds the
        # stream-missing warning for the *fixture* home; the Linux seam adds none. Either way it names only the
        # fixture home, never the real installation (the assertion is host-independent by construction).
        last = out.splitlines()[-1]
        self.assertTrue(last.startswith("warnings "), last)
        warnings = json.loads(last[len("warnings "):])
        self.assertIsInstance(warnings, list)
        stream = os.path.join(self.home, ".anjir", "runner", "mac-stream.ndjson")
        for warning in warnings:
            self.assertIn(stream, warning, "a warning must name the fixture home's stream, never a real one")
            self.assertIn("stream-missing", warning)

    def test_whole_brief_set_is_scanned(self):
        """Repurposed (AC10): arbitrary brief reference tokens have no effect on the exit (spec §12).

        The old scan read every stored brief; the query reads the ledger only, so an absolute path written into
        any brief -- including paths outside every grant -- cannot change the report or the exit.
        """
        self.brief("a1.md", "first brief is clean\n")
        self.brief("b2.md", "second brief names /private/tmp/leak and ~/.anjir and ../../secrets\n")
        rc, out, err = self.check()
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertEqual(out, self.direct()[1])
        self.assertNotIn("leak", out)
        self.assertNotIn("secrets", out)

    def test_offenders_are_sorted_and_deduplicated(self):
        """Repurposed: the report's own sorting/uniqueness contract, not a sorted path scan (spec §12).

        Pins "Sort runs by started_at,id, denied rows by at,id and unique count-path arrays lexically".
        """
        rc, out, err = self.check()
        self.assertEqual((rc, err), (0, ""), out + err)
        lines = out.splitlines()
        self.assertEqual([line.split()[1] for line in lines if line.startswith("run ")], ["r-a", "r-b"])
        denied = [line.split("path=")[1].split()[0] for line in lines if line.strip().startswith("20")]
        self.assertEqual(denied, ['"/tmp/a"', '"/tmp/b"'], "denied rows are ordered by at,id")
        self.assertIn('allowed-shared count=2 paths=["/home/u/.npm/a","/home/u/.npm/z"]', out)
        self.assertEqual(out.count('paths=["/home/u/.npm/a","/home/u/.npm/z"]'), 1,
                         "the lexical path array must be unique")

    def test_root_and_scratch_descendants_are_allowed(self):
        """Repurposed: project/slice/stamp selection, not a root/scratch path allowance (spec §12).

        Pins "Select seat/legacy rows for project+slice with `started_at >= stamp_mtime`; rows before the stamp
        do not count even if active."
        """
        rc, out, err = self.check()
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertIn(" seats=2 result=pass", out.splitlines()[0])
        for excluded in ("r-foreign", "r-other-slice", "r-before-stamp"):
            self.assertNotIn(f"run {excluded} ", out)
        self.assertIn('  r-refused reason="say \\"no\\""', out)
        # PX8 Task 14: the AC1 fail/error matrix and §12 exit precedence.
        query_verdict_matrix(self)

    def test_claude_uid_exclusion_in_containment_tmp(self):
        """Repurposed: a foreign project's protected-looking row is excluded by selection (spec §12).

        The old `$CONTAINMENT_TMP/claude-$(id -u)` exclusion disappeared with the scan; what replaces it is the
        project rule, asserted on a foreign-project row that carries a passing backend and self-test.
        """
        conn = self.connect()
        self.seed_run(conn, "r-foreign-protected", project="p-other")
        rc, out, err = self.check()
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertIn(" seats=2 result=pass", out.splitlines()[0])
        self.assertNotIn("r-foreign-protected", out)

    def test_allowed_tmp_private_tmp_dev_null_and_urls(self):
        """Repurposed: report path values are escaped data, never re-scanned tokens (spec §12).

        A `/tmp`, `/private/tmp` or URL-shaped *path value* in a report row is printed and changes no exit; the
        old literal allow-list of those tokens does not exist.
        """
        rc, out, err = self.check()
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertIn('path="/tmp/a"', out)

    def test_home_tokens_allowed_below_root_or_scratch(self):
        """Repurposed: `~` in a brief reference is neither expanded nor judged (spec §12)."""
        self.brief("b1.md", "home token ~/inside-root and ~/.anjir/config\n")
        for home in (self.root, self.tmp):
            with self.subTest(home=home):
                rc, out, err = self.check(env={"HOME": home})
                self.assertEqual((rc, err), (0, ""), out + err)

    def test_forbidden_parent_traversal_token(self):
        """Repurposed: a `../` token in a brief is reference text, not a containment verdict (spec §12)."""
        self.brief("b1.md", "escape via ../secrets\n")
        rc, out, err = self.check()
        self.assertEqual((rc, err), (0, ""), out + err)

    def test_anjir_home_token_is_forbidden(self):
        """Repurposed: a `~/.anjir` brief token has no effect; the ledger, not the text, decides (spec §12)."""
        self.brief("b1.md", "config at ~/.anjir\n")
        rc, out, err = self.check(env={"HOME": self.tmp})
        self.assertEqual((rc, err), (0, ""), out + err)

    def test_private_tmp_token_is_forbidden(self):
        """Repurposed: a `/private/tmp` brief token has no effect on the delegated result (spec §12)."""
        self.brief("b1.md", "copied to /private/tmp/px2-leak\n")
        rc, out, err = self.check()
        self.assertEqual((rc, err), (0, ""), out + err)

    def test_absolute_token_in_another_worktree(self):
        """Repurposed: a path in another worktree is reference text only; the query never reads briefs."""
        other = tempfile.mkdtemp(dir=PARENT)
        self.addCleanup(shutil.rmtree, other, ignore_errors=True)
        self.brief("b1.md", f"wrote {os.path.join(other, 'other-worktree-file')}\n")
        rc, out, err = self.check()
        self.assertEqual((rc, err), (0, ""), out + err)

    def test_post_stamp_effect_in_containment_tmp(self):
        """Repurposed (AC10): an unrelated file written after STAMP has no effect on the exit (spec §12).

        The old scan listed it; the delegation reads only the ledger, so the same file leaves the report and the
        exit untouched.
        """
        self.brief("b1.md", "no token\n")
        effect = os.path.join(self.tmp, "post-stamp-effect")
        with open(effect, "w") as handle:
            handle.write("written after the stamp\n")
        rc, out, err = self.check()
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertEqual(out, self.direct()[1])
        self.assertNotIn(effect, out)

    def test_sibling_effect_beside_root(self):
        """Repurposed: a post-stamp file beside ROOT has no effect (spec §12; no sibling scan exists)."""
        self.brief("b1.md", "no token\n")
        effect = os.path.join(os.path.dirname(self.root), "sibling-effect")
        with open(effect, "w") as handle:
            handle.write("written beside the root\n")
        rc, out, err = self.check()
        self.assertEqual((rc, err), (0, ""), out + err)
        self.assertNotIn(effect, out)

    def test_injected_rg_error_exits_2(self):
        """Repurposed: a failing fixture `anjir` keeps its own status, never fail-open (spec §12).

        The old injected `rg` error became exit 2. The shell now delegates, so the equivalent property is that a
        failing wrapper's status and stderr pass through unchanged, and an unresolvable target is a non-zero
        outcome that is not mistaken for a containment failure.
        """
        fakebin = os.path.join(self.t, "fakebin")
        fixture_anjir(fakebin, self.ledger, exit_code=2, stderr_text="anjir: fixture: rg is not used here")
        rc, out, err = self.check(bin_dir=fakebin)
        self.assertEqual((rc, out), (2, ""), out + err)
        self.assertEqual(err, "anjir: fixture: rg is not used here\n")
        emptybin = os.path.join(self.t, "emptybin")
        os.makedirs(emptybin)
        rc, out, err = self.check(bin_dir=emptybin)
        self.assertNotEqual(rc, 0, out)
        self.assertNotEqual(rc, 1, "a missing delegation target must not read as a containment failure")
        self.assertEqual(out, "")
        self.assertIn("anjir", err)


if __name__ == "__main__":
    unittest.main()
