"""ROSTER Task 1: canonical seat names, shipped team, deterministic installation projection (in-process).

AC1 (defaults, fresh and imported installations), AC2 (old-name overrides, conflicts, selections, writes) and
the AC7 metadata/baseline-storage parts. Every store is an isolated file-backed `config.db`; no subprocess,
no network and no live data. The projection is read-only: raw rows are compared before and after every read.
"""
import io
import os
import shutil
import sqlite3
import tempfile
import unittest
from contextlib import redirect_stderr
from unittest import mock

from anjirlib.core import (config, config_codec, config_store, db, occupancy, paths, protocol, roster,
                           seat_names)
from anjirlib.core.errors import AnjirError
import anjir
import anjirlib.core.handoffs as handoffs
import anjirlib.core.handover as core_handover
import anjirlib.core.sessions as sessions
from support import Base, HBase, seed_config
from test_context import CBase

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
LIVE_ROSTER = os.path.join(REPO_ROOT, "tests", "fixtures", "live-roster.toml")
SHIPPED = config_codec.load_defaults()["version"]  # every release moves it; tests never pin a literal

CANONICAL = ("project-manager", "senior-advisor", "process-auditor", "external-researcher",
             "spike-investigator", "design-writer", "ui-designer", "spec-writer", "spec-reviewer",
             "plan-writer", "plan-reviewer", "plan-dry-runner", "code-writer", "code-reviewer",
             "behavior-verifier", "test-suite-runner", "test-quality-auditor", "security-reviewer",
             "system-operator", "document-writer", "mechanical-worker")
ACTOR_MODELS = {
    "opus": "claude-opus-5-5", "sol": "openai/gpt-6.1-sol", "glm": "zai/glm-5.3",
    "glm-kenari": "kenari/glm-5-3", "terra": "openai/gpt-5.6-terra",
    "code-writer-high": "claude-sonnet-5-5", "code-writer-cloud": "claude-sonnet-5-5",
    "code-writer-mid": "zai/glm-5.3", "code-writer-budget": "kenari/deepseek-v4-1-flash",
    "code-writer-low": "claude-haiku-5-5"}
SOL, TERRA, OPUS, SONNET = "openai/gpt-6.1-sol", "openai/gpt-5.6-terra", "claude-opus-5-5", "claude-sonnet-5-5"
GLMS = ["zai/glm-5.3", "kenari/glm-5-3"]
POLICY = {
    "O": [OPUS],
    "P": [OPUS, SOL],  # project-manager: Opus first, then Sol (PM-START)
    "W": [SOL, TERRA, OPUS, SONNET] + GLMS,
    "R": [OPUS, SOL, TERRA, SONNET] + GLMS,
    "D": ["kenari/deepseek-v4-1-flash"] + GLMS + [SOL, SONNET],
    "T": GLMS + ["claude-haiku-5-5", SOL, SONNET, OPUS],
    "B": [SONNET] + GLMS + ["kenari/deepseek-v4-1-flash", "claude-haiku-5-5", TERRA],
}
# (division, default actor, policy) per the spec's shipped seat table
SEAT_TABLE = {
    "project-manager": ("manage", "opus", "P"), "senior-advisor": ("manage", "opus", "O"),
    "process-auditor": ("manage", "sol", "R"), "external-researcher": ("design", "sol", "W"),
    "spike-investigator": ("design", "sol", "W"), "design-writer": ("design", "sol", "W"),
    "ui-designer": ("design", "sol", "W"), "spec-writer": ("design", "sol", "W"),
    "spec-reviewer": ("design", "opus", "R"), "plan-writer": ("design", "sol", "W"),
    "plan-reviewer": ("design", "opus", "R"), "plan-dry-runner": ("design", "code-writer-budget", "D"),
    "code-writer": ("build", "code-writer-high", "B"), "code-reviewer": ("build", "opus", "R"),
    "behavior-verifier": ("test", "glm", "T"), "test-suite-runner": ("test", "code-writer-low", "T"),
    "test-quality-auditor": ("test", "sol", "R"), "security-reviewer": ("test", "opus", "R"),
    "system-operator": ("operate", "sol", "W"), "document-writer": ("documents-support", "code-writer-low", "T"),
    "mechanical-worker": ("documents-support", "code-writer-low", "T")}
BRIEFS = {
    "project-manager": ("Coordination, state, routing, closing work", "writes no work artifacts"),
    "senior-advisor": ("Advice on architecture, assumptions, consistency", "holds no decision"),
    "code-writer": ("Writes code, configuration and tests to plan", "does not judge own work"),
    "code-reviewer": ("Independent review against the spec", "is not the change's author"),
    "behavior-verifier": ("Verifies real behavior, including hands-on", "does not fix"),
    "document-writer": ("Manuals, reports, proposals, user material", "invents no facts"),
}


def seat(seat_id, position="P", actors=(), **extra):
    body = {"position": position, "nickname": None, "character": None, "duties": None, "profile": None,
            "expertise": [], "actors": list(actors)}
    body.update(extra)
    return {"kind": "seat", "id": seat_id, "body": body, "base": None, "legacy_seat": None}


def portable(record):
    return {key: record[key] for key in ("kind", "id", "body", "base", "legacy_seat")}


class ProjectionBase(Base):
    """A real `db.connect` on isolated served stores, each beside its own state file."""

    def served(self, name, roster_text=None, fixture=None):
        directory = os.path.join(self.tmp.name, name)
        os.makedirs(directory)
        if fixture is not None:
            shutil.copyfile(fixture, os.path.join(directory, "roster.toml"))
        elif roster_text is not None:
            with open(os.path.join(directory, "roster.toml"), "w") as handle:
                handle.write(roster_text)
        path = os.path.join(directory, "state.db")
        with mock.patch.dict(os.environ, {"ANJIR_DB": path}), redirect_stderr(io.StringIO()):
            conn = db.connect(path)
        self.addCleanup(conn.close)
        return conn

    def authorized(self):
        return mock.patch.object(protocol, "by_user_allowed", return_value=True)

    def apply(self, conn, records, *, replace=False):
        with self.authorized():
            return config_store.apply(conn, records, replace=replace, event="config_import", detail={})

    def raw(self, conn):
        """Rows, events and version straight from the sibling file (a read-only URI connection)."""
        path = paths.config_file(conn)
        cfg = sqlite3.connect(f"file:{path}?mode=ro", uri=True, isolation_level=None)
        try:
            return (cfg.execute("SELECT kind,id,body,base,legacy_seat,updated_at,updated_by,ordinal"
                                " FROM entities ORDER BY kind,id").fetchall(),
                    cfg.execute("SELECT id,kind,detail FROM config_events ORDER BY id").fetchall(),
                    cfg.execute("PRAGMA user_version").fetchone()[0])
        finally:
            cfg.close()

    def edit_config(self, conn, sql, params=()):
        """A direct sqlite write that simulates a store written by an older anjir (no tracked provenance)."""
        cfg = sqlite3.connect(paths.config_file(conn), isolation_level=None)
        try:
            cfg.execute(sql, params)
        finally:
            cfg.close()

    def statuses(self, conn):
        return config_store.read(conn)["statuses"]


