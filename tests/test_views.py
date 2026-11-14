"""anjir tests: F12 views/render split: characterization snapshots, structural proofs and TestReplyState
(moved from test_protocol.py)."""
import ast
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
import anjirlib.cli.main as cli_main  # noqa: F401  F13: moved compositions are parsed from here
import anjirlib.core.views as views
import anjirlib.core.db as core_db
import anjirlib.core.config as config
import anjirlib.core.sessions as sessions
import anjirlib.cli.render as render

T = 1790000000.0  # F12 §8: pinned time (2026-09-21 14:13:20 UTC; same value as test_foundation FIXED_TIME)
LONG = "x" * 200
TESTDATA = os.path.join(os.path.dirname(os.path.abspath(anjir.__file__)), "testdata")
SNAPSHOT_FILES = {
    "S1": "f12_s1_status_project.txt", "S2": "f12_s2_status_all_projects.txt", "S3": "f12_s3_status_all_sessions.txt",
    "S4": "f12_s4_status_conv.txt", "S5": "f12_s5_inbox.txt", "S6": "f12_s6_log.txt",
    "S7": "f12_s7_standup_all.txt", "S8": "f12_s8_standup_project.txt", "S9": "f12_s9_standup_invalid_team.txt"}
ROSTER = ('[team]\nname = "Team F12"\n\n[seats.cc]\nnickname = "Om Pusing"\nposition = "PM"\n\n'
          '[seats.terra]\nnickname = "Terra"\nposition = "Reviewer"\n\n[seats.vac]\nnickname = "Kosong"\n'
          'position = "Spare"\n')
ROSTER_BAD_TEAM = ROSTER.replace('name = "Team F12"', 'name = ""')
# (name, harness, native_id, project_id, last_model, model_source)
SESSIONS = [("cc", "claude", "sid-cc-1", None, "rec-cc", "transcript"),
            ("terra", "codex", "t-terra-1", None, "rec-terra", "rollout"),
            ("olddead", "claude", "n-olddead", None, "rec-old", "transcript"),
            ("claude-abcd1234", "claude", "abcd1234-x", None, None, None),
            ("lone", "claude", "n-lone", None, None, None),
            ("mystery", "gemini", "g-1", None, None, None),
            ("boomer", "boom", "b-1", None, "rec-boom", "transcript"),
            ("other", "codex", "n-other", "p1234567890abcdef", "rec-other", "rollout")]


class Boom:
    """Adapter double whose probes raise (spec §4.2: adapter exceptions keep today's fallbacks)."""
    def is_alive(self, s):
        raise RuntimeError("probe failed")

    def is_mid_turn(self, s):
        raise RuntimeError("probe failed")

    def current_model(self, s):
        raise RuntimeError("probe failed")


class RichFixture(Base):
    """F12 §8 rich fixture: built by direct INSERTs (no send path), so every column is explicit.

    SO2a Task 5: this module pins an empty valid defaults object locally, so the S1–S9 characterization
    snapshots keep their pre-cutover bytes (no newly shipped default seats in the TEAM section)."""

    def setUp(self):
        super().setUp()
        patcher = empty_defaults()
        patcher.start()
        self.addCleanup(patcher.stop)

    def _pin_utc(self):  # copy of TestFoundationNet._pin_utc (tests/test_foundation.py:154-167)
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

    def write_roster(self, text):
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            f.write(text)
        seed_config(self.conn, text)

    def _row(self, table, **cols):
        self.conn.execute(f"INSERT INTO {table}({', '.join(cols)}) VALUES({', '.join('?' * len(cols))})",
                          tuple(cols.values()))

    def _msg(self, msg_id, recipient, sender, body, conv="c1", status="sent", ago=0, updated_ago=None, **cols):
        self._row("messages", msg_id=msg_id, recipient=recipient, conv_id=conv, sender=sender, body=body,
                  status=status, created_at=T - ago, updated_at=T - (ago if updated_ago is None else updated_ago),
                  **cols)

    def build(self):
        self.fake = Fake(model="live-model", dead={"n-olddead", "abcd1234-x"})
        self.adapters = {"claude": self.fake, "codex": self.fake, "boom": Boom()}
        self.ng = tempfile.TemporaryDirectory()  # a non-git directory: project_id(ng) is None
        self.addCleanup(self.ng.cleanup)
        self.write_roster(ROSTER)
        for name, harness, native, project, model, source in SESSIONS:
            self._row("sessions", name=name, harness=harness, native_id=native, socket=None, cwd="/w",
                      project_id=project, last_model=model, model_source=source, tier=None, last_seen=T)
        # SO Task 12: cc and terra hold active occupancies, so the §3.12 party view (not sessions.name)
        # supplies their seat; vac stays vacant. The snapshot then exercises the effective display.
        for seat, harness, native in (("cc", "claude", "sid-cc-1"), ("terra", "codex", "t-terra-1")):
            self._row("occupancies", id="o-" + seat, seat=seat, project_id="p", actor=seat, harness=harness,
                      native_id=native, model=None, state="active", started_at=T - 3600, started_by="test")
        for cid, project, max_hops, used, batches, ext_used in [("c1", None, 12, 3, 2, 1),
                                                                ("c2", "p1234567890abcdef", 6, 1, 1, 0),
                                                                ("c3", None, 6, 0, 1, 0)]:
            self._row("conversations", id=cid, project_id=project, cross_project=0, max_hops=max_hops,
                      peer_extensions=2, hops_used=used, batches_granted=batches, peer_extensions_used=ext_used,
                      state="open", created_at=T - 90000, hops_auto=0)
        self._msg("q1", "terra", "cc", "please review the plan", ago=5400, answered_by="a1", hop=1, sender_model="m-cc")
        self._msg("a1", "cc", "terra", "looks fine, one nit", ago=5300, reply_to="q1", expects_reply=0, hop=2,
                  sender_model="m-terra")
        self._msg("m-cap", "terra", "cc", "capped one", status="capped", ago=4000)
        self._msg("m-cap2", "terra", "cc", "capped one again", ago=3900, resend_of="m-cap", expects_reply=0)
        self._msg("m-fail", "terra", "cc", "failed one " + LONG, status="failed", error="not_alive", ago=3000)
        self._msg("m-res", "terra", "cc", "reserved row\nnaïve", status="reserved", ago=900)
        self._msg("m-old", "terra", "olddead", "from a dead session", ago=600, expects_reply=0)
        self._msg("m-boom", "terra", "boomer", "from a session whose probe raises", ago=500, expects_reply=0)
        self._msg("q-blk", "terra", "cc", "verdict please", ago=1500, answered_by="m-block", asks_verdict=1)
        self._msg("m-block", "cc", "terra", "blocking: fix x " + LONG, ago=700, reply_to="q-blk", verdict="blocking",
                  expects_reply=0)
        self._msg("m-vreq", "cc", "terra", "decide please", ago=7050, asks_verdict=1)
        self._msg("m-sup", "cc", "terra", "older revision", ago=2000, asks_verdict=1, verdict_superseded_by="m-vreq",
                  answered_by="m-vreq", expects_reply=0)
        self._msg("m-waive", "cc", "terra", "waived revision", ago=1900, asks_verdict=1, verdict_waived=1,
                  answered_by="m-vreq", expects_reply=0)
        self._msg("m-adopt", "cc", "terra", "OK from an adopter", ago=1800, verdict="ok", verdict_adopted_by="cc",
                  expects_reply=0)
        self._msg("m-ok2", "lone", "other", "fine with me", conv="c2", ago=100, verdict="ok", expects_reply=0)
        self._msg("m-late", "cc", "terra", "late one " + LONG, ago=7100, late=1)
        for i in range(1, 23):
            self._msg(f"bulk{i:02d}", "cc", "terra", f"bulk {i}", ago=7000 - i)
        self._msg("n1", "cc", "anjir", "notice body", ago=30, kind="notice", expects_reply=0)
        self._msg("c2q", "lone", "other", "c2 question", conv="c2", ago=3000)
        self._msg("c2m", "lone", "other", "c2 fyi", conv="c2", ago=120, expects_reply=0)
        self._msg("c3m", "terra", "cc", "old one", conv="c3", ago=86400, expects_reply=0)
        with mock.patch.object(anjir.time, "time", return_value=T):
            anjir.event(self.conn, "outbox_failed", "c1", None, path="/w/.anjir/outbox/a.json", thread="t-terra-1",
                        text=LONG)
            anjir.event(self.conn, "codex_stop_error", None, None, error="boom")
            anjir.event(self.conn, "venv_was_broken")
        self._row("handovers", id="h1", seat="alpha", from_name="cc", from_harness="claude", from_native="sid-cc-1",
                  file="/tmp/alpha.md", model="opus", permission_mode="auto", to_name="terra", backup=None,
                  state="open", created_at=T - 300, updated_at=T - 300)
        self._row("handovers", id="h2", seat="beta", from_name="olddead", from_harness="claude",
                  from_native="n-olddead", file="/tmp/beta.md", model=None, permission_mode="plan", to_name=None,
                  backup=None, state="open", created_at=T - 1200, updated_at=T - 1200)

    def run_snapshots(self):
        """S1-S9 of spec §8, in order: {key: raw text}."""
        self._pin_utc()
        ad, ng, out = self.adapters, self.ng.name, {}
        with mock.patch.object(anjir.time, "time", return_value=T):
            out["S1"] = anjir.status_text(self.conn, cwd=ng, adapters=ad)
            out["S2"] = anjir.status_text(self.conn, all_projects=True, adapters=ad)
            out["S3"] = anjir.status_text(self.conn, all_projects=True, all_sessions=True, adapters=ad)
            out["S4"] = anjir.status_text(self.conn, conv="c2", cwd=ng, adapters=ad)
            out["S5"] = anjir.inbox_text(self.conn, "cc")
            out["S6"] = anjir.log_text(self.conn, "c1", adapters=ad)
            out["S7"] = anjir.standup_text(self.conn, since="24h", all_projects=True, adapters=ad, now=T)
            out["S8"] = anjir.standup_text(self.conn, cwd=ng, adapters=ad, now=T)
            self.write_roster(ROSTER_BAD_TEAM)
            out["S9"] = anjir.standup_text(self.conn, since="24h", all_projects=True, adapters=ad, now=T)
        return out


