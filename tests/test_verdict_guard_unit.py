"""VERDICT-GUARD in-process unit cases for `anjirlib/core/seat_runs.py` (`docs/process.md` §2.3(a)).

The cases drive the module's pure ledger reads and writes in this process only: an in-memory SQLite ledger of
the production `db.SCHEMA` declaration (plus the additive `task` column C1 adds), no subprocess, no Git
fixture, no tmux. They pin `task_problem`, `_has_task`, `_guarded_rows`, `guard_rules`, `first_line_verdict`
and the `task` parameter of `_start`/`start`, which are the functions VERDICT-GUARD added or changed.

`tests/test_verdict_guard.py` keeps the CLI and report-file (subprocess) cases; nothing is moved from it.
"""
import sqlite3
import unittest

import support  # noqa: F401  the whole-suite import rule: repo root plus the per-test environment wrapper
import anjirlib.core.db as db
import anjirlib.core.seat_runs as seat_runs

SLICE = "r3-1"
PHASE = "code-review"
SEAT = "code-reviewer"
PROJECT = "p1"
CLAUDE = "claude-opus-5-5"
OTHER = "openai/gpt-6.1-sol"


def ledger(with_task=True):
    """An in-memory ledger of the production declaration, with the additive `task` column unless asked not to."""
    conn = sqlite3.connect(":memory:", isolation_level=None)
    conn.row_factory = sqlite3.Row
    conn.executescript(db.SCHEMA)
    if with_task:
        conn.execute("ALTER TABLE seat_runs ADD COLUMN task TEXT")
    return conn


def insert(conn, rid, *, task="T1", verdict="blocking", started=1.0, ended=2.0, seat=SEAT, model=CLAUDE,
           phase=PHASE, slice_name=SLICE, project=PROJECT, kind="seat"):
    """One ended executed row carrying `task`, plus the columns a guard read needs."""
    conn.execute(
        "INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,"
        "exit_code,verdict,verdict_line,kind,task) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
        (rid, slice_name, phase, seat, model, project, "c", "/w", f"/w/{rid}.log", started, ended, 0, verdict,
         f"{verdict}: x", kind, task))


def insert_without_task(conn, rid, *, verdict="blocking", started=1.0, seat=SEAT, model=CLAUDE, phase=PHASE,
                        slice_name=SLICE, project=PROJECT):
    """One ended executed row on a ledger whose `seat_runs` has no `task` column (a pre-slice read-only shape)."""
    conn.execute(
        "INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,"
        "exit_code,verdict,verdict_line) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
        (rid, slice_name, phase, seat, model, project, "c", "/w", f"/w/{rid}.log", started, started + 1.0, 0,
         verdict, f"{verdict}: x"))


class TaskProblemTest(unittest.TestCase):
    """C1: one optional `[A-Za-z0-9._-]{1,64}` task id; None (no value) is the only accepted absence."""

    def test_no_value_is_fine(self):
        self.assertIsNone(seat_runs.task_problem(None))

    def test_valid_values_are_accepted(self):
        for good in ("T7", "a", "A-Z.a_z-9", "0", "x" * 63, "x" * 64):
            with self.subTest(good=good):
                self.assertIsNone(seat_runs.task_problem(good))

    def test_an_empty_value_names_the_flag(self):
        self.assertEqual(seat_runs.task_problem(""), "--task is empty")

    def test_a_non_string_is_not_a_value(self):
        for bad, shown in ((7, "7"), (0, "0"), (["T7"], "['T7']"), (b"T7", "b'T7'"), (True, "True")):
            with self.subTest(bad=bad):
                self.assertEqual(seat_runs.task_problem(bad), f"invalid task {shown}")

    def test_a_malformed_value_is_named_exactly(self):
        for bad in ("a b", "a/b", "a:b", "T7\n", "tá7", " ", "x" * 65):
            with self.subTest(bad=bad):
                self.assertEqual(seat_runs.task_problem(bad), f"invalid task {bad}")