class TestSeatNames(unittest.TestCase):
    def test_alias_table_is_exactly_the_specified_one(self):
        self.assertEqual(seat_names.ALIASES, {
            "pm": "project-manager", "co-pm": "senior-advisor", "spec-author": "spec-writer",
            "ba": "spec-reviewer", "fabian": "spec-reviewer", "plan-author": "plan-writer",
            "plan-review": "plan-reviewer", "dry-run": "plan-dry-runner", "dev": "code-writer",
            "arya": "code-writer", "developer-routine": "code-writer", "developer-standard": "code-writer",
            "code-review": "code-reviewer", "qa": "behavior-verifier", "luna-maya": "behavior-verifier",
            "helper": "mechanical-worker"})
        self.assertEqual(seat_names.CANONICAL_SEATS, CANONICAL)
        for token in CANONICAL + ("reviewer", "custom-seat"):
            self.assertEqual(seat_names.canonical(token), token)  # a canonical or custom token is unchanged
        self.assertEqual(seat_names.canonical("pm"), "project-manager")
        self.assertEqual(seat_names.spellings("code-writer")[0], "code-writer")
        self.assertEqual(set(seat_names.spellings("code-writer")),
                         {"code-writer", "dev", "arya", "developer-routine", "developer-standard"})

    def test_explicit_input_notice_versus_stored_resolution(self):
        stream = io.StringIO()
        self.assertEqual(seat_names.resolve_operand("pm", stream=stream), "project-manager")
        self.assertIn("pm", stream.getvalue())
        self.assertIn("project-manager", stream.getvalue())
        quiet = io.StringIO()
        self.assertEqual(seat_names.resolve_operand("project-manager", stream=quiet), "project-manager")
        self.assertEqual(seat_names.resolve_operand("custom", stream=quiet), "custom")
        self.assertEqual(quiet.getvalue(), "")  # canonical and custom operands print no notice
        self.assertEqual(seat_names.canonical("pm"), "project-manager")  # stored resolution is silent
        with mock.patch.object(seat_names, "ALIAS_WINDOW_OPEN", False):
            with self.assertRaises(AnjirError) as cm:
                seat_names.resolve_operand("pm", stream=quiet)
            self.assertEqual(cm.exception.code, 2)
            self.assertIn("project-manager", str(cm.exception))
            self.assertEqual(seat_names.canonical("pm"), "project-manager")  # history resolves forever
            self.assertEqual(seat_names.resolve_operand("project-manager", stream=quiet), "project-manager")
        self.assertEqual(quiet.getvalue(), "")

    def test_reviewer_has_no_alias_and_new_use_is_refused(self):
        self.assertNotIn("reviewer", seat_names.ALIASES)
        with self.assertRaises(AnjirError) as cm:
            seat_names.resolve_operand("reviewer", stream=io.StringIO())
        self.assertEqual(cm.exception.code, 2)
        for choice in ("spec-reviewer", "plan-reviewer", "code-reviewer"):
            self.assertIn(choice, str(cm.exception))


class TestShippedDefaults(ProjectionBase):
    """AC1: exact seats, briefs, actors, policies and placement order; no network or model call."""

    def test_seat_actor_and_policy_contract(self):
        defaults = config_codec.load_defaults()
        self.assertRegex(defaults["version"], r"^\d+\.\d+\.\d+$")
        seats = {e["id"]: e["body"] for e in defaults["entities"] if e["kind"] == "seat"}
        actors = {e["id"]: e["body"] for e in defaults["entities"] if e["kind"] == "actor"}
        self.assertEqual(tuple(seats), CANONICAL)
        self.assertNotIn("reviewer", seats)
        self.assertEqual({key: value["model"] for key, value in actors.items()}, ACTOR_MODELS)
        self.assertEqual(list(actors), list(ACTOR_MODELS))
        for seat_id, (division, default_actor, policy) in SEAT_TABLE.items():
            with self.subTest(seat=seat_id):
                body = seats[seat_id]
                self.assertEqual(body["division"], division)
                self.assertEqual(body.get("reports_to"), None if seat_id == "project-manager" else "project-manager")
                self.assertEqual(body["allowed_models"], POLICY[policy])
                self.assertEqual(len(set(body["allowed_models"])), len(body["allowed_models"]))
                self.assertTrue(body["actors"])
                self.assertEqual(body["actors"][0], default_actor)
                self.assertGreater(len(body["profile"]), 200)
                for actor_id in body["actors"]:
                    self.assertIsNotNone(actors[actor_id]["model"])
                if seat_id != "code-writer":
                    # a standing substitute is selectable without an override: every actor listed after the
                    # default runs a model the seat's own policy permits
                    for actor_id in body["actors"]:
                        self.assertIn(actors[actor_id]["model"], body["allowed_models"], (seat_id, actor_id))
        for seat_id, (brief, limit) in BRIEFS.items():
            self.assertIn(brief.lower(), seats[seat_id]["duties"].lower())
            self.assertIn(limit.lower(), seats[seat_id]["duties"].lower())
        # the code-writer seat: exactly the five approved placements, in table order, high first, Terra by policy
        self.assertEqual(seats["code-writer"]["actors"],
                         ["code-writer-high", "code-writer-cloud", "code-writer-mid", "code-writer-budget",
                          "code-writer-low"])
        self.assertNotEqual(actors[seats["code-writer"]["actors"][0]]["model"], "kenari/deepseek-v4-1-flash")
        self.assertIn(TERRA, seats["code-writer"]["allowed_models"])
        # several seats reference the same actor; Sonnet appears as two actors (cloud versus local lane)
        self.assertGreater(sum(1 for body in seats.values() if "opus" in body["actors"]), 5)
        self.assertEqual(actors["code-writer-high"]["model"], actors["code-writer-cloud"]["model"])
        # O is Opus only; the project-manager seat is Opus first, then Sol, with the actors in the same order
        self.assertEqual(POLICY["O"], seats["senior-advisor"]["allowed_models"])
        self.assertEqual(POLICY["P"], seats["project-manager"]["allowed_models"])
        self.assertEqual(seats["project-manager"]["actors"], ["opus", "sol"])

    def test_effective_defaults_for_fresh_projects_have_no_empty_actors(self):
        conn = self.served("fresh")
        for project in ("proj-aaaa", "proj-bbbb"):
            pointer = os.path.join(self.tmp.name, f"{project}.toml")
            with open(pointer, "w") as handle:
                handle.write(f'schema = 1\nid = "{project}"\n')
            conn.execute("INSERT OR REPLACE INTO projects VALUES(?, ?, 1, NULL)", (project, pointer))
            effective = config.effective(conn, project)
            self.assertEqual(tuple(effective["seats"]), CANONICAL)
            self.assertEqual(effective["ignored"], [])
            self.assertTrue(all(seat["actors"] for seat in effective["seats"].values()))
        findings = occupancy.doctor_findings(conn)
        self.assertNotIn("empty-actors", {f["kind"] for f in findings})
        self.assertEqual(self.raw(conn)[0], [])  # defaults live in the release tree: no user rows

    def test_explicit_empty_or_filtered_selection_keeps_its_diagnostic(self):
        conn = self.served("filtered")
        pointer = os.path.join(self.tmp.name, "filtered.toml")
        with open(pointer, "w") as handle:
            handle.write('schema = 1\nid = "proj-filt"\nseats = ["code-writer"]\nactors = ["opus"]\n')
        conn.execute("INSERT OR REPLACE INTO projects VALUES('proj-filt', ?, 1, NULL)", (pointer,))
        effective = config.effective(conn, "proj-filt")
        self.assertEqual(list(effective["seats"]), ["code-writer"])
        self.assertEqual(effective["seats"]["code-writer"]["actors"], [])  # filtered out, never invented
        self.assertEqual(effective["seats"]["code-writer"]["reports_to"], "project-manager")
        self.assertNotIn("project-manager", effective["seats"])  # a selected-out manager never reappears
        findings = occupancy.doctor_findings(conn)
        self.assertIn(("empty-actors", "proj-filt"), {(f["kind"], f["project_id"]) for f in findings})