# (coverage item, snapshot, substring) - F12 §8, one per coverage item, substrings only that path prints
MARKERS = [
    ("seat with nickname", "S1", "cc seat=cc@p (Om Pusing, PM) actor=Om Pusing"),
    ("non-seat session", "S1", "  lone "),
    ("hidden dead auto-named session", "S1", "(1 dead auto-named sessions hidden; --all-sessions shows them)"),
    ("hidden session shown with --all-sessions", "S3", "claude-abcd1234"),
    ("live model", "S1", "model=live-model (live)"),
    ("recorded model", "S1", "model=rec-old (transcript)"),
    ("unknown harness", "S1", "model=? (?) project=-"),
    ("project id cut to 10", "S2", "project=p123456789"),
    ("open handover offer", "S2", "model~opus mode=auto  to=terra  backup=-"),
    ("handover offer with model any", "S2", "model~any mode=plan  to=any  backup=-"),
    ("handover unowned", "S2", "handover of beta: sender dead, no live backup, seat unowned"),
    ("conversation line (status)", "S1", "hops=3/24 peer_ext=1/2"),
    ("needs attention: failed message", "S1", "c1 m-fail cc->terra failed not_alive :: 'failed one "),
    ("needs attention: stale reserved row", "S1", "c1 m-res cc->terra unknown (stale)"),
    ("repr of newline and non-ASCII", "S1", "'reserved row\\nnaïve'"),
    ("resent-handled message (log side)", "S6", "resend_of=m-cap"),
    ("open block", "S1", "c1 m-block terra blocks cc 11m :: 'blocking: fix x "),
    ("pending verdict", "S1", "c1 m-vreq terra->cc verdict pending (stale) 117m"),
    ("UNANSWERED over 20", "S1", "older unanswered messages; use anjir log --conv C)"),
    ("UNANSWERED for one conversation", "S4", "c2 c2q other->lone stale 50m :: 'c2 question'"),
    ("undelivered event with conversation", "S1", "outbox_failed c1 {"),
    ("undelivered event without conversation", "S2", "codex_stop_error - {"),
    ("standup team name in header", "S7", "Team F12 2026-09-20 14:13 .. 2026-09-21 14:13 (all projects)"),
    ("standup without project", "S8", "(no project)"),
    ("conversation line (standup)", "S7", "hops 3/24  last "),
    ("conversation older than 24 h (full date)", "S7", "last 2026-09-20 14:13"),
    ("venv_was_broken", "S7", "venv was broken (hooks and gate skipped), noticed 2026-09-21 14:13"),
    ("totals ok and blocking (two ok, one blocking, so a swap shows)", "S7", "notices 1  verdicts ok 2 blocking 1"),
    ("log: answered", "S6", "status=sent answered_by=a1"),
    ("log: late", "S6", "status=sent stale late"),
    ("log: sender model", "S6", "model=m-cc"),
    ("log: asks_verdict", "S6", " asks_verdict"),
    ("log: verdict blocking", "S6", " verdict=blocking"),
    ("log: verdict ok adopted", "S6", " verdict=ok adopted_by=cc"),
    ("log: superseded_by", "S6", " superseded_by=m-vreq"),
    ("log: waived", "S6", " waived"),
    ("inbox: BLOCKED", "S5", "  BLOCKED c1 m-block by terra: send the revision with --verdict and wait for OK :: "),
    ("inbox: LATE", "S5", "  c1 m-late from=terra LATE 118m :: "),
    ("inbox: VERDICT REQUESTED", "S5", " VERDICT REQUESTED "),
    ("inbox: more", "S5", "older; use anjir log --conv C)"),
    ("retired invalid team table ignored", "S9", "STANDUP Team F12 "),
]
# (coverage item, snapshot, line prefix, substring that line must contain / end with)
LINE_MARKERS = [
    ("probe that raises (status)", "S1", "  boomer", " ? "),
    ("unknown harness line", "S1", "  mystery", " ? "),
    ("vacant seat", "S7", "  vac", "Kosong (Spare)"),
    ("dead but active member", "S7", "  olddead", " dead "),
    ("probe that raises (standup member)", "S7", "  boomer", " ? "),
    ("standup team header (S9)", "S9", "STANDUP Team F12 2026-", "(all projects)"),]
# (snapshot, line prefix, body, cut): the line must end with repr(body[:cut])
TRUNC = [("S1", "  c1 m-fail ", "failed one " + LONG, 80), ("S1", "  c1 m-block ", "blocking: fix x " + LONG, 80),
         ("S5", "  BLOCKED c1 m-block ", "blocking: fix x " + LONG, 100), ("S5", "  c1 m-late ", "late one " + LONG, 120)]
ABSENT = [("resent-handled message is not listed", "S1", "m-cap cc->terra")]


