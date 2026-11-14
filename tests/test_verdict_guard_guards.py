"""VERDICT-GUARD fix 1 (code review 1, finding 1): the task id reaches the guards **through the product**.

`tests/test_verdict_guard.py` pins the rule itself by calling `seat_runs.guard_rules(..., task)` directly, and its
`TaskCliTest` only checks that the flag is stored or refused on an empty history. The task travels to that call at
three places in the product: the CLI's own preflight (`seat_recorder._guard_names`), the runner's insertion-time
re-check (`seat_runner._guard_and_insert`) and the runner's PF precheck (`seat_runner._pf_guard_state`).

Every case here seeds one seat's Claude `code-review` history with T8 `blocking` then T8 `ok` and then, in one
case per call site, asks the product for a judgement:

- the real `anjir seat-run` CLI must spawn `--task=T9` (a later task's first round) and must refuse `--task=T8`
  with one `claude-after-ok` refusal row naming T8, exactly as it already refuses the same launch with no task;
- `_guard_and_insert` must admit a tasked payload for T9 and refuse one for T8 inside its transaction, with the
  CLI preflight finding no rule at all (`guard_rules` empty), which is the review's "runner-side re-check only"
  case;
- `_pf_guard_state` must report no rule for T9 and the `claude-after-ok` rule for T8 on the same payload.

The CLI cases drive the real parser, transport, launch validation, guard transaction and row writes against the
fixture runner of `tests/test_seat_runs_process.py`; only the sandbox backend, completion, marker, ingestion and
spawn edges are doubles. The two runner cases call the production functions in this process over the same ledger.
"""
import os
import subprocess
import unittest

import support  # noqa: F401  the whole-suite import rule: repo root plus the per-test environment wrapper
import anjirlib.core.db as db
import anjirlib.core.seat_runner as seat_runner
from support import Base
from test_seat_runs_process import CLAUDE_MODEL, make_harness, payload as request_payload

PHASE = "code-review"
SEAT = "code-reviewer"
# The seeded history is the ticket's own shape: T8's first round blocking, its second round ok, so the next
# Claude round of T8 must stop and the next Claude round of a *later* task must start.
SEEDED_TASK = "T8"
LATER_TASK = "T9"


def seed_review_rows(ledger, *, slice_name, project, task=SEEDED_TASK, seat=SEAT, model=CLAUDE_MODEL,
                     phase=PHASE, verdicts=("blocking", "ok")):
    """Insert one seat's Claude review history, one ended executed row per verdict, oldest first."""
    conn = db.connect(ledger)
    try:
        with db.tx(conn):
            for index, verdict in enumerate(verdicts):
                # the seeded ids keep the runner's own `r-<12 hex>` shape, so PF's `--basis` accepts them
                rid = f"r-{index:012x}"
                started = 1000.0 + index
                conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                             "started_at,ended_at,exit_code,verdict,verdict_line,task) "
                             "VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                             (rid, slice_name, phase, seat, model, project, "claude", "/w", f"/w/{rid}.log",
                              started, started + 1, 0, verdict, f"{verdict}: seeded", task))
    finally:
        conn.close()


class _SeededGuardsCase(Base):
    """One fixture runner over a ledger already holding the seeded T8 history."""

    n = 0

    def setUp(self):
        super().setUp()
        self.harness = make_harness(self, ledger=self.db)
        seed_review_rows(self.db, slice_name=self.harness.slice, project=self.harness.project)

    # -- the real CLI --------------------------------------------------------------------------------------
    def run_cli(self, code, *, task=None, seat=SEAT, model=CLAUDE_MODEL, phase=PHASE):
        _SeededGuardsCase.n += 1
        argv, log = self.harness.cli_argv(self.harness.command(code), serial=_SeededGuardsCase.n,
                                         phase=phase, seat=seat, model=model)
        if task is not None:
            at = argv.index("--")
            argv = argv[:at] + [f"--task={task}"] + argv[at:]
        proc = subprocess.run(argv, capture_output=True, text=True, cwd=self.harness.repo,
                              env=self.harness.cli_env(), stdin=subprocess.DEVNULL, timeout=120)
        return proc, log

    def row_for(self, log):
        found = [row for row in self.harness.rows() if row["log"] == log]
        self.assertEqual(len(found), 1, found)
        return found[0]

    # -- the runner's own two reads ------------------------------------------------------------------------
    def payload_for(self, task, *, guard_rules=()):
        """One execute-mode request body over the seeded ledger, with the CLI preflight's rule list as given."""
        body = request_payload(self.harness, self.db, phase=PHASE, seat=SEAT, model=CLAUDE_MODEL)
        body["guard_rules"] = list(guard_rules)
        if task is not None:
            body["task"] = task
        return body

    def insert(self, body, run_id):
        conn = db.connect(self.db)
        self.addCleanup(conn.close)
        outcome = seat_runner._guard_and_insert(conn, body, run_id,
                                                {"cwd": self.harness.repo, "project": self.harness.project,
                                                 "log": body["log"]},
                                                {"kind": "seat"}, pf_evaluated=True)
        row = conn.execute("SELECT * FROM seat_runs WHERE id=?", (run_id,)).fetchone()
        return outcome, dict(row) if row is not None else None