class TestLegacyImport(ProjectionBase):
    """The live roster fixture imported through the real legacy path (AC1 existing install, AC2)."""

    def setUp(self):
        super().setUp()
        self.conn2 = self.served("live", fixture=LIVE_ROSTER)

    def test_untouched_imports_project_onto_the_shipped_seats_without_conflict(self):
        conn = self.conn2
        snapshot = config_store.read(conn)
        seats = [r["id"] for r in snapshot["entities"] if r["kind"] == "seat"]
        self.assertEqual(len(seats), 12)
        self.assertEqual(set(snapshot["statuses"].values()), {"imported"})
        before = self.raw(conn)
        detail = config.effective_detail(conn, None)
        self.assertEqual(detail["diagnostics"], [])
        self.assertEqual(tuple(detail["seats"]), CANONICAL)
        code_writer = detail["seats"]["code-writer"]
        self.assertEqual(code_writer["actors"], ["code-writer-high", "code-writer-cloud", "code-writer-mid",
                                                 "code-writer-budget", "code-writer-low"])
        self.assertEqual(code_writer["allowed_models"], POLICY["B"])
        self.assertIn(TERRA, code_writer["allowed_models"])
        self.assertIn("kenari/glm-5-3", code_writer["allowed_models"])
        # legacy null-model actors do not precede or replace the shipped actors
        self.assertFalse({"arya", "developer-routine", "developer-standard", "luna-maya", "pm"} & set(detail["actors"]))
        for actor in detail["actors"].values():
            self.assertIsNotNone(actor["model"])
        # each placement is selectable with its concrete model; none resolves to a null-model legacy actor
        entry = occupancy.seat_entry(detail, "code-writer")
        for actor_id, model in (("code-writer-high", SONNET), ("code-writer-mid", "zai/glm-5.3"),
                                ("code-writer-budget", "kenari/deepseek-v4-1-flash"),
                                ("code-writer-low", "claude-haiku-5-5")):
            with self.subTest(actor=actor_id):
                chosen = occupancy.select_actor(entry, detail["actors"], model)
                self.assertEqual(chosen, actor_id)
                self.assertIsNotNone(detail["actors"][chosen]["model"])
        self.assertEqual(occupancy.select_actor(entry, detail["actors"], None), "code-writer-high")
        self.assertEqual(occupancy.select_actor(entry, detail["actors"], SONNET, explicit="code-writer-cloud"),
                         "code-writer-cloud")
        # original bodies and legacy actors stay stored and inspectable, separately identifiable
        retained = {item["id"]: item for item in detail["retained"]}
        self.assertEqual(set(retained), set(seats))
        self.assertEqual({item["status"] for item in retained.values()}, {"imported"})
        self.assertEqual({r["id"] for r in snapshot["entities"] if r["kind"] == "actor"}, set(seats))
        self.assertEqual(retained["arya"]["body"]["actors"], ["arya"])
        # a pure read: nothing in the sibling file changed, and user_version stayed 1
        config.show_data(conn, None)
        config.doctor_findings(conn)
        config.export_records(config_store.read(conn))
        self.assertEqual(self.raw(conn), before)
        self.assertEqual(before[2], 1)

    def test_old_and_new_selections_expose_the_same_logical_seat_in_two_projects(self):
        conn = self.conn2
        for project, seats in (("proj-old1", '["pm", "dev", "reviewer"]'), ("proj-new1", '["project-manager", "code-writer"]')):
            pointer = os.path.join(self.tmp.name, f"{project}.toml")
            with open(pointer, "w") as handle:
                handle.write(f'schema = 1\nid = "{project}"\nseats = {seats}\n')
            conn.execute("INSERT OR REPLACE INTO projects VALUES(?, ?, 1, NULL)", (project, pointer))
        old, new = config.effective(conn, "proj-old1"), config.effective(conn, "proj-new1")
        self.assertEqual(list(old["seats"]), ["project-manager", "code-writer"])
        self.assertEqual(old["seats"], new["seats"])
        self.assertEqual(old["hash"], new["hash"])
        self.assertEqual(old["ignored"], [{"kind": "seat", "id": "reviewer"}])  # reviewer is no effective seat
        self.assertEqual(new["ignored"], [])
        with open(os.path.join(self.tmp.name, "proj-old1.toml")) as handle:
            self.assertIn('"pm"', handle.read())  # the selection file keeps its old spelling

    def test_unchanged_replace_rewrites_updated_by_but_never_marks_a_row_edited(self):
        conn = self.conn2
        snapshot = config_store.read(conn)
        before_effective = config.effective(conn, None)
        self.assertEqual({r["updated_by"] for r in snapshot["entities"]}, {"migration"})
        self.apply(conn, [portable(r) for r in snapshot["entities"]], replace=True)
        after = config_store.read(conn)
        self.assertEqual({r["updated_by"] for r in after["entities"]}, {"user"})
        self.assertEqual(set(after["statuses"].values()), {"imported"})
        self.assertEqual(config.effective(conn, None), before_effective)
        self.assertEqual(config.effective_detail(conn, None)["diagnostics"], [])
        self.assertEqual(self.raw(conn)[2], 1)

    def test_updated_by_alone_is_not_an_edit_even_without_tracked_writes(self):
        conn = self.conn2
        self.edit_config(conn, "UPDATE entities SET updated_by='user', updated_at=updated_at+5")
        self.assertEqual(set(self.statuses(conn).values()), {"imported"})  # the tracked baseline still matches
        self.assertEqual(config.effective_detail(conn, None)["diagnostics"], [])

    def test_changed_body_replace_marks_only_that_row_edited(self):
        conn = self.conn2
        snapshot = config_store.read(conn)
        records = [portable(r) for r in snapshot["entities"]]
        for record in records:
            if record["kind"] == "seat" and record["id"] == "arya":
                record["body"] = {**record["body"], "position": "Changed Developer"}
        self.apply(conn, records, replace=True)
        statuses = self.statuses(conn)
        self.assertEqual(statuses["arya"], "edited")
        self.assertEqual({v for k, v in statuses.items() if k != "arya"}, {"imported"})
        effective = config.effective_detail(conn, None)
        self.assertEqual(effective["diagnostics"], [])  # one explicit candidate, the other aliases are imports
        self.assertEqual(effective["seats"]["code-writer"]["position"], "Changed Developer")
        self.assertEqual(effective["seats"]["code-writer"]["actors"], ["arya"])
        self.assertEqual(effective["sources"]["seat"]["code-writer"]["layer"], "user")
        self.assertEqual(effective["seats"]["code-writer"]["allowed_models"], POLICY["B"])  # inherited policy
        # restoring the imported body makes it imported again (a user-marked body equal to its baseline)
        records[[i for i, r in enumerate(records) if r["id"] == "arya" and r["kind"] == "seat"][0]]["body"] = \
            next(r["body"] for r in snapshot["entities"] if r["id"] == "arya" and r["kind"] == "seat")
        self.apply(conn, records, replace=True)
        self.assertEqual(self.statuses(conn)["arya"], "imported")

    def test_replace_never_deletes_retained_originals(self):
        conn = self.conn2
        before_rows = self.raw(conn)[0]
        exported = config.export_records(config_store.read(conn))
        self.assertEqual([r["kind"] for r in exported], ["setting"])  # untouched imports are not exported
        self.apply(conn, exported, replace=True)
        after_rows = {(r[0], r[1]): r for r in self.raw(conn)[0]}
        for row in before_rows:
            if row[0] != "setting":
                self.assertEqual(after_rows[(row[0], row[1])][:5], row[:5])  # retained rows untouched
                self.assertEqual(after_rows[(row[0], row[1])][6], row[6])  # including their provenance

    def test_store_without_tracked_provenance_reads_cleanly(self):
        conn = self.conn2
        self.edit_config(conn, "DELETE FROM config_events WHERE kind='body_provenance'")
        snapshot = config_store.read(conn)
        self.assertEqual(set(snapshot["statuses"].values()), {"imported"})  # migration-owned, legacy evidence
        self.assertEqual(config.effective_detail(conn, None)["diagnostics"], [])
        self.assertEqual(self.raw(conn)[2], 1)