class TestViewsCharacterization(RichFixture):
    def check_markers(self, texts):
        for item, key, sub in MARKERS:
            self.assertIn(sub, texts[key], f"{item}: {key}")
        for item, key, prefix, sub in LINE_MARKERS:
            lines = [l for l in texts[key].splitlines() if l.startswith(prefix)]
            self.assertTrue(lines and all(sub in l for l in lines), f"{item}: {key} {lines}")
        vacant = [l for l in texts["S7"].splitlines() if l.startswith("  vac")]
        self.assertTrue(vacant and vacant[0].endswith("vacant"), f"vacant seat line: {vacant}")
        for key, prefix, body, cut in TRUNC:
            lines = [l for l in texts[key].splitlines() if l.startswith(prefix)]
            self.assertEqual(len(lines), 1, f"{key} {prefix}")
            self.assertTrue(lines[0].endswith(repr(body[:cut])), f"truncation {cut}: {key} {prefix}")
        event = [l for l in texts["S1"].splitlines() if l.startswith("  outbox_failed c1 {")]
        self.assertEqual([len(l) for l in event], [len("  outbox_failed c1 ") + 160], "detail cut at 160")
        for item, key, sub in ABSENT:
            self.assertNotIn(sub, texts[key], item)

    def check(self, key, text):
        text = text.replace(self.tmp.name, "<TMP>")  # S9 names the temporary roster path
        path = os.path.join(TESTDATA, SNAPSHOT_FILES[key])
        with open(path) as f:
            expected = f.read()
        if key == "S1":  # MP2 R2 (F-V2-3): default status hides an unstamped conversationless event; the
            expected = expected.replace('  codex_stop_error - {"error": "boom"}\n', '')  # S2 still shows it.
        self.assertEqual(text, expected, key)

    def test_f12_rich_fixture_snapshots(self):
        self.build()
        # SO2a §3.4: the effective installation seats/actors, not the retired raw file.
        _eff = config.effective(self.conn, None)
        roster = _eff["seats"]
        actors = _eff["actors"]
        texts = self.run_snapshots()
        self.check_markers(texts)
        # F1 (cr-1 finding 1): the four facade compositions return exactly the lines the reports print. Each
        # compared side is produced by a different facade call, so a wrong return value in any one of them fails.
        ad, start, end = self.adapters, T - 24 * 3600, T
        handover = ["HANDOVER"] + [l for l in texts["S2"].split("\nHANDOVER\n")[1].split("\nCONVERSATIONS")[0]
                                   .splitlines() if l]
        attention = [l for l in texts["S2"].split("\nNEEDS ATTENTION\n")[1].split("\nOPEN VERDICTS")[0].splitlines()
                     if "handover of" in l]
        team = [l for l in texts["S7"].split("\nTEAM\n")[1].split("\nCONVERSATIONS")[0].splitlines() if l]
        convs = [l for l in texts["S7"].split("\nCONVERSATIONS\n")[1].split("\nNEEDS ATTENTION")[0].splitlines() if l]
        section, unowned = anjir._handover_status(self.conn, ad, T)
        row = self.conn.execute("SELECT * FROM sessions WHERE name='cc'").fetchone()
        for name, got, want in [
                ("_handover_status section", section, handover),
                ("_handover_status attention", unowned, attention),
                ("_team_lines", anjir._team_lines(self.conn, roster, actors, True, None, ad, start, end), team),
                ("_conversation_lines", anjir._conversation_lines(self.conn, True, None, start, end), convs),
                ("_team_line", [anjir._team_line(self.conn, "cc     Om Pusing (PM)", row, ad, start, end, 23)],
                 [l for l in team if l.startswith("  cc ")])]:
            with self.subTest(helper=name):
                self.assertEqual(got, want)
        # F1 (cr-1 finding 2): status_data's two clock reads are ordered: the handover read first, then the
        # top-level now. A stepping clock makes the handover "open N min" use T and the UNANSWERED minutes T+600.
        with mock.patch.object(anjir.time, "time", side_effect=[T, T + 600]):
            stepped = anjir.status_text(self.conn, all_projects=True, adapters=ad)
        self.assertIn("  alpha  from cc (claude sid-cc-1)  open 5 min  model~opus mode=auto  to=terra  backup=-",
                      stepped)
        self.assertIn("  c2 c2q other->lone stale 60m :: 'c2 question'", stepped)
        for key, text in texts.items():
            self.check(key, text)
        with self.assertRaises(anjir.AnjirError) as cm:  # Review Focus 2
            anjir.log_text(self.conn, "nope", adapters=self.adapters)
        self.assertEqual((cm.exception.code, str(cm.exception)), (2, "unknown conversation nope; start it with --new"))
        with self.assertRaises(anjir.AnjirError) as cm:
            anjir.standup_text(self.conn, since="bogus", all_projects=True, adapters=self.adapters, now=T)
        self.assertEqual((cm.exception.code, str(cm.exception)), (2, anjir.SINCE_ERR))


def _imports(source):
    """(modules imported, True if any relative import) of a module source."""
    mods, relative = [], False
    for node in ast.walk(ast.parse(source)):
        if isinstance(node, ast.Import):
            mods += [a.name for a in node.names]
        elif isinstance(node, ast.ImportFrom):
            relative = relative or node.level > 0
            mods.append(node.module or "")
            mods += [f"{node.module}.{a.name}" for a in node.names]
    return mods, relative


def _views_violations(source):
    mods, relative = _imports(source)
    return [m for m in mods if m == "anjir" or m.startswith(("anjirlib.api", "anjirlib.cli"))] + (["relative"] if relative else [])


def _render_violations(source):
    mods, relative = _imports(source)
    return [m for m in mods if m == "anjir" or m.split(".")[0] in ("anjirlib", "sqlite3")] + (["relative"] if relative else [])


