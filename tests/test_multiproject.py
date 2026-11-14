"""SO Task 13 (R18, R19, R20; AC48-AC53): the one executable six-project scenario, its route and
state isolation, the cardinality boundary, and the six concurrent writers on one ledger.

The shared scenario builder (`ScenarioBase.build`) creates six project pairs by calling the public
CLI `register` entry point (the same seam every real session uses); every test below reads the
resulting ledger through the public party/config seams. `test_s05_six_writers` runs six child
processes behind one file barrier against the one temporary ledger, each sending ten
own-pm -> own-ba messages through `send.send` with a fake adapter that appends each delivery to
its own per-recipient file.
"""
import contextlib
import glob
import io
import os
import subprocess
import sys
import time
import unittest
from unittest import mock

from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
import anjir
import anjirlib.core.config as config
import anjirlib.core.handover as core_handover
import anjirlib.core.protocol as protocol
import anjirlib.core.sessions as sessions
from anjirlib.core.errors import AnjirError

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

# One roster for all six projects: pm has one actor, ba has two so a known model picks one
# deterministically. `dana` (gpt-6-luna) is the ba actor of projects 1 and 2 alike.
ROSTER_SIX = ('[seats.pm]\nnickname="PM"\nposition="PM"\nprofile="PM-PROFILE"\nactors=["pma"]\n\n'
              '[seats.ba]\nnickname="BA"\nposition="BA"\nprofile="BA-PROFILE"\n'
              'expertise=["routing", "review"]\nactors=["dana", "erin"]\n\n'
              '[actors.pma]\nname="PM A"\nmodel="glm-5.3"\npersona="PMA-PERSONA"\n\n'
              '[actors.dana]\nname="Dana"\nmodel="gpt-6-luna"\npersona="DANA-PERSONA"\n\n'
              '[actors.erin]\nname="Erin"\nmodel="glm-5.3"\npersona="ERIN-PERSONA"\n')

PROJECTS = ("p1", "p2", "p3", "p4", "p5", "p6")

# The six-worker child. It records barrier evidence, waits for the parent's `go` file, then sends
# ten own-pm -> own-ba messages in ten separate new conversations through `send.send`, appending
# every delivery to its own file. It never imports `support` (a separate process, no unittest).
WORKER = r'''
import json, os, sys, time
sys.path.insert(0, os.environ["ANJIR_ROOT"])
import anjir
import anjirlib.core.send as core_send

BARRIER = os.environ["BARRIER"]
EVIDENCE = os.environ["EVIDENCE"]
GO = os.environ["GO"]
IDX = os.environ["IDX"]
PROJECT = os.environ["PROJECT"]
SENDER = os.environ["SENDER"]
RECIPIENT = os.environ["RECIPIENT"]
DELIVERY = os.environ["DELIVERY_FILE"]


def note(text):
    with open(EVIDENCE, "a") as f:
        f.write("%s %s %.3f\n" % (IDX, text, time.monotonic()))


class Adapter:
    def current_model(self, s):
        return "gpt-6-luna"

    def is_alive(self, s):
        return True

    def deliver(self, s, text):
        with open(DELIVERY, "a") as f:
            f.write("%s\t%s\n" % (s["native_id"], text.replace("\n", "\\n")))


note("start")
with open(os.path.join(BARRIER, "ready-" + IDX), "w") as f:
    f.write("1")
deadline = time.monotonic() + 15
while not os.path.exists(GO):
    if time.monotonic() >= deadline:
        note("timeout")
        sys.exit(3)
    time.sleep(0.01)
note("go")
conn = anjir.connect(os.environ["ANJIR_DB"])
ad = {"claude": Adapter(), "codex": Adapter()}
for i in range(10):
    conv = "w" + IDX + "-" + str(i)
    anjir.open_conversation(conn, conv, PROJECT)
    _mid, res = core_send.send(conn, conv, SENDER, [RECIPIENT], "m-" + IDX + "-" + str(i), adapters=ad)
    if res != {RECIPIENT: "sent"}:
        note("bad " + json.dumps(res))
        sys.exit(4)
note("done")
conn.close()
'''