class HasTaskTest(unittest.TestCase):
    """C1: the additive column's presence probe, on both ledger shapes."""

    def test_a_column_is_present(self):
        conn = ledger(with_task=True)
        self.addCleanup(conn.close)
        self.assertIs(seat_runs._has_task(conn), True)

    def test_a_ledger_without_the_column_says_no(self):
        conn = ledger(with_task=False)
        self.addCleanup(conn.close)
        self.assertIs(seat_runs._has_task(conn), False)

    def test_a_similar_column_name_is_not_the_task_column(self):
        conn = ledger(with_task=False)
        self.addCleanup(conn.close)
        conn.execute("ALTER TABLE seat_runs ADD COLUMN not_a_task TEXT")
        self.assertIs(seat_runs._has_task(conn), False)


class GuardedRowsTest(unittest.TestCase):
    """C2: the slice's executed rows in `(started_at, id)` order, each carrying its `task` (None without it)."""

    def setUp(self):
        self.conn = ledger()
        self.addCleanup(self.conn.close)

    def rows(self, slice_name=SLICE, project=PROJECT):
        return seat_runs._guarded_rows(self.conn, slice_name, project)

    def test_rows_keep_the_started_at_id_order_and_their_tasks(self):
        insert(self.conn, "r-b", task="T2", started=2.0)
        insert(self.conn, "r-a", task="T1", started=1.0)
        insert(self.conn, "r-c", task=None, started=3.0)
        rows = self.rows()
        self.assertEqual([row["id"] for row in rows], ["r-a", "r-b", "r-c"])
        self.assertEqual([row["task"] for row in rows], ["T1", "T2", None])
        self.assertEqual(list(rows[0].keys()),
                         ["id", "phase", "seat", "model", "started_at", "verdict", "task"])

    def test_the_tie_is_broken_by_id(self):
        insert(self.conn, "r-2", started=5.0)
        insert(self.conn, "r-1", started=5.0)
        self.assertEqual([row["id"] for row in self.rows()], ["r-1", "r-2"])

    def test_other_slices_and_projects_are_not_this_slice(self):
        insert(self.conn, "r-keep", started=1.0)
        insert(self.conn, "r-other-slice", started=2.0, slice_name="other")
        insert(self.conn, "r-other-project", started=3.0, project="p2")
        insert(self.conn, "r-null-project", started=4.0, project=None)
        self.assertEqual([row["id"] for row in self.rows()], ["r-keep"])
        self.assertEqual([row["id"] for row in self.rows(project="p2")], ["r-other-project"])
        self.assertEqual([row["id"] for row in self.rows(project=None)], ["r-null-project"])

    def test_refusals_are_not_executed_rows(self):
        insert(self.conn, "r-legacy", started=1.0, kind=None)
        insert(self.conn, "r-seat", started=2.0, kind="seat")
        insert(self.conn, "r-refusal", started=3.0, kind="refusal")
        insert(self.conn, "r-pm", started=4.0, kind="pm")
        self.assertEqual([row["id"] for row in self.rows()], ["r-legacy", "r-seat"])

    def test_a_ledger_without_the_column_reads_every_task_as_none(self):
        legacy = ledger(with_task=False)
        self.addCleanup(legacy.close)
        insert_without_task(legacy, "r-x", verdict="blocking", started=1.0)
        insert_without_task(legacy, "r-y", verdict="ok", started=2.0)
        rows = seat_runs._guarded_rows(legacy, SLICE, PROJECT)
        self.assertEqual([row["id"] for row in rows], ["r-x", "r-y"])
        self.assertEqual([row["task"] for row in rows], [None, None])
        self.assertEqual([row["verdict"] for row in rows], ["blocking", "ok"])