class TestAcknowledge(ProjectionBase):
    """ROSTER R8/AC8 on the real shipped defaults and a renamed base: the acknowledgment moves only `base`."""

    def stale(self, name="ack"):
        conn = self.served(name)
        self.apply(conn, [seat("pm", "Old PM", actors=["opus"]), seat("spec-writer", "Mine", actors=["sol"])])
        self.edit_config(conn, "UPDATE entities SET base='pm@0.0.1' WHERE id='pm'")
        self.edit_config(conn, "UPDATE entities SET base='spec-writer@0.0.1' WHERE id='spec-writer'")
        return conn

    def warned(self, conn):
        return sorted(f["detail"].split(" was overridden")[0] for f in config.doctor_findings(conn)
                      if f["kind"] == "base-changed")

    def strip_base(self, rows):
        return [row[:3] + row[4:] for row in rows]

    def test_canonical_acknowledgment_of_an_old_base_changes_only_that_entity_base(self):
        conn = self.stale()
        self.assertEqual(self.warned(conn), ["seat pm", "seat spec-writer"])
        statuses = self.statuses(conn)
        before_hash = config.effective(conn, None)["hash"]
        rows, events, version = self.raw(conn)
        with self.authorized():
            result = config.acknowledge(conn, "seat", "project-manager")
        self.assertEqual(result, {"kind": "seat", "id": "project-manager", "version": SHIPPED,
                                  "acknowledged": ["pm"]})
        self.assertEqual(self.warned(conn), ["seat spec-writer"])
        new_rows, new_events, new_version = self.raw(conn)
        changed = [(a[1], a[2]) for a, b in zip(rows, new_rows) if a != b]
        self.assertEqual(changed, [("pm", rows[[r[1] for r in rows].index("pm")][2])])
        self.assertEqual(self.strip_base(new_rows), self.strip_base(rows), "body/actors/ownership/authority")
        self.assertEqual({r[1]: r[3] for r in new_rows}["pm"], f"pm@{SHIPPED}", "the stored id prefix is kept")
        self.assertEqual({r[1]: r[3] for r in new_rows}["spec-writer"], "spec-writer@0.0.1")
        self.assertEqual(new_events[:len(events)], events, "provenance and earlier events are untouched")
        self.assertEqual([e[1] for e in new_events[len(events):]], ["config_acknowledge"])
        self.assertEqual((new_version, version), (1, 1), "user_version never moves")
        self.assertEqual(self.statuses(conn), statuses, "acknowledgment is not an edit")
        self.assertEqual(config.effective(conn, None)["hash"], before_hash)
        # idempotent: a repeat, and the stored spelling of the same entity, change no row
        for entity in ("project-manager", "pm"):
            with self.authorized():
                again = config.acknowledge(conn, "seat", entity)
            self.assertEqual(again["acknowledged"], [])
            self.assertEqual(self.raw(conn)[0], new_rows)
        # the next shipped version warns again, only for entities acknowledged at the old one
        real = config_codec.load_defaults
        bumped = lambda: {**real(), "version": "9.9.9"}
        with mock.patch.object(config_codec, "load_defaults", bumped):
            self.assertEqual(self.warned(conn), ["seat pm", "seat spec-writer"])
            with self.authorized():
                self.assertEqual(config.acknowledge(conn, "seat", "spec-writer")["acknowledged"], ["spec-writer"])
            self.assertEqual(self.warned(conn), ["seat pm"])

    def test_migration_owned_imports_keep_their_status_and_authority_column(self):
        conn = self.served("imports", fixture=LIVE_ROSTER)
        self.edit_config(conn, "UPDATE entities SET base='arya@0.0.1' WHERE id='arya'")
        statuses = self.statuses(conn)
        self.assertEqual(statuses["arya"], "imported")
        rows = self.raw(conn)[0]
        self.assertEqual(self.warned(conn), ["seat arya"])
        with self.authorized():
            result = config.acknowledge(conn, "seat", "code-writer")  # the logical entity of every old spelling
        self.assertEqual(result["acknowledged"], ["arya"])
        self.assertEqual(self.warned(conn), [])
        new_rows = self.raw(conn)[0]
        self.assertEqual(self.strip_base(new_rows), self.strip_base(rows))
        self.assertEqual({r[6] for r in new_rows}, {r[6] for r in rows})  # updated_by: still `migration`
        self.assertEqual(self.statuses(conn), statuses)

    def test_refusals_write_nothing_and_diff_never_acknowledges(self):
        conn = self.stale("refuse")
        before = self.raw(conn)
        config.diff_data(conn, "seat", "project-manager")
        self.assertEqual(self.raw(conn), before)
        self.assertEqual(self.warned(conn), ["seat pm", "seat spec-writer"])
        with self.assertRaises(AnjirError) as cm:  # not the user's terminal
            config.acknowledge(conn, "seat", "project-manager")
        self.assertIn("terminal", str(cm.exception))
        with self.authorized():
            for kind, entity in (("seat", "plan-writer"), ("seat", "reviewer"), ("seat", "nobody"),
                                 ("actor", "opus"), ("setting", "team.name"), ("bogus", "x")):
                with self.subTest(kind=kind, entity=entity):
                    with self.assertRaises(AnjirError):
                        config.acknowledge(conn, "seat" if kind == "bogus" else kind, entity)
        self.assertEqual(self.raw(conn), before)

    def test_unchanged_replace_and_export_roundtrip_keep_status_and_hash(self):
        conn = self.stale("roundtrip")
        with self.authorized():
            config.acknowledge(conn, "seat", "project-manager")
        statuses, digest = self.statuses(conn), config.effective(conn, None)["hash"]
        self.apply(conn, [seat("pm", "Old PM", actors=["opus"])])  # an unchanged body is not an edit
        self.assertEqual(self.statuses(conn), statuses)
        self.assertEqual(config.effective(conn, None)["hash"], digest)
        exported = config.export_records(config_store.read(conn))
        self.apply(conn, exported, replace=True)
        # the normal export emits one logical canonical override, so the reimport addresses `project-manager`
        self.assertEqual(self.statuses(conn)["project-manager"], statuses["pm"])
        self.assertEqual(config.effective(conn, None)["hash"], digest)


