"""PF Task 2 (spec R4, AC4, AC5): P1 temporary-root inspection and bounded literal brief text.

Fixtures are built by `pf_helpers` under this test's own temporary directory (outside every git worktree),
with isolated Git config, `DEVNULL` stdin and a timeout. Access errors are mocked so the unwritable and
non-searchable cases are meaningful under root too. These are callable adapters only: no launcher consults
them until Task 6.
"""
import datetime, os, pathlib, subprocess
from decimal import Decimal
from unittest import mock

import support  # noqa: F401  shared test isolation and the facade guard
import anjirlib.core.preflight as preflight
import pf_helpers
from support import Base

EXEMPT = "Temporary files go under the TMPDIR of your environment."

# Task 3: one fixed evaluation clock for every capacity fixture (integral seconds, so ages are exact).
NOW = 1_760_000_000.0
LANE_MODEL = {"claude": "claude-opus-5-5", "codex": "openai/gpt-6.1-sol",
              "kenari": "kenari/deepseek-v4-1-flash", "zai": "zai/glm-5"}
LANE_REQUIRED = {"claude": ["1wk", "5h"], "codex": ["1wk", "5h"], "kenari": ["1mo", "1wk"],
                 "zai": ["1wk", "5h"]}


def _pair(reasons):
    """The (code, message) pairs of a reason tuple, in order."""
    return [(reason.code, reason.message) for reason in reasons]