class TestViewsStructure(RichFixture):
    F12_MOVED = ("UNDELIVERED_EVENTS", "_is_default_name", "_resent", "reply_state", "_scope", "SINCE_RE", "SINCE_ERR",
                 "_parse_since", "_seat_state", "_fmt_full", "_fmt_time")
    EXECUTE_FREE = ("_needs_attention_lines", "_open_verdicts_lines", "_unanswered_lines", "_handover_status",
                    "_team_lines", "_team_line", "_conversation_lines",
                    "log_text", "inbox_text", "status_text", "standup_text")  # facade compositions that must hold no `.execute(` call
    ROUTES_DONE = ("log", "inbox", "status", "standup")   # text entry points whose views/render calls are spied

    def _root(self):
        return os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

    def _read(self, *parts):
        with open(os.path.join(self._root(), *parts), encoding="utf-8") as f:
            return f.read()

    def test_f12_import_direction(self):
        self.assertEqual(_views_violations(self._read("anjirlib", "core", "views.py")), [])
        self.assertEqual(_render_violations(self._read("anjirlib", "cli", "render.py")), [])
        core = os.path.join(self._root(), "anjirlib", "core")
        for fname in sorted(os.listdir(core)):
            if fname.endswith(".py") and fname != "views.py":
                mods, _ = _imports(self._read("anjirlib", "core", fname))
                with self.subTest(module=fname):
                    self.assertNotIn("anjirlib.core.views", mods)
        # controls: the detectors flag a bad virtual source and pass a good one
        for bad in ("import anjir", "from anjirlib.api import x", "import anjirlib.cli.render", "from . import x"):
            self.assertTrue(_views_violations(bad), bad)
        for bad in ("import anjir", "import sqlite3", "import anjirlib.core.db", "from anjirlib.core import db"):
            self.assertTrue(_render_violations(bad), bad)
        self.assertEqual(_views_violations("import re, sqlite3\nimport anjirlib.core.db as db"), [])
        self.assertEqual(_render_violations("from datetime import datetime"), [])

    def _facade_functions(self):
        # F13: the moved compositions (roster_text, whoami and the EXECUTE_FREE/F12_MOVED names) are parsed
        # from cli/main.py; doctor and the remaining facade functions are parsed from anjir.py.
        def funcs_of(*parts):
            tree = ast.parse(self._read(*parts))
            return {n.name: n for n in tree.body if isinstance(n, ast.FunctionDef)}
        funcs = funcs_of("anjir.py")
        funcs.update(funcs_of("anjirlib", "cli", "main.py"))
        return funcs

    def test_f12_facade_compositions_route_through_views_and_render(self):
        funcs = self._facade_functions()
        loads = lambda node: {n.id for n in ast.walk(node) if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Load)}
        attrs = lambda node: {(n.value.id, n.attr) for n in ast.walk(node)
                              if isinstance(n, ast.Attribute) and isinstance(n.value, ast.Name)}
        for name, node in funcs.items():  # moved names are read only as views.X / render.X attributes
            with self.subTest(function=name):
                self.assertEqual(sorted(loads(node) & set(self.F12_MOVED)), [])
        self.assertIn(("views", "_seat_state"), attrs(funcs["roster_text"]))            # R7
        self.assertIn(("views", "_is_default_name"), attrs(funcs["doctor"]))
        self.assertIn(("outbox", "OUTBOX_TTL"), attrs(funcs["doctor"]))
        self.assertNotIn("OUTBOX_TTL", loads(funcs["doctor"]))
        for name in self.EXECUTE_FREE:  # compositions hold no SQL
            execs = [n for n in ast.walk(funcs[name]) if isinstance(n, ast.Call) and isinstance(n.func, ast.Attribute)
                     and n.func.attr == "execute"]
            self.assertEqual(execs, [], name)
        # F9 scanner rule (Global Constraints): every patch attribute name is a string literal, and each patch is
        # built lazily, so a route whose views/render function does not exist yet is never touched.
        routes = {
            "log": (lambda: anjir.log_text(self.conn, "c1", adapters=self.adapters),
                    lambda: mock.patch.object(views, "log_data", wraps=views.log_data),
                    lambda: mock.patch.object(render, "log", wraps=render.log)),
            "inbox": (lambda: anjir.inbox_text(self.conn, "cc"),
                      lambda: mock.patch.object(views, "inbox_data", wraps=views.inbox_data),
                      lambda: mock.patch.object(render, "inbox", wraps=render.inbox)),
            "status": (lambda: anjir.status_text(self.conn, all_projects=True, adapters=self.adapters),
                       lambda: mock.patch.object(views, "status_data", wraps=views.status_data),
                       lambda: mock.patch.object(render, "status", wraps=render.status)),
            "standup": (lambda: anjir.standup_text(self.conn, all_projects=True, adapters=self.adapters, now=T),
                        lambda: mock.patch.object(views, "standup_data", wraps=views.standup_data),
                        lambda: mock.patch.object(render, "standup", wraps=render.standup))}
        if self.ROUTES_DONE:
            self.build()
        for key in self.ROUTES_DONE:  # the text entry point reaches views.X_data and render.X exactly once
            call, view_patch, render_patch = routes[key]
            with mock.patch.object(anjir.time, "time", return_value=T), view_patch() as v, render_patch() as r:
                call()
            with self.subTest(route=key):
                v.assert_called_once()
                r.assert_called_once()

    def test_f12_data_is_json_and_render_needs_no_db(self):
        self.build()
        captured = []

        def record(name, real):  # a plain wrapper; the patch attribute names below are string literals (F9 scanner)
            def wrapper(*args, **kwargs):
                result = real(*args, **kwargs)
                captured.append((name, result))
                return result
            return wrapper
        with mock.patch.object(views, "status_data", new=record("status_data", views.status_data)), \
             mock.patch.object(views, "standup_data", new=record("standup_data", views.standup_data)), \
             mock.patch.object(views, "log_data", new=record("log_data", views.log_data)), \
             mock.patch.object(views, "inbox_data", new=record("inbox_data", views.inbox_data)):
            texts = self.run_snapshots()
            with mock.patch.object(anjir.time, "time", return_value=T):
                texts["EMPTY"] = anjir.standup_text(self.conn, since="1m", all_projects=True,
                                                    adapters=self.adapters, now=T)
        self.assertEqual([n for n, _ in captured], ["status_data"] * 4 + ["inbox_data", "log_data"]
                         + ["standup_data"] * 4)
        for _, data in captured:
            json.dumps(data)  # every top-level data result is JSON-serialisable
        empty = captured[-1][1]  # Review Focus 5: an empty window queries neither conversations nor totals
        self.assertEqual((empty["messages"], empty["conversations"], empty["totals"]), (0, [], None))
        self.assertIn("nothing happened in this window", texts["EMPTY"])
        self.conn.close()  # render needs no database
        renderers = {"status_data": render.status, "inbox_data": render.inbox, "log_data": render.log,
                     "standup_data": render.standup}
        self.assertEqual([renderers[n](d) for n, d in captured], list(texts.values()))