class GuardRulesSeparationTest(unittest.TestCase):
    """`model-separation` and `no-first-pass` read the whole slice, whatever the task is."""

    def setUp(self):
        self.conn = ledger()
        self.addCleanup(self.conn.close)

    def guard(self, phase, model=OTHER, task=None, seat=SEAT):
        return seat_runs.guard_rules(self.conn, SLICE, phase, seat, model, PROJECT, task)

    def test_a_qa_run_on_the_first_pass_model_is_refused(self):
        insert(self.conn, "r-fp", verdict="ok", started=1.0, phase="first-pass", model=OTHER, task="T9")
        (rule,) = self.guard("qa", task="T7")
        self.assertEqual(rule, seat_runs.Rule("model-separation", f"model {OTHER} also ran first-pass (r-fp)"))

    def test_a_qa_run_without_any_first_pass_is_refused(self):
        insert(self.conn, "r-dev", verdict="ok", started=1.0, phase="develop", model=OTHER)
        (rule,) = self.guard("qa")
        self.assertEqual(rule, seat_runs.Rule("no-first-pass", f"slice {SLICE} has no first-pass run"))

    def test_a_qa_run_after_another_model_first_pass_is_allowed(self):
        insert(self.conn, "r-fp", verdict="ok", started=1.0, phase="first-pass", model=OTHER)
        insert(self.conn, "r-fp2", verdict="blocking", started=2.0, phase="first-pass", model="other-b")
        self.assertEqual(self.guard("qa", model="third-model"), [])

    def test_a_first_pass_run_naming_both_later_phases_is_refused_once(self):
        insert(self.conn, "r-qa", verdict="ok", started=1.0, phase="qa", model=OTHER)
        insert(self.conn, "r-dev", verdict="blocking", started=2.0, phase="develop", model=OTHER)
        (rule,) = self.guard("first-pass")
        self.assertEqual(rule, seat_runs.Rule(
            "model-separation", f"model {OTHER} also ran develop (r-dev), qa (r-qa)"))

    def test_a_first_pass_run_naming_only_one_later_phase_is_refused(self):
        insert(self.conn, "r-qa", verdict="ok", started=1.0, phase="qa", model=OTHER)
        (rule,) = self.guard("first-pass")
        self.assertEqual(rule.explanation, f"model {OTHER} also ran qa (r-qa)")
        insert(self.conn, "r-dev", verdict="ok", started=2.0, phase="develop", model="another")
        (rule,) = self.guard("first-pass")
        self.assertEqual(rule.explanation, f"model {OTHER} also ran qa (r-qa)")

    def test_a_first_pass_run_naming_neither_is_allowed(self):
        insert(self.conn, "r-both", verdict="ok", started=1.0, phase="qa", model=OTHER)
        insert(self.conn, "r-dev", verdict="blocking", started=2.0, phase="develop", model=OTHER)
        insert(self.conn, "r-dev2", verdict="blocking", started=3.0, phase="develop", model=OTHER)
        self.assertEqual(self.guard("first-pass", model="fresh-model"), [])