class TaskCliGuardTest(_SeededGuardsCase):
    """The task must reach the CLI's preflight guard read, which is where a real launch is decided."""

    def test_a_later_task_on_a_claude_model_spawns(self):
        proc, log = self.run_cli("print('OK')", task=LATER_TASK)
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(self.harness.spawns(), ["spawn"], "T8's ok is not part of T9's history")
        row = self.row_for(log)
        self.assertEqual((row["kind"], row["task"], row["seat"], row["verdict"]),
                         ("seat", LATER_TASK, SEAT, "ok"))
        self.assertEqual(self.harness.refusals(), [])

    def test_the_same_task_is_refused_naming_it(self):
        before = len(self.harness.refusals())
        proc, log = self.run_cli("print('OK')", task=SEEDED_TASK)
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertEqual(self.harness.spawns(), [], "a refusal starts no child")
        self.assertEqual(len(self.harness.refusals()), before + 1, "one recorded refusal row")
        refusal = self.harness.refusals()[-1]
        self.assertEqual(refusal["kind"], "refusal")
        self.assertIn("claude-after-ok", refusal["refusal_reason"])
        self.assertIn(SEEDED_TASK, refusal["refusal_reason"], "the refusal names the task")
        self.assertIn("of task " + SEEDED_TASK, refusal["refusal_reason"])
        self.assertIsNotNone(refusal["ended_at"], "a refusal row ends immediately")
        self.assertIn("claude-after-ok", proc.stderr)
        self.assertIn(SEEDED_TASK, proc.stderr)
        self.assertFalse(os.path.exists(log), "the child's log is never created")
        self.assertEqual(self.row_for(log)["kind"], "refusal", "the only row on that log is the refusal")

    def test_the_same_launch_without_the_task_is_refused(self):
        proc, log = self.run_cli("print('OK')")
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertEqual(self.harness.spawns(), [])
        refusal = self.harness.refusals()[-1]
        self.assertIn("claude-after-ok", refusal["refusal_reason"], "an untasked run keeps the whole-slice read")
        self.assertNotIn("of task ", refusal["refusal_reason"])
        self.assertFalse(os.path.exists(log))


class TaskInsertionRecheckTest(_SeededGuardsCase):
    """`_guard_and_insert` must forward the payload's task inside its own transaction, with no CLI rule given."""

    def test_the_insertion_recheck_admits_a_later_task(self):
        outcome, row = self.insert(self.payload_for(LATER_TASK, guard_rules=()), "r-recheck-later")
        self.assertEqual(outcome["kind"], "seat", outcome)
        self.assertIn(row["kind"], (None, "seat"), "an executed seat row, never a refusal")
        self.assertEqual((row["task"], row["seat"]), (LATER_TASK, SEAT))
        self.assertIsNone(row["ended_at"], "the row is the live run, not a refusal")
        self.assertEqual([rule.name for rule in outcome["rules"]], [])

    def test_the_insertion_recheck_refuses_the_same_task(self):
        outcome, row = self.insert(self.payload_for(SEEDED_TASK, guard_rules=()), "r-recheck-same")
        self.assertEqual(outcome["kind"], "refusal", outcome)
        self.assertIn("claude-after-ok", outcome["reason"])
        self.assertIn("of task " + SEEDED_TASK, outcome["reason"], "the refusal names the task")
        self.assertEqual(row["kind"], "refusal")
        self.assertIn("claude-after-ok", row["refusal_reason"])
        self.assertIsNotNone(row["ended_at"], "the CLI preflight found no rule, so this re-check writes the row")


class TaskPfRecheckTest(_SeededGuardsCase):
    """`_pf_guard_state` must forward the payload's task too: PF then runs only for an unrefused launch."""

    def state(self, task):
        rules, _actor, _address, _gap_line = seat_runner._pf_guard_state(
            self.db, self.payload_for(task), self.harness.project)
        return rules

    def test_the_pf_recheck_reads_a_later_task_as_unrefused(self):
        self.assertEqual(self.state(LATER_TASK), [], "T8's ok never refuses T9")

    def test_the_pf_recheck_reads_the_same_task_as_refused(self):
        (rule,) = self.state(SEEDED_TASK)
        self.assertEqual(rule.name, "claude-after-ok")
        self.assertIn("of task " + SEEDED_TASK, rule.explanation)


if __name__ == "__main__":
    unittest.main()