class TestPreUpgradeCollisions(ProjectionBase):
    """Two different edits saved before the upgrade: reads never raise, never pick a winner, repair is explicit."""

    def conflicted(self):
        conn = self.served("conflict", fixture=LIVE_ROSTER)
        # simulate a store written by an older anjir: no tracked provenance, two bodies edited by the user
        self.edit_config(conn, "DELETE FROM config_events WHERE kind='body_provenance'")
        for seat_id, position in (("arya", "Arya Edited"), ("developer-routine", "Routine Edited")):
            row = next(r for r in config_store.read(conn)["entities"]
                       if r["kind"] == "seat" and r["id"] == seat_id)
            body = config_codec.canonical_json({**row["body"], "position": position})
            self.edit_config(conn, "UPDATE entities SET body=?, updated_by='user', updated_at=updated_at+10"
                                   " WHERE kind='seat' AND id=?", (body, seat_id))
        return conn

    def test_read_exposes_the_complete_shipped_seat_and_a_structured_conflict(self):
        conn = self.conflicted()
        before = self.raw(conn)
        self.assertEqual({k: v for k, v in self.statuses(conn).items() if v != "imported"},
                         {"arya": "unknown", "developer-routine": "unknown"})
        detail = config.effective_detail(conn, None)  # never raises the refusal
        shipped = config_codec.complete_seat(
            next(e["body"] for e in config_codec.load_defaults()["entities"] if e["id"] == "code-writer"),
            next(e["body"] for e in config_codec.load_defaults()["entities"] if e["id"] == "code-writer"), {})
        self.assertEqual(detail["seats"]["code-writer"], shipped)
        self.assertEqual(detail["sources"]["seat"]["code-writer"]["layer"], "default")
        self.assertEqual(len(detail["diagnostics"]), 1)
        diagnostic = detail["diagnostics"][0]
        self.assertEqual((diagnostic["kind"], diagnostic["seat"]), ("alias-conflict", "code-writer"))
        self.assertEqual(diagnostic["sources"], [{"id": "arya", "status": "unknown"},
                                                 {"id": "developer-routine", "status": "unknown"}])
        self.assertIn("no user override was applied", diagnostic["detail"])
        # no timestamp/ordinal/last-wins: both candidate bodies stay retained for export/repair
        retained = {item["id"]: item for item in detail["retained"]}
        self.assertEqual({retained[i]["reason"] for i in ("arya", "developer-routine")}, {"conflict"})
        self.assertEqual(retained["arya"]["body"]["position"], "Arya Edited")
        # the same diagnostic through every existing surface
        self.assertEqual(config.show_data(conn, None)["diagnostics"], detail["diagnostics"])
        self.assertEqual(roster.roster_data(conn, None)["diagnostics"], detail["diagnostics"])
        findings = [f for f in config.doctor_findings(conn) if f["kind"] == "alias-conflict"]
        self.assertEqual(len(findings), 1)
        self.assertIn("arya", findings[0]["detail"])
        self.assertIn("developer-routine", findings[0]["detail"])
        self.assertNotIn("diagnostics", config.effective(conn, None))
        # inspection, occupancy lookup and context reads keep working; raw rows are unchanged
        self.assertIsNotNone(occupancy.seat_entry(config.effective(conn, None), "dev"))
        self.assertEqual(self.raw(conn), before)

    def test_admission_evaluates_the_declared_fallback_policy(self):
        """ROSTER R7/AC7: with two differing saved edits the host runner reads the shipped seat, and its
        policy, actor list and exact-id membership decide admission (no user body is a hidden winner)."""
        from anjirlib.core import seat_runs
        conn = self.conflicted()
        before = self.raw(conn)
        effective = config.effective(conn, None)
        admitted, denial = seat_runs.admit(effective, "arya", "claude-sonnet-5-5")
        self.assertEqual((admitted, denial), ("code-writer-high", None))
        for model in ("openai/gpt-6.1-sol", "claude-sonnet-5", "anthropic/claude-sonnet-5-5"):
            admitted, denial = seat_runs.admit(effective, "code-writer", model)
            self.assertIsNone(admitted)
            self.assertIn(f"seat code-writer requested model {model} is not permitted", denial)
            self.assertNotIn("override", denial)
        self.assertEqual(self.raw(conn), before, "admission only reads")

    def test_new_edit_leaving_a_collision_refuses_atomically_with_both_ids(self):
        conn = self.conflicted()
        before = self.raw(conn)
        stored = next(r for r in config_store.read(conn)["entities"] if r["kind"] == "seat" and r["id"] == "arya")
        with self.assertRaises(AnjirError) as cm:
            self.apply(conn, [{**portable(stored), "body": {**stored["body"], "position": "Another Edit"}}])
        self.assertEqual(cm.exception.code, 2)
        for token in ("arya", "developer-routine", "export", "import"):
            self.assertIn(token, str(cm.exception))
        self.assertEqual(self.raw(conn), before)  # no partial write, no event

    def test_unrelated_edit_is_not_blocked_by_an_older_collision(self):
        conn = self.conflicted()
        self.apply(conn, [seat("custom-one", "Custom")])
        self.assertIn("custom-one", config.effective(conn, None)["seats"])
        self.assertEqual(len(config.effective_detail(conn, None)["diagnostics"]), 1)

    def test_canonical_repair_supersedes_the_old_rows_without_duplicating_the_override(self):
        conn = self.conflicted()
        before_rows = {(r[0], r[1]): r for r in self.raw(conn)[0]}
        repair = seat("code-writer", "Repaired", actors=["code-writer-high"], division="build",
                      allowed_models=[SONNET])
        self.apply(conn, [repair])
        detail = config.effective_detail(conn, None)
        self.assertEqual(detail["diagnostics"], [])
        self.assertEqual(detail["seats"]["code-writer"]["position"], "Repaired")
        statuses = self.statuses(conn)
        self.assertEqual((statuses["code-writer"], statuses["arya"], statuses["developer-routine"]),
                         ("edited", "superseded", "superseded"))
        # the originals stay stored, byte for byte, and are reported as retained
        after_rows = {(r[0], r[1]): r for r in self.raw(conn)[0]}
        for key in (("seat", "arya"), ("seat", "developer-routine")):
            self.assertEqual(after_rows[key], before_rows[key])
        self.assertEqual({i["id"] for i in detail["retained"] if i["reason"] == "not-active"} & {"arya"}, {"arya"})
        # a normal export emits one logical canonical override, never the old originals
        emitted = config.export_records(config_store.read(conn))
        self.assertEqual([r["id"] for r in emitted if r["kind"] == "seat"], ["code-writer"])
        self.assertEqual(self.raw(conn)[2], 1)

    def test_terminal_replace_repair_resolves_the_collision(self):
        conn = self.conflicted()
        self.apply(conn, [seat("code-writer", "Replaced", actors=["code-writer-high"])], replace=True)
        detail = config.effective_detail(conn, None)
        self.assertEqual(detail["diagnostics"], [])
        self.assertEqual(detail["seats"]["code-writer"]["position"], "Replaced")

    def test_removing_one_row_is_always_allowed_and_resolves_a_two_row_collision(self):
        conn = self.conflicted()
        with self.authorized():
            config.remove(conn, "seat", "developer-routine")
        detail = config.effective_detail(conn, None)
        self.assertEqual(detail["diagnostics"], [])
        self.assertEqual(detail["seats"]["code-writer"]["position"], "Arya Edited")
        self.assertEqual(detail["seats"]["code-writer"]["actors"], ["arya"])  # a user-edited actor list wins