class GuardRulesClaudeHistoryTest(unittest.TestCase):
    """The C2 Claude-history guards: seat/phase/model selection, canonical seats and the task narrowing."""

    def setUp(self):
        self.conn = ledger()
        self.addCleanup(self.conn.close)

    def guard(self, task=None, *, seat=SEAT, model=CLAUDE, phase=PHASE):
        return seat_runs.guard_rules(self.conn, SLICE, phase, seat, model, PROJECT, task)

    def test_the_last_ok_of_the_seat_refuses_its_next_claude_run(self):
        insert(self.conn, "r-ok", verdict="ok", started=1.0)
        insert(self.conn, "r-old-block", verdict="blocking", started=0.5)
        (rule,) = self.guard()
        self.assertEqual(rule, seat_runs.Rule(
            "claude-after-ok",
            f"seat {SEAT} has an ok of a Claude run in phase {PHASE} (r-ok); the next run of this seat in "
            f"this phase runs on a model that is not Claude"))

    def test_two_blocks_since_the_last_ok_refuse_the_next_claude_run(self):
        insert(self.conn, "r-block1", verdict="blocking", started=1.0)
        insert(self.conn, "r-block2", verdict="blocked", started=2.0)
        insert(self.conn, "r-block3", verdict="blocking", started=3.0)
        (rule,) = self.guard()
        self.assertEqual(rule, seat_runs.Rule(
            "claude-two-blocks",
            f"seat {SEAT} has two blocking Claude runs in phase {PHASE} since its last ok "
            f"(r-block2, r-block3)"))

    def test_a_block_before_the_last_ok_does_not_count(self):
        insert(self.conn, "r-block1", verdict="blocking", started=1.0)
        insert(self.conn, "r-block2", verdict="blocking", started=2.0)
        insert(self.conn, "r-ok", verdict="ok", started=3.0)
        insert(self.conn, "r-block3", verdict="blocking", started=4.0)
        self.assertEqual(self.guard(), [], "one block after the last ok is not two")

    def test_one_block_after_the_last_ok_does_not_count(self):
        insert(self.conn, "r-ok", verdict="ok", started=1.0)
        insert(self.conn, "r-block", verdict="blocking", started=2.0)
        self.assertEqual(self.guard(), [])

    def test_two_oks_leave_only_the_last_one_authoritative(self):
        insert(self.conn, "r-ok1", verdict="ok", started=1.0)
        insert(self.conn, "r-block", verdict="blocking", started=2.0)
        insert(self.conn, "r-ok2", verdict="ok", started=3.0)
        (rule,) = self.guard()
        self.assertEqual(rule.name, "claude-after-ok")
        self.assertIn("(r-ok2)", rule.explanation)

    def test_rows_of_other_phases_seats_and_models_are_not_history(self):
        insert(self.conn, "r-ok", verdict="ok", started=1.0)
        insert(self.conn, "r-other-phase", verdict="blocking", started=2.0, phase="qa")
        insert(self.conn, "r-other-seat", verdict="blocking", started=3.0, seat="spec-reviewer")
        insert(self.conn, "r-other-model", verdict="ok", started=4.0, model=OTHER)
        (rule,) = self.guard()
        self.assertEqual(rule.name, "claude-after-ok", "only r-ok is in this seat's phase history")
        self.assertIn("(r-ok)", rule.explanation)

    def test_a_model_that_is_not_claude_has_no_history_rule(self):
        insert(self.conn, "r-ok", verdict="ok", started=1.0, model=OTHER)
        insert(self.conn, "r-block", verdict="blocking", started=2.0, model=OTHER)
        self.assertEqual(self.guard(model="openai/gpt-6.1-sol"), [])
        self.assertEqual(self.guard(model="glm-5.3"), [])

    def test_a_seat_spelled_with_an_alias_reads_the_canonical_seat_history(self):
        insert(self.conn, "r-ok", verdict="ok", started=1.0, seat="code-reviewer")
        (rule,) = self.guard(seat="code-review")
        self.assertEqual(rule.name, "claude-after-ok")
        self.assertIn(f"seat {SEAT} ", rule.explanation)

    def test_a_history_row_stored_under_an_alias_is_the_canonical_seat_row(self):
        insert(self.conn, "r-ok", verdict="ok", started=1.0, seat="code-review")
        insert(self.conn, "r-block1", verdict="blocking", started=2.0, seat="code-review")
        insert(self.conn, "r-block2", verdict="blocking", started=3.0, seat="code-review")
        (rule,) = self.guard()
        self.assertEqual(rule.name, "claude-two-blocks")
        self.assertIn("(r-block1, r-block2)", rule.explanation)
        self.assertIn(f"seat {SEAT} ", rule.explanation)

    def test_the_senior_advisor_exemption_holds_for_both_spellings(self):
        insert(self.conn, "r-ok", verdict="ok", started=1.0, seat="senior-advisor")
        insert(self.conn, "r-block1", verdict="blocking", started=2.0, seat="senior-advisor")
        insert(self.conn, "r-block2", verdict="blocking", started=3.0, seat="senior-advisor")
        self.assertEqual(self.guard(seat="senior-advisor"), [])
        self.assertEqual(self.guard(seat="co-pm"), [], "co-pm is the senior-advisor's alias")

    def test_an_empty_history_has_no_rule(self):
        self.assertEqual(self.guard(), [])