class TestReplyState(Base):
    def setUp(self):
        super().setUp()
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("terra", "codex", "t1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "test", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        anjir.open_conversation(self.conn, "c1", "p")
        # SO Task 6: status_text derives its project from cwd; the fixture's cwd is the project p here.
        original, sessions.project_id = sessions.project_id, lambda cwd: "p"
        self.addCleanup(setattr, sessions, "project_id", original)
        self.mid, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "question", adapters=self.ad)

    def row(self):
        return self.conn.execute("SELECT * FROM messages WHERE msg_id=?", (self.mid,)).fetchone()

    def age(self, seconds):
        self.conn.execute("UPDATE messages SET updated_at=? WHERE msg_id=?", (time.time() - seconds, self.mid))

    def test_states(self):
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "unacked")
        self.age(601)
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "stale")
        anjir.send(self.conn, "c1", "terra", ["cc"], "answer", reply_to=[self.mid], adapters=self.ad)
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "answered")

    def test_mid_turn_recipient_is_not_stale(self):
        self.age(601)
        self.fake.busy = {"t1"}
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "unacked")

    def test_dead_recipient_left_mid_turn_is_stale(self):  # plan review I2
        self.age(601)
        self.fake.busy = {"t1"}
        self.fake.dead.add("t1")
        self.assertEqual(anjir.reply_state(self.conn, self.row(), time.time(), self.ad, {}), "stale")

    def test_status_unanswered_section_not_needs_attention(self):  # Terra: keep NEEDS ATTENTION for failures
        self.age(601)
        out = anjir.status_text(self.conn, cwd="/w", adapters=self.ad)
        unanswered = out.split("UNANSWERED")[1].split("UNDELIVERED EVENTS")[0]
        attention = out.split("NEEDS ATTENTION")[1].split("UNANSWERED")[0]
        self.assertIn(self.mid, unanswered)
        self.assertNotIn(self.mid, attention)

    def test_unanswered_is_limited_to_20_newest(self):  # review focus 3
        self.conn.execute("UPDATE conversations SET max_hops=30, hops_auto=0, batches_granted=2 WHERE id='c1'")
        for i in range(25):
            anjir.send(self.conn, "c1", "cc", ["terra"], f"q{i}", adapters=self.ad)
        self.conn.execute("UPDATE messages SET updated_at=? WHERE status='sent'", (time.time() - 601,))
        out = anjir.status_text(self.conn, cwd="/w", adapters=self.ad)
        unanswered = out.split("UNANSWERED")[1].split("UNDELIVERED EVENTS")[0]
        self.assertEqual(len([l for l in unanswered.splitlines() if l.strip()]), 21)  # 20 rows + "(more …)" line

    def test_log_shows_state(self):
        self.assertIn("status=sent unacked", anjir.log_text(self.conn, "c1", adapters=self.ad))




    def test_fyi_is_never_stale_and_not_in_inbox(self):  # gaps G-1, G-2
        mid, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "fyi only", adapters=self.ad, fyi=True)
        self.conn.execute("UPDATE messages SET updated_at=? WHERE status='sent'", (time.time() - 601,))
        row = self.conn.execute("SELECT * FROM messages WHERE msg_id=?", (mid,)).fetchone()
        self.assertEqual(anjir.reply_state(self.conn, row, time.time(), self.ad, {}), "fyi")
        inbox = anjir.inbox_text(self.conn, "terra")
        self.assertIn(self.mid, inbox)
        self.assertNotIn(mid, inbox)
        self.assertIn("(nothing waiting", anjir.inbox_text(self.conn, "cc"))

    def test_dead_auto_named_sessions_hidden(self):  # item 2
        anjir.upsert_session(self.conn, "codex-0123456789ab", "codex", "01a0-0123456789ab", None, "/w", None, "t",
                             adapters=self.ad)
        anjir.upsert_session(self.conn, "oldname", "codex", "t8", None, "/w", None, "t", adapters=self.ad)
        self.fake.dead.update({"01a0-0123456789ab", "t8"})
        out = anjir.status_text(self.conn, cwd="/w", adapters=self.ad)
        self.assertNotIn("codex-0123456789ab", out)
        self.assertIn("oldname", out)
        self.assertIn("1 dead auto-named sessions hidden", out)
        self.assertIn("codex-0123456789ab",
                      anjir.status_text(self.conn, cwd="/w", adapters=self.ad, all_sessions=True))

    def test_fyi_flag_set_at_insert_and_inherited_by_resend(self):  # review I3, M2
        mid, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "fyi", adapters=self.ad, fyi=True)
        self.assertEqual(self.conn.execute("SELECT expects_reply FROM messages WHERE msg_id=?", (mid,)).fetchone()[0], 0)
        mid2, _ = anjir.send(self.conn, "c1", "cc", ["terra"], "again", adapters=self.ad, resend_of=mid)
        self.assertEqual(self.conn.execute("SELECT expects_reply FROM messages WHERE msg_id=?", (mid2,)).fetchone()[0], 0)

    def test_default_name_is_derived_not_pattern(self):  # review M1
        anjir.upsert_session(self.conn, "claude-deadbeef", "claude", "zz99", None, "/w", None, "t", adapters=self.ad)
        anjir.upsert_session(self.conn, "claude-abcd1234", "claude", "abcd1234-x", None, "/w", None, "t", adapters=self.ad)
        self.fake.dead.update({"zz99", "abcd1234-x"})
        out = anjir.status_text(self.conn, cwd="/w", adapters=self.ad)
        self.assertIn("claude-deadbeef", out)
        self.assertNotIn("claude-abcd1234", out)

    def test_inbox_is_capped_at_20(self):  # review M4
        self.conn.execute("UPDATE conversations SET max_hops=30, hops_auto=0, batches_granted=2 WHERE id='c1'")
        for i in range(25):
            anjir.send(self.conn, "c1", "cc", ["terra"], f"q{i}", adapters=self.ad)
        out = anjir.inbox_text(self.conn, "terra").splitlines()
        self.assertEqual(len(out), 22)  # header + 20 rows + "(more …)"
        self.assertIn("(more: 6", out[-1])