class TestAliasEditing(ProjectionBase):
    def test_identical_edited_aliases_coalesce_into_one_override(self):
        conn = self.served("identical")
        self.apply(conn, [seat("dev", "Same Body", actors=["code-writer-high"]),
                          seat("arya", "Same Body", actors=["code-writer-high"])])
        detail = config.effective_detail(conn, None)
        self.assertEqual(detail["diagnostics"], [])
        self.assertEqual(detail["seats"]["code-writer"]["position"], "Same Body")
        self.assertEqual(detail["sources"]["seat"]["code-writer"]["layer"], "user")
        # an alias-spelled shipped override carries the shipped metadata it omitted
        self.assertEqual(detail["seats"]["code-writer"]["division"], "build")
        self.assertEqual(detail["seats"]["code-writer"]["allowed_models"], POLICY["B"])

    def test_differing_explicit_aliases_in_one_candidate_are_refused(self):
        conn = self.served("differing")
        before = self.raw(conn)
        with self.assertRaises(AnjirError) as cm:
            self.apply(conn, [seat("dev", "One", actors=["code-writer-high"]),
                              seat("arya", "Two", actors=["code-writer-high"])])
        self.assertIn("dev", str(cm.exception))
        self.assertIn("arya", str(cm.exception))
        self.assertEqual(self.raw(conn), before)

    def test_canonical_write_addresses_the_logical_override(self):
        conn = self.served("logical")
        self.apply(conn, [seat("pm", "Old PM", actors=["opus"])])
        self.assertEqual(config.effective(conn, None)["seats"]["project-manager"]["position"], "Old PM")
        self.assertEqual(self.statuses(conn)["pm"], "edited")
        self.apply(conn, [seat("project-manager", "New PM", actors=["opus"])])
        self.assertEqual(config.effective(conn, None)["seats"]["project-manager"]["position"], "New PM")
        self.assertEqual(self.statuses(conn)["pm"], "superseded")
        self.assertEqual([r["id"] for r in config.export_records(config_store.read(conn))
                          if r["kind"] == "seat"], ["project-manager"])
        # reset by any spelling reveals the shipped seat and removes only the active override
        with self.authorized():
            result = config.reset(conn, "seat", "project-manager")
        self.assertEqual(result["removed"], ["seat:project-manager"])
        self.assertEqual(config.effective(conn, None)["seats"]["project-manager"]["position"], "Project Manager")

    def test_old_base_id_still_refers_to_the_renamed_default(self):
        conn = self.served("base")
        self.apply(conn, [seat("pm", "Old PM", actors=["opus"])])
        stored = {r["id"]: r for r in config_store.read(conn)["entities"]}
        self.assertEqual(stored["pm"]["base"], f"pm@{SHIPPED}")  # the stored spelling keeps its own base
        diff = config.diff_data(conn, "seat", "pm")
        self.assertEqual((diff["id"], diff["base"]), ("project-manager", f"pm@{SHIPPED}"))
        self.assertEqual(diff["default"]["position"], "Project Manager")
        self.assertEqual(config.diff_data(conn, "seat", "project-manager")["user"]["position"], "Old PM")
        self.edit_config(conn, "UPDATE entities SET base='pm@0.0.1' WHERE id='pm'")
        findings = [f for f in config.doctor_findings(conn) if f["kind"] == "base-changed"]
        self.assertEqual(len(findings), 1)
        self.assertIn("pm was overridden at default version 0.0.1", findings[0]["detail"])
        self.assertIn("`anjir config acknowledge seat pm`", findings[0]["detail"])  # the hint names the clearing command

    def test_retired_reviewer_is_history_only(self):
        conn = self.served("reviewer")
        self.apply(conn, [seat("reviewer", "Old Reviewer", actors=["opus"])])
        detail = config.effective_detail(conn, None)
        self.assertNotIn("reviewer", detail["seats"])
        self.assertEqual([(i["id"], i["reason"]) for i in detail["retained"]], [("reviewer", "retired")])
        with self.assertRaises(AnjirError):
            config.diff_data(conn, "seat", "reviewer")  # no default to compare
        with self.assertRaises(AnjirError):
            seat_names.resolve_operand("reviewer", stream=io.StringIO())
        self.assertEqual([r["id"] for r in config.export_records(config_store.read(conn))
                          if r["kind"] == "seat"], ["reviewer"])  # still exportable, never mapped to a job

    def test_unknown_baseline_is_treated_as_an_override_candidate(self):
        conn = self.served("unknown")
        self.apply(conn, [seat("dev", "Mystery", actors=["code-writer-high"])])
        self.edit_config(conn, "DELETE FROM config_events WHERE kind='body_provenance'")
        self.assertEqual(self.statuses(conn)["dev"], "unknown")  # never fabricated as untouched
        detail = config.effective_detail(conn, None)
        self.assertEqual(detail["seats"]["code-writer"]["position"], "Mystery")
        self.assertEqual(detail["diagnostics"], [])


class TestMetadataAndStorage(ProjectionBase):
    def test_metadata_validation(self):
        defaults = config_codec.load_defaults()

        def check(**extra):
            return config_codec.validate([seat("custom", "C", **extra)], layer="t", defaults=defaults)

        check(division="build", allowed_models=[SONNET], reports_to="project-manager")
        check(allowed_models=[])  # an empty list allows none
        for bad in ({"division": ""}, {"division": 3}, {"division": "tab\there"}, {"reports_to": "ghost"},
                    {"allowed_models": [SONNET, SONNET]}, {"allowed_models": ["auto"]},
                    {"allowed_models": "claude"}, {"allowed_models": [None]}, {"reports_to": 4}):
            with self.subTest(bad=bad):
                with self.assertRaises(AnjirError) as cm:
                    check(**bad)
                self.assertEqual(cm.exception.code, 2)

    def test_custom_seat_derives_allowed_models_and_missing_fields_stay_missing_on_disk(self):
        conn = self.served("custom")
        actor = {"kind": "actor", "id": "alpha", "body": {"name": "Alpha", "model": "vendor/model-1",
                                                           "persona": ""}, "base": None, "legacy_seat": None}
        beta = {"kind": "actor", "id": "beta", "body": {"name": "Beta", "model": "vendor/model-1",
                                                         "persona": ""}, "base": None, "legacy_seat": None}
        self.apply(conn, [seat("lead", "Lead", actors=["alpha", "beta", "opus"]), actor, beta])
        effective = config.effective(conn, None)["seats"]["lead"]
        self.assertEqual((effective["division"], effective["reports_to"]), (None, None))
        self.assertEqual(effective["allowed_models"], ["vendor/model-1", OPUS])
        stored = next(r for r in config_store.read(conn)["entities"] if r["id"] == "lead")
        self.assertNotIn("allowed_models", stored["body"])  # derivation never rewrites the stored body

    def test_metadata_changes_hash_deterministically_and_round_trips(self):
        conn = self.served("hash-a")
        base_hash = config.effective(conn, None)["hash"]
        self.apply(conn, [seat("project-manager", "PM", actors=["opus"], division="manage",
                               allowed_models=[OPUS])])
        first = config.effective(conn, None)
        self.assertNotEqual(first["hash"], base_hash)
        self.apply(conn, [seat("project-manager", "PM", actors=["opus"], division="manage",
                               allowed_models=[OPUS, SONNET])])
        self.assertNotEqual(config.effective(conn, None)["hash"], first["hash"])
        self.apply(conn, [seat("project-manager", "PM", actors=["opus"], division="manage",
                               allowed_models=[OPUS])])
        self.assertEqual(config.effective(conn, None)["hash"], first["hash"])
        # export -> reimport into an empty store: same effective seats, actors and hash
        directory = os.path.join(self.tmp.name, "export-dir")
        config_codec.write_dir(directory, config.export_records(config_store.read(conn)))
        other = self.served("hash-b")
        with self.authorized():
            config.import_dir(other, directory)
        again = config.effective(other, None)
        self.assertEqual((again["seats"], again["actors"], again["hash"]),
                         (first["seats"], first["actors"], first["hash"]))

    def test_explicit_null_division_round_trips_through_toml(self):
        conn = self.served("null-division")
        self.apply(conn, [seat("code-writer", "CW", actors=["code-writer-high"], division=None,
                               reports_to=None, allowed_models=[SONNET])])
        records = config.export_records(config_store.read(conn))
        directory = os.path.join(self.tmp.name, "null-dir")
        config_codec.write_dir(directory, records)
        loaded = config_codec.load_dir(directory)
        body = next(r["body"] for r in loaded if r["id"] == "code-writer")
        self.assertEqual((body["division"], body["reports_to"], body["allowed_models"]), (None, None, [SONNET]))

    def test_user_version_stays_one_after_every_write_path(self):
        conn = self.served("version", fixture=LIVE_ROSTER)
        self.assertEqual(self.raw(conn)[2], 1)
        self.apply(conn, [seat("lead", "Lead")])
        self.assertEqual(self.raw(conn)[2], 1)
        self.apply(conn, [seat("lead", "Lead 2")], replace=True)
        self.assertEqual(self.raw(conn)[2], 1)
        with self.authorized():
            config.remove(conn, "seat", "lead")
            config.reset(conn, "seat", "arya")
        self.assertEqual(self.raw(conn)[2], 1)
        events = [e[1] for e in self.raw(conn)[1]]
        self.assertIn("body_provenance", events)
        # a store whose provenance events are all gone is still a clean version-1 read
        self.edit_config(conn, "DELETE FROM config_events WHERE kind='body_provenance'")
        config_store.read(conn)
        self.assertEqual(self.raw(conn)[2], 1)

    def test_malformed_provenance_detail_is_ignored_never_raised(self):
        conn = self.served("malformed", fixture=LIVE_ROSTER)
        for detail in ('{"origin": 3, "rows": 5}', '{"origin": "edit", "rows": [1, {"kind": "seat"}]}',
                       '{"superseded": "x"}', '{}'):
            self.edit_config(conn, "INSERT INTO config_events(at, kind, detail) VALUES(1, 'body_provenance', ?)",
                             (detail,))
        self.assertEqual(set(self.statuses(conn).values()), {"imported"})