class ScenarioBase(Base):
    """The one shared scenario builder: a served roster, six project selections, and a public-CLI
    `register` for each pm/ba pair. The project resolver is patched (the §3.4 grammar owns the real
    id) the way the Task 6-12 fixtures already pin a project."""

    def setUp(self):
        super().setUp()
        self.write_roster(ROSTER_SIX)
        self.fake = HFake(started=time.time() - 60)  # permission mode "auto", so handover accept works
        self.ad = {"claude": self.fake, "codex": self.fake}
        self.state = {"project": PROJECTS[0]}
        patcher = mock.patch.object(sessions, "resolve_project",
                                    side_effect=lambda conn, cwd: self.state["project"])
        patcher.start()
        self.addCleanup(patcher.stop)

    def write_roster(self, text):
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as handle:
            handle.write(text)
        seed_config(self.conn, text)

    def register(self, native, seat, model, project):
        """A real `anjir register [--name SEAT]` in PROJECT with a controlled discovered model."""
        self.state["project"] = project
        out, err = io.StringIO(), io.StringIO()
        env = {"CLAUDE_CODE_SESSION_ID": native}
        argv = ["register"] + (["--name", seat] if seat else [])
        with mock.patch.dict(os.environ, env), \
             mock.patch.object(sessions.adapters_module, "ADAPTERS", self.ad), \
             mock.patch.object(sessions.adapters_module.Claude, "current_model", return_value=model), \
             contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = anjir.main(argv)
        return rc, out.getvalue(), err.getvalue()

    def build(self, projects=PROJECTS):
        """Create one concurrently seated pm/ba pair per project; return the pairs keyed by project."""
        pairs = {}
        for index, pid in enumerate(projects, start=1):
            for seat, native, model in (("pm", f"pm{index}", "glm-5.3"), ("ba", f"ba{index}", "gpt-6-luna")):
                rc, _out, err = self.register(native, seat, model, pid)
                if rc != 0:
                    raise AssertionError(f"register {seat}@{pid} failed: {err}")
            pairs[pid] = self.pair(pid, index)
        return pairs

    def pair(self, pid, index):
        pm = sessions.get_session(self.conn, f"pm@{pid}")
        ba = sessions.get_session(self.conn, f"ba@{pid}")
        return {"project": pid, "pm_handle": pm["handle"], "ba_handle": ba["handle"],
                "pm_native": f"pm{index}", "ba_native": f"ba{index}",
                "pm_occ": pm["occupancy"], "ba_occ": ba["occupancy"]}

    def actor_of(self, occupancy_id):
        return self.conn.execute("SELECT actor FROM occupancies WHERE id=?", (occupancy_id,)).fetchone()[0]

    def project_state(self, pid):
        """Every project-scoped row of PID plus its ba inbox, for a before/after isolation check."""
        convs = [r[0] for r in self.conn.execute("SELECT id FROM conversations WHERE project_id=?", (pid,))]
        placeholders = ",".join("?" * len(convs)) or "NULL"
        return {
            "sessions": [tuple(r) for r in self.conn.execute(
                "SELECT * FROM sessions WHERE project_id=? ORDER BY name", (pid,))],
            "occupancies": [tuple(r) for r in self.conn.execute(
                "SELECT * FROM occupancies WHERE project_id=? ORDER BY id", (pid,))],
            "handoffs": [tuple(r) for r in self.conn.execute(
                "SELECT * FROM handoffs WHERE project_id=? ORDER BY id", (pid,))],
            "handovers": [tuple(r) for r in self.conn.execute(
                "SELECT * FROM handovers WHERE seat LIKE ? ORDER BY id", ("%@" + pid,))],
            "conversations": [tuple(r) for r in self.conn.execute(
                "SELECT * FROM conversations WHERE project_id=? ORDER BY id", (pid,))],
            "messages": [tuple(r) for r in self.conn.execute(
                f"SELECT * FROM messages WHERE conv_id IN ({placeholders}) ORDER BY msg_id, recipient", convs)],
            "inbox": anjir.inbox_text(self.conn, f"ba@{pid}"),
        }

    def gate(self, pid, native):
        self.state["project"] = pid
        return protocol.gate(self.conn, "/w", env={"CLAUDE_CODE_SESSION_ID": native})