class TestMP2EventOwnership(Base):
    """MP2 Task 1 (R1–R3, AC1–AC2): additive event ownership and project-scoped status."""

    def setUp(self):
        super().setUp()
        self.ad = {"claude": Fake(), "codex": Fake()}

    def cols(self, conn, table="events"):
        return {r[1] for r in conn.execute(f"PRAGMA table_info({table})")}

    def legacy(self, events=(), name="legacy"):
        """A complete version-2 ledger copied from self.db whose `events` table lacks `project_id`.

        The copy is checkpointed and returned to rollback-journal mode so a later hash compares the
        database bytes only. `events` rows are inserted with the legacy five columns.
        """
        d = os.path.join(self.tmp.name, name)
        os.makedirs(d, exist_ok=True)
        path = os.path.join(d, "state.db")
        for source, target in ((self.db, path), (os.path.join(os.path.dirname(self.db), "config.db"),
                                                 os.path.join(d, "config.db"))):
            if not os.path.exists(source):
                continue
            with contextlib.closing(sqlite3.connect(source)) as src, contextlib.closing(sqlite3.connect(target)) as dst:
                src.backup(dst)
        con = sqlite3.connect(path, isolation_level=None)
        con.execute("PRAGMA wal_checkpoint(TRUNCATE)")
        con.execute("CREATE TABLE events_old(id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT,"
                    " msg_id TEXT, detail TEXT)")
        con.execute("INSERT INTO events_old SELECT id, at, kind, conv_id, msg_id, detail FROM events")
        con.execute("DELETE FROM events_old")
        for kind, conv, detail in events:
            con.execute("INSERT INTO events_old(kind, conv_id, detail) VALUES(?,?,?)", (kind, conv, detail))
        con.execute("DROP TABLE events")
        con.execute("ALTER TABLE events_old RENAME TO events")
        con.execute("PRAGMA user_version=2")
        con.execute("PRAGMA journal_mode=DELETE")
        con.close()
        cfg = os.path.join(d, "config.db")
        if os.path.exists(cfg):
            with contextlib.closing(sqlite3.connect(cfg, isolation_level=None)) as c:
                c.execute("PRAGMA journal_mode=DELETE")
        return path

    def test_mp2_event_additive_schema(self):
        # AC1 fresh schema: the column is part of the events CREATE TABLE, not only a later ALTER.
        self.assertIn("project_id", self.cols(self.conn))
        fresh = [r[1] for r in self.conn.execute("PRAGMA table_info(events)")]
        self.assertLess(fresh.index("project_id"), fresh.index("detail"))  # declared, not only appended
        create = self.conn.execute("SELECT sql FROM sqlite_master WHERE type='table' AND name='events'").fetchone()[0]
        self.assertIn("project_id", create)
        with core_db.tx(self.conn):
            core_db.event(self.conn, "probe_kind", "c1", "m1", event_project_id="proj-a",
                          project_id="json-only", note="n")
        row = self.conn.execute("SELECT project_id, detail FROM events WHERE kind='probe_kind'").fetchone()
        self.assertEqual(row["project_id"], "proj-a")  # ownership lives in the column ...
        self.assertEqual(json.loads(row["detail"]), {"project_id": "json-only", "note": "n"})  # ... not in JSON
        self.assertIn("project_id", self.cols(self.conn))
        # AC1 unstamped event: a connection whose events table has the older shape (no project_id) still
        # accepts an event that carries no ownership stamp, because the column is not named then.
        older = sqlite3.connect(":memory:")
        older.execute("CREATE TABLE events(id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT,"
                      " msg_id TEXT, detail TEXT)")
        self.assertNotIn("project_id", self.cols(older))
        with core_db.tx(older):
            core_db.event(older, "probe_unstamped", "c1", "m1", note="n")
        row = older.execute("SELECT kind, detail FROM events WHERE kind='probe_unstamped'").fetchone()
        self.assertEqual((row[0], json.loads(row[1])), ("probe_unstamped", {"note": "n"}))
        older.close()
        # AC1 legacy version-2 ledger: one additive column through the normal writable connect, old detail
        # bytes and user_version unchanged, and the historical row gains a NULL ownership.
        detail = '{"note":"legacy", "project_id": "json-proj", "z":1}'
        path = self.legacy([("outbox_failed", "c-old", detail)])
        con = sqlite3.connect(path)
        con.execute("PRAGMA journal_mode=WAL")
        con.close()
        migrated = core_db.connect(path)
        self.assertIn("project_id", self.cols(migrated))
        self.assertEqual(migrated.execute("PRAGMA user_version").fetchone()[0], 2)
        old = migrated.execute("SELECT project_id, detail FROM events WHERE kind='outbox_failed'").fetchone()
        self.assertEqual((old["project_id"], old["detail"]), (None, detail))
        self.assertEqual([r[1] for r in migrated.execute("PRAGMA table_info(events)")].count("project_id"), 1)
        # AC1 settled ledger: no additive write transaction. A held write lock must not block the connect.
        blocker = sqlite3.connect(path, isolation_level=None, timeout=0)
        blocker.execute("BEGIN IMMEDIATE")
        try:
            settled = core_db.connect(path, timeout=0)
            self.assertEqual(settled.execute("PRAGMA user_version").fetchone()[0], 2)
            settled.close()
        finally:
            blocker.execute("ROLLBACK")
            blocker.close()
        migrated.close()
        # AC1 two simultaneous first connectors on a legacy ledger both succeed, one column only, and every
        # additive application runs inside the serialized write transaction (never in autocommit).
        for round_no in range(6):
            path = self.legacy([("outbox_failed", "c-old", detail)], name=f"race{round_no}")
            errors, inside, barrier = [], [], threading.Barrier(2)

            def first():
                try:
                    barrier.wait(timeout=10)
                    core_db.connect(path, timeout=10).close()
                except BaseException as exc:  # recorded, asserted empty below
                    errors.append(exc)

            real_apply = core_db._apply_schema

            def record(conn):
                inside.append(conn.in_transaction)
                return real_apply(conn)
            threads = [threading.Thread(target=first) for _ in range(2)]
            with mock.patch.object(core_db, "_apply_schema", side_effect=record):
                [t.start() for t in threads]
                [t.join(20) for t in threads]
            self.assertEqual(errors, [], f"round {round_no}")
            self.assertTrue(inside, f"round {round_no}")
            self.assertTrue(all(inside), f"round {round_no}: additive step outside a transaction")
            with contextlib.closing(sqlite3.connect(path)) as check:
                names = [r[1] for r in check.execute("PRAGMA table_info(events)")]
            self.assertEqual(names.count("project_id"), 1, f"round {round_no}")
            with contextlib.closing(sqlite3.connect(path)) as again:
                self.assertEqual(again.execute("PRAGMA user_version").fetchone()[0], 2)

    def _scope_fixture(self):
        for cid, pid in (("ca", "pa"), ("cb", "pb"), ("cn", None)):
            self.conn.execute("INSERT INTO conversations(id, project_id, cross_project, max_hops) VALUES(?,?,0,6)",
                              (cid, pid))
        ev = lambda kind, conv, pid, text: core_db.event(self.conn, kind, conv, None, event_project_id=pid, text=text)
        with core_db.tx(self.conn):
            ev("outbox_failed", "ca", "pb", "TEXT-A-CONV")        # conversation owns A; the stamp B is inert
            ev("outbox_failed", None, "pa", "ORPHAN-A")
            ev("turn_window_unknown", "missing", "pa", "DANGLING-A")
            for i in range(25):
                ev("outbox_failed", "cb", "pb", f"FOREIGN-{i:02d}")
            ev("outbox_failed", None, "pb", "ORPHAN-B")
            ev("outbox_failed", None, None, "ORPHAN-NONE")
            ev("outbox_failed", "missing", None, "DANGLING-NONE")
            ev("notice_error", "cn", None, "NULLPROJ-CONV")
            ev("outbox_failed", "cb", "pa", "TEXT-B-CONV")  # conversation owns B; the stamp A is inert
        ev("delivery_report_failed", None, "pa", "TEXT-A-SECOND")

    def out(self, conn, proj, conv=None, all_projects=False):
        return views.status_data(conn, proj=proj, conv=conv, all_projects=all_projects, all_sessions=False,
                                 adapters=self.ad, roster={}, actors={}, roster_warning=None)

    def texts(self, data):
        return [json.loads(e["detail"]).get("text") for e in data["undelivered_events"]]

    def test_mp2_event_scope_before_limit(self):
        self._scope_fixture()
        a = self.texts(self.out(self.conn, "pa"))
        self.assertEqual(sorted(a), ["DANGLING-A", "ORPHAN-A", "TEXT-A-CONV", "TEXT-A-SECOND"])  # 20 not hit
        self.assertEqual(a[0], "TEXT-A-SECOND")  # newest first
        b = self.texts(self.out(self.conn, "pb"))
        self.assertEqual(len(b), 20)
        self.assertEqual(b[0], "TEXT-B-CONV")
        self.assertTrue(all(t.startswith("FOREIGN-") or t in ("TEXT-B-CONV", "ORPHAN-B") for t in b))
        self.assertNotIn("ORPHAN-NONE", b)  # an unstamped orphan is hidden even for its would-be project
        for foreign in ("TEXT-A-CONV", "ORPHAN-A", "DANGLING-A", "TEXT-A-SECOND", "ORPHAN-NONE", "NULLPROJ-CONV"):
            self.assertNotIn(foreign, b)
        n = self.texts(self.out(self.conn, None))
        self.assertEqual(n, ["NULLPROJ-CONV"])  # a null project sees no unstamped orphan
        everything = self.texts(self.out(self.conn, "pa", all_projects=True))
        self.assertIn("ORPHAN-NONE", everything)
        self.assertIn("DANGLING-NONE", everything)
        self.assertIn("TEXT-B-CONV", everything)
        self.assertEqual(len(everything), 20)  # the existing descending-id LIMIT still applies
        explicit = self.texts(self.out(self.conn, "pa", conv="ca"))
        self.assertEqual(explicit, ["TEXT-A-CONV"])  # no unstamped orphan via --conv
        combined = self.texts(self.out(self.conn, "pa", conv="ca", all_projects=True))
        self.assertEqual(combined, ["TEXT-A-CONV"])
        lone_b = self.texts(self.out(self.conn, "pa", conv="cb"))
        self.assertEqual(len(lone_b), 20)  # explicit conv on B still shows only B's conversation events
        self.assertTrue(all(t.startswith("FOREIGN-") or t == "TEXT-B-CONV" for t in lone_b))
        # AC2/F10: a dangling conversation id grants no visibility by itself; the orphan rule applies.
        self.assertEqual(self.texts(self.out(self.conn, "pb", conv="missing")), [])
        self.assertEqual(self.texts(self.out(self.conn, "pa", conv="missing")), ["DANGLING-A"])
        dangling_all = self.texts(self.out(self.conn, "pb", conv="missing", all_projects=True))
        self.assertEqual(sorted(dangling_all), ["DANGLING-A", "DANGLING-NONE"])
        shape = self.out(self.conn, "pa")
        self.assertEqual(set(shape), {"roster_warning", "sessions", "hidden_dead_auto", "handover", "conversations",
                                      "now", "needs_attention", "open_verdicts", "unanswered", "undelivered_events"})
        self.assertEqual({k for e in shape["undelivered_events"] for k in e}, {"kind", "conv_id", "detail"})

    def test_mp2_dangling_conv_follows_orphan_rule(self):
        """CR-6 finding 1: `--conv` on an absent conversation does not bypass project scope.

        A dangling id is an orphan, so only a non-null stamp equal to the current project is visible without
        `--all-projects`; an extant foreign conversation stays explicitly selectable."""
        self._scope_fixture()
        with core_db.tx(self.conn):  # a dangling id carrying a *foreign* stamp
            core_db.event(self.conn, "outbox_failed", "missing", None, event_project_id="pb", text="DANGLING-B")
        a = self.texts(self.out(self.conn, "pa", conv="missing"))
        self.assertEqual(a, ["DANGLING-A"])   # own stamp only
        self.assertNotIn("DANGLING-B", a)     # a foreign stamp stays hidden
        self.assertNotIn("DANGLING-NONE", a)  # a null stamp stays hidden
        b = self.texts(self.out(self.conn, "pb", conv="missing"))
        self.assertEqual(b, ["DANGLING-B"])   # the finding's decisive case: project B, absent conversation
        self.assertNotIn("DANGLING-A", b)
        self.assertNotIn("DANGLING-NONE", b)
        self.assertEqual(self.texts(self.out(self.conn, None, conv="missing")), [])  # a null project sees none
        for proj in ("pa", "pb", None):
            every = self.texts(self.out(self.conn, proj, conv="missing", all_projects=True))
            self.assertEqual(sorted(every), ["DANGLING-A", "DANGLING-B", "DANGLING-NONE"])
        # extant conversations keep their own selection, foreign included, with and without --all-projects
        self.assertEqual(self.texts(self.out(self.conn, "pa", conv="ca")), ["TEXT-A-CONV"])
        foreign = self.texts(self.out(self.conn, "pa", conv="cb"))
        self.assertEqual(len(foreign), 20)
        self.assertTrue(all(t.startswith("FOREIGN-") or t == "TEXT-B-CONV" for t in foreign))
        self.assertEqual(self.texts(self.out(self.conn, "pa", conv="cn")), ["NULLPROJ-CONV"])
        # the real status path (project B, dangling conversation) prints no foreign or unstamped row
        original = sessions.project_id
        sessions.project_id = lambda cwd: {"A": "pa", "B": "pb"}.get(cwd)
        try:
            real = anjir.status_text(self.conn, conv="missing", cwd="B", adapters=self.ad)
        finally:
            sessions.project_id = original
        self.assertIn("DANGLING-B", real)
        for hidden in ("DANGLING-A", "DANGLING-NONE", "ORPHAN-A", "FOREIGN-", "TEXT-A-CONV"):
            self.assertNotIn(hidden, real)

    def test_mp2_readonly_legacy_event_scope(self):
        # AC2/R2: a read-only version-2 ledger with no `events.project_id` is read without migrating it.
        for cid, pid in (("ca", "pa"), ("cb", "pb"), ("cn", None)):
            self.conn.execute("INSERT INTO conversations(id, project_id, cross_project, max_hops) VALUES(?,?,0,6)",
                              (cid, pid))
        path = self.legacy([("outbox_failed", "ca", '{"text":"RO-A"}'),
                            ("outbox_failed", "cb", '{"text":"RO-B"}'),
                            ("outbox_failed", None, '{"text":"RO-ORPHAN"}'),
                            ("turn_window_unknown", "missing", '{"text":"RO-DANGLING"}'),
                            ("notice_error", "cn", '{"text":"RO-NULLPROJ"}')])
        def blob():
            with open(path, "rb") as f:
                return f.read()
        before = blob()
        directory = os.path.dirname(path)
        original = sessions.project_id
        sessions.project_id = lambda cwd: {"A": "pa", "B": "pb", "N": None}.get(cwd)
        os.chmod(directory, 0o555)  # no -wal/-shm or migration write is possible in this directory
        try:
            ro = core_db.connect(path, readonly=True)
            try:
                self.assertNotIn("project_id", self.cols(ro))
                a = self.texts(self.out(ro, "pa"))
                self.assertEqual(sorted(a), ["RO-A"])
                self.assertEqual(sorted(self.texts(self.out(ro, "pb"))), ["RO-B"])
                self.assertEqual(sorted(self.texts(self.out(ro, None))), ["RO-NULLPROJ"])
                self.assertEqual(sorted(self.texts(self.out(ro, "pa", conv="ca"))), ["RO-A"])
                # CR-6 finding 1 (legacy read-only schema, no ownership column): every orphan is unstamped, so
                # a dangling id shows nothing without --all-projects and everything with it.
                self.assertEqual(self.texts(self.out(ro, "pa", conv="missing")), [])
                self.assertEqual(self.texts(self.out(ro, "pb", conv="missing")), [])
                self.assertEqual(self.texts(self.out(ro, "pa", conv="missing", all_projects=True)), ["RO-DANGLING"])
                self.assertNotIn("RO-DANGLING", anjir.status_text(ro, cwd="A", adapters=self.ad, conv="missing"))
                self.assertIn("RO-DANGLING", anjir.status_text(ro, cwd="A", adapters=self.ad, conv="missing",
                                                               all_projects=True))
                allp = self.texts(self.out(ro, "pa", all_projects=True))
                self.assertEqual(sorted(allp), ["RO-A", "RO-B", "RO-DANGLING", "RO-NULLPROJ", "RO-ORPHAN"])
                # the real status path (read-only connect -> status_text -> status_data) never fails
                self.assertIn("RO-A", anjir.status_text(ro, cwd="A", adapters=self.ad))
                self.assertNotIn("RO-B", anjir.status_text(ro, cwd="A", adapters=self.ad))
                self.assertIn("RO-ORPHAN", anjir.status_text(ro, cwd="A", adapters=self.ad, all_projects=True))
                self.assertNotIn("RO-ORPHAN", anjir.status_text(ro, cwd="N", adapters=self.ad))
            finally:
                ro.close()
        finally:
            sessions.project_id = original
            os.chmod(directory, 0o755)
        self.assertEqual(blob(), before)  # no write, no migration
        with contextlib.closing(sqlite3.connect(path)) as raw:
            self.assertNotIn("project_id", [r[1] for r in raw.execute("PRAGMA table_info(events)")])
            self.assertEqual(raw.execute("PRAGMA user_version").fetchone()[0], 2)