class TestPmGateSeam(CBase):
    """The PM gate must not fail open once effective seats are keyed by canonical name."""

    def over_threshold(self, native, seat_token, *, roster_text=None):
        if roster_text is not None:
            self.write_roster(roster_text)
        self.register("claude-" + native, native, "/work/" + native)
        self.raw_occupy("claude-" + native, seat_token)
        return self.claude_env(native)

    def test_old_pm_names_still_get_the_refusal(self):
        env = self.over_threshold("pm-50", "pm", roster_text='[seats.pm]\nnickname = "Om Pusing"\nposition = "PM"\n')
        rc, lines = __import__("anjirlib.core.context", fromlist=["x"]).pm_refresh_gate(self.conn, env)
        self.assertEqual(rc, 1)
        self.assertTrue(any("pm context 50%" in line for line in lines), lines)

    def test_canonical_project_manager_occupancy_gets_the_refusal(self):
        env = self.over_threshold("pm-50", "project-manager")
        from anjirlib.core import context
        rc, lines = context.pm_refresh_gate(self.conn, env)
        self.assertEqual(rc, 1)
        self.assertNotEqual((rc, lines), (0, []))

    def test_old_occupancy_on_the_shipped_seat_without_a_user_roster_is_gated(self):
        env = self.over_threshold("pm-50", "pm")
        from anjirlib.core import context
        self.assertEqual(context.pm_refresh_gate(self.conn, env)[0], 1)

    def test_below_threshold_passes_under_both_spellings(self):
        from anjirlib.core import context
        for seat_token in ("pm", "project-manager"):
            with self.subTest(seat=seat_token):
                env = self.over_threshold("pm-49", seat_token)
                self.assertEqual(context.pm_refresh_gate(self.conn, env), (0, []))
                self.conn.execute("DELETE FROM occupancies")
                self.conn.execute("DELETE FROM sessions")

    def test_conflict_projection_does_not_disturb_the_gate(self):
        """ROSTER R4/AC6: two differing saved edits project to the shipped fallback; the PM gate still reads."""
        from anjirlib.core import context
        self.default_roster()  # the store exists with its config sibling
        shipped = next(e["body"] for e in config_codec.load_defaults()["entities"] if e["id"] == "code-writer")
        cfg = sqlite3.connect(paths.config_file(self.conn), isolation_level=None)
        try:  # a store written by an older anjir: two bodies edited differently, no tracked provenance
            cfg.execute("DELETE FROM config_events WHERE kind='body_provenance'")
            for ordinal, (seat_id, position) in enumerate((("arya", "Arya Edited"),
                                                           ("developer-routine", "Routine Edited")), 50):
                cfg.execute("INSERT INTO entities(kind,id,body,base,legacy_seat,updated_at,updated_by,ordinal)"
                            " VALUES('seat',?,?,NULL,NULL,1,'user',?)",
                            (seat_id, config_codec.canonical_json({**shipped, "position": position}), ordinal))
        finally:
            cfg.close()
        detail = config.effective_detail(self.conn, "p")
        self.assertEqual([d["kind"] for d in detail["diagnostics"]], ["alias-conflict"])
        for token, native, expected in (("pm", "pm-50", 1), ("project-manager", "pm-50", 1),
                                        ("pm", "pm-49", 0), ("code-writer", "pm-50", 0)):
            with self.subTest(seat=token, native=native):
                env = self.over_threshold(native, token)
                self.assertEqual(context.pm_refresh_gate(self.conn, env)[0], expected)
                self.conn.execute("DELETE FROM occupancies")
                self.conn.execute("DELETE FROM sessions")

    def test_non_pm_stays_ungated(self):
        from anjirlib.core import context
        env = self.over_threshold("pm-50", "code-writer")
        self.assertEqual(context.pm_refresh_gate(self.conn, env), (0, []))