class GuardRulesTaskTest(unittest.TestCase):
    """C2: a tasked run counts only its own task's Claude rows; an untasked run keeps the whole-slice read."""

    def setUp(self):
        self.conn = ledger()
        self.addCleanup(self.conn.close)

    def guard(self, task):
        return seat_runs.guard_rules(self.conn, SLICE, PHASE, SEAT, CLAUDE, PROJECT, task)

    def seed(self):
        insert(self.conn, "r-t7-1", task="T7", verdict="blocking", started=1.0)
        insert(self.conn, "r-t7-2", task="T7", verdict="blocking", started=2.0)
        insert(self.conn, "r-t8-1", task="T8", verdict="blocking", started=3.0)
        insert(self.conn, "r-t8-2", task="T8", verdict="ok", started=4.0)
        insert(self.conn, "r-t9-1", task="T9", verdict="blocking", started=5.0)
        insert(self.conn, "r-legacy", task=None, verdict="blocking", started=6.0)

    def test_a_task_counts_only_its_own_rows_and_names_itself(self):
        self.seed()
        (rule,) = self.guard("T7")
        self.assertEqual(rule, seat_runs.Rule(
            "claude-two-blocks",
            f"seat {SEAT} has two blocking Claude runs in phase {PHASE} of task T7 since its last ok "
            f"(r-t7-1, r-t7-2)"))

    def test_a_later_task_is_allowed(self):
        self.seed()
        self.assertEqual(self.guard("T9"), [], "T8's ok is not T9's history")
        self.assertEqual(self.guard("T10"), [])

    def test_an_ok_of_the_same_task_still_refuses_it(self):
        self.seed()
        (rule,) = self.guard("T8")
        self.assertEqual(rule, seat_runs.Rule(
            "claude-after-ok",
            f"seat {SEAT} has an ok of a Claude run in phase {PHASE} of task T8 (r-t8-2); the next run of "
            f"this seat in this phase runs on a model that is not Claude"))

    def test_an_untasked_row_is_not_in_a_tasked_history(self):
        insert(self.conn, "r-t7", task="T7", verdict="blocking", started=1.0)
        insert(self.conn, "r-legacy-ok", task=None, verdict="ok", started=2.0)
        self.assertEqual(self.guard("T7"), [], "the untasked ok is not T7's")
        self.assertEqual(self.guard(None)[0].name, "claude-after-ok", "an untasked run still reads it")

    def test_an_untasked_run_keeps_the_whole_slice_read_and_names_no_task(self):
        self.seed()
        (rule,) = self.guard(None)
        self.assertEqual(rule.name, "claude-two-blocks", "the whole slice is read, tasked rows included")
        self.assertIn("(r-t9-1, r-legacy)", rule.explanation)
        self.assertNotIn("task", rule.explanation)
        self.assertNotIn("of task ", rule.explanation)

    def test_the_task_scope_is_named_on_the_two_blocks_rule_too(self):
        insert(self.conn, "r-b1", task="T7", verdict="blocking", started=1.0)
        insert(self.conn, "r-b2", task="T7", verdict="blocked", started=2.0)
        (rule,) = self.guard("T7")
        self.assertEqual(rule.name, "claude-two-blocks")
        self.assertIn(f"phase {PHASE} of task T7 since its last ok", rule.explanation)
        self.assertIn("(r-b1, r-b2)", rule.explanation)

    def test_a_ledger_without_the_column_has_no_tasked_history(self):
        legacy = ledger(with_task=False)
        self.addCleanup(legacy.close)
        insert_without_task(legacy, "r-x", verdict="blocking", started=1.0)
        insert_without_task(legacy, "r-y", verdict="blocking", started=2.0)
        self.assertEqual(seat_runs.guard_rules(legacy, SLICE, PHASE, SEAT, CLAUDE, PROJECT, "T7"), [])
        self.assertEqual(seat_runs.guard_rules(legacy, SLICE, PHASE, SEAT, CLAUDE, PROJECT, None)[0].name,
                         "claude-two-blocks")

    def test_a_refusal_row_is_not_part_of_a_tasked_history(self):
        insert(self.conn, "r-refused-ok", task="T7", verdict="ok", started=1.0, kind="refusal")
        self.assertEqual(self.guard("T7"), [])
        self.assertEqual(self.guard(None), [])