class TestSixProjectScenario(ScenarioBase):
    """AC48-AC51: the mandatory six-project scenario, its isolation, and the cardinality boundary."""

    def test_s01_six_projects(self):
        # AC48: one executable scenario creates six concurrently seated pm/ba pairs. The same actor
        # entry (not merely equal free text) occupies ba in projects 1 and 2.
        pairs = self.build()
        self.assertEqual(set(pairs), set(PROJECTS))
        for pid, info in pairs.items():
            pm = sessions.get_session(self.conn, f"pm@{pid}")
            ba = sessions.get_session(self.conn, f"ba@{pid}")
            self.assertEqual((pm["seat"], pm["name"], pm["project_id"]), ("project-manager", f"project-manager@{pid}", pid))
            self.assertEqual((ba["seat"], ba["name"], ba["project_id"]), ("spec-reviewer", f"spec-reviewer@{pid}", pid))
            self.assertEqual(self.actor_of(info["pm_occ"]), "pma")
            self.assertEqual(self.actor_of(info["ba_occ"]), "dana")
        # six independent seat contexts: six active pm and six active ba occupancies
        active = self.conn.execute("SELECT seat, COUNT(*) AS n FROM occupancies WHERE state='active'"
                                   " GROUP BY seat ORDER BY seat").fetchall()
        self.assertEqual([(r["seat"], r["n"]) for r in active], [("project-manager", 6), ("spec-reviewer", 6)])
        self.assertEqual({r[0] for r in self.conn.execute(
            "SELECT DISTINCT project_id FROM occupancies WHERE state='active'")}, set(PROJECTS))
        # the same actor entry across projects: the same roster entry id and the same entry data
        eff1, eff2 = config.effective(self.conn, "p1"), config.effective(self.conn, "p2")
        self.assertIn("dana", eff1["seats"]["spec-reviewer"]["actors"])
        self.assertIn("dana", eff2["seats"]["spec-reviewer"]["actors"])
        self.assertEqual(eff1["actors"]["dana"], eff2["actors"]["dana"])
        # the delivered profile of both ba sessions comes from that one entry's persona
        ba1 = [t for n, t in self.fake.sent if n == "ba1"]
        ba2 = [t for n, t in self.fake.sent if n == "ba2"]
        self.assertEqual(len(ba1), 1)
        self.assertEqual(len(ba2), 1)
        self.assertEqual(ba1, ba2)
        self.assertIn("DANA-PERSONA", ba1[0])
        self.assertIn("expertise: routing, review", ba1[0])

    def test_s02_route_isolation(self):
        # AC49: own A -> ba succeeds; an accidental ba@B and B's handle are refused by project
        # scope; an explicit authorized cross_project new conversation with the qualified address
        # succeeds.
        pairs = self.build()
        b = pairs["p2"]
        anjir.open_conversation(self.conn, "c-a", "p1")
        _mid, res = anjir.send(self.conn, "c-a", "pm@p1", ["ba@p1"], "hello", adapters=self.ad)
        self.assertEqual(res, {"spec-reviewer@p1": "sent"})
        before = self.conn.execute("SELECT COUNT(*) FROM messages").fetchone()[0]
        with self.assertRaises(AnjirError) as caught:
            anjir.send(self.conn, "c-a", "pm@p1", ["ba@p2"], "x", adapters=self.ad)
        self.assertIn("crosses projects", str(caught.exception))
        with self.assertRaises(AnjirError) as caught:
            anjir.send(self.conn, "c-a", "pm@p1", [b["ba_handle"]], "x", adapters=self.ad)
        self.assertIn("crosses projects", str(caught.exception))
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM messages").fetchone()[0], before)
        # the authorized cross-project new conversation with the qualified address succeeds
        anjir.open_conversation(self.conn, "c-x", "p1", cross_project=True)
        _mid2, res2 = anjir.send(self.conn, "c-x", "pm@p1", ["ba@p2"], "cross", adapters=self.ad)
        self.assertEqual(res2, {"spec-reviewer@p2": "sent"})
        self.assertEqual(self.conn.execute(
            "SELECT recipient FROM messages WHERE body='cross'").fetchone()[0], "spec-reviewer@p2")

    def test_s03_state_isolation(self):
        # AC50: exercise handover/provenance/pending requests/verdicts/blocks/profile/brief/wrap/seat
        # state in A; none changes B's inbox, handoff, offer, gate, actor or received profile. The
        # existing project_id safety invariant still refuses a cross-project send.
        pairs = self.build()
        b_before = self.project_state("p2")
        b_gate_before = self.gate("p2", "pm2")
        b_profile_before = [t for n, t in self.fake.sent if n == "ba2"]
        self.assertEqual(b_gate_before, (0, []))

        # A: a verdict request, a blocking answer, an open block, and provenance on both messages
        self.state["project"] = "p1"
        anjir.open_conversation(self.conn, "c-a", "p1")
        q, _ = anjir.send(self.conn, "c-a", "pm@p1", ["ba@p1"], "review?", adapters=self.ad, verdict=True)
        block, _ = anjir.send(self.conn, "c-a", "ba@p1", ["pm@p1"], "blocking: fix x", reply_to=[q],
                              adapters=self.ad)
        self.conn.execute("UPDATE messages SET verdict='blocking' WHERE msg_id=?", (block,))
        self.assertEqual([x["msg_id"] for x in anjir.open_blocks(self.conn, requester="project-manager@p1")], [block])
        occ = pairs["p1"]["pm_occ"]
        self.assertEqual(self.conn.execute("SELECT sender_occupancy FROM messages WHERE msg_id=?",
                                           (q,)).fetchone()[0], occ)
        # A: a repeated explicit registration re-delivers the profile (an A-side profile event)
        rc, out, err = self.register("pm1", "pm", "glm-5.3", "p1")
        self.assertEqual(rc, 0, err)
        self.assertIn("profile for seat project-manager delivered", out)
        # A: a brief/wrap handoff belongs to A's project
        hid = anjir.write_handoff(self.conn, "claude", "pm1", "pm@p1", self.tmp.name, "A brief", "A-BODY")[0]
        self.assertEqual(self.conn.execute("SELECT project_id FROM handoffs WHERE id=?", (hid,)).fetchone()[0],
                         "p1")
        # A: an offer and an accept transfer A's pm occupancy to a receiver in A
        self.register("rx1", None, "glm-5.3", "p1")
        offer_file = os.path.join(self.tmp.name, "a.md")
        with open(offer_file, "w") as handle:
            handle.write("x\n")
        core_handover.handover_offer(self.conn, "pm", offer_file, env={"CLAUDE_CODE_SESSION_ID": "pm1"})
        self.assertIsNotNone(self.conn.execute("SELECT 1 FROM handovers WHERE seat='project-manager@p1' AND state='open'")
                             .fetchone())
        core_handover.handover_accept(self.conn, "pm", adapters=self.ad,
                                      env={"CLAUDE_CODE_SESSION_ID": "rx1"})
        self.assertEqual(sessions.get_session(self.conn, "pm@p1")["native_id"], "rx1")
        self.assertIsNone(self.conn.execute("SELECT 1 FROM handovers WHERE seat='project-manager@p1' AND state='open'")
                          .fetchone())

        # B is untouched in every project-scoped table, its gate, its actor and its received profile
        self.assertEqual(self.project_state("p2"), b_before)
        self.assertEqual(self.gate("p2", "pm2"), b_gate_before)
        self.assertEqual(self.actor_of(pairs["p2"]["ba_occ"]), "dana")
        self.assertEqual([t for n, t in self.fake.sent if n == "ba2"], b_profile_before)

        # the existing project_id safety invariant: the A conversation stays A's and a cross send refuses
        self.assertEqual(self.conn.execute("SELECT project_id FROM conversations WHERE id='c-a'").fetchone()[0],
                         "p1")
        with self.assertRaises(AnjirError):
            anjir.send(self.conn, "c-a", "pm@p1", ["ba@p2"], "x", adapters=self.ad)

    def test_s04_cardinality_boundary(self):
        # AC51: the scenario covers user AC1-AC5; it neither requires nor forbids parallel session
        # occupancy of one address. Read against §1 D10: live refusal/unchecked-run tests live
        # outside the mandatory scenario, and single/pool is absent.
        pairs = self.build()
        # AC1: six projects active at once, each with its own pm and ba seat.
        self.assertEqual(len(pairs), 6)
        for pid in PROJECTS:
            self.assertEqual(sessions.get_session(self.conn, f"pm@{pid}")["seat"], "project-manager")
            self.assertEqual(sessions.get_session(self.conn, f"ba@{pid}")["seat"], "spec-reviewer")
        # AC2: the same actor occupies a seat in both project 1 and project 2.
        self.assertEqual(self.actor_of(pairs["p1"]["ba_occ"]), self.actor_of(pairs["p2"]["ba_occ"]))
        self.assertEqual(config.effective(self.conn, "p1")["actors"]["dana"],
                         config.effective(self.conn, "p2")["actors"]["dana"])
        # AC3: routing A -> seat A succeeds, an accidental A -> seat B is refused.
        anjir.open_conversation(self.conn, "c-a", "p1")
        self.assertEqual(anjir.send(self.conn, "c-a", "pm@p1", ["ba@p1"], "ok", adapters=self.ad)[1],
                         {"spec-reviewer@p1": "sent"})
        with self.assertRaises(AnjirError):
            anjir.send(self.conn, "c-a", "pm@p1", ["ba@p2"], "no", adapters=self.ad)
        # AC4: A state does not leak to B (a light check; s03 is the exhaustive one).
        b_inbox = anjir.inbox_text(self.conn, "ba@p2")
        anjir.send(self.conn, "c-a", "pm@p1", ["ba@p1"], "more", adapters=self.ad)
        self.assertEqual(anjir.inbox_text(self.conn, "ba@p2"), b_inbox)
        # AC5: the existing project_id isolation is a safety invariant (D12's non-null rule holds).
        self.assertEqual(self.conn.execute("SELECT project_id FROM conversations WHERE id='c-a'").fetchone()[0],
                         "p1")
        self.assertIn('row["project_id"] is None', __import__("inspect").getsource(protocol._check_scope))
        # D10: single/pool is absent, and the scenario keeps no run/parallel-occupancy policy.
        for table in ("occupancies", "seat_runs"):
            columns = {r[1] for r in self.conn.execute(f"PRAGMA table_info({table})")}
            self.assertEqual(columns & {"single", "pool", "cardinality"}, set())
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM seat_runs").fetchone()[0], 0)