class TestCanonicalAddresses(HBase):
    """ROSTER Task 2 (AC3, AC5 alias window): one project-scoped live address under either spelling; stored
    rows, ids and hashes are never rewritten; output is canonical; explicit old input gets a notice."""

    def age_to_old_spelling(self):
        """Make the fixture's pm occupancy, offer and handoff look like rows written before the upgrade."""
        self.conn.execute("UPDATE occupancies SET seat='pm'")

    def ledger(self):
        return [self.conn.execute(f"SELECT * FROM {table} ORDER BY rowid").fetchall()
                for table in ("occupancies", "messages", "handoffs", "handovers")]

    def test_old_and_canonical_spelling_are_one_live_address(self):
        self.age_to_old_spelling()
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["handle"], "claude-aaaa1111")
        self.assertEqual(anjir.get_session(self.conn, "project-manager@p")["handle"], "claude-aaaa1111")
        before = self.ledger()
        for token in ("pm", "project-manager"):
            with self.subTest(second_holder_via=token):
                with self.assertRaises(AnjirError) as cm:
                    with anjir.tx(self.conn):
                        occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-bbbb2222"), token,
                                         None, "register")
                self.assertIn("held by a live session", str(cm.exception))
                self.assertEqual(self.ledger(), before)  # a refusal writes nothing
        # the reverse order: a canonical holder blocks the old spelling
        self.conn.execute("UPDATE occupancies SET seat='project-manager'")
        with self.assertRaises(AnjirError):
            with anjir.tx(self.conn):
                occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-bbbb2222"), "pm", None,
                                 "register")

    def test_new_occupancy_is_canonical_and_a_successor_keeps_the_address_spelling(self):
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='x'")
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-bbbb2222"), "ba", None, "register")
        self.assertEqual(self.occ("bbbb2222-rx")["seat"], "spec-reviewer")  # a new address is canonical
        self.conn.execute("UPDATE occupancies SET seat='ba'")  # ... an address stored before the upgrade
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='x'")
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "fab"), "spec-reviewer", None, "register")
        # the successor continues the spelling its address already carries in messages and offers
        self.assertEqual(self.occ("cccc3333-fab")["seat"], "ba")
        self.assertEqual(anjir.get_session(self.conn, "spec-reviewer@p")["handle"], "fab")

    def test_cross_project_holders_do_not_leak(self):
        self.age_to_old_spelling()
        self.conn.execute("UPDATE sessions SET project_id='other' WHERE name='claude-bbbb2222'")
        with mock.patch.object(sessions, "resolve_project", return_value="other"):
            with anjir.tx(self.conn):
                occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-bbbb2222"),
                                 "project-manager", None, "register")
        self.assertEqual(anjir.get_session(self.conn, "project-manager@other")["handle"], "claude-bbbb2222")
        self.assertEqual(anjir.get_session(self.conn, "pm@p")["handle"], "claude-aaaa1111")

    def test_old_offer_and_seat_handoff_work_through_the_canonical_name_without_rewriting(self):
        hid = anjir.write_handoff(self.conn, "claude", "aaaa1111-pm", "project-manager@p", self.tmp.name,
                                  "brief", "PM-BODY")[0]
        self.offer()
        self.age_to_old_spelling()
        self.conn.execute("UPDATE handoffs SET key='seat:pm@p'")
        self.conn.execute("UPDATE handovers SET seat='pm@p'")
        before = [tuple(r) for r in self.conn.execute("SELECT id, key, author_name FROM handoffs")]
        self.assertEqual(handoffs._seat_handoff(self.conn, "project-manager@p")["id"], hid)
        self.assertEqual(handoffs._seat_handoff(self.conn, "pm@p")["id"], hid)
        self.assertEqual(self.open_offer_any()["id"], self.open_offer_any("pm@p")["id"])
        out = anjir.handover_accept(self.conn, "project-manager", env=self.env("bbbb2222-rx"), adapters=self.ad)
        self.assertIn("you now hold seat project-manager", out)
        self.assertIn("PM-BODY", out)  # the old-key handoff was claimed by the successor
        self.assertEqual(self.occ("bbbb2222-rx")["seat"], "pm")  # the address keeps the spelling its offer used
        self.assertEqual(anjir.get_session(self.conn, "project-manager@p")["native_id"], "bbbb2222-rx")
        self.assertEqual([tuple(r) for r in self.conn.execute("SELECT id, key, author_name FROM handoffs")], before)

    def open_offer_any(self, address="project-manager@p"):
        return core_handover._open_offer(self.conn, address)

    def test_old_pending_offer_is_accepted_by_the_already_issued_old_command_with_a_notice(self):
        self.offer()
        self.age_to_old_spelling()
        self.conn.execute("UPDATE handovers SET seat='pm@p'")
        err = io.StringIO()
        with redirect_stderr(err):
            out = anjir.handover_accept(self.conn, "pm", env=self.env("bbbb2222-rx"), adapters=self.ad)
        self.assertIn("seat pm is renamed project-manager", err.getvalue())
        self.assertIn("you now hold seat project-manager", out)  # output and prompts are canonical

    def test_notice_and_cutoff_are_the_same_for_the_cli_and_the_api(self):
        from anjirlib.api import registry
        from anjirlib.api import http as api_http  # noqa: F401  registers the operations
        identity = {"principal": "session", "harness": "claude", "native_id": "aaaa1111-pm",
                    "name": "claude-aaaa1111"}
        err = io.StringIO()
        with redirect_stderr(err):
            out = registry.call("handover_offer", self.conn, identity, {"seat": "pm", "file": self.file})
        self.assertEqual(out["seat"], "project-manager")  # canonical result
        self.assertIn("seat pm is renamed project-manager", err.getvalue())  # notice on stderr, never in JSON
        self.assertNotIn("renamed", str(out))
        with mock.patch.object(seat_names, "ALIAS_WINDOW_OPEN", False):
            with self.assertRaises(AnjirError) as api_error:
                registry.call("handover_cancel", self.conn, identity, {"seat": "pm"})
            with self.assertRaises(AnjirError) as cli_error:
                core_handover.handover_cancel(self.conn, "pm", env=self.env("aaaa1111-pm"))
            for error in (api_error.exception, cli_error.exception):
                self.assertEqual(error.code, 2)
                self.assertIn("project-manager", str(error))
            # historical reads still work after the cutoff, under either spelling
            self.age_to_old_spelling()
            self.assertEqual(anjir.get_session(self.conn, "pm@p")["handle"], "claude-aaaa1111")
            self.assertEqual(anjir.get_session(self.conn, "project-manager@p")["handle"], "claude-aaaa1111")
            self.assertEqual(registry.call("handover_cancel", self.conn, identity,
                                           {"seat": "project-manager"})["seat"], "project-manager")

    def test_removed_reviewer_is_history_only_and_never_a_new_seat(self):
        self.conn.execute("INSERT INTO occupancies(id,seat,project_id,actor,harness,native_id,model,state,"
                          "started_at,started_by) VALUES('o-rev','reviewer','p',NULL,'claude','rrrr9999',NULL,"
                          "'ended',1.0,'test')")
        self.assertIsNotNone(self.conn.execute("SELECT 1 FROM occupancies WHERE seat='reviewer'").fetchone())
        for choice in ("spec-reviewer", "plan-reviewer", "code-reviewer"):
            with self.assertRaises(AnjirError) as cm:
                with anjir.tx(self.conn):
                    occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-bbbb2222"), "reviewer",
                                     None, "register")
            self.assertIn(choice, str(cm.exception))
        with self.assertRaises(AnjirError):
            occupancy.validate_handle(self.conn, "reviewer")
        self.assertNotIn("reviewer", config.effective(self.conn, "p")["seats"])

    def test_whoami_and_roster_expose_canonical_names_and_metadata(self):
        self.age_to_old_spelling()
        seat = roster.whoami_data(self.conn, {"principal": "session", "harness": "claude",
                                              "native_id": "aaaa1111-pm"})["seat"]
        self.assertEqual((seat["name"], seat["address"]), ("project-manager", "project-manager@p"))
        self.assertEqual((seat["division"], seat["reports_to"]), ("manage", None))
        listed = {item["name"]: item for item in roster.roster_data(self.conn, "p")["seats"]}
        self.assertEqual(listed["project-manager"]["occupant"]["occupancy"], seat["occupancy"])
        self.assertEqual(listed["code-writer"]["allowed_models"], POLICY["B"])

    def test_historical_rows_are_byte_identical_after_canonical_operations(self):
        self.age_to_old_spelling()
        self.offer()
        self.conn.execute("UPDATE handovers SET seat='pm@p'")
        before = self.ledger()
        anjir.get_session(self.conn, "project-manager@p")
        handoffs._seat_handoff(self.conn, "project-manager@p")
        roster.roster_data(self.conn, "p")
        occupancy.doctor_findings(self.conn)
        self.assertEqual(self.ledger(), before)


if __name__ == "__main__":
    unittest.main()