class RulesOnALedgerWithoutTheTaskColumnTest(unittest.TestCase):
    """`_guarded_rows` decorates rows with `task=None` on a ledger without the column, so every rule must read
    those plain dict rows by their real lowercase column names."""

    def setUp(self):
        self.conn = ledger(with_task=False)
        self.addCleanup(self.conn.close)

    def guard(self, phase, seat, model, task=None):
        return seat_runs.guard_rules(self.conn, SLICE, phase, seat, model, PROJECT, task)

    def test_the_qa_model_separation_rule_names_the_first_pass_row(self):
        insert_without_task(self.conn, "r-fp", verdict="ok", started=1.0, phase="first-pass", model=OTHER)
        (rule,) = self.guard("qa", "behavior-verifier", OTHER, "T7")
        self.assertEqual(rule, seat_runs.Rule("model-separation", f"model {OTHER} also ran first-pass (r-fp)"))

    def test_the_qa_no_first_pass_rule_still_reads_the_rows(self):
        insert_without_task(self.conn, "r-dev", verdict="ok", started=1.0, phase="develop", model=OTHER)
        (rule,) = self.guard("qa", "behavior-verifier", OTHER)
        self.assertEqual(rule, seat_runs.Rule("no-first-pass", f"slice {SLICE} has no first-pass run"))

    def test_the_first_pass_separation_rule_names_both_later_phases(self):
        insert_without_task(self.conn, "r-dev", verdict="blocking", started=1.0, phase="develop", model=OTHER)
        insert_without_task(self.conn, "r-qa", verdict="ok", started=2.0, phase="qa", model=OTHER)
        (rule,) = self.guard("first-pass", "code-writer", OTHER)
        self.assertEqual(rule, seat_runs.Rule(
            "model-separation", f"model {OTHER} also ran develop (r-dev), qa (r-qa)"))

    def test_the_claude_after_ok_rule_names_the_ok_row(self):
        insert_without_task(self.conn, "r-ok", verdict="ok", started=1.0)
        (rule,) = self.guard(PHASE, SEAT, CLAUDE)
        self.assertEqual(rule.name, "claude-after-ok")
        self.assertIn("(r-ok)", rule.explanation)

    def test_the_two_blocks_rule_names_both_blocking_rows(self):
        insert_without_task(self.conn, "r-block1", verdict="blocking", started=1.0)
        insert_without_task(self.conn, "r-block2", verdict="blocked", started=2.0)
        (rule,) = self.guard(PHASE, SEAT, CLAUDE)
        self.assertEqual(rule.name, "claude-two-blocks")
        self.assertIn("(r-block1, r-block2)", rule.explanation)


class FirstLineVerdictTest(unittest.TestCase):
    """C3: `parse_verdict` of the first nonempty line only, as `(verdict, line)`."""

    def test_the_first_line_is_the_verdict(self):
        self.assertEqual(seat_runs.first_line_verdict("OK"), ("ok", "OK"))
        self.assertEqual(seat_runs.first_line_verdict("blocking: the change is not safe"),
                         ("blocking", "blocking: the change is not safe"))
        self.assertEqual(seat_runs.first_line_verdict("blocked: the change is not safe"),
                         ("none", "blocked: the change is not safe"),
                         "unlike log_verdict, a first line is only a plain verdict")

    def test_empty_leading_lines_are_skipped(self):
        self.assertEqual(seat_runs.first_line_verdict("\n \t\nOK\nblocking: later\n"), ("ok", "OK"))

    def test_the_line_is_stripped_like_log_verdict(self):
        self.assertEqual(seat_runs.first_line_verdict("**OK**\n"), ("ok", "OK"))
        self.assertEqual(seat_runs.first_line_verdict("`_ OK _`\n"), ("ok", "OK"))
        self.assertEqual(seat_runs.first_line_verdict("  *blocking: x*  \n"), ("blocking", "blocking: x"))

    def test_a_later_line_is_never_the_verdict(self):
        self.assertEqual(seat_runs.first_line_verdict("still working\nOK"), ("none", "still working"))
        self.assertEqual(seat_runs.first_line_verdict("a summary\n\nblocking: later"),
                         ("none", "a summary"))

    def test_the_line_is_bounded_to_200_characters(self):
        text = "OK " + "x" * 300
        self.assertEqual(seat_runs.first_line_verdict(text), ("ok", text[:200]))

    def test_empty_and_missing_text_are_none_with_no_line(self):
        for text in ("", None, "\n", " \t\r\n\f\v\n\n"):
            with self.subTest(text=text):
                self.assertEqual(seat_runs.first_line_verdict(text), ("none", None))