class TestSixWriters(ScenarioBase):
    """AC52 (R19): six subprocesses, one per project, on the one temporary ledger behind a shared
    start barrier; each sends ten own-pm -> own-ba messages and every delivery lands in its own
    per-recipient file with no `database is locked`."""

    def test_s05_six_writers(self):
        self.build()
        worker = os.path.join(self.tmp.name, "worker.py")
        with open(worker, "w") as handle:
            handle.write(WORKER)
        barrier = os.path.join(self.tmp.name, "barrier")
        os.makedirs(barrier, exist_ok=True)
        evidence = os.path.join(self.tmp.name, "evidence.txt")
        go = os.path.join(barrier, "go")
        delivery = {pid: os.path.join(self.tmp.name, f"deliver-{i}.txt")
                    for i, pid in enumerate(PROJECTS, start=1)}
        clean = {k: v for k, v in os.environ.items()
                 if k not in ("CLAUDE_CODE_MESSAGING_SOCKET", "CLAUDE_CODE_SESSION_ID", "CODEX_SANDBOX",
                              "CODEX_THREAD_ID", "TMUX", "TMUX_PANE")}
        procs = []
        for i, pid in enumerate(PROJECTS, start=1):
            env = dict(clean)
            env.update(ANJIR_ROOT=ROOT, ANJIR_DB=self.db, BARRIER=barrier, EVIDENCE=evidence, GO=go,
                       IDX=str(i), PROJECT=pid, SENDER=f"project-manager@{pid}", RECIPIENT=f"spec-reviewer@{pid}",
                       DELIVERY_FILE=delivery[pid])
            procs.append(subprocess.Popen([sys.executable, "-B", worker], env=env, text=True,
                                          stdout=subprocess.PIPE, stderr=subprocess.PIPE))
        try:
            # every worker reaches the barrier before any of them sends
            deadline = time.time() + 15
            while len(glob.glob(os.path.join(barrier, "ready-*"))) < 6:
                if time.time() >= deadline:
                    self.fail("workers never reached the start barrier")
                time.sleep(0.02)
            with open(evidence) as handle:
                before = handle.read()
            self.assertNotIn(" go ", before)  # nobody proceeded before the barrier released
            open(go, "w").close()
            results = [(p.returncode, out, err) for p, (out, err) in
                       zip(procs, [p.communicate(timeout=20) for p in procs])]
        finally:
            for p in procs:
                if p.poll() is None:
                    p.kill()
                    p.communicate()
        for returncode, _out, err in results:
            self.assertEqual(returncode, 0, err)
            self.assertNotIn("database is locked", err)
        with open(evidence) as handle:
            log = handle.read()
        self.assertEqual(log.count(" go "), 6)      # every worker passed the barrier
        self.assertEqual(log.count(" done "), 6)    # every worker finished its ten sends
        self.assertNotIn("timeout", log)
        self.assertNotIn("bad ", log)
        for i, pid in enumerate(PROJECTS, start=1):
            with open(delivery[pid]) as handle:
                lines = handle.read().splitlines()
            self.assertEqual(len(lines), 10)
            self.assertTrue(all(line.startswith(f"ba{i}\t") for line in lines), lines)
            for j in range(10):
                self.assertTrue(any(f"m-{i}-{j}" in line for line in lines),
                                f"message m-{i}-{j} was not delivered")
            # the ten messages live in ten separate new conversations, all of this project
            convs = [r[0] for r in self.conn.execute("SELECT id FROM conversations WHERE project_id=?", (pid,))]
            self.assertEqual(sorted(convs), sorted(f"w{i}-{j}" for j in range(10)))


if __name__ == "__main__":
    unittest.main()