# ---------------------------------------------------------------------------------------------- R3.1 Task 2
class OldLedgerFixture(Base):
    """R3.1 Task 2 (AC2, m2): the shared-view fixture gains an old named dead session and an old eligible
    message in a *new* fixture, so `RichFixture` and its golden bytes stay untouched. The default CLI reports
    still render both with their original text, while the age-filtered helper read hides them."""

    def setUp(self):
        super().setUp()
        self.fake = Fake(model="live-model")
        self.adapters = {"claude": self.fake, "codex": self.fake}
        self.old_last_seen = T - 40 * 86400
        for name, project in (("keeper", "p"), ("named-olddead", "p")):
            self.conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id, last_model,"
                              " model_source, last_seen) VALUES(?,?,?,NULL,'/w',?,NULL,NULL,?)",
                              (name, "claude", "n-" + name, project, self.old_last_seen))
        self.fake.dead.add("n-named-olddead")
        self.conn.execute("INSERT INTO conversations(id, project_id, cross_project, max_hops, peer_extensions,"
                          " created_at, hops_auto) VALUES('cold','p',0,6,1,?,0)", (T - 40 * 86400,))
        self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                          " updated_at, expects_reply) VALUES('old-msg','keeper','cold','named-olddead',"
                          " 'old eligible question','sent',?,?,1)",
                          (T - 40 * 86400, T - 40 * 86400))
        patcher = mock.patch.object(sessions, "project_id", lambda cwd: "p")
        patcher.start()
        self.addCleanup(patcher.stop)
        self.roster = config.effective(self.conn, "p")["seats"]
        self.actors = config.effective(self.conn, "p")["actors"]

    def rows(self, **kw):
        options = {"proj": "p", "all_projects": True, "all_sessions": False}
        options.update(kw)
        return views.session_status_rows(self.conn, adapters=self.adapters, roster=self.roster,
                                         actors=self.actors, **options)