class StartTaskTest(unittest.TestCase):
    """C1: the `task` parameter of `_start` and `start`; the row's other columns are unchanged."""

    def setUp(self):
        self.conn = ledger()
        self.addCleanup(self.conn.close)

    def row(self, rid):
        return self.conn.execute("SELECT * FROM seat_runs WHERE id=?", (rid,)).fetchone()

    def test_start_stores_the_task_and_every_other_column(self):
        rid = seat_runs.start(self.conn, SLICE, PHASE, SEAT, CLAUDE, PROJECT, "cmd", "/cwd", "/log", 10.0,
                              override_reason="why", actor="a-1", seat_address=f"{SEAT}@{PROJECT}",
                              harness_ref="h-1", run_id="r-fixed", task="T7")
        self.assertEqual(rid, "r-fixed")
        row = dict(self.row("r-fixed"))
        self.assertEqual((row["slice"], row["phase"], row["seat"], row["model"], row["project_id"]),
                         (SLICE, PHASE, SEAT, CLAUDE, PROJECT))
        self.assertEqual((row["command"], row["cwd"], row["log"], row["started_at"]),
                         ("cmd", "/cwd", "/log", 10.0))
        self.assertEqual((row["override_reason"], row["actor"], row["seat_address"], row["harness_ref"]),
                         ("why", "a-1", f"{SEAT}@{PROJECT}", "h-1"))
        self.assertEqual(row["task"], "T7")
        self.assertIsNone(row["ended_at"], "the run is open, not finished")

    def test_start_without_a_task_stores_null(self):
        seat_runs.start(self.conn, SLICE, PHASE, SEAT, CLAUDE, PROJECT, "cmd", "/cwd", "/log", 20.0,
                        run_id="r-notasked")
        self.assertIsNone(self.row("r-notasked")["task"])

    def test_two_rows_keep_their_own_tasks(self):
        seat_runs.start(self.conn, SLICE, PHASE, SEAT, CLAUDE, PROJECT, "c1", "/w", "/l1", 1.0,
                        run_id="r-one", task="T7")
        seat_runs.start(self.conn, SLICE, PHASE, SEAT, CLAUDE, PROJECT, "c2", "/w", "/l2", 2.0,
                        run_id="r-two")
        self.assertEqual((self.row("r-one")["task"], self.row("r-two")["task"]), ("T7", None))

    def test_the_underscore_start_stores_the_task_in_caller_order(self):
        rid = seat_runs._start(self.conn, SLICE, PHASE, SEAT, CLAUDE, PROJECT, "cmd", "/cwd", "/log", 30.0,
                               "why", "a-2", f"{SEAT}@{PROJECT}", "h-2", "r-under", "T9")
        self.assertEqual(rid, "r-under")
        row = dict(self.row("r-under"))
        self.assertEqual((row["task"], row["override_reason"], row["actor"], row["seat_address"],
                          row["harness_ref"]),
                         ("T9", "why", "a-2", f"{SEAT}@{PROJECT}", "h-2"))

    def test_a_run_without_a_supplied_id_gets_the_uuid_default(self):
        """The trailing `task` value never shifts the `run_id` default: a launch may name a task and no id."""
        rid = seat_runs.start(self.conn, SLICE, PHASE, SEAT, CLAUDE, PROJECT, "cmd", "/cwd", "/log", 40.0,
                              task="T7")
        self.assertRegex(rid, r"\Ar-[0-9a-f]{12}$")
        row = dict(self.row(rid))
        self.assertEqual((row["task"], row["started_at"]), ("T7", 40.0))
        self.assertRegex(seat_runs._start(self.conn, SLICE, PHASE, SEAT, CLAUDE, PROJECT, "c", "/w", "/l", 41.0),
                         r"\Ar-[0-9a-f]{12}$")
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM seat_runs WHERE id IS NULL").fetchone()[0], 0,
                         "every row has its own id")


if __name__ == "__main__":
    unittest.main()