def _utc(epoch):
    """The strict UTC seconds spelling (`YYYY-MM-DDTHH:MM:SSZ`) of a fixture timestamp."""
    return datetime.datetime.fromtimestamp(epoch, datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def _field(name, value):
    """One shell-quoted `key=value` token; a value needing quoting is quoted, never expanded."""
    text = str(value)
    if text and all(char.isalnum() or char in "._:/+-" for char in text):
        return f"{name}={text}"
    return f'{name}="{text}"'


def _row(lane, window, numeric, *, account="a", now=NOW, age=60, reset=3600, state="ok", source="api",
         extra=""):
    """One contracted reader row; `reset=None` prints `-`, `age=None` prints a `-` read_at."""
    fields = [("lane", lane), ("account", account), ("window", window)] + list(numeric.items())
    fields += [("resets", "-" if reset is None else _utc(now + reset)),
               ("read_at", "-" if age is None else _utc(now - age)),
               ("source", source), ("state", state)]
    return " ".join(_field(name, value) for name, value in fields) + extra


def _pct(window, used="40", *, lane="claude", **kw):
    return _row(lane, window, {"used_pct": used}, **kw)


def _rp(window, remaining="500", **kw):
    kw.setdefault("account", "-")
    return _row("kenari", window, {"remaining_rp": remaining}, **kw)


def _zai(window, used="3", limit="10", **kw):
    kw.setdefault("account", "-")
    return _row("zai", window, {"used": used, "limit": limit}, **kw)


def _windows(kind, lane="", **kw):
    """A passing output covering one lane's required windows (non-Claude lanes are account `-`)."""
    if kind == "pct":
        kw.setdefault("account", "a" if lane == "claude" else "-")
        rows = [_pct(window, lane=lane, **kw) for window in ("5h", "1wk")]
    elif kind == "rp":
        kw.setdefault("account", "-")
        rows = [_rp(window, **kw) for window in ("1wk", "1mo")]
    else:
        kw.setdefault("account", "-")
        rows = [_zai(window, **kw) for window in ("5h", "1wk")]
    return "\n".join(rows) + "\n"


def _capacity(output, *, lane="claude", account="a", estimate="10pct", now=NOW, returncode=0, error=None):
    """Drive the pure P2 decision with a raw reader result."""
    raw = preflight.CapacityRead(returncode, output, error)
    return preflight.capacity_check(raw, now=now, lane=lane, account=account,
                                    estimate=preflight.parse_estimate(estimate))


class PreflightTest(Base):
    """P1: the directory/root decision and the literal brief-text policy."""

    def _fixtures(self):
        root = self.tmp.name
        fixtures = {}
        ext = os.path.join(root, "ext")
        os.makedirs(ext)
        fixtures["ext"] = ext
        repo = pf_helpers.git_fixture(root)
        fixtures["repo"] = repo
        inner = os.path.join(repo, "inner")
        os.makedirs(inner)
        fixtures["inner"] = inner
        wt = os.path.join(root, "wt")
        pf_helpers.git(repo, "worktree", "add", "-q", wt, "-b", "side")
        fixtures["wt"] = wt
        plain = os.path.join(root, "plain.txt")
        with open(plain, "w") as handle:
            handle.write("not a directory\n")
        fixtures["file"] = plain
        fixtures["link_out"] = os.path.join(root, "link-out")
        os.symlink(ext, fixtures["link_out"])
        fixtures["link_in"] = os.path.join(root, "link-in")
        os.symlink(inner, fixtures["link_in"])
        fixtures["missing_ext"] = os.path.join(ext, "missing", "child")
        fixtures["missing_in"] = os.path.join(repo, "tmp", "child")
        sub = os.path.join(ext, "sub")
        os.makedirs(sub)
        fixtures["ext_sub"] = sub
        return fixtures

    def _home_fixture(self, fixtures):
        """A child HOME with both Claude account directories, a custom one, a plain file and a symlink."""
        home = os.path.join(self.tmp.name, "home")
        for name in (".claude", ".claude-b", ".claude-c"):
            os.makedirs(os.path.join(home, name), exist_ok=True)
        with open(os.path.join(home, "plain.txt"), "w") as handle:
            handle.write("not a directory\n")
        os.symlink(os.path.join(home, ".claude-b"), os.path.join(home, "link-b"))
        fixtures.update(home=home, link_b=os.path.join(home, "link-b"),
                        file=os.path.join(home, "plain.txt"))
        return fixtures

    def _env(self, fixtures, **extra):
        env = {"PATH": os.environ.get("PATH", ""), "TMPDIR": fixtures["ext"]}
        env.update(extra)
        return env

    def test_p1_directory_matrix(self):
        """AC4: every root case, the discovery-override neutralization and the no-creation/no-assignment rules."""
        fx = self._fixtures()
        real = os.path.realpath
        tmpdir_message = "P1: TMPDIR {} is not an absolute writable directory"
        cases = [
            ("unset", None, {}, [("tmpdir", tmpdir_message.format("<unset>"))], None),
            ("empty", "", {}, [("tmpdir", tmpdir_message.format("<empty>"))], None),
            ("relative", "tmp/child", {}, [("tmpdir", tmpdir_message.format("tmp/child"))], None),
            ("dot relative", ".", {}, [("tmpdir", tmpdir_message.format("."))], None),
            ("missing external child", fx["missing_ext"], {},
             [("tmpdir", tmpdir_message.format(fx["missing_ext"]))], None),
            ("missing in-tree child", fx["missing_in"], {},
             [("tmpdir", tmpdir_message.format(fx["missing_in"])),
              ("git-tree", f"P1: TMPDIR {real(fx['missing_in'])} is inside a git tree")], None),
            ("regular file", fx["file"], {}, [("tmpdir", tmpdir_message.format(fx["file"]))], None),
            ("external valid root", fx["ext"], {}, [], real(fx["ext"])),
            ("external child directory", fx["ext_sub"], {}, [], real(fx["ext_sub"])),
            ("in-tree root", fx["inner"], {},
             [("git-tree", f"P1: TMPDIR {real(fx['inner'])} is inside a git tree")], None),
            ("repository root itself", fx["repo"], {},
             [("git-tree", f"P1: TMPDIR {real(fx['repo'])} is inside a git tree")], None),
            ("linked worktree", fx["wt"], {},
             [("git-tree", f"P1: TMPDIR {real(fx['wt'])} is inside a git tree")], None),
            ("symlink into a git tree", fx["link_in"], {},
             [("git-tree", f"P1: TMPDIR {real(fx['link_in'])} is inside a git tree")], None),
            ("symlink to an external root", fx["link_out"], {}, [], real(fx["ext"])),
            ("trailing separator on an external root", fx["ext"] + os.sep, {}, [], real(fx["ext"])),
            ("inherited git ceiling does not hide an in-tree root", fx["inner"],
             {"GIT_CEILING_DIRECTORIES": fx["repo"]},
             [("git-tree", f"P1: TMPDIR {real(fx['inner'])} is inside a git tree")], None),
            ("inherited ceiling on a repository root", fx["repo"], {"GIT_CEILING_DIRECTORIES": fx["repo"]},
             [("git-tree", f"P1: TMPDIR {real(fx['repo'])} is inside a git tree")], None),
            ("inherited discovery override does not admit an external root", fx["ext"],
             {"GIT_DIR": os.path.join(fx["repo"], ".git"), "GIT_WORK_TREE": fx["repo"]}, [], real(fx["ext"])),
            ("inherited GIT_DIR alone does not admit an external root", fx["ext"],
             {"GIT_DIR": os.path.join(fx["repo"], ".git")}, [], real(fx["ext"])),
            ("inherited common dir and discovery switch", fx["ext"],
             {"GIT_COMMON_DIR": os.path.join(fx["repo"], ".git"), "GIT_DISCOVERY_ACROSS_FILESYSTEM": "1",
              "GIT_INDEX_FILE": os.path.join(fx["repo"], ".git", "index")}, [], real(fx["ext"])),
            ("inherited config redirection cannot admit an in-tree root", fx["inner"],
             {"GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_SYSTEM": os.devnull},
             [("git-tree", f"P1: TMPDIR {real(fx['inner'])} is inside a git tree")], None),
        ]
        for name, value, extra, want, want_path in cases:
            with self.subTest(case=name):
                env = self._env(fx, **extra)
                before_env, before_os = dict(env), dict(os.environ)
                path, reasons = preflight.inspect_external_directory(value, env=env)
                self.assertEqual(_pair(reasons), want)
                self.assertEqual(path, want_path)
                self.assertIsInstance(reasons, tuple)
                self.assertEqual(env, before_env, "the child environment is never edited")
                self.assertEqual(dict(os.environ), before_os, "the process environment is never edited")
                if want_path is None:
                    self.assertIsNone(path)
        with self.subTest(case="no root is created and none is assigned"):
            self.assertFalse(os.path.exists(fx["missing_ext"]))
            self.assertFalse(os.path.exists(fx["missing_in"]))
            env = {"PATH": os.environ.get("PATH", "")}
            path, reasons = preflight.inspect_external_directory(fx["ext"], env=env)
            self.assertEqual((path, reasons), (real(fx["ext"]), ()))
            self.assertNotIn("TMPDIR", env, "PF never assigns a TMPDIR")
        with self.subTest(case="unwritable directory refuses"):
            with mock.patch("os.access", side_effect=lambda path, mode: mode != os.W_OK):
                path, reasons = preflight.inspect_external_directory(fx["ext"], env=self._env(fx))
            self.assertEqual(_pair(reasons), [("tmpdir", tmpdir_message.format(fx["ext"]))])
            self.assertIsNone(path)
        with self.subTest(case="non-searchable directory refuses"):
            with mock.patch("os.access", side_effect=lambda path, mode: mode != os.X_OK):
                path, reasons = preflight.inspect_external_directory(fx["ext"], env=self._env(fx))
            self.assertEqual(_pair(reasons), [("tmpdir", tmpdir_message.format(fx["ext"]))])
            self.assertIsNone(path)
        with self.subTest(case="search access is required separately from write access"):
            calls = []

            def access(path, mode):
                calls.append(mode)
                return True

            with mock.patch("os.access", side_effect=access):
                path, reasons = preflight.inspect_external_directory(fx["ext"], env=self._env(fx))
            self.assertEqual((path, reasons), (real(fx["ext"]), ()))
            self.assertEqual(sorted(calls), sorted([os.W_OK, os.X_OK]))
        with self.subTest(case="discovery env, argv, stdin and timeout"):
            fake = subprocess.CompletedProcess([], 128, "", "fatal: not a git repository (or any parent)\n")
            env = self._env(fx, GIT_DIR="/elsewhere/.git", GIT_WORK_TREE="/elsewhere",
                            GIT_CEILING_DIRECTORIES="/ceiling", GIT_COMMON_DIR="/elsewhere/.git",
                            GIT_DISCOVERY_ACROSS_FILESYSTEM="1", GIT_INDEX_FILE="/elsewhere/index",
                            GIT_CONFIG_GLOBAL="/live/global.cfg")
            with mock.patch.object(preflight.subprocess, "run", return_value=fake) as run:
                path, reasons = preflight.inspect_external_directory(fx["ext"], env=env)
            self.assertEqual((path, reasons), (real(fx["ext"]), ()))
            argv, kwargs = run.call_args
            self.assertEqual(argv[0], ["git", "-C", real(fx["ext"]), "rev-parse", "--show-toplevel"])
            self.assertEqual(kwargs["stdin"], subprocess.DEVNULL)
            self.assertEqual(kwargs["timeout"], 10)
            git_env = kwargs["env"]
            self.assertEqual({name: value for name, value in git_env.items() if name.upper().startswith("GIT_")},
                             {"GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_SYSTEM": os.devnull,
                              "GIT_CONFIG_NOSYSTEM": "1"})
            self.assertEqual(git_env["PATH"], env["PATH"])
        with self.subTest(case="git executable failure fails closed"):
            with mock.patch.object(preflight.subprocess, "run", side_effect=FileNotFoundError("no git")):
                path, reasons = preflight.inspect_external_directory(fx["ext"], env=self._env(fx))
            self.assertIsNone(path)
            self.assertEqual([code for code, _ in _pair(reasons)], ["inspection"])
            self.assertTrue(reasons[0].message.startswith(f"P1: cannot inspect TMPDIR {real(fx['ext'])}: "))
            self.assertIn("no git", reasons[0].message)
        with self.subTest(case="permission error during discovery fails closed"):
            fake = subprocess.CompletedProcess([], 128, "",
                                              "fatal: cannot change to '/x': Permission denied\n")
            with mock.patch.object(preflight.subprocess, "run", return_value=fake):
                path, reasons = preflight.inspect_external_directory(fx["ext"], env=self._env(fx))
            self.assertIsNone(path)
            self.assertEqual([code for code, _ in _pair(reasons)], ["inspection"])
            self.assertIn("Permission denied", reasons[0].message)
        with self.subTest(case="a bare repository is an inspection error, not 'not a repository'"):
            fake = subprocess.CompletedProcess([], 128, "", "fatal: this operation must be run in a work tree\n")
            with mock.patch.object(preflight.subprocess, "run", return_value=fake):
                path, reasons = preflight.inspect_external_directory(fx["ext"], env=self._env(fx))
            self.assertIsNone(path)
            self.assertEqual([code for code, _ in _pair(reasons)], ["inspection"])
        with self.subTest(case="discovery timeout fails closed"):
            with mock.patch.object(preflight.subprocess, "run",
                                   side_effect=subprocess.TimeoutExpired("git", 10)):
                path, reasons = preflight.inspect_external_directory(fx["ext"], env=self._env(fx))
            self.assertIsNone(path)
            self.assertEqual([code for code, _ in _pair(reasons)], ["inspection"])
        with self.subTest(case="a missing path reports its nearest parent's tree as a diagnostic"):
            fake = subprocess.CompletedProcess([], 0, fx["repo"] + "\n", "")
            with mock.patch.object(preflight.subprocess, "run", return_value=fake) as run:
                path, reasons = preflight.inspect_external_directory(fx["missing_in"], env=self._env(fx))
            self.assertIsNone(path)
            self.assertEqual([code for code, _ in _pair(reasons)], ["tmpdir", "git-tree"])
            self.assertEqual(run.call_args[0][0], ["git", "-C", fx["repo"], "rev-parse", "--show-toplevel"])
        with self.subTest(case="P1 states: directory first, then text"):
            pass_clean = preflight.p1_check(fx["ext"], b"clean brief\n", env=self._env(fx))
            self.assertEqual((pass_clean.id, pass_clean.state, pass_clean.reasons), ("P1", "pass", ()))
            self.assertIsInstance(pass_clean.reasons, tuple)
            empty = preflight.p1_check(fx["ext"], b"", env=self._env(fx))
            self.assertEqual((empty.state, empty.reasons), ("pass", ()))
            no_text = preflight.p1_check(fx["ext"], None, env=self._env(fx))
            self.assertEqual((no_text.state, no_text.reasons), ("not_evaluated", ()))
            bad_text = preflight.p1_check(fx["ext"], b"TMPDIR\n", env=self._env(fx))
            self.assertEqual((bad_text.state, _pair(bad_text.reasons)),
                             ("fail", [("brief-token", "P1: brief line 1 contains forbidden token TMPDIR")]))
            bad_dir = preflight.p1_check(None, b"clean brief\n", env=self._env(fx))
            self.assertEqual((bad_dir.state, _pair(bad_dir.reasons)),
                             ("fail", [("tmpdir", tmpdir_message.format("<unset>"))]))
            bad_dir_no_text = preflight.p1_check(None, None, env=self._env(fx))
            self.assertEqual((bad_dir_no_text.state, _pair(bad_dir_no_text.reasons)),
                             ("fail", [("tmpdir", tmpdir_message.format("<unset>"))]))
            both = preflight.p1_check(fx["inner"], b"TMPDIR\n", env=self._env(fx))
            self.assertEqual((both.state, _pair(both.reasons)),
                             ("fail", [("git-tree", f"P1: TMPDIR {real(fx['inner'])} is inside a git tree"),
                                       ("brief-token", "P1: brief line 1 contains forbidden token TMPDIR")]))
            self.assertEqual(both.as_dict(),
                             {"id": "P1", "state": "fail", "reasons": [
                                 {"code": "git-tree",
                                  "message": f"P1: TMPDIR {real(fx['inner'])} is inside a git tree"},
                                 {"code": "brief-token",
                                  "message": "P1: brief line 1 contains forbidden token TMPDIR"}]})
        with self.subTest(case="one_line escapes every control character"):
            self.assertEqual(preflight.one_line("a\nb\rc\x00d\x07e\tf"), "a\\nb\\rc\\x00d\\x07e\\tf")
            self.assertEqual(preflight.one_line("plain text"), "plain text")
            self.assertEqual(preflight.one_line(12), "12")
            self.assertNotIn("\n", preflight.one_line("x\ny"))

    def test_p1_literal_brief_matrix(self):
        """AC5: the four tokens, the seven reference phrases, line endings, encoding and the exact exemption."""
        token = "P1: brief line {} contains forbidden token {}"
        cases = [
            # the four case-sensitive tokens, one per line, canonical spelling reported
            ("TMPDIR token", b"intro\nTMPDIR here\n", [("brief-token", token.format(2, "TMPDIR"))]),
            ("tempfile token", b"tempfile.mkstemp()\n", [("brief-token", token.format(1, "tempfile"))]),
            ("mkdtemp token", b"  mkdtemp()\n", [("brief-token", token.format(1, "mkdtemp"))]),
            ("dir= token", b"use dir=/scratch\n", [("brief-token", token.format(1, "dir="))]),
            # case sensitivity of the temporary-root tokens
            ("lower-case tmpdir is allowed", b"tmpdir and Tempfile and MKDTEMP and DIR=\n", []),
            # first token in the listed order wins, one per category per line
            ("first token in listed order", b"dir= and TMPDIR and tempfile\n",
             [("brief-token", token.format(1, "TMPDIR"))]),
            ("only one token reason per line", b"TMPDIR tempfile mkdtemp dir=\n",
             [("brief-token", token.format(1, "TMPDIR"))]),
            # the seven case-insensitive reference phrases, canonical lower-case spelling
            ("still apply", b"STILL APPLY\n", [("brief-reference", token.format(1, "still apply"))]),
            ("still holds", b"Still Holds\n", [("brief-reference", token.format(1, "still holds"))]),
            ("except where", b"except WHERE\n", [("brief-reference", token.format(1, "except where"))]),
            ("as in brief", b"As In Brief\n", [("brief-reference", token.format(1, "as in brief"))]),
            ("same as round", b"same as ROUND\n", [("brief-reference", token.format(1, "same as round"))]),
            ("same limits as round", b"SAME LIMITS AS ROUND\n",
             [("brief-reference", token.format(1, "same limits as round"))]),
            ("unchanged from brief", b"unchanged from BRIEF\n",
             [("brief-reference", token.format(1, "unchanged from brief"))]),
            ("one reference reason per line", b"still apply still holds except where\n",
             [("brief-reference", token.format(1, "still apply"))]),
            # token before reference on the same line, whatever the textual order
            ("token then reference", b"TMPDIR still apply\n",
             [("brief-token", token.format(1, "TMPDIR")),
              ("brief-reference", token.format(1, "still apply"))]),
            ("reference text first, token reason still first", b"still apply TMPDIR\n",
             [("brief-token", token.format(1, "TMPDIR")),
              ("brief-reference", token.format(1, "still apply"))]),
            # negations and code blocks are not exempt
            ("negation is not exempt", b"Never use TMPDIR.\n", [("brief-token", token.format(1, "TMPDIR"))]),
            ("code block is not exempt", b"```\nTMPDIR\n```\n", [("brief-token", token.format(2, "TMPDIR"))]),
            ("quoted evidence is not exempt", b"> TMPDIR is forbidden\n",
             [("brief-token", token.format(1, "TMPDIR"))]),
            # the single exact exemption line, allowed but not required
            ("exact exemption line", (EXEMPT + "\n").encode(),
             []),
            ("exemption line without a trailing newline", EXEMPT.encode(), []),
            ("exemption line with CRLF", (EXEMPT + "\r\n").encode(), []),
            # A terminal CR is a CRLF ending only when a consumed LF followed it; a standalone CR at EOF is
            # line content, so the exact sentence no longer matches (spec §2.1 R4; QA round 1 finding 1).
            ("the exact sentence followed by a standalone CR at EOF refuses", (EXEMPT + "\r").encode(),
             [("brief-token", token.format(1, "TMPDIR"))]),
            ("a standalone CR inside a non-final segment refuses", (EXEMPT + "\r" + "x" + "\n").encode(),
             [("brief-token", token.format(1, "TMPDIR"))]),
            ("a non-exact exemption line still carries the token reason", (EXEMPT + " still apply\n").encode(),
             [("brief-token", token.format(1, "TMPDIR")),
              ("brief-reference", token.format(1, "still apply"))]),
            ("leading space invalidates the exemption", (" " + EXEMPT + "\n").encode(),
             [("brief-token", token.format(1, "TMPDIR"))]),
            ("trailing space invalidates the exemption", (EXEMPT + " \n").encode(),
             [("brief-token", token.format(1, "TMPDIR"))]),
            ("markdown prefix invalidates the exemption", ("- " + EXEMPT + "\n").encode(),
             [("brief-token", token.format(1, "TMPDIR"))]),
            ("case change invalidates the exemption", (EXEMPT.replace("Temporary", "temporary") + "\n").encode(),
             [("brief-token", token.format(1, "TMPDIR"))]),
            # token-free alternative prose passes; an empty readable brief passes
            ("token-free prose", b"Keep scratch data in the system scratch area.\n", []),
            ("empty readable brief", b"", []),
            ("blank lines only", b"\n\n\n", []),
            # line counting and endings
            ("LF line numbers", b"a\nb\nTMPDIR\nstill holds\n",
             [("brief-token", token.format(3, "TMPDIR")),
              ("brief-reference", token.format(4, "still holds"))]),
            ("CRLF line numbers", b"a\r\nTMPDIR\r\nb\r\n", [("brief-token", token.format(2, "TMPDIR"))]),
            ("one terminal CR of a CRLF ending is removed", b"a\r\r\nTMPDIR\r\n", [("brief-token", token.format(2, "TMPDIR"))]),
            ("a lone CR is not a line break", b"a\rb TMPDIR", [("brief-token", token.format(1, "TMPDIR"))]),
            ("vertical tab is not a physical line break", b"a\x0bTMPDIR",
             [("brief-token", token.format(1, "TMPDIR"))]),
            ("form feed is not a physical line break", b"a\x0cTMPDIR",
             [("brief-token", token.format(1, "TMPDIR"))]),
            ("unicode line separator is not a physical line break", "a\u2028TMPDIR".encode(),
             [("brief-token", token.format(1, "TMPDIR"))]),
            ("unicode next line is not a physical line break", "a\u0085TMPDIR".encode(),
             [("brief-token", token.format(1, "TMPDIR"))]),
            # encoding is its own code, never input
            ("invalid UTF-8", b"\xff\xfe TMPDIR\n", [("encoding", "P1: brief is not UTF-8")]),
            ("invalid UTF-8 alone", b"clean\n\xff\n", [("encoding", "P1: brief is not UTF-8")]),
        ]
        for name, data, want in cases:
            with self.subTest(case=name):
                reasons = preflight.lint_brief(data)
                self.assertEqual(_pair(reasons), want)
                self.assertIsInstance(reasons, tuple)
                for _code, message in _pair(reasons):
                    self.assertNotIn("\n", message)
                    self.assertNotIn("\r", message)
        with self.subTest(case="the policy tables are the documented order"):
            self.assertEqual(preflight.TEMP_TOKENS, ("TMPDIR", "tempfile", "mkdtemp", "dir="))
            self.assertEqual(preflight.REFERENCE_PHRASES,
                             ("still apply", "still holds", "except where", "as in brief", "same as round",
                              "same limits as round", "unchanged from brief"))
            self.assertEqual(preflight.EXEMPT_TMPDIR_LINE, EXEMPT)

    # ---------------------------------------------------------------------------------------------------
    # Task 3 (spec R2/R5/R6, AC6, AC7): the contracted capacity reader, account binding and exact fit.
    # ---------------------------------------------------------------------------------------------------

    def _estimate_cases(self):
        """(text, value, unit) for the accepted grammar, then every rejected spelling."""
        accepted = [("0pct", Decimal("0"), "pct"), ("95pct", Decimal("95"), "pct"),
                    ("12.5pct", Decimal("12.5"), "pct"), ("100pct", Decimal("100"), "pct"),
                    ("0rp", Decimal(0), "rp"), ("250rp", Decimal(250), "rp")]
        rejected = ["", "pct", "rp", "-5pct", "+5pct", "1e3pct", "1E3pct", "100.01pct", "101pct",
                    "12.345pct", ".5pct", "5.pct", "1 0pct", "10 pct", "10PCT", "10Rp", "1.5rp",
                    "-1rp", "1e3rp", "rp10", "10", " 10pct", "10pct ", "NaNpct", "Infinitypct",
                    "10%%pct", "١٠pct"]
        return accepted, rejected

    def _account_cases(self, fx):
        """(child env, expected account, expected CLAUDE_CONFIG_DIR in the capacity env, expected env change)."""
        home = fx["home"]
        return [
            ("unset", {}, "a", None, None),
            ("empty override", {"CLAUDE_CONFIG_DIR": ""}, "a", None, None),
            ("default .claude", {"CLAUDE_CONFIG_DIR": os.path.join(home, ".claude")}, "a", None, None),
            ("default .claude with a trailing separator",
             {"CLAUDE_CONFIG_DIR": os.path.join(home, ".claude") + os.sep}, "a", None, None),
            ("account b", {"CLAUDE_CONFIG_DIR": os.path.join(home, ".claude-b")}, "b",
             os.path.join(home, ".claude-b"), None),
            ("account b through a symlink", {"CLAUDE_CONFIG_DIR": fx["link_b"]}, "b",
             os.path.realpath(os.path.join(home, ".claude-b")), None),
            ("account b with a trailing separator", {"CLAUDE_CONFIG_DIR": os.path.join(home, ".claude-b") + os.sep},
             "b", os.path.join(home, ".claude-b"), None),
            ("custom directory", {"CLAUDE_CONFIG_DIR": os.path.join(home, ".claude-c")}, None, None, "account"),
            ("missing directory", {"CLAUDE_CONFIG_DIR": os.path.join(home, "missing")}, None, None, "account"),
            ("regular file", {"CLAUDE_CONFIG_DIR": fx["file"]}, None, None, "account"),
            ("relative directory", {"CLAUDE_CONFIG_DIR": ".claude-b"}, None, None, "account"),
        ]

    def test_p2_contract_parser(self):
        """AC6: lanes and aliases, accounts, required/extra windows, framing, reader failures and the adapter."""
        # --- the estimate grammar (R2) -------------------------------------------------------------------
        accepted, rejected = self._estimate_cases()
        for text, value, unit in accepted:
            with self.subTest(case="estimate accepted", text=text):
                estimate = preflight.parse_estimate(text)
                self.assertEqual((estimate.value, estimate.unit), (value, unit))
                self.assertIsInstance(estimate.value, Decimal)
                self.assertEqual((estimate.value, estimate.unit), (preflight.Estimate(value, unit).value,
                                                                   preflight.Estimate(value, unit).unit))
        for text in rejected:
            with self.subTest(case="estimate rejected", text=text):
                with self.assertRaises(ValueError):
                    preflight.parse_estimate(text)

        # --- lane resolution (R5): prefix only, canonical lane, no bare alias or fallback ------------------
        lane_cases = [
            ("claude-opus-5-5", "claude", "a"),
            ("claude-haiku-4-5", "claude", "a"),
            ("openai/gpt-6.1-sol", "codex", "-"),
            ("kenari/deepseek-v4-1-flash", "kenari", "-"),
            ("zai/glm-5", "zai", "-"),
        ]
        # cr-2 finding 3: Claude now resolves the child HOME first, so the lane fixtures use a real directory.
        # A non-Claude lane still ignores HOME entirely (see the invalid-HOME case below).
        lane_home = os.path.join(self.tmp.name, "lane-home")
        os.makedirs(lane_home, exist_ok=True)
        for model, lane, account in lane_cases:
            with self.subTest(case="lane", model=model):
                got_lane, got_account, env, reasons = preflight.resolve_lane_account(
                    model, {"HOME": lane_home}, "/tmp")
                self.assertEqual((got_lane, got_account, reasons), (lane, account, ()))
                self.assertEqual(env, {"HOME": lane_home})
        for model in ("gpt-6.1-sol", "opus-5-5", "", "auto", "anthropic/claude-opus-5-5", "OPENAI/gpt-6.1-sol",
                      " claude-opus-5-5", "claude", "claudeopus-5-5", "Claude-opus-5-5", "openai", "kenari",
                      "zai"):
            with self.subTest(case="unknown lane", model=model):
                lane, account, env, reasons = preflight.resolve_lane_account(model, {"HOME": "/h"}, "/tmp")
                self.assertEqual((lane, account), (None, None))
                self.assertEqual(_pair(reasons), [("lane", f"P2: no quota lane for model {preflight.one_line(model)}")])
                self.assertEqual(env, {"HOME": "/h"}, "no fallback environment is invented")

        # --- Claude account binding (R5): a / b only, from the actual child HOME ---------------------------
        fx = self._fixtures()
        self._home_fixture(fx)
        for name, child_env, want_account, want_config, want_code in self._account_cases(fx):
            with self.subTest(case="account", detail=name):
                env = dict(child_env, HOME=fx["home"], CLAUDE_CONFIG_DIR_ORIG="kept")
                del env["CLAUDE_CONFIG_DIR_ORIG"]
                before = dict(env)
                lane, account, out, reasons = preflight.resolve_lane_account("claude-opus-5-5", env, fx["ext"])
                self.assertEqual(env, before, "the caller's child environment is never edited")
                self.assertEqual(lane, "claude" if want_account else None)
                self.assertEqual(account, want_account)
                if want_account is None:
                    self.assertEqual([code for code, _ in _pair(reasons)], [want_code])
                    self.assertTrue(reasons[0].message.startswith("P2: unsupported Claude account directory "))
                    self.assertEqual(out, env, "a refused account yields no normalized environment")
                elif want_account == "a":
                    self.assertEqual(reasons, ())
                    self.assertNotIn("CLAUDE_CONFIG_DIR", out, "account a removes the variable entirely")
                else:
                    self.assertEqual(reasons, ())
                    self.assertEqual(out["CLAUDE_CONFIG_DIR"], want_config)
        with self.subTest(case="an unresolvable child HOME fails closed before either account branch"):
            # cr-2 finding 3: HOME is resolved first, for an unset, cleared and explicitly default config-dir
            # alike. No account is selected and no fallback (harness/reader default home) is invented.
            for config in (None, "", os.path.join(fx["home"], ".claude")):
                for name, home in (("unset", None), ("empty", ""), ("relative", "relative-home"),
                                   ("missing directory", os.path.join(fx["home"], "gone-home")),
                                   ("regular file", fx["file"])):
                    env = {} if home is None else {"HOME": home}
                    if config is not None:
                        env["CLAUDE_CONFIG_DIR"] = config
                    before = dict(env)
                    lane, account, out, reasons = preflight.resolve_lane_account("claude-opus-5-5", env,
                                                                                fx["ext"])
                    with self.subTest(case="invalid HOME", home=name, config=repr(config)):
                        self.assertEqual((lane, account), (None, None))
                        self.assertEqual([code for code, _ in _pair(reasons)], ["account"])
                        shown = {"unset": "<unset>", "empty": "<empty>"}.get(name, home)
                        self.assertEqual(reasons[0].message,
                                         f"P2: cannot resolve Claude child HOME {shown}")
                        # R2 normalizes an empty explicit config-dir before either branch, so that one key is
                        # cleared even on refusal; nothing else is rewritten and no account is selected.
                        expected = {key: value for key, value in before.items()
                                    if not (key == "CLAUDE_CONFIG_DIR" and value == "")}
                        self.assertEqual(out, expected, "a refused HOME yields no normalized account")
            # the process HOME is never a fallback: an explicit empty child HOME refuses even when the
            # recorder's own process HOME is a usable directory
            with mock.patch.dict(os.environ, {"HOME": fx["home"]}):
                lane, account, _out, reasons = preflight.resolve_lane_account(
                    "claude-opus-5-5", {"HOME": ""}, fx["ext"])
            self.assertEqual((lane, account), (None, None))
            self.assertEqual([code for code, _ in _pair(reasons)], ["account"])
        with self.subTest(case="a configured but nonexistent account directory refuses"):
            for name in (".claude", ".claude-b"):
                env = {"HOME": fx["home"], "CLAUDE_CONFIG_DIR": os.path.join(fx["home"], "gone", name)}
                lane, account, out, reasons = preflight.resolve_lane_account("claude-opus-5-5", env, fx["ext"])
                with self.subTest(case="missing account directory", name=name):
                    self.assertEqual((lane, account), (None, None))
                    self.assertEqual([code for code, _ in _pair(reasons)], ["account"])
            # a symlink whose target is absent resolves to the b-shaped path but is still not a directory
            dangling = os.path.join(fx["home"], "dangling")
            os.symlink(os.path.join(fx["home"], ".claude-b"), dangling)   # realpath equals a real dir
            missing_link = os.path.join(fx["home"], "missing-link")
            os.symlink(os.path.join(fx["home"], "no-such-target"), missing_link)
            for config in (missing_link, os.path.join(fx["home"], ".claude-b") + "-missing"):
                env = {"HOME": fx["home"], "CLAUDE_CONFIG_DIR": config}
                lane, account, _out, reasons = preflight.resolve_lane_account("claude-opus-5-5", env, fx["ext"])
                with self.subTest(case="dangling account path", config=config):
                    self.assertEqual((lane, account), (None, None))
                    self.assertEqual([code for code, _ in _pair(reasons)], ["account"])
            # and a *file* at the b-shaped path is not an account directory, even though its resolved name is
            # exactly `<child-HOME>/.claude-b`: the filesystem check refuses rather than trusting the spelling
            file_home = os.path.join(self.tmp.name, "home-file-b")
            os.makedirs(file_home)
            with open(os.path.join(file_home, ".claude-b"), "w") as handle:
                handle.write("not a directory\n")
            env = {"HOME": file_home, "CLAUDE_CONFIG_DIR": os.path.join(file_home, ".claude-b")}
            lane, account, out, reasons = preflight.resolve_lane_account("claude-opus-5-5", env, fx["ext"])
            self.assertEqual((lane, account), (None, None))
            self.assertEqual([code for code, _ in _pair(reasons)], ["account"])
            self.assertEqual(out, env, "a refused account yields no normalized environment")
        with self.subTest(case="an unset config directory still needs a resolvable child HOME (account a)"):
            # Corrected contrary assertion (was: unset config-dir needs no HOME). R5 requires a resolvable child
            # account context for account a as well; `{}` now refuses instead of selecting `a`.
            lane, account, out, reasons = preflight.resolve_lane_account("claude-opus-5-5", {}, fx["ext"])
            self.assertEqual((lane, account, out), (None, None, {}))
            self.assertEqual(_pair(reasons), [("account", "P2: cannot resolve Claude child HOME <unset>")])
            lane, account, out, reasons = preflight.resolve_lane_account(
                "claude-opus-5-5", {"HOME": fx["home"]}, fx["ext"])
            self.assertEqual((lane, account, out, reasons), ("claude", "a", {"HOME": fx["home"]}, ()))
        with self.subTest(case="a non-Claude lane never resolves a Claude HOME"):
            for model, lane in (("openai/gpt-6.1-sol", "codex"), ("kenari/x", "kenari"), ("zai/glm-5", "zai")):
                got = preflight.resolve_lane_account(model, {"HOME": ""}, fx["ext"])
                with self.subTest(case="non-Claude lane", model=model):
                    self.assertEqual((got[0], got[1], got[3]), (lane, "-", ()))

        with self.subTest(case="other lanes ignore a Claude config directory and keep it"):
            env = {"HOME": fx["home"], "CLAUDE_CONFIG_DIR": os.path.join(fx["home"], ".claude-b")}
            for model, lane in (("openai/gpt-6.1-sol", "codex"), ("kenari/x", "kenari"), ("zai/glm-5", "zai")):
                got = preflight.resolve_lane_account(model, env, fx["ext"])
                self.assertEqual((got[0], got[1], got[3]), (lane, "-", ()))
                self.assertEqual(got[2], env, "non-Claude lanes do not rewrite the Claude account")

        # --- the pure parser: all four lanes, alias normalization, required and extra windows --------------
        passing = [
            ("claude a", _windows("pct", "claude"), "claude", "a"),
            ("claude b", _windows("pct", "claude", account="b"), "claude", "b"),
            ("codex", _windows("pct", "codex"), "codex", "-"),
            ("codex via the chatgpt alias", _windows("pct", "chatgpt"), "codex", "-"),
            ("kenari", _windows("rp"), "kenari", "-"),
            ("zai", _windows("zai", used="0", limit="10"), "zai", "-"),
        ]
        for name, output, lane, account in passing:
            with self.subTest(case="passing output", detail=name):
                estimate = "500rp" if lane == "kenari" else "10pct"
                check, windows = _capacity(output, lane=lane, account=account, estimate=estimate)
                self.assertEqual((check.id, check.state, check.reasons), ("P2", "pass", ()))
                self.assertIsInstance(windows, list)
                self.assertEqual(sorted(window["window"] for window in windows), LANE_REQUIRED[lane])
                for window in windows:
                    self.assertEqual(set(window), {"lane", "account", "window", "used_pct", "remaining_rp",
                                                   "resets", "read_at", "source", "state", "unit"})
                    self.assertEqual((window["lane"], window["account"], window["source"], window["state"]),
                                     (lane, account, "api", "ok"))
                    self.assertEqual(window["read_at"], _utc(NOW - 60))
                    self.assertEqual(window["resets"], _utc(NOW + 3600))
        with self.subTest(case="both Claude accounts are read; the unselected one does not govern"):
            both = (_windows("pct", "claude", account="a")
                    + _windows("pct", "claude", account="b", used="99", state="stale", source="rollout"))
            check, windows = _capacity(both, lane="claude", account="a")
            self.assertEqual((check.state, check.reasons), ("pass", ()))
            self.assertEqual({window["account"] for window in windows}, {"a"})
            check_b, windows_b = _capacity(both, lane="claude", account="b")
            self.assertEqual(check_b.state, "fail")
            self.assertEqual([code for code, _ in _pair(check_b.reasons)], ["reading"] * 4)
            self.assertTrue(all("claude/b/" in message for _code, message in _pair(check_b.reasons)))
            self.assertEqual(_pair(check_b.reasons)[:2],
                             [("reading", "P2: claude/b/1wk is not decision-grade: state is stale"),
                              ("reading", "P2: claude/b/1wk is not decision-grade: source is rollout")])
            self.assertEqual({window["account"] for window in windows_b}, {"b"},
                             "a readable failing selection persists its own selected windows")
        with self.subTest(case="a well-framed other-account row alone cannot satisfy the selection"):
            only_b = _windows("pct", "claude", account="b")
            check, windows = _capacity(only_b, lane="claude", account="a")
            self.assertEqual((check.state, windows), ("fail", []))
            self.assertEqual(_pair(check.reasons),
                             [("reading", "P2: claude/a/1wk is not decision-grade: missing required window"),
                              ("reading", "P2: claude/a/5h is not decision-grade: missing required window")])
        with self.subTest(case="extra windows govern, including Z.ai unknown units"):
            extra = _windows("pct", "claude") + _pct("7d", "96")
            check, _windows_out = _capacity(extra, lane="claude", account="a")
            self.assertEqual((check.state, _pair(check.reasons)),
                             ("fail", [("fit", "P2: estimate 10pct does not fit claude/a/7d")]))
            zai_extra = _windows("zai") + _zai("1mo", "9", "10")
            self.assertEqual(_capacity(_windows("zai"), lane="zai", account="-")[0].state, "pass")
            check, windows = _capacity(zai_extra, lane="zai", account="-")
            self.assertEqual((check.state, _pair(check.reasons)),
                             ("fail", [("fit", "P2: estimate 10pct does not fit zai/-/1mo")]))
            self.assertEqual(sorted(window["window"] for window in windows), ["1mo", "1wk", "5h"])
            self.assertEqual([window["unit"] for window in windows if window["window"] == "1mo"], ["pct"],
                             "metadata without an explicit unit falls back to the lane's unit")
            zai_extra_ok = _windows("zai") + _zai("1mo", "1", "10")
            check, windows = _capacity(zai_extra_ok, lane="zai", account="-")
            self.assertEqual(check.state, "pass")
            self.assertEqual(sorted(window["window"] for window in windows), ["1mo", "1wk", "5h"])
        with self.subTest(case="a missing required window refuses in window-name order"):
            check, windows = _capacity(_pct("5h"), lane="claude", account="a")
            self.assertEqual(check.state, "fail")
            self.assertEqual([window["window"] for window in windows], ["5h"],
                             "the readable selected window is still persisted")
            self.assertEqual(_pair(check.reasons),
                             [("reading", "P2: claude/a/1wk is not decision-grade: missing required window")])
            check, _ = _capacity("", lane="claude", account="a")
            self.assertEqual(_pair(check.reasons),
                             [("reading", "P2: claude/a/1wk is not decision-grade: missing required window"),
                              ("reading", "P2: claude/a/5h is not decision-grade: missing required window")])
        with self.subTest(case="duplicate fields, rows and framing refuse"):
            duplicate_key = _pct("5h", used="10", extra=' used_pct=20') + "\n" + _pct("1wk")
            duplicate_row = _pct("5h") + "\n" + _pct("5h") + "\n" + _pct("1wk")
            normalized_duplicate = (_pct("5h") + "\n" + _row("CLAUDE", "5H", {"used_pct": "10"})
                                    + "\n" + _pct("1wk"))
            alias_collision = (_row("codex", "5h", {"used_pct": "10"}, account="-") + "\n"
                               + _row("chatgpt", "5h", {"used_pct": "10"}, account="-"))
            alias_duplicate = _windows("pct", "codex") + _row("chatgpt", "1wk", {"used_pct": "10"}, account="-")
            malformed_unselected = (_windows("pct", "claude", account="a")
                                    + 'lane=claude account=b window=5h "unquoted\n')
            for name, output, lane, account, code in [
                ("duplicate key", duplicate_key, "claude", "a", "reading"),
                ("duplicate row", duplicate_row, "claude", "a", "reading"),
                ("duplicate row through key case", normalized_duplicate, "claude", "a", "reading"),
                ("codex/chatgpt collision", alias_collision, "codex", "-", "reading"),
                ("codex/chatgpt duplicate row", alias_duplicate, "codex", "-", "reading"),
                ("malformed unselected framing", malformed_unselected, "claude", "a", "reading"),
            ]:
                with self.subTest(case="framing", detail=name):
                    check, windows = _capacity(output, lane=lane, account=account)
                    self.assertEqual((check.state, windows), ("fail", []))
                    self.assertEqual([got for got, _ in _pair(check.reasons)], [code])
                    self.assertEqual(check.reasons[0].message, "P2: unreadable capacity")
            for name, output in [
                ("unexpected lane", _windows("pct", "claude") + _row("openai", "5h", {"used_pct": "1"},
                                                                        account="-")),
                ("valid but unexpected lane",
                 _windows("pct", "claude") + _row("zai", "5h", {"used": "1", "limit": "10"})),
                ("unexpected codex lane while reading claude", _windows("pct", "codex")),
                ("bare value", _windows("pct", "claude") + "\nbogus"),
                ("missing required field", _pct("5h").replace(" source=api", "")),
                ("missing state field", _pct("5h").replace(" state=ok", "")),
                ("missing window field", _pct("5h").replace(" window=5h", "")),
                ("missing read_at field", _pct("5h").replace(f" read_at={_utc(NOW - 60)}", "")),
            ]:
                with self.subTest(case="framing", detail=name):
                    check, _ = _capacity(output, lane="claude", account="a")
                    self.assertEqual((check.state, _pair(check.reasons)), ("fail", [("reading", "P2: unreadable capacity")]))
        with self.subTest(case="human-mode producer output is unreadable capacity, never adapted"):
            # Verbatim shapes of scripts/capacity.sh's human sections (that script has no --machine mode here).
            human = {
                "claude": "== Claude (Max/Pro)\n5h used=45% resets=2026-10-18T10:00:00Z\n"
                          "1wk used=12% resets=2026-10-25T10:00:00Z\n",
                "codex": "== ChatGPT (Codex)\n5h used=45% resets=2026-10-18T10:00:00Z plan=pro\n"
                         "week used=12% resets=2026-10-25T10:00:00Z plan=pro\n",
                "kenari": "== kenari (Studio)\n1wk used=Rp100 remaining=Rp500 resets=2026-10-25T10:00:00Z\n",
                "zai": "== Z.ai GLM Coding Plan\npro unit=5h used=3/10 (30%) resets=-\n",
            }
            for lane, output in human.items():
                estimate = "500rp" if lane == "kenari" else "10pct"
                account = "a" if lane == "claude" else "-"
                with self.subTest(case="human output", lane=lane):
                    check, windows = _capacity(output, lane=lane, account=account, estimate=estimate)
                    self.assertEqual((check.state, windows), ("fail", []))
                    self.assertEqual(_pair(check.reasons), [("reading", "P2: unreadable capacity")])
        with self.subTest(case="a quoted reason with spaces is a literal token, never expanded or executed"):
            marker = os.path.join(self.tmp.name, "executed")
            quoted = (_windows("pct", "claude").replace(
                " state=ok", f' reason="HTTP 429 $(touch {marker}) `touch {marker}`" state=ok', 1))
            self.assertIn('reason="HTTP 429 $(touch', quoted)
            check, windows = _capacity(quoted, lane="claude", account="a")
            self.assertEqual((check.state, check.reasons), ("pass", ()))
            self.assertFalse(os.path.exists(marker), "token contents are never executed")
            unknown_keys = (_windows("pct", "claude").replace(" state=ok", " plan=pro future=1 state=ok"))
            self.assertEqual(_capacity(unknown_keys, lane="claude", account="a")[0].state, "pass")
        with self.subTest(case="timestamp spelling"):
            for read_at, detail in [("2026-10-18T23:00:00.5Z", "read_at is not a UTC timestamp"),
                                    ("2026-10-18T23:00:00", "read_at is not a UTC timestamp"),
                                    ("2026-10-18T23:00:00+07:00", "read_at is not a UTC timestamp"),
                                    ("2026-13-18T23:00:00Z", "read_at is not a UTC timestamp"),
                                    ("2026-10-18T23:00:00z", "read_at is not a UTC timestamp")]:
                output = _windows("pct", "claude").replace(_utc(NOW - 60), read_at)
                with self.subTest(case="timestamp", read_at=read_at):
                    check, _ = _capacity(output, lane="claude", account="a")
                    self.assertEqual([code for code, _ in _pair(check.reasons)], ["reading", "reading"])
                    self.assertEqual(_pair(check.reasons),
                                     [("reading", f"P2: claude/a/1wk is not decision-grade: {detail}"),
                                      ("reading", f"P2: claude/a/5h is not decision-grade: {detail}")])
            dash = _windows("pct", "claude").replace(_utc(NOW - 60), "-")
            self.assertEqual([code for code, _ in _pair(_capacity(dash, lane="claude", account="a")[0].reasons)],
                             ["reading", "reading"])
            spaced = _windows("pct", "claude").replace(_utc(NOW - 60), "2026-10-18 23:00:00Z")
            self.assertEqual(_pair(_capacity(spaced, lane="claude", account="a")[0].reasons),
                             [("reading", "P2: unreadable capacity")],
                             "a space splits the token, so the framing is not contracted")

        # --- reader return codes, deadline and missing packaged reader (R5) -------------------------------
        exit_three_good = _windows("pct", "claude")
        check, windows = _capacity(exit_three_good, lane="claude", account="a", returncode=3)
        self.assertEqual((check.state, len(windows)), ("pass", 2), "selected data decides exit 3")
        exit_three_bad = (_windows("pct", "claude", account="a")
                          + _windows("pct", "claude", account="b", state="stale", source="rollout"))
        self.assertEqual(_capacity(exit_three_bad, lane="claude", account="a", returncode=3)[0].state, "pass")
        for name, raw in [
            ("exit 2", preflight.CapacityRead(2, "", None)),
            ("exit 1", preflight.CapacityRead(1, _windows("pct", "claude"), None)),
            ("no return code", preflight.CapacityRead(None, _windows("pct", "claude"), None)),
            ("timeout", preflight.CapacityRead(None, "", "timed out after 60s")),
            ("missing reader", preflight.CapacityRead(None, "", "capacity reader not found: /x/scripts/capacity.sh")),
            ("execution error", preflight.CapacityRead(None, "", "sh: capacity.sh: Permission denied")),
        ]:
            with self.subTest(case="reader failure", detail=name):
                check, windows = _capacity(raw.output, lane="claude", account="a", returncode=raw.returncode,
                                           error=raw.error)
                self.assertEqual((check.state, windows), ("fail", []))
                self.assertEqual([code for code, _ in _pair(check.reasons)], ["reader"])
                self.assertTrue(check.reasons[0].message.startswith("P2: capacity reader failed: "))
                detail = raw.error or f"exit {raw.returncode}"
                self.assertIn(preflight.one_line(detail), check.reasons[0].message)

        # --- the adapter (R5): argv, environment, stdin, deadline and product-relative location ----------
        fake = subprocess.CompletedProcess([], 0, _windows("pct", "claude"), "")
        env = {"PATH": os.environ.get("PATH", ""), "HOME": fx["home"], "ANTHROPIC_BASE_URL": "http://endpoint",
               "CAPACITY_SECTIONS": "zai", "CLAUDE_CONFIG_DIR": os.path.join(fx["home"], ".claude-b")}
        with mock.patch.object(preflight.subprocess, "run", return_value=fake) as run:
            read = preflight.read_capacity("claude", "b", env)
        self.assertEqual((read.returncode, read.error), (0, None))
        self.assertEqual(read.output, _windows("pct", "claude"))
        argv, kwargs = run.call_args
        self.assertEqual(argv[0][:2], ["sh", str(preflight.CAPACITY_SCRIPT)])
        self.assertEqual(argv[0][2:], ["--machine"])
        self.assertEqual(kwargs["stdin"], subprocess.DEVNULL)
        self.assertEqual(kwargs["timeout"], 60)
        self.assertTrue(kwargs["capture_output"])
        self.assertEqual(kwargs["env"]["CAPACITY_SECTIONS"], "claude", "the inherited filter is ignored")
        self.assertEqual(kwargs["env"]["HOME"], fx["home"], "the child HOME is retained")
        self.assertEqual(kwargs["env"]["CLAUDE_CONFIG_DIR"], os.path.join(fx["home"], ".claude-b"))
        self.assertEqual(kwargs["env"]["ANTHROPIC_BASE_URL"], "http://endpoint")
        self.assertEqual(env["CAPACITY_SECTIONS"], "zai", "the caller's environment is never edited")
        with self.subTest(case="the reader lives beside the installed product, not the cwd"):
            self.assertEqual(pathlib.Path(preflight.CAPACITY_SCRIPT),
                             pathlib.Path(preflight.__file__).resolve().parents[2] / "scripts" / "capacity.sh")
            self.assertEqual(pathlib.Path(preflight.CAPACITY_SCRIPT),
                             pathlib.Path(__file__).resolve().parents[1] / "scripts" / "capacity.sh")
            cwd = os.getcwd()
            os.chdir(self.tmp.name)
            try:
                with mock.patch.object(preflight.subprocess, "run", return_value=fake) as run2:
                    preflight.read_capacity("codex", "-", env)
                self.assertEqual(run2.call_args[0][0][1], str(preflight.CAPACITY_SCRIPT))
            finally:
                os.chdir(cwd)
        with self.subTest(case="account a removes the config variable even for an explicit default path"):
            env_a = dict(env, CLAUDE_CONFIG_DIR=os.path.join(fx["home"], ".claude"))
            with mock.patch.object(preflight.subprocess, "run", return_value=fake) as run3:
                preflight.read_capacity("claude", "a", env_a)
            self.assertNotIn("CLAUDE_CONFIG_DIR", run3.call_args[1]["env"])
        for name, side_effect, want in [
            ("missing reader", FileNotFoundError("no sh"), "capacity reader not found"),
            ("timeout", subprocess.TimeoutExpired("sh", 60), "timed out"),
            ("execution error", PermissionError("denied"), "denied"),
        ]:
            with self.subTest(case="adapter failure", detail=name):
                with mock.patch.object(preflight.subprocess, "run", side_effect=side_effect):
                    read = preflight.read_capacity("claude", "a", env)
                self.assertIsNone(read.returncode)
                self.assertEqual(read.output, "")
                self.assertIn(want, read.error)
                check, windows = preflight.capacity_check(read, now=NOW, lane="claude", account="a",
                                                         estimate=preflight.parse_estimate("10pct"))
                self.assertEqual((check.state, windows, [code for code, _ in _pair(check.reasons)]),
                                 ("fail", [], ["reader"]))
        with self.subTest(case="account b never borrows another account's directory"):
            with mock.patch.object(preflight.subprocess, "run", return_value=fake) as run4:
                read = preflight.read_capacity("claude", "b", {"HOME": fx["home"]})
            self.assertFalse(run4.called, "an unbound account b never runs the reader")
            self.assertEqual((read.returncode, read.output), (None, ""))
            self.assertIn("no resolved CLAUDE_CONFIG_DIR", read.error)
        with self.subTest(case="a reader failure detail is bounded and one-line"):
            long_error = "boom " + "x" * 500 + "\nsecond line"
            check, windows = preflight.capacity_check(preflight.CapacityRead(None, "", long_error),
                                                      now=NOW, lane="claude", account="a",
                                                      estimate=preflight.parse_estimate("10pct"))
            message = check.reasons[0].message
            self.assertTrue(message.startswith("P2: capacity reader failed: "))
            self.assertNotIn("\n", message)
            self.assertEqual(len(message), len("P2: capacity reader failed: ") + 200)
            self.assertEqual(message, "P2: capacity reader failed: " + preflight.one_line(long_error)[:200])
            short_error = "boom\nsecond line"
            check, _ = preflight.capacity_check(preflight.CapacityRead(None, "", short_error), now=NOW,
                                                lane="claude", account="a",
                                                estimate=preflight.parse_estimate("10pct"))
            self.assertEqual(check.reasons[0].message, "P2: capacity reader failed: boom\\nsecond line")
        with self.subTest(case="a nonzero exit keeps the captured streams"):
            fake_bad = subprocess.CompletedProcess([], 2, "", "capacity: unknown section: nope\n")
            with mock.patch.object(preflight.subprocess, "run", return_value=fake_bad):
                read = preflight.read_capacity("claude", "a", env)
            self.assertEqual((read.returncode, read.output, read.error), (2, "", "capacity: unknown section: nope"))

    def test_reader_output_without_account_b_row_refuses_missing_window(self):
        """R19: a not-usable account b leaves no row, so its selection refuses as missing (no PF change)."""
        check, windows = _capacity(_windows("pct", "claude"), lane="claude", account="b")
        self.assertEqual((check.state, windows), ("fail", []))
        self.assertEqual(_pair(check.reasons),
                         [("reading", "P2: claude/b/1wk is not decision-grade: missing required window"),
                          ("reading", "P2: claude/b/5h is not decision-grade: missing required window")])

    def test_p2_freshness_and_fit_boundaries(self):
        """AC7: the fixed-clock freshness/state rules and the exact fit boundaries, with no bypass token."""
        lane_account = [("claude", "a", "10pct"), ("codex", "-", "10pct"), ("kenari", "-", "500rp"),
                        ("zai", "-", "10pct")]

        def check_for(lane, account, estimate, output, now=NOW):
            return _capacity(output, lane=lane, account=account, estimate=estimate, now=now)

        def passing(lane, now=NOW):
            if lane == "kenari":
                return _windows("rp", now=now)
            if lane == "zai":
                return _windows("zai", now=now)
            return _windows("pct", lane, now=now)

        with self.subTest(case="the evaluation clock is the only freshness source"):
            self.assertEqual(check_for("claude", "a", "10pct", _windows("pct", "claude"))[0].state, "pass")
            # age exactly 1800 passes; 1801 fails; a future reading fails; both are per selected window
            edge = _windows("pct", "claude").replace(_utc(NOW - 60), _utc(NOW - 1800))
            self.assertEqual(check_for("claude", "a", "10pct", edge)[0].state, "pass")
            stale = _windows("pct", "claude").replace(_utc(NOW - 60), _utc(NOW - 1801))
            check, _ = check_for("claude", "a", "10pct", stale)
            self.assertEqual([code for code, _ in _pair(check.reasons)], ["reading", "reading"])
            self.assertEqual(_pair(check.reasons)[0],
                             ("reading", "P2: claude/a/1wk is not decision-grade: read_at is 1801s old"))
            future = _windows("pct", "claude").replace(_utc(NOW - 60), _utc(NOW + 1))
            check, _ = check_for("claude", "a", "10pct", future)
            self.assertEqual([code for code, _ in _pair(check.reasons)], ["reading", "reading"])
            self.assertEqual(_pair(check.reasons),
                             [("reading", "P2: claude/a/1wk is not decision-grade: read_at is in the future"),
                              ("reading", "P2: claude/a/5h is not decision-grade: read_at is in the future")])
        with self.subTest(case="a reset must be absent or strictly after the clock"):
            for name, offset, want in [("strictly after", 1, "pass"), ("equal to now", 0, "fail"),
                                       ("in the past", -1, "fail")]:
                output = _windows("pct", "claude").replace(_utc(NOW + 3600), _utc(NOW + offset))
                check, _ = check_for("claude", "a", "10pct", output)
                with self.subTest(case="reset", detail=name):
                    self.assertEqual(check.state, want)
                    if want == "fail":
                        self.assertEqual(_pair(check.reasons),
                                         [("reading", "P2: claude/a/1wk is not decision-grade: reset is not "
                                                      "after the evaluation time"),
                                          ("reading", "P2: claude/a/5h is not decision-grade: reset is not "
                                                      "after the evaluation time")])
            absent = _windows("pct", "claude").replace(_utc(NOW + 3600), "-")
            self.assertEqual(check_for("claude", "a", "10pct", absent)[0].state, "pass")
            missing_read_at = _windows("pct", "claude").replace(_utc(NOW - 60), "-")
            check, _ = check_for("claude", "a", "10pct", missing_read_at)
            self.assertEqual(_pair(check.reasons)[0],
                             ("reading", "P2: claude/a/1wk is not decision-grade: read_at is missing"))
        with self.subTest(case="every non-ok state refuses, and rollout refuses even when labelled ok"):
            for state in ("stale", "expired", "unknown", "pending", "OK"):
                check, _ = check_for("claude", "a", "10pct",
                                     _windows("pct", "claude").replace(" state=ok", f" state={state}"))
                with self.subTest(case="state", detail=state):
                    self.assertEqual([code for code, _ in _pair(check.reasons)], ["reading", "reading"])
                    self.assertEqual(_pair(check.reasons)[0],
                                     ("reading", f"P2: claude/a/1wk is not decision-grade: state is {state}"))
            for source in ("rollout", "cache", "user-report", "API"):
                check, _ = check_for("claude", "a", "10pct",
                                     _windows("pct", "claude").replace(" source=api", f" source={source}"))
                with self.subTest(case="source", detail=source):
                    self.assertEqual([code for code, _ in _pair(check.reasons)], ["reading", "reading"])
                    self.assertEqual(_pair(check.reasons)[0],
                                     ("reading", f"P2: claude/a/1wk is not decision-grade: source is {source}"))
            dash_pct = _windows("pct", "claude").replace("used_pct=40", "used_pct=-")
            check, _ = check_for("claude", "a", "10pct", dash_pct)
            self.assertEqual(_pair(check.reasons),
                             [("reading", "P2: claude/a/1wk is not decision-grade: used_pct - is not a finite "
                                          "percentage"),
                              ("reading", "P2: claude/a/5h is not decision-grade: used_pct - is not a finite "
                                          "percentage")])
            dash_rp = _windows("rp").replace("remaining_rp=500", "remaining_rp=-")
            self.assertEqual([code for code, _ in _pair(check_for("kenari", "-", "500rp", dash_rp)[0].reasons)],
                             ["reading", "reading"])
            missing_read_at = _windows("pct", "claude", age=None)
            self.assertEqual(_pair(check_for("claude", "a", "10pct", missing_read_at)[0].reasons),
                             [("reading", "P2: claude/a/1wk is not decision-grade: read_at is missing"),
                              ("reading", "P2: claude/a/5h is not decision-grade: read_at is missing")])
            no_reset = _windows("pct", "claude", reset=None)
            self.assertEqual(check_for("claude", "a", "10pct", no_reset)[0].state, "pass",
                             "an absent reset is allowed")
            stale_dash = (_windows("pct", "claude", state="stale", source="rollout")
                          .replace("used_pct=40", "used_pct=-"))
            stale_check, _ = check_for("claude", "a", "10pct", stale_dash)
            self.assertEqual(len(stale_check.reasons), 4,
                             "a non-OK row keeps its own reasons and a '-' is not an extra numeric reason")
            self.assertIn(("reading", "P2: claude/a/1wk is not decision-grade: state is stale"),
                          _pair(stale_check.reasons))
        with self.subTest(case="percent fit: exactly 95 passes, anything above fails"):
            for used, want in [("0", "pass"), ("84.99", "pass"), ("85", "pass"), ("85.01", "fail"),
                               ("95", "fail"), ("100", "fail")]:
                check, _ = check_for("claude", "a", "10pct", _windows("pct", "claude", used=used))
                with self.subTest(case="pct fit", used=used):
                    self.assertEqual(check.state, want)
                    if want == "fail":
                        self.assertEqual(_pair(check.reasons),
                                         [("fit", "P2: estimate 10pct does not fit claude/a/1wk"),
                                          ("fit", "P2: estimate 10pct does not fit claude/a/5h")])
            self.assertEqual(check_for("claude", "a", "0pct", _windows("pct", "claude", used="95"))[0].state,
                             "pass")
            self.assertEqual(check_for("claude", "a", "95pct", _windows("pct", "claude", used="0"))[0].state,
                             "pass")
            self.assertEqual(check_for("claude", "a", "95.01pct", _windows("pct", "claude", used="0"))[0].state,
                             "fail")
        with self.subTest(case="rp fit: equality passes, one below fails, and rp is never a percent"):
            for remaining, want in [("500", "pass"), ("501", "pass"), ("499", "fail"), ("0", "fail")]:
                check, _ = check_for("kenari", "-", "500rp", _windows("rp", remaining=remaining))
                with self.subTest(case="rp fit", remaining=remaining):
                    self.assertEqual(check.state, want)
                    if want == "fail":
                        self.assertEqual(_pair(check.reasons),
                                         [("fit", "P2: estimate 500rp does not fit kenari/-/1mo"),
                                          ("fit", "P2: estimate 500rp does not fit kenari/-/1wk")])
            used_pct_row = _windows("rp").replace("remaining_rp=500", "remaining_rp=500 used_pct=99")
            self.assertEqual(check_for("kenari", "-", "500rp", used_pct_row)[0].state, "pass")
        with self.subTest(case="one failing window fails the whole selection"):
            output = _windows("pct", "claude").replace("used_pct=40", "used_pct=86", 1)
            check, _ = check_for("claude", "a", "10pct", output)
            self.assertEqual((check.state, _pair(check.reasons)),
                             ("fail", [("fit", "P2: estimate 10pct does not fit claude/a/5h")]))
        with self.subTest(case="unit mismatch refuses before any fit claim"):
            for lane, account, estimate, output in [
                ("claude", "a", "500rp", _windows("pct", "claude")),
                ("kenari", "-", "10pct", _windows("rp")),
                ("zai", "-", "500rp", _windows("zai")),
            ]:
                check, windows = check_for(lane, account, estimate, output)
                with self.subTest(case="unit", lane=lane):
                    self.assertEqual((check.state, windows), ("fail", []))
                    unit = "rp" if estimate.endswith("rp") else "pct"
                    self.assertEqual(_pair(check.reasons),
                                     [("unit", f"P2: estimate unit {unit} does not match lane {lane}")])
        with self.subTest(case="numeric fields: finite, in range and exactly integral where required"):
            bad_pct = [("NaN", "not a finite percentage"), ("nan", "not a finite percentage"),
                       ("Infinity", "not a finite percentage"), ("inf", "not a finite percentage"),
                       ("-1", "not a finite percentage"), ("-0.5", "not a finite percentage"),
                       ("1e2", "not a finite percentage"), ("0x10", "not a finite percentage"),
                       ("", "not a finite percentage"), ("-", "not a finite percentage"),
                       ("٤٠", "not a finite percentage"), ("100.01", "outside [0,100]"),
                       ("101", "outside [0,100]")]
            for used, detail in bad_pct:
                output = _windows("pct", "claude").replace("used_pct=40", f"used_pct={used}")
                with self.subTest(case="pct numeric", used=used):
                    check, _ = check_for("claude", "a", "10pct", output)
                    self.assertEqual(_pair(check.reasons),
                                     [("reading", f"P2: claude/a/1wk is not decision-grade: "
                                                  f"used_pct {used} is {detail}"),
                                      ("reading", f"P2: claude/a/5h is not decision-grade: "
                                                  f"used_pct {used} is {detail}")])
            for remaining, detail in [("NaN", "is not a nonnegative integer"),
                                      ("Infinity", "is not a nonnegative integer"),
                                      ("-1", "is not a nonnegative integer"),
                                      ("1.5", "is not a nonnegative integer"),
                                      ("1e3", "is not a nonnegative integer"),
                                      ("", "is not a nonnegative integer"),
                                      ("-", "is not a nonnegative integer"),
                                      ("5_00", "is not a nonnegative integer")]:
                output = _windows("rp").replace("remaining_rp=500", f"remaining_rp={remaining}")
                with self.subTest(case="rp numeric", remaining=remaining):
                    check, _ = check_for("kenari", "-", "500rp", output)
                    self.assertEqual(_pair(check.reasons),
                                     [("reading", f"P2: kenari/-/1mo is not decision-grade: "
                                                  f"remaining_rp {remaining} {detail}"),
                                      ("reading", f"P2: kenari/-/1wk is not decision-grade: "
                                                  f"remaining_rp {remaining} {detail}")])
            for used, limit in [("0", "0"), ("1", "0"), ("11", "10"), ("-1", "10"), ("1.5", "10"),
                                ("3", "10.0"), ("NaN", "10"), ("3", "Infinity")]:
                output = _windows("zai").replace("used=3 limit=10", f"used={used} limit={limit}")
                with self.subTest(case="zai numeric", used=used, limit=limit):
                    check, _ = check_for("zai", "-", "10pct", output)
                    self.assertEqual([code for code, _ in _pair(check.reasons)], ["reading", "reading"])
            zero_limit = _windows("zai").replace("used=3 limit=10", "used=0 limit=0")
            check, _ = check_for("zai", "-", "0pct", zero_limit)
            self.assertEqual(_pair(check.reasons),
                             [("reading", "P2: zai/-/1wk is not decision-grade: limit must be greater than zero"),
                              ("reading", "P2: zai/-/5h is not decision-grade: limit must be greater than zero")])
        with self.subTest(case="long-precision percentages compare losslessly for Claude and OpenAI"):
            # cr-2 finding 1: an ambient-Decimal sum rounds 95.0000000000000000000000000001 to 95 and would
            # authorize an over-ceiling launch. The comparison must be lossless for the accepted grammar.
            above = "95.0000000000000000000000000001"
            equal = "95.0000000000000000000000000000"
            below = "94.9999999999999999999999999999"
            for lane, account in (("claude", "a"), ("codex", "-")):
                for used, want in ((above, "fail"), (equal, "pass"), (below, "pass")):
                    output = _windows("pct", lane, used=used)
                    check, _ = check_for(lane, account, "0pct", output)
                    with self.subTest(case="long precision", lane=lane, used=used):
                        self.assertEqual(check.state, want)
                        if want == "fail":
                            self.assertEqual(_pair(check.reasons),
                                             [("fit", f"P2: estimate 0pct does not fit {lane}/{account}/1wk"),
                                              ("fit", f"P2: estimate 0pct does not fit {lane}/{account}/5h")])
                # a long-precision estimate boundary is equally exact: 94.99 + 0.01 is exactly 95
                for used, estimate, want in (("94.99", "0.01pct", "pass"),
                                             ("94.9900000000000000000000000001", "0.01pct", "fail"),
                                             ("94.9899999999999999999999999999", "0.01pct", "pass")):
                    output = _windows("pct", lane, used=used)
                    check, _ = check_for(lane, account, estimate, output)
                    with self.subTest(case="long precision estimate", lane=lane, used=used, estimate=estimate):
                        self.assertEqual(check.state, want)

        with self.subTest(case="the Z.ai fit is an exact rational comparison, never a rounded percentage"):
            # 94 used of 100 with a 1pct estimate is exactly 95 and passes; 95 used is 96 and fails
            for used, limit, estimate, want in [("94", "100", "1pct", "pass"), ("95", "100", "1pct", "fail"),
                                                ("940", "1000", "1pct", "pass"),
                                                ("941", "1000", "1pct", "fail"),
                                                ("1", "3", "61pct", "pass"),
                                                ("1", "3", "62pct", "fail"),
                                                ("1", "3", "61.66pct", "pass"),
                                                ("1", "3", "61.67pct", "fail"),
                                                ("2", "3", "28pct", "pass"),
                                                ("2", "3", "29pct", "fail"),
                                                ("95", "100", "0pct", "pass")]:
                output = _windows("zai", used=used, limit=limit)
                check, _ = check_for("zai", "-", estimate, output)
                with self.subTest(case="zai exact", used=used, limit=limit, estimate=estimate):
                    self.assertEqual(check.state, want)
            rounded_ok = _windows("zai", used="94", limit="100")
            # 94% rounds to 94 and 94 + 1.4 = 95.4 > 95; only the exact 95.4 comparison may refuse it
            self.assertEqual(check_for("zai", "-", "1.4pct", rounded_ok)[0].state, "fail")
            self.assertEqual(check_for("zai", "-", "1pct", rounded_ok)[0].state, "pass")
        with self.subTest(case="reason order: framing, missing windows, row quality by window, then fit"):
            output = (_pct("1wk", "96")
                      + "\n" + _pct("5h", "10", state="stale")
                      + "\n" + _pct("9h", "10", state="stale"))
            check, _ = check_for("claude", "a", "10pct", output)
            self.assertEqual(_pair(check.reasons), [
                ("reading", "P2: claude/a/5h is not decision-grade: state is stale"),
                ("reading", "P2: claude/a/9h is not decision-grade: state is stale"),
                ("fit", "P2: estimate 10pct does not fit claude/a/1wk")])
        with self.subTest(case="no user-report, cache or manual token bypasses any failure"):
            for source in ("user-report", "cache", "manual"):
                output = _windows("pct", "claude").replace(" source=api", f" source={source}")
                check, _ = check_for("claude", "a", "10pct", output)
                with self.subTest(case="bypass source", source=source):
                    self.assertEqual(_pair(check.reasons),
                                     [("reading", f"P2: claude/a/1wk is not decision-grade: source is {source}"),
                                      ("reading", f"P2: claude/a/5h is not decision-grade: source is {source}")])
            for note in ('note="user report says fine"', 'reason="user-report fresh"',
                         'source_note="manual reading user-report"', 'freshness="user-report"'):
                bypass_fit = _windows("pct", "claude", used="99").replace(" state=ok", f" {note} state=ok")
                with self.subTest(case="bypass fit", note=note):
                    self.assertEqual(check_for("claude", "a", "10pct", bypass_fit)[0].state, "fail")
                bypass_state = _windows("pct", "claude", state="stale").replace(" state=stale",
                                                                               f" {note} state=stale")
                with self.subTest(case="bypass state", note=note):
                    self.assertEqual([code for code, _ in _pair(
                        check_for("claude", "a", "10pct", bypass_state)[0].reasons)], ["reading", "reading"])
            # the same extra metadata on otherwise valid rows is forward-compatible and does not refuse
            self.assertEqual(check_for("claude", "a", "10pct", _windows("pct", "claude").replace(
                " state=ok", ' note="user report says fine" state=ok'))[0].state, "pass")
        with self.subTest(case="the selected window metadata is the reader's, never the raw output"):
            output = _windows("pct", "claude")
            check, windows = check_for("claude", "a", "10pct", output)
            self.assertEqual(check.state, "pass")
            expected = {"lane": "claude", "account": "a", "used_pct": "40", "remaining_rp": None,
                        "resets": _utc(NOW + 3600), "read_at": _utc(NOW - 60), "source": "api",
                        "state": "ok", "unit": "pct"}
            self.assertEqual(windows, [dict(expected, window="1wk"), dict(expected, window="5h")])
            self.assertNotIn(output, repr(windows))
        with self.subTest(case="every lane's passing output survives the same fixed clock"):
            for lane, account, estimate in lane_account:
                check, windows = check_for(lane, account, estimate, passing(lane))
                with self.subTest(case="lane", lane=lane):
                    self.assertEqual((check.state, len(windows)), ("pass", 2))