class TestDefaultCallerParity(OldLedgerFixture):
    def test_r31_default_cli_age_defaults_are_unchanged(self):
        """The CLI passes no age filter and renders no metadata: both old rows still show, with the same text."""
        with mock.patch.object(anjir.time, "time", return_value=T):
            text = anjir.status_text(self.conn, cwd="/w", adapters=self.adapters)
        self.assertIn("named-olddead", text)
        self.assertIn("old-msg", text)
        self.assertIn("old eligible question", text)
        self.assertNotIn("hidden_dead_old", text)
        self.assertNotIn("projects:", text)
        untouched = ["  named-olddead        claude dead  model=? (?) project=p",
                     "  cold old-msg named-olddead->keeper stale 57600m :: 'old eligible question'"]
        for line in untouched:
            self.assertIn(line, text)
        with mock.patch.object(anjir.time, "time", return_value=T):
            standup = anjir.standup_text(self.conn, since="90d", cwd="/w", adapters=self.adapters, now=T)
        self.assertIn("old-msg", standup)
        # review m3: standup's TEAM block lists this dead session for the window, so AC2's standup half
        # covers the session as well as its message
        self.assertIn("  named-olddead", standup)

    def test_r31_old_callers_keep_all_shapes(self):
        rows, hidden, side = self.rows()
        self.assertEqual(hidden, 0)
        self.assertEqual(sorted(side), list(range(len(rows))))
        self.assertEqual({row["name"] for row in rows}, {"keeper", "named-olddead"})
        metadata = {}
        rows2, hidden2, side2 = self.rows(dead_older_than_days=7, now=T, metadata=metadata)
        self.assertEqual(hidden2, 0)
        self.assertEqual([row["name"] for row in rows2], ["keeper"])
        self.assertEqual(side2, {0: self.old_last_seen})
        self.assertEqual(metadata["actor_id_by_index"], {0: None})
        with mock.patch.object(anjir.time, "time", return_value=T):
            data = anjir.status_text(self.conn, cwd="/w", adapters=self.adapters)
        self.assertIn("named-olddead", data)

    def test_r31_helper_metadata_is_absent_when_not_asked_for(self):
        """A caller that passes no metadata dict gets exactly the old three-value tuple and no side effects."""
        before = self.conn.total_changes
        rows, hidden, side = self.rows()
        self.assertEqual(self.conn.total_changes, before)
        self.assertEqual(len(rows), 2)
        self.assertFalse(any("actor_id" in row for row in rows))


# ---------------------------------------------------------------------------------------------- R3.1 Task 3
class InboxDefaultsFixture(OldLedgerFixture):
    """R3.1 Task 3 (AC2/AC4): an old pending verdict request, an old stale message and a fresh one in a new
    fixture, so `RichFixture` and its golden bytes stay untouched."""

    def setUp(self):
        super().setUp()
        self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                          " updated_at, expects_reply, asks_verdict) VALUES('old-verdict','keeper','cold',"
                          " 'named-olddead','old verdict question','sent',?,?,1,1)",
                          (T - 40 * 86400, T - 40 * 86400))
        self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                          " updated_at, expects_reply) VALUES('fresh-msg','keeper','cold','named-olddead',"
                          " 'fresh question','sent',?,?,1)", (T - 700, T - 700))

    def unanswered(self, **kw):
        return views.unanswered_data(self.conn, None, True, None, self.adapters, T, **kw)

    def verdicts(self):
        return views.open_verdicts_data(self.conn, None, True, None, self.adapters, T)


class TestInboxDefaultCallerParity(InboxDefaultsFixture):
    def test_r31_default_cli_inbox_text_is_unchanged_and_keeps_old_rows(self):
        """The CLI passes no age filter and renders no kind or metadata word."""
        with mock.patch.object(anjir.time, "time", return_value=T):
            text = anjir.status_text(self.conn, cwd="/w", adapters=self.adapters)
        self.assertIn("  cold old-msg named-olddead->keeper stale 57600m :: 'old eligible question'", text)
        self.assertIn("  cold old-verdict named-olddead->keeper verdict pending (stale) 57600m", text)
        self.assertIn("fresh-msg", text)
        for absent in ("hidden_old", "sender_kind", "recipient_kind", "_kind="):
            self.assertNotIn(absent, text)

    def test_r31_shared_items_gain_only_the_two_kind_keys(self):
        """The shared read models gain exactly `sender_kind`/`recipient_kind`; no `requester_kind`, no metadata."""
        unanswered = {"conv_id", "msg_id", "sender", "recipient", "state", "updated_at", "body",
                      "sender_kind", "recipient_kind"}
        block = {"kind", "conv_id", "msg_id", "sender", "requester", "created_at", "body",
                 "sender_kind", "recipient_kind"}
        pending = {"kind", "conv_id", "msg_id", "sender", "recipient", "reply_state", "updated_at",
                   "sender_kind", "recipient_kind"}
        for item in self.unanswered()["items"]:
            with self.subTest(item=item["msg_id"]):
                self.assertEqual(set(item), unanswered)
                self.assertIn(item["sender_kind"], (None, "seat", "session"))
                self.assertIn(item["recipient_kind"], (None, "seat", "session"))
        for item in self.verdicts()["items"]:
            with self.subTest(item=item["msg_id"]):
                self.assertEqual(set(item), block if item["kind"] == "block" else pending)
                self.assertNotIn("requester_kind", item)
        self.assertEqual(set(self.unanswered()), {"items", "more"})

    def test_r31_metadata_is_opt_in_and_the_default_call_keeps_old_rows(self):
        default = self.unanswered()
        self.assertEqual(set(default), {"items", "more"})
        self.assertNotIn("hidden_old", default)  # not part of the shared shape
        self.assertEqual([i["msg_id"] for i in default["items"]],
                         ["fresh-msg", "old-msg", "old-verdict"])
        metadata = {}
        filtered = self.unanswered(older_than_days=7, metadata=metadata)
        self.assertEqual(set(filtered), {"items", "more"})
        self.assertEqual(metadata, {"hidden_old": 2})  # the two 40-day-old eligible rows
        self.assertEqual([i["msg_id"] for i in filtered["items"]], ["fresh-msg"])
        # the pending verdict request is hidden as unanswered but never filtered out of OPEN VERDICTS
        self.assertEqual([i["msg_id"] for i in self.verdicts()["items"]], ["old-verdict"])
        self.assertEqual(self.verdicts()["items"][0]["kind"], "pending")

    def test_r31_bad_days_raise_in_the_shared_helper(self):
        for bad in (0, -1, True, 1.5, "7"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                self.unanswered(older_than_days=bad)

    def test_r31_party_kind_is_a_pure_function_of_the_displayed_party(self):
        seats = config.effective(self.conn, None)["seats"]
        self.assertEqual(views.party_kind(seats, "code-writer"), "seat")
        self.assertEqual(views.party_kind(seats, "code-writer@p"), "seat")
        self.assertEqual(views.party_kind(seats, "dev@p"), "seat")            # an alias
        self.assertEqual(views.party_kind(seats, "claude-abcd1234"), "session")
        self.assertEqual(views.party_kind(seats, "codex-0123456789ab"), "session")
        self.assertEqual(views.party_kind(seats, "pi-01234567"), "session")
        # the seat test runs before the prefix test: a seat id that starts with a session prefix is a seat
        self.assertEqual(views.party_kind({"claude-helper": {}}, "claude-helper@p"), "seat")
        self.assertEqual(views.party_kind({"pi-lead": {}}, "pi-lead"), "seat")
        for party in (None, "", "keeper", "named-olddead"):
            with self.subTest(party=party):
                self.assertIsNone(views.party_kind(seats, party))
