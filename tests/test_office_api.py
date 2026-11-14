"""R3 (read-only web view): the office API's shared read models.

Task 1 pins the full `anjir status` text on the code before the session-row extraction, then proves the same
case unchanged after the move (spec AC2), and covers `views.session_status_rows` itself. The pin fixture
renders no timestamp: it has no open handover offer, no conversation and no message, so neither the clock
nor the host time zone reaches the text (review 2 finding 10).
"""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
import anjirlib.core.config as config
import anjirlib.core.occupancy as occupancy
import anjirlib.core.seat_runner as seat_runner
import anjirlib.core.sessions as sessions_module
import anjirlib.core.views as views

T = 1790000000.0

# AC2: the pinned `anjir status` text. `cc` holds the code-writer seat, `lone` holds none, `mystery` runs an
# unknown harness (so liveness stays `?`) and `claude-deadbeef` is a dead default-named session, hidden
# unless --all-sessions is given. Distinct `last_seen` values per session feed the Task 1 side-map cases.
PIN_SESSIONS = [  # (name, harness, native_id, last_model, model_source, last_seen)
    ("cc", "claude", "sid", "rec-cc", "transcript", 281.5),
    ("lone", "claude", "n-lone", None, None, 282.5),
    ("claude-deadbeef", "claude", "deadbeefcafe", "rec-dead", "transcript", None),
    ("mystery", "gemini", "g-1", None, None, 284.5),
]

PIN_HIDDEN = """SESSIONS
  cc seat=code-writer (Code Writer, Code Writer) actor=none claude alive model=live-model (live) project=p
  lone                 claude alive model=live-model (live) project=p
  mystery              gemini ?     model=? (?) project=p
  (1 dead auto-named sessions hidden; --all-sessions shows them)
CONVERSATIONS
NEEDS ATTENTION
OPEN VERDICTS
UNANSWERED
UNDELIVERED EVENTS"""

PIN_ALL_SESSIONS = """SESSIONS
  cc seat=code-writer (Code Writer, Code Writer) actor=none claude alive model=live-model (live) project=p
  claude-deadbeef      claude dead  model=rec-dead (transcript) project=p
  lone                 claude alive model=live-model (live) project=p
  mystery              gemini ?     model=? (?) project=p
CONVERSATIONS
NEEDS ATTENTION
OPEN VERDICTS
UNANSWERED
UNDELIVERED EVENTS"""


class PinFixture(Base):
    """The AC2 fixture: one seated session at code-writer@p, one unseated, one dead default-named, one
    unknown harness. Fake adapters only; the runner notice is patched out by the caller."""

    def setUp(self):
        super().setUp()
        self.fake = Fake(model="live-model", dead={"deadbeefcafe"})
        self.adapters = {"claude": self.fake, "codex": self.fake}
        for name, harness, native, model, source, last_seen in PIN_SESSIONS:
            anjir.upsert_session(self.conn, name, harness, native, None, "/w", model, source,
                                 adapters=self.adapters)
            self.conn.execute("UPDATE sessions SET project_id='p', last_seen=? WHERE name=?",
                              (last_seen, name))
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "cc"), "code-writer", None, "register")
        patcher = mock.patch.object(sessions_module, "project_id", lambda cwd: "p")
        patcher.start()
        self.addCleanup(patcher.stop)
        self.roster = config.effective(self.conn, "p")["seats"]
        self.actors = config.effective(self.conn, "p")["actors"]

    def status_text(self, **kw):
        """`anjir status` with the clock pinned and the installed-runner notice removed (AC2)."""
        with mock.patch.object(views.time, "time", return_value=T), \
                mock.patch.object(seat_runner, "build_notice", return_value=None):
            return anjir.status_text(self.conn, adapters=self.adapters, **kw)


class TestStatusTextPin(PinFixture):
    def test_ac2_status_text_is_pinned(self):
        self.assertEqual(self.status_text(all_projects=True), PIN_HIDDEN)
        self.assertEqual(self.status_text(all_projects=True, all_sessions=True), PIN_ALL_SESSIONS)

    def test_ac2_pin_does_not_depend_on_the_host_time_zone(self):
        """Review 2 finding 10: the fixture renders no absolute timestamp, so another zone keeps every byte."""
        old_tz = os.environ.get("TZ")
        os.environ["TZ"] = "Asia/Jakarta"
        time.tzset()

        def restore():
            if old_tz is None:
                os.environ.pop("TZ", None)
            else:
                os.environ["TZ"] = old_tz
            time.tzset()
        self.addCleanup(restore)
        self.assertEqual(self.status_text(all_projects=True), PIN_HIDDEN)


class TestSessionStatusRows(PinFixture):
    def rows(self, **kw):
        options = {"proj": "p", "all_projects": True, "all_sessions": False}
        options.update(kw)
        return views.session_status_rows(self.conn, adapters=self.adapters, roster=self.roster,
                                         actors=self.actors, **options)

    def source_last_seen(self, name):
        return self.conn.execute("SELECT last_seen FROM sessions WHERE name=?", (name,)).fetchone()[0]

    def test_side_map_has_one_entry_per_returned_row_with_its_last_seen(self):
        rows, hidden_dead_auto, last_seen_by_index = self.rows()
        self.assertEqual(hidden_dead_auto, 1)
        self.assertEqual(sorted(last_seen_by_index), list(range(len(rows))))
        for index, row in enumerate(rows):
            with self.subTest(row=row["name"]):
                self.assertEqual(last_seen_by_index[index], self.source_last_seen(row["name"]))
        self.assertEqual({row["name"]: last_seen_by_index[i] for i, row in enumerate(rows)},
                         {"cc": 281.5, "lone": 282.5, "mystery": 284.5})

    def test_all_sessions_returns_the_dead_default_named_row_and_keys_the_map_by_its_index(self):
        rows, hidden_dead_auto, last_seen_by_index = self.rows(all_sessions=True)
        self.assertEqual(hidden_dead_auto, 0)
        self.assertEqual([row["name"] for row in rows],
                         ["cc", "claude-deadbeef", "lone", "mystery"])
        self.assertEqual(sorted(last_seen_by_index), list(range(len(rows))))
        self.assertEqual(last_seen_by_index[1], self.source_last_seen("claude-deadbeef"))
        self.assertIsNone(last_seen_by_index[1])  # the pin fixture stores no last_seen for that row

    def test_hidden_dead_default_named_sessions_are_counted_not_returned(self):
        rows, hidden_dead_auto, last_seen_by_index = self.rows(all_sessions=False)
        self.assertEqual(hidden_dead_auto, 1)
        self.assertNotIn("claude-deadbeef", [row["name"] for row in rows])
        self.assertEqual(len(last_seen_by_index), len(rows))

    def test_status_data_uses_the_same_rows_and_discards_the_side_map(self):
        rows, hidden_dead_auto, _ = self.rows()
        data = views.status_data(self.conn, proj="p", conv=None, all_projects=True, all_sessions=False,
                                 adapters=self.adapters, roster=self.roster, actors=self.actors,
                                 roster_warning=None)
        self.assertEqual(data["sessions"], rows)
        self.assertEqual(data["hidden_dead_auto"], hidden_dead_auto)
        self.assertNotIn("last_seen", data["sessions"][0])


# ---------------------------------------------------------------------------------------------- Task 3
import ast as _ast
import json as _json
import threading as _threading
import urllib.error as _urlerror
import urllib.request as _urlrequest

from anjirlib.api import http as _api_http, ops_records as _ops_records, registry as _registry
from anjirlib.core import competence as _competence
from anjirlib.core import sync as _sync
from anjirlib.core.errors import AnjirError

_RUN_COLUMNS = ("id,slice,phase,seat,model,project_id,command,cwd,log,started_at,ended_at,exit_code,verdict,"
                "verdict_line,override_reason,actor,seat_address,harness_ref,kind,sandbox_backend,write_list_hash,"
                "write_list_json,self_test,self_test_detail,recorder_marker,recorder_peak_rate,pi_session_dir,"
                "run_area,refusal_reason,host_platform,runner_pid,leader_pid,process_group,leader_started_at,"
                "pf_json,containment,containment_checked_at,containment_detail,stack,tier")


class HttpBase(Base):
    """A live `make_server` on a thread over the temporary ledger; reads use the disk read token."""

    def setUp(self):
        super().setUp()
        self.srv = _api_http.make_server("127.0.0.1", 0)
        _threading.Thread(target=self.srv.serve_forever, daemon=True).start()
        self.base = f"http://127.0.0.1:{self.srv.server_address[1]}"
        self.token = _api_http.read_token()
        self.addCleanup(self._stop)

    def _stop(self):
        self.srv.shutdown()
        self.srv.server_close()

    def req(self, path, data=None, token="ok"):
        r = _urlrequest.Request(self.base + path, data=None if data is None else _json.dumps(data).encode(),
                                method="GET" if data is None else "POST")
        if token:
            r.add_header("Authorization", f"Bearer {self.token if token == 'ok' else token}")
        try:
            with _urlrequest.urlopen(r, timeout=10) as resp:
                return resp.status, resp.read().decode()
        except _urlerror.HTTPError as e:
            return e.code, e.read().decode()

    def post(self, path, data=None):
        code, body = self.req(path, {} if data is None else data)
        return code, _json.loads(body)


class TestRunsOperation(HttpBase):
    def add(self, run_id, started, *, seat="code-writer", kind=None, slice="s1", **extra):
        values = {"id": run_id, "slice": slice, "phase": "develop", "seat": seat, "model": "m1",
                  "project_id": "p1", "command": "cmd", "cwd": "/w", "log": "/w/l", "started_at": started,
                  "kind": kind, **extra}
        self.conn.execute(f"INSERT INTO seat_runs({','.join(values)}) VALUES({','.join('?' * len(values))})",
                          tuple(values.values()))
        self.conn.commit()

    def call(self, **args):
        return _registry.call("runs", self.conn, None, args)

    def test_newest_first_with_kinds_and_no_pm_session(self):
        self.add("a", 100.0)
        self.add("b", 300.0, kind="seat")
        self.add("c", 200.0, kind="refusal")
        self.add("d", 400.0, kind="pm-session")
        self.add("e", 300.0, kind="seat")  # ties break on id, descending
        code, body = self.post("/v1/runs")
        self.assertEqual(code, 200)
        self.assertEqual([r["id"] for r in body["runs"]], ["e", "b", "c", "a"])
        self.assertEqual(self.call(limit=2)["runs"][0]["id"], "e")
        self.assertEqual(len(self.call(limit=2)["runs"]), 2)
        self.assertEqual(_registry.check(_registry.get("runs").output, body), [])

    def test_slice_filter(self):
        self.add("a", 1.0, slice="s1")
        self.add("b", 2.0, slice="s2")
        self.assertEqual([r["id"] for r in self.post("/v1/runs", {"slice": "s2"})[1]["runs"]], ["b"])

    def test_bad_input_is_400_over_http(self):
        for data in ({"limit": 0}, {"limit": 201}, {"limit": "5"}, {"limit": True}, {"slice": "Bad!"},
                     {"slice": 3}, {"unknown": 1}):
            with self.subTest(data=data):
                self.assertEqual(self.post("/v1/runs", data)[0], 400)
        self.assertEqual(self.post("/v1/runs", {"limit": 1})[0], 200)
        self.assertEqual(self.post("/v1/runs", {"limit": 200})[0], 200)

    def test_excluded_columns_never_appear(self):
        excluded = ("command", "cwd", "log", "run_area", "pi_session_dir", "pf_json", "write_list_json",
                    "self_test_detail", "containment_detail", "refusal_reason", "harness_ref", "sandbox_backend",
                    "write_list_hash", "self_test", "recorder_marker", "host_platform", "seat_address")
        extra = {name: f"MARK-{name}-X" for name in excluded}
        for name in ("runner_pid", "leader_pid", "process_group"):
            extra[name] = 987650 + len(name)
        extra["leader_started_at"] = 555.5
        extra["recorder_peak_rate"] = 876543
        extra["containment_checked_at"] = 444.25
        self.add("x1", 10.0, **extra)
        code, text = self.req("/v1/runs", {})
        self.assertEqual(code, 200)
        for marker in list(extra.values()):
            self.assertNotIn(str(marker), text)
        for name in excluded:
            self.assertNotIn(f'"{name}"', text)
        self.assertEqual(set(_json.loads(text)["runs"][0]), set(_ops_records.RUN_FIELDS))

    def test_refusal_free_text_is_returned_as_stored(self):
        self.add("r1", 10.0, kind="refusal", verdict_line="no go in /srv/secret/path",
                 override_reason="see /etc/override", containment="denied")
        row = self.post("/v1/runs")[1]["runs"][0]
        self.assertEqual((row["kind"], row["verdict_line"], row["override_reason"], row["containment"]),
                         ("refusal", "no go in /srv/secret/path", "see /etc/override", "denied"))

    def test_old_seat_spelling_is_canonical(self):
        self.add("o1", 10.0, seat="ba")
        self.assertEqual(self.post("/v1/runs")[1]["runs"][0]["seat"], "spec-reviewer")

    def test_old_shape_table_gives_null_columns(self):
        self.conn.execute("DROP TABLE seat_runs")
        self.conn.execute("CREATE TABLE seat_runs(id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL, "
                          "seat TEXT NOT NULL, model TEXT NOT NULL, project_id TEXT, started_at REAL NOT NULL, "
                          "ended_at REAL, exit_code INTEGER, verdict TEXT, verdict_line TEXT)")
        self.conn.execute("INSERT INTO seat_runs VALUES('old','s1','develop','pm','m1','p1',5.0,6.0,0,'ok','fine')")
        self.conn.commit()
        row = self.post("/v1/runs")[1]["runs"][0]
        self.assertEqual(row["seat"], "project-manager")
        for name in ("kind", "stack", "tier", "containment", "actor", "override_reason"):
            self.assertIsNone(row[name], name)
        self.assertEqual((row["id"], row["verdict_line"], row["exit_code"]), ("old", "fine", 0))

    def test_missing_table_gives_no_runs(self):
        self.conn.execute("DROP TABLE seat_runs")
        self.conn.commit()
        self.assertEqual(self.post("/v1/runs"), (200, {"runs": []}))

    def test_requires_the_token(self):
        self.assertEqual(self.req("/v1/runs", {}, token=None)[0], 401)


class TestCompetenceOperation(HttpBase):
    def setUp(self):
        super().setUp()
        for n, (actor, kind, model, stack, tier, result) in enumerate((
                ("opus", "declare", "m1", "py", "mid", None),
                ("opus", "calibration", "m1", "py", "mid", "pass"),
                ("ghost", "calibration", "gm", "py", "low", "pass"),
                ("nomodel", "calibration", "ev-model", "py", "mid", "pass"))):
            _competence.insert_event(self.conn, _competence.new_event(
                machine="m", at=1000.0 + n, kind=kind, actor=actor, model=model, stack=stack, tier=tier,
                source="decision", result=result, by="user"))
        self.conn.commit()

    def models(self):
        return {a: (b or {}).get("model") for a, b in config.effective(self.conn, None)["actors"].items()}

    def expected(self, now, actor=None):
        return _competence.show_report(_competence.read_events(self.conn), self.models(), now, actor=actor)

    def test_rows_equal_show_report_with_and_without_actor(self):
        for args in ({}, {"actor": "opus"}, {"actor": "ghost"}):
            with self.subTest(args=args):
                code, body = self.post("/v1/competence", args)
                self.assertEqual(code, 200)
                self.assertEqual(set(body), {"now", "rows", "actors", "sync"})  # R3.1 R4: the closed body keys
                self.assertEqual(body["rows"], self.expected(body["now"], args.get("actor")))
                self.assertEqual(_registry.check(_registry.get("competence").output, body), [])
        self.assertTrue(self.post("/v1/competence")[1]["rows"])

    def test_configured_model_wins_over_the_event_model(self):
        rows = {r["actor"]: r for r in self.post("/v1/competence")[1]["rows"]}
        self.assertEqual(rows["opus"]["model"], "claude-opus-5-5")
        self.assertEqual(rows["ghost"]["model"], "gm")

    def test_actor_without_a_model_matches_the_cli_models(self):
        # `_installation_models` maps a body without a model (or no body) to None; the event model then applies.
        actors = {"opus": {"name": "Opus"}, "nomodel": None, "ghost": {"name": "G", "model": None}}
        with mock.patch.object(config, "effective", return_value={"actors": actors}):
            body = _registry.call("competence", self.conn, None, {})
        models = {"opus": None, "nomodel": None, "ghost": None}
        self.assertEqual(body["rows"], _competence.show_report(_competence.read_events(self.conn), models,
                                                               body["now"]))
        self.assertEqual({r["actor"]: r["model"] for r in body["rows"]}, {"opus": "m1", "ghost": "gm",
                                                                         "nomodel": "ev-model"})

    def test_row_fields_are_exact(self):
        row = self.post("/v1/competence")[1]["rows"][0]
        self.assertEqual(set(row), {"actor", "stack", "tier", "model", "status", "score", "events", "neutral",
                                    "age_days", "declared", "ceiling"})

    def test_unknown_actor_is_400_naming_it(self):
        code, body = self.post("/v1/competence", {"actor": "nobody"})
        self.assertEqual(code, 400)
        self.assertIn("nobody", body["error"])
        self.assertEqual(self.post("/v1/competence", {"actor": "sol"})[0], 200)  # configured, no events

    def test_unmigrated_ledger_has_no_rows(self):
        self.conn.execute("DROP TABLE competence_events")
        self.conn.commit()
        code, body = self.post("/v1/competence")
        self.assertEqual((code, body["rows"]), (200, []))

    def test_sync_is_three_nulls_without_a_hub(self):
        body = self.post("/v1/competence")[1]
        self.assertEqual(body["sync"], {"hub": None, "synced_at": None, "skew": None})
        self.assertEqual(_registry.check(_registry.get("competence").output, body), [])

    def test_sync_has_the_hub_and_two_nulls_without_a_state(self):
        _sync.write_spec(self.conn, "vps-dev:.anjir-hub")
        self.assertEqual(self.post("/v1/competence")[1]["sync"],
                         {"hub": "vps-dev:.anjir-hub", "synced_at": None, "skew": None})

    def test_sync_carries_a_matching_state(self):
        _sync.write_spec(self.conn, "vps-dev:.anjir-hub")
        _sync.write_state(self.conn, "vps-dev:.anjir-hub", 1234.5, -2.5)
        self.assertEqual(self.post("/v1/competence")[1]["sync"],
                         {"hub": "vps-dev:.anjir-hub", "synced_at": 1234.5, "skew": -2.5})

    def test_sync_ignores_a_state_of_another_hub(self):
        _sync.write_spec(self.conn, "vps-dev:.anjir-hub")
        _sync.write_state(self.conn, "other:hub", 1234.5, -2.5)
        self.assertEqual(self.post("/v1/competence")[1]["sync"],
                         {"hub": "vps-dev:.anjir-hub", "synced_at": None, "skew": None})

    def test_sync_reading_either_file_failing_gives_three_nulls(self):
        _sync.write_spec(self.conn, "vps-dev:.anjir-hub")
        _sync.write_state(self.conn, "vps-dev:.anjir-hub", 1234.5, -2.5)
        for name in ("read_spec", "read_state"):
            with self.subTest(name=name), mock.patch.object(_sync, name,
                                                            side_effect=AnjirError("unreadable", 2)):
                self.assertEqual(self.post("/v1/competence")[1]["sync"],
                                 {"hub": None, "synced_at": None, "skew": None})

    def test_requires_the_token(self):
        self.assertEqual(self.req("/v1/competence", {}, token=None)[0], 401)


class TestRecordsRegistration(Base):
    def test_schema_lists_both_as_read_and_allow_list_is_unchanged(self):
        from anjirlib.cli import operation
        ops = _registry.schema()["operations"]
        for name in ("runs", "competence"):
            self.assertEqual(ops[name]["kind"], "read")
        self.assertEqual(operation.ALLOWED_READS, ("health", "roster", "sessions", "whoami", "handoffs_list"))

    def test_operation_bodies_use_no_environment_cwd_subprocess_or_print(self):
        path = _ops_records.__file__
        with open(path, encoding="utf-8") as handle:
            tree = _ast.parse(handle.read())
        found = set()
        for node in _ast.walk(tree):
            if isinstance(node, _ast.Attribute) and isinstance(node.value, _ast.Name):
                found.add(f"{node.value.id}.{node.attr}")
            elif isinstance(node, _ast.Name):
                found.add(node.id)
            elif isinstance(node, (_ast.Import, _ast.ImportFrom)):
                found.update(alias.name.split(".")[0] for alias in node.names)
        for banned in ("os.environ", "os.getenv", "os.getcwd", "subprocess", "print", "os"):
            self.assertNotIn(banned, found)


# ---------------------------------------------------------------------------------------------------------
# Task 2: the `status` and `inbox` read operations (spec R1, R2, R5; AC1, AC3, AC6; D1, D2)
# ---------------------------------------------------------------------------------------------------------
import ast
import anjirlib.core.adapters as adapters_module
import anjirlib.core.protocol as protocol_module
from anjirlib.api import http as api_http, ops_views, registry
# The F6 scanner (frozen item, tests/test_sessions.py rule 5) classifies ADAPTERS patches by a known reader name.
# `core_sessions.adapters_module` and `protocol.adapters_module` are the same `anjirlib.core.adapters` module that
# `ops_views` reads at call time, so these patches still prove the late read of status (sessions rows) and inbox
# (protocol reply states).
import anjirlib.core.sessions as core_sessions
import anjirlib.core.protocol as protocol

READER = {"principal": "http", "harness": None, "native_id": None, "name": None}
R1_KEYS = {"name", "seat", "actor", "actor_id", "nickname", "position", "harness", "alive", "model",
           "model_source", "project_id", "last_seen"}
BLOCK_KEYS = {"kind", "conv_id", "msg_id", "sender", "requester", "created_at", "body", "project_id",
              "sender_kind", "recipient_kind"}
PENDING_KEYS = {"kind", "conv_id", "msg_id", "sender", "recipient", "reply_state", "updated_at", "project_id",
                "sender_kind", "recipient_kind"}
UNANSWERED_KEYS = {"conv_id", "msg_id", "sender", "recipient", "state", "updated_at", "body", "project_id",
                   "sender_kind", "recipient_kind"}


class HttpMixin:
    """`make_server("127.0.0.1", 0)` on a thread, as tests/test_api.py TestApiServer."""

    def start_server(self):
        self.srv = api_http.make_server("127.0.0.1", 0)
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()
        self.base = f"http://127.0.0.1:{self.srv.server_address[1]}"
        self.token = api_http.read_token()
        self.addCleanup(self.stop_server)

    def stop_server(self):
        self.srv.shutdown()
        self.srv.server_close()

    def http(self, path, token="ok", data=None):
        """Returns (status, raw body text, parsed JSON)."""
        r = urllib.request.Request(self.base + path, data=None if data is None else json.dumps(data).encode(),
                                   method="GET" if data is None else "POST")
        if token:
            r.add_header("Authorization", f"Bearer {self.token if token == 'ok' else token}")
        try:
            with urllib.request.urlopen(r, timeout=10) as resp:
                raw = resp.read().decode()
                return resp.status, raw, json.loads(raw)
        except urllib.error.HTTPError as e:
            raw = e.read().decode()
            return e.code, raw, json.loads(raw)


class OfficeFixture(PinFixture, HttpMixin):
    """The AC1 fixture: the pin fixture's four sessions spread over two projects (`p`, `q`)."""

    def setUp(self):
        super().setUp()
        for name in ("lone", "mystery"):
            self.conn.execute("UPDATE sessions SET project_id='q' WHERE name=?", (name,))
        patcher = mock.patch.object(core_sessions.adapters_module, "ADAPTERS", self.adapters)
        patcher.start()
        self.addCleanup(patcher.stop)
        self.effective = config.effective(self.conn, None)

    def call(self, name, args=None):
        return registry.call(name, self.conn, READER, args)

    def expected_rows(self, all_sessions=False):
        data = views.status_data(self.conn, proj=None, conv=None, all_projects=True, all_sessions=all_sessions,
                                 adapters=self.adapters, roster=self.effective["seats"],
                                 actors=self.effective["actors"], roster_warning=None)
        return data["sessions"], data["hidden_dead_auto"]


class TestStatusOperation(OfficeFixture):
    def test_ac1_result_passes_the_output_schema_and_has_only_r1_keys(self):
        out = self.call("status")
        self.assertEqual(registry.check(registry.get("status").output, out), [])
        self.assertEqual(set(out), {"now", "sessions", "hidden_dead_auto", "projects", "hidden_dead_old"})
        for row in out["sessions"]:
            self.assertEqual(set(row), R1_KEYS)

    def test_ac1_rows_equal_status_data_rows_plus_last_seen(self):
        for all_sessions in (False, True):
            with self.subTest(all_sessions=all_sessions):
                out = self.call("status", {"all_sessions": all_sessions})
                expected, hidden = self.expected_rows(all_sessions)
                self.assertEqual([{k: v for k, v in r.items() if k not in ("last_seen", "actor_id")}
                                  for r in out["sessions"]],
                                 expected)
                self.assertEqual(out["hidden_dead_auto"], hidden)
                for row in out["sessions"]:
                    src = self.conn.execute("SELECT last_seen, project_id FROM sessions WHERE name=?",
                                            (row["name"],)).fetchone()
                    self.assertEqual(row["last_seen"], src["last_seen"])
                    self.assertEqual(row["project_id"], src["project_id"])

    def test_ac1_covers_two_projects_seated_unseated_and_unknown_harness(self):
        rows = {r["name"]: r for r in self.call("status")["sessions"]}
        self.assertEqual({n: r["project_id"] for n, r in rows.items()}, {"cc": "p", "lone": "q", "mystery": "q"})
        self.assertEqual(rows["cc"]["seat"], "code-writer@p")  # installation view: no project to shorten against
        self.assertIsNone(rows["lone"]["seat"])
        self.assertEqual(rows["mystery"]["alive"], "?")
        self.assertEqual(rows["cc"]["last_seen"], 281.5)

    def test_ac1_dead_default_named_row_is_counted_then_shown(self):
        hidden = self.call("status")
        self.assertEqual(hidden["hidden_dead_auto"], 1)
        self.assertNotIn("claude-deadbeef", [r["name"] for r in hidden["sessions"]])
        shown = self.call("status", {"all_sessions": True})
        self.assertEqual(shown["hidden_dead_auto"], 0)
        dead = [r for r in shown["sessions"] if r["name"] == "claude-deadbeef"]
        self.assertEqual(len(dead), 1)
        self.assertEqual(dead[0]["alive"], "dead")
        self.assertIsNone(dead[0]["last_seen"])

    def test_ac1_unknown_input_and_bad_type_are_value_errors(self):
        for args in ({"all_sessions": "yes"}, {"project": "p"}):
            with self.subTest(args=args), self.assertRaises(ValueError):
                self.call("status", args)

    def test_ac1_late_adapter_read(self):
        """Mutation: bind the map as a default argument or from a facade copy -> the fake is never reached."""
        rec = Fake(model="late-model")
        fake_map = {"claude": rec, "codex": rec}
        calls = []
        orig = rec.is_alive
        rec.is_alive = lambda s: (calls.append(s["name"]), orig(s))[1]
        with mock.patch.object(core_sessions.adapters_module, "ADAPTERS", fake_map):
            out = self.call("status")
        self.assertIn("cc", calls)
        self.assertEqual({r["model"] for r in out["sessions"] if r["harness"] == "claude"}, {"late-model"})

    def test_ac1_rebind_between_extraction_and_projection_keeps_captured_values(self):
        """The side map is read from the helper's result: a rename and a new last_seen after the extraction
        change neither the row nor its timestamp, and no second query by name is made."""
        real = views.session_status_rows

        def extract_then_change(*a, **kw):
            result = real(*a, **kw)
            self.conn.execute("UPDATE sessions SET name='renamed', last_seen=999.0 WHERE name='lone'")
            return result
        with mock.patch.object(views, "session_status_rows", side_effect=extract_then_change):
            out = self.call("status")
        lone = [r for r in out["sessions"] if r["harness"] == "claude" and r["seat"] is None]
        self.assertEqual([(r["name"], r["last_seen"]) for r in lone], [("lone", 282.5)])

    def test_ac1_rebind_does_not_break_over_http(self):
        self.start_server()
        real = views.session_status_rows

        def extract_then_change(*a, **kw):
            result = real(*a, **kw)
            other = anjir.connect(self.db)  # the server thread cannot use the test's connection
            try:
                other.execute("UPDATE sessions SET name='renamed', last_seen=999.0 WHERE name='lone'")
            finally:
                other.close()
            return result
        with mock.patch.object(views, "session_status_rows", side_effect=extract_then_change):
            code, raw, body = self.http("/v1/status")
        self.assertEqual(code, 200, raw)
        self.assertIn(282.5, [r["last_seen"] for r in body["sessions"]])

    def test_ac1_over_http_passes_the_schema(self):
        self.start_server()
        code, raw, body = self.http("/v1/status")
        self.assertEqual(code, 200, raw)
        self.assertEqual(registry.check(registry.get("status").output, body), [])
        code, raw, body = self.http("/v1/status", data={"all_sessions": True})
        self.assertEqual(code, 200, raw)
        self.assertIn("claude-deadbeef", [r["name"] for r in body["sessions"]])
        self.assertEqual(self.http("/v1/status", data={"all_sessions": 3})[0], 400)


def _msg(conn, msg_id, recipient, conv, sender, body, *, status="sent", ago=3000, error=None, **cols):
    now = time.time()
    row = {"msg_id": msg_id, "recipient": recipient, "conv_id": conv, "sender": sender, "body": body,
           "status": status, "error": error, "created_at": now - ago, "updated_at": now - ago}
    row.update(cols)
    conn.execute(f"INSERT INTO messages({','.join(row)}) VALUES({','.join('?' * len(row))})", tuple(row.values()))


class InboxFixture(Base, HttpMixin):
    """Two projects: pa holds an open block and a pending verdict request, pb a stale unanswered message,
    and `cn` a conversation with no project."""

    def setUp(self):
        super().setUp()
        self.fake = Fake(model="live-model")
        self.adapters = {"claude": self.fake, "codex": self.fake}
        for name, native in (("snd", "n-snd"), ("rcv", "n-rcv"), ("lone", "n-lone")):
            anjir.upsert_session(self.conn, name, "claude", native, None, "/w", None, None, adapters=self.adapters)
        for cid, project in (("ca", "pa"), ("cb", "pb"), ("cn", None)):
            self.conn.execute("INSERT INTO conversations(id, project_id, cross_project, max_hops, peer_extensions,"
                              " created_at, hops_auto) VALUES(?,?,0,12,2,?,0)", (cid, project, time.time()))
        # pa: rcv's verdict request mq is answered by snd's blocking reply mb -> an open block
        _msg(self.conn, "mq", "snd", "ca", "rcv", "verdict please", asks_verdict=1, answered_by="mb", expects_reply=0)
        _msg(self.conn, "mb", "rcv", "ca", "snd", "BLOCKING body text", reply_to="mq", verdict="blocking",
             expects_reply=0, ago=100)
        _msg(self.conn, "mp", "rcv", "ca", "snd", "pending request body", asks_verdict=1, ago=4000)
        _msg(self.conn, "mu", "rcv", "cb", "snd", "stale unanswered body", ago=2000)
        _msg(self.conn, "mn", "rcv", "cn", "snd", "no project body", ago=2000)
        patcher = mock.patch.object(protocol.adapters_module, "ADAPTERS", self.adapters)
        patcher.start()
        self.addCleanup(patcher.stop)

    def call(self):
        return registry.call("inbox", self.conn, READER, {})


class TestInboxOperation(InboxFixture):
    def test_ac3_items_carry_project_id_and_bodies_and_only_r2_keys(self):
        out = self.call()
        self.assertEqual(registry.check(registry.get("inbox").output, out), [])
        self.assertEqual(set(out), {"now", "open_verdicts", "unanswered"})
        self.assertFalse(out["open_verdicts"]["not_migrated"])
        verdicts = {(i["kind"], i["msg_id"]): i for i in out["open_verdicts"]["items"]}
        self.assertEqual(set(verdicts), {("block", "mb"), ("pending", "mp")})
        block, pending = verdicts[("block", "mb")], verdicts[("pending", "mp")]
        self.assertEqual(set(block), BLOCK_KEYS)
        self.assertEqual(set(pending), PENDING_KEYS)
        self.assertEqual((block["project_id"], pending["project_id"]), ("pa", "pa"))
        self.assertEqual(block["body"], "BLOCKING body text")
        self.assertEqual(pending["reply_state"], "stale")
        unanswered = {i["msg_id"]: i for i in out["unanswered"]["items"]}
        self.assertEqual({"mp", "mu", "mn"}, set(unanswered))
        for item in unanswered.values():
            self.assertEqual(set(item), UNANSWERED_KEYS)
        self.assertEqual((unanswered["mu"]["project_id"], unanswered["mn"]["project_id"]), ("pb", None))
        self.assertEqual(unanswered["mu"]["body"], "stale unanswered body")
        self.assertEqual(unanswered["mu"]["state"], "stale")
        self.assertEqual(out["unanswered"]["more"], 0)

    def test_ac3_matches_the_view_functions(self):
        now = 1000.0
        with mock.patch.object(ops_views.time, "time", return_value=now):
            out = self.call()
        v = views.open_verdicts_data(self.conn, None, True, None, self.adapters, now)
        u = views.unanswered_data(self.conn, None, True, None, self.adapters, now)
        strip = lambda items: [{k: x for k, x in i.items() if k != "project_id"} for i in items]
        self.assertEqual(strip(out["open_verdicts"]["items"]), v["items"])
        self.assertEqual(strip(out["unanswered"]["items"]), u["items"])
        self.assertEqual(out["now"], now)

    def test_ac3_late_adapter_read(self):
        rec = Fake()
        calls = []
        orig = rec.is_alive
        rec.is_alive = lambda s: (calls.append(s["name"]), orig(s))[1]
        rec.is_mid_turn = lambda s: (calls.append("mid:" + s["name"]), False)[1]
        with mock.patch.object(protocol.adapters_module, "ADAPTERS", {"claude": rec}):
            self.call()
        self.assertTrue(calls, "inbox must reach the adapter map in force at call time")

    def test_ac3_not_migrated_on_a_ledger_without_the_verdict_columns(self):
        old = sqlite3.connect(":memory:")
        old.row_factory = sqlite3.Row
        old.executescript("CREATE TABLE conversations(id TEXT PRIMARY KEY, project_id TEXT);"
                          "CREATE TABLE messages(msg_id TEXT, recipient TEXT, conv_id TEXT, sender TEXT, body TEXT,"
                          " status TEXT, answered_by TEXT, created_at REAL, updated_at REAL);")
        self.addCleanup(old.close)
        out = registry.call("inbox", old, READER, {})
        self.assertTrue(out["open_verdicts"]["not_migrated"])
        self.assertEqual(out["open_verdicts"]["items"], [])
        self.assertEqual(registry.check(registry.get("inbox").output, out), [])

    def test_ac3_over_http_passes_the_schema(self):
        self.start_server()
        code, raw, body = self.http("/v1/inbox")
        self.assertEqual(code, 200, raw)
        self.assertEqual(registry.check(registry.get("inbox").output, body), [])
        self.assertEqual({i["msg_id"] for i in body["unanswered"]["items"]}, {"mp", "mu", "mn"})
        self.assertEqual(self.http("/v1/inbox", data={"x": 1})[0], 400)


LEAK_NATIVE_OFFER = "LEAKOFFERNATIVE0001"
LEAK_ERROR = "LEAKATTNERROR0002 /secret/err/path"
LEAK_DETAIL = "LEAKEVENTDETAIL0003 /secret/detail/path"
LEAK_SESSION = "LEAKSESSIONNATIVE0004"
LEAK_CWD = "/LEAKCWDPATH0005"


class TestFieldLeak(InboxFixture):
    """Every session has a chosen name; each excluded field holds a marker found in no name or allowed text."""

    MARKERS = (LEAK_NATIVE_OFFER, LEAK_NATIVE_OFFER[:8], LEAK_ERROR, "LEAKATTNERROR0002", LEAK_DETAIL,
               "LEAKEVENTDETAIL0003", LEAK_SESSION, LEAK_CWD)

    def setUp(self):
        super().setUp()
        self.conn.execute("UPDATE sessions SET native_id=?, cwd=?, socket=? WHERE name='lone'",
                          (LEAK_SESSION, LEAK_CWD, LEAK_CWD + "/sock"))
        _msg(self.conn, "mf", "rcv", "ca", "snd", "failed delivery body", status="failed", error=LEAK_ERROR,
             expects_reply=0)
        self.conn.execute("INSERT INTO handovers(id, seat, from_name, from_harness, from_native, file, state,"
                          " created_at, updated_at) VALUES('h1', 'project-manager', 'snd', 'claude', ?, '/w/h.md',"
                          " 'open', ?, ?)", (LEAK_NATIVE_OFFER, time.time(), time.time()))
        self.conn.execute("INSERT INTO events(at, kind, conv_id, detail) VALUES(?, 'outbox_failed', 'ca', ?)",
                          (time.time(), LEAK_DETAIL))
        self.start_server()

    def test_fixture_reaches_the_excluded_fields_in_the_cli_read_model(self):
        """Guards the test itself: the markers do sit in the data `anjir status` renders."""
        attention = views.needs_attention_data(self.conn, None, True, None, time.time())
        self.assertIn(LEAK_ERROR, [a["error"] for a in attention])
        offers = views.handover_status_data(self.conn, self.adapters, time.time())["offers"]
        self.assertEqual([o["from_native_short"] for o in offers], [LEAK_NATIVE_OFFER[:8]])
        data = views.status_data(self.conn, proj=None, conv=None, all_projects=True, all_sessions=True,
                                 adapters=self.adapters, roster={}, actors={}, roster_warning=None)
        self.assertEqual([e["detail"] for e in data["undelivered_events"]], [LEAK_DETAIL])

    def test_no_marker_in_either_http_body(self):
        for path in ("/v1/status", "/v1/inbox"):
            code, raw, body = self.http(path)
            self.assertEqual(code, 200, raw)
            for marker in self.MARKERS:
                with self.subTest(path=path, marker=marker):
                    self.assertNotIn(marker, raw)
        code, raw, body = self.http("/v1/status", data={"all_sessions": True})
        self.assertEqual(code, 200)
        for marker in self.MARKERS:
            self.assertNotIn(marker, raw)
        self.assertEqual({r["name"] for r in body["sessions"]}, {"snd", "rcv", "lone"})


class TestRegistrationAndBoundary(InboxFixture):
    def test_ac6_schema_lists_both_as_read_and_serve_schema_prints_them(self):
        schema = registry.schema()["operations"]
        for name in ("status", "inbox"):
            self.assertEqual(schema[name]["kind"], "read")
            self.assertIs(schema[name]["input"]["additionalProperties"], False)
        out = subprocess.run([sys.executable, os.path.join(os.path.dirname(anjir.__file__), "anjir.py"),
                              "serve", "--schema"], capture_output=True, text=True, timeout=60,
                             env={**os.environ, "ANJIR_DB": self.db})
        self.assertEqual(out.returncode, 0, out.stderr)
        printed = json.loads(out.stdout)["operations"]
        self.assertEqual((printed["status"]["kind"], printed["inbox"]["kind"]), ("read", "read"))

    def test_ac6_both_are_401_without_a_token_and_writes_stay_403(self):
        self.start_server()
        for path in ("/v1/status", "/v1/inbox"):
            self.assertEqual(self.http(path, token=None)[0], 401)
            self.assertEqual(self.http(path, token="wrong")[0], 401)
        self.assertEqual(self.http("/v1/send", data={"conv": "ca", "recipients": ["rcv"], "text": "x"})[0], 403)

    def test_ac6_allowed_reads_are_unchanged(self):
        from anjirlib.cli import operation
        self.assertEqual(operation.ALLOWED_READS, ("health", "roster", "sessions", "whoami", "handoffs_list"))

    def test_ac6_operation_bodies_use_no_environment_cwd_subprocess_or_print(self):
        with open(ops_views.__file__) as f:
            tree = ast.parse(f.read())
        found = []
        for node in ast.walk(tree):
            if isinstance(node, ast.Attribute):
                if node.attr in ("environ", "getenv", "getcwd"):
                    found.append(node.attr)
                if isinstance(node.value, ast.Name) and node.value.id == "subprocess":
                    found.append("subprocess")
            elif isinstance(node, ast.Name) and node.id in ("print", "subprocess", "getenv", "getcwd", "environ"):
                found.append(node.id)
            elif isinstance(node, (ast.Import, ast.ImportFrom)):
                names = [a.name for a in node.names] + [getattr(node, "module", None) or ""]
                if any(n.split(".")[0] in ("subprocess", "os") for n in names):
                    found.append("import")
        self.assertEqual(found, [])

    def test_adapter_map_is_not_a_default_argument(self):
        for fn in (ops_views.status, ops_views.inbox):
            self.assertFalse(fn.__defaults__ and any(isinstance(d, dict) for d in fn.__defaults__))


# --------------------------------------------------------------------------------------------- Task 2
# R3.1 R1/R2/R16: status read fields (`actor_id`), the project label map and the safe age filter. The pin
# fixture and its golden CLI text stay untouched: the old named dead session and the old eligible message live
# in the new fixtures below (plan review m2).
AGE_NOW = 1790000000.0


class StatusAgeFixture(OfficeFixture):
    """Task 2 (R1, AC1): dead sessions at controlled ages over two projects and a null project. Rows are added
    beside the pin fixture's own four, which keep their values, so `test_ac2_status_text_is_pinned` is unaffected."""

    ROWS = [  # (name, harness, native_id, project, last_seen)
        ("old-p", "claude", "n-old-p", "p", AGE_NOW - 7 * 86400 - 60),
        ("old-q", "claude", "n-old-q", "q", AGE_NOW - 8 * 86400),
        ("old-none", "claude", "n-old-none", None, AGE_NOW - 30 * 86400),
        ("edge", "claude", "n-edge", "p", AGE_NOW - 7 * 86400),
        ("fresh", "claude", "n-fresh", "q", AGE_NOW - 6 * 86400),
        ("nullseen", "claude", "n-nullseen", "p", None),
        ("unknown-dead", "gemini", "n-unknown-dead", "q", AGE_NOW - 30 * 86400),
        ("claude-deadold1", "claude", "deadold1xxxx", "p", AGE_NOW - 9 * 86400),
    ]

    def setUp(self):
        super().setUp()
        for name, harness, native, project, last_seen in self.ROWS:
            self.conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id, last_model,"
                              " model_source, last_seen) VALUES(?,?,?,NULL,'/w',?,NULL,NULL,?)",
                              (name, harness, native, project, last_seen))
            if harness == "claude":
                self.fake.dead.add(native)

    def call_at(self, now=AGE_NOW, **args):
        with mock.patch.object(ops_views.time, "time", return_value=now):
            return self.call("status", args or None)


class TestStatusAgeContract(StatusAgeFixture):
    def test_r31_omitted_filter_keeps_every_session_and_reports_no_hidden_age(self):
        out = self.call_at()
        self.assertEqual(registry.check(registry.get("status").output, out), [])
        self.assertEqual(out["now"], AGE_NOW)
        self.assertEqual(out["hidden_dead_old"], [])
        names = [r["name"] for r in out["sessions"]]
        for name, *_ in self.ROWS:
            if name != "claude-deadold1":  # the only default-named dead row is hidden by auto, not by age
                self.assertIn(name, names)

    def test_r31_strict_cutoff_boundary_null_unknown_and_payload_now(self):
        out = self.call_at(dead_older_than_days=7)
        names = {r["name"] for r in out["sessions"]}
        for hidden in ("old-p", "old-q", "old-none"):
            self.assertNotIn(hidden, names)
        # equality stays visible, null last_seen is never age-hidden, unknown liveness is not claimed dead
        for kept in ("edge", "fresh", "nullseen", "unknown-dead"):
            self.assertIn(kept, names)
        # six days: `old-p` and `edge` are both older; `claude-deadold1` stays auto-hidden, never age-hidden
        self.assertEqual(self.call_at(dead_older_than_days=6)["hidden_dead_old"],
                         [{"project_id": "p", "count": 2}, {"project_id": "q", "count": 1},
                          {"project_id": None, "count": 1}])

    def test_r31_slow_probes_use_the_captured_now_not_a_post_probe_clock(self):
        """A slow probe advances the fake clock by a day per session; the cutoff must use the payload `now`."""
        slow = Fake(model="live-model", dead={r[2] for r in self.ROWS})
        clock = [AGE_NOW]
        real = slow.is_alive

        def slow_is_alive(s):
            clock[0] += 86400.0  # each probe costs a day of wall clock
            return real(s)
        slow.is_alive = slow_is_alive
        self.adapters = {"claude": slow, "codex": slow}
        with mock.patch.object(core_sessions.adapters_module, "ADAPTERS", self.adapters), \
                mock.patch.object(ops_views.time, "time", side_effect=lambda: clock[0]):
            out = self.call("status", {"dead_older_than_days": 7})
        self.assertEqual(out["now"], AGE_NOW)
        names = {r["name"] for r in out["sessions"]}
        self.assertIn("edge", names)  # exactly at the cutoff stays visible
        self.assertIn("fresh", names)  # 6 days old: a post-probe clock would have hidden it by days
        self.assertNotIn("old-p", names)
        self.assertEqual({e["project_id"]: e["count"] for e in out["hidden_dead_old"]},
                         {"p": 1, "q": 1, None: 1})

    def test_r31_hidden_auto_precedes_age_and_counts_once_ordered_null_last(self):
        filtered = self.call_at(dead_older_than_days=7)
        self.assertEqual(filtered["hidden_dead_auto"], 2)  # claude-deadbeef (null last_seen) + claude-deadold1
        self.assertEqual(filtered["hidden_dead_old"],
                         [{"project_id": "p", "count": 1}, {"project_id": "q", "count": 1},
                          {"project_id": None, "count": 1}])
        shown = self.call_at(dead_older_than_days=7, all_sessions=True)
        self.assertEqual(shown["hidden_dead_auto"], 0)
        # now the default-named old dead row is age-hidden, and counted exactly once
        self.assertEqual(shown["hidden_dead_old"],
                         [{"project_id": "p", "count": 2}, {"project_id": "q", "count": 1},
                          {"project_id": None, "count": 1}])
        self.assertIn("claude-deadbeef", [r["name"] for r in shown["sessions"]])  # null last_seen survives
        unfiltered = self.call_at(all_sessions=True)
        self.assertEqual([r["name"] for r in unfiltered["sessions"]],
                         sorted(["cc", "claude-deadbeef", "claude-deadold1", "edge", "fresh", "lone", "mystery",
                                 "nullseen", "old-none", "old-p", "old-q", "unknown-dead"]))
        self.assertEqual(unfiltered["hidden_dead_auto"], 0)

    def test_r31_all_sessions_stays_independent_of_the_age_filter(self):
        for days in (None, 1, 7, 365):
            with self.subTest(days=days):
                args = {} if days is None else {"dead_older_than_days": days}
                self.call_at(**args)  # default: dead default-named rows stay auto-hidden at any age
                self.assertEqual(self.call_at(**args)["hidden_dead_auto"], 2)

    def test_r31_bad_days_are_value_errors_before_any_probe(self):
        probes = []
        recording = Fake(model="live-model")
        orig = recording.is_alive
        recording.is_alive = lambda s: (probes.append(s["name"]), orig(s))[1]
        self.adapters = {"claude": recording, "codex": recording}
        for bad in (0, -1, -86400, True, False, 1.5, 7.0, "7"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                self.call("status", {"dead_older_than_days": bad})
        self.assertEqual(probes, [])  # validation runs before the probe loop
        for bad in (0, -1, True, 1.5):
            with self.subTest(in_process_helper=bad), self.assertRaises(ValueError):
                views.session_status_rows(self.conn, proj=None, all_projects=True, all_sessions=False,
                                          adapters=self.adapters, roster=self.effective["seats"],
                                          actors=self.effective["actors"], dead_older_than_days=bad,
                                          now=AGE_NOW, metadata={})

    def test_r31_over_http_schema_keys_and_400(self):
        self.start_server()
        with mock.patch.object(ops_views.time, "time", return_value=AGE_NOW):  # the server thread shares it
            code, raw, body = self.http("/v1/status", data={"dead_older_than_days": 7})
        self.assertEqual(code, 200, raw)
        self.assertEqual(registry.check(registry.get("status").output, body), [])
        self.assertEqual(set(body), {"now", "sessions", "hidden_dead_auto", "projects", "hidden_dead_old"})
        self.assertNotIn("old-p", [r["name"] for r in body["sessions"]])
        self.assertEqual({e["project_id"]: e["count"] for e in body["hidden_dead_old"]},
                         {"p": 1, "q": 1, None: 1})
        for row in body["sessions"]:
            self.assertEqual(set(row), R1_KEYS)
        for bad in ({"dead_older_than_days": 0}, {"dead_older_than_days": True},
                    {"dead_older_than_days": 1.5}, {"dead_older_than_days": "7"}):
            with self.subTest(bad=bad):
                self.assertEqual(self.http("/v1/status", data=bad)[0], 400)


class StatusSourceFixture(OfficeFixture):
    """Task 2 (R1): the actor id travels with the same source row as `last_seen`, never a second join by name."""

    def setUp(self):
        super().setUp()
        self.conn.execute("UPDATE occupancies SET actor='code-writer-mid' WHERE state='active'")
        self.conn.commit()

    def helper(self, metadata=None):
        return views.session_status_rows(self.conn, proj=None, all_projects=True, all_sessions=False,
                                         adapters=self.adapters, roster=self.effective["seats"],
                                         actors=self.effective["actors"], metadata=metadata)


class TestStatusSourceCapture(StatusSourceFixture):
    def test_r31_three_value_return_is_unchanged_and_metadata_is_opt_in(self):
        rows, hidden, last_seen = self.helper()
        self.assertEqual(hidden, 1)
        self.assertEqual(sorted(last_seen), list(range(len(rows))))
        metadata = {}
        rows2, hidden2, last_seen2 = self.helper(metadata)
        self.assertEqual((rows2, hidden2, last_seen2), (rows, hidden, last_seen))
        self.assertEqual(sorted(metadata), ["actor_id_by_index", "hidden_dead_old"])
        self.assertEqual(metadata["hidden_dead_old"], [])
        self.assertEqual(sorted(metadata["actor_id_by_index"]), sorted(last_seen))
        self.assertEqual(metadata["actor_id_by_index"],
                         {i: (row["name"] == "cc" and "code-writer-mid") or None for i, row in enumerate(rows)})
        self.assertNotIn("actor_id", rows[0])  # the shared display rows are unchanged

    def test_r31_actor_id_is_captured_with_its_source_row(self):
        """A later rejoin by name (or a re-read after a rebind) would return the new actor or nothing."""
        real = views.session_status_rows

        def extract_then_change(*a, **kw):
            result = real(*a, **kw)
            self.conn.execute("UPDATE occupancies SET actor=NULL WHERE state='active'")
            self.conn.execute("UPDATE sessions SET name='renamed-cc' WHERE name='cc'")
            return result
        with mock.patch.object(views, "session_status_rows", side_effect=extract_then_change):
            out = self.call("status")
        captured = [r for r in out["sessions"] if r["actor_id"] is not None]
        self.assertEqual([(r["name"], r["actor_id"]) for r in captured], [("cc", "code-writer-mid")])

    def test_r31_over_http_actor_id_is_nullable_and_captured(self):
        self.start_server()
        code, raw, body = self.http("/v1/status")
        self.assertEqual(code, 200, raw)
        by_name = {r["name"]: r for r in body["sessions"]}
        self.assertEqual(by_name["cc"]["actor_id"], "code-writer-mid")
        self.assertIsNone(by_name["lone"]["actor_id"])
        self.assertEqual(by_name["lone"]["actor"], None)  # no occupancy: unchanged old field


class ProjectLabelFixture(Base, HttpMixin):
    """Task 2 (R2, AC3): origin labels, full-cwd plurality, ties, cwd edge cases, hidden sessions, key
    fallbacks and every collider suffixed. Secret markers never reach the HTTP body."""

    def setUp(self):
        super().setUp()
        p = self.project
        # origin labels, including a terminal .git
        self.project("p-origin", origin="github.com/acme/alpha.git")
        self.project("p-origin-null", origin=None)
        # plurality < 50%, over full cwds
        for i, cwd in enumerate(("/SECRETCWDP0001/team/beta", "/SECRETCWDP0001/team/beta")):
            self.session(f"plural-beta-{i}", "p-origin-null", cwd)
        for i, cwd in enumerate(("/SECRETCWDP0002/other/gamma", "/SECRETCWDP0002/other/delta",
                                 "/SECRETCWDP0002/other/epsilon")):
            self.session(f"plural-other-{i}", "p-origin-null", cwd)
        # equal frequency: greatest maximum last_seen wins (null oldest), then the lexical cwd
        self.session("tie1", "p-tie-lastseen", "/s/x/aaa", 100.0)
        self.session("tie2", "p-tie-lastseen", "/s/x/aaa", 150.0)
        self.session("tie3", "p-tie-lastseen", "/s/y/bbb", 200.0)
        self.session("tie4", "p-tie-lastseen", "/s/y/bbb", None)
        self.session("lex1", "p-tie-lexical", "/s/ccc", None)
        self.session("lex2", "p-tie-lexical", "/s/ddd", None)
        # a null last_seen is the oldest, so the cwd that does have a timestamp wins the tie
        self.session("nullt1", "p-tie-null", "/t/qq", None)
        self.session("nullt2", "p-tie-null", "/t/rrr", 5.0)
        # null, empty, root and trailing-slash cwds. Both repo spellings name one directory; either way the
        # basename is `repo`, so the winner here does not depend on normalisation (m1: `CwdNormalisationFixture`
        # pins a case where it does)
        self.session("edge1", "p-cwd-edge", None)
        self.session("edge2", "p-cwd-edge", "")
        self.session("edge3", "p-cwd-edge", "/")
        self.session("edge4", "p-cwd-edge", "/s/trailing/repo/")
        self.session("edge5", "p-cwd-edge", "/s/trailing/repo")
        # hidden rows still decide the winning label
        self.session("claude-hidden1", "p-hidden", "/h/win/labelwin", last_seen=None, harness="claude",
                     native_id="hidden1xxxx")
        self.session("claude-hidden2", "p-hidden", "/h/win/labelwin", last_seen=AGE_NOW, harness="claude",
                     native_id="hidden2xxxx")
        self.session("visible-loser", "p-hidden", "/h/lose/labellose", last_seen=AGE_NOW)
        # a project with no session at all, an explicit id and a SHA id fall back to the project key
        self.project("p-empty", origin=None)
        self.project("alpha", origin=None)
        self.project("a" * 40, origin=None)
        # two duplicate base labels, and a key-derived label that collides with an origin label
        self.project("p-dup-a", origin="host/x/dup")
        self.project("p-dup-b", origin="host/y/dup")
        # a case-only difference is not a collision: base labels compare exact and case-sensitively
        self.project("p-case-a", origin="host/x/Dup")
        self.project("p-case-b", origin="host/y/DUP")
        # full-cwd plurality differs from basename plurality: shared@/one=2, shared@/two=2, winner@/three=3
        self.session("samebase-w1", "p-samebase", "/one/shared")
        self.session("samebase-w2", "p-samebase", "/one/shared")
        self.session("samebase-w3", "p-samebase", "/two/shared")
        self.session("samebase-w4", "p-samebase", "/two/shared")
        for i in range(3):
            self.session(f"samebase-loser-{i}", "p-samebase", "/three/winner")
        # a project whose only session is hidden by the status filter keeps its map entry
        self.session("old-only", "p-oldonly", "/o/keepme", last_seen=AGE_NOW - 30 * 86400, harness="claude",
                     native_id="n-oldonly")
        self.fake = Fake(dead={"hidden1xxxx", "hidden2xxxx", "n-oldonly"})
        self.adapters = {"claude": self.fake, "codex": self.fake}
        patcher = mock.patch.object(core_sessions.adapters_module, "ADAPTERS", self.adapters)
        patcher.start()
        self.addCleanup(patcher.stop)

    def project(self, project_id, origin=None):
        self.conn.execute("INSERT INTO projects(project_id, file, seen_at, origin) VALUES(?,NULL,?,?)",
                          (project_id, T, origin))

    def session(self, name, project_id, cwd, last_seen=None, harness="custom-harness", native_id=None):
        self.conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id, last_model,"
                          " model_source, last_seen) VALUES(?,?,?,NULL,?,?,NULL,NULL,?)",
                          (name, harness, native_id or "n-" + name, cwd, project_id, last_seen))

    def labels(self):
        return [(e["project_id"], e["label"]) for e in views.project_labels(self.conn)]


class TestProjectLabels(ProjectLabelFixture):
    def test_r31_project_labels(self):
        self.assertEqual(self.labels(), [
            ("a" * 40, "aaaaaaaaaaaa"),
            ("alpha", "alpha (alpha)"),          # key-derived label collides with p-origin's origin label
            ("p-case-a", "Dup"),
            ("p-case-b", "DUP"),
            ("p-cwd-edge", "repo"),
            ("p-dup-a", "dup (p-dup-a)"),
            ("p-dup-b", "dup (p-dup-b)"),
            ("p-empty", "p-empty"),
            ("p-hidden", "labelwin"),            # the two hidden auto-named rows outvote the visible one
            ("p-oldonly", "keepme"),
            ("p-origin", "alpha (p-origin)"),
            ("p-origin-null", "beta"),           # the most frequent full cwd, plural but below 50%
            ("p-samebase", "winner"),            # full cwds are counted; basenames would say `shared`
            ("p-tie-lastseen", "bbb"),           # greatest maximum last_seen wins the tie
            ("p-tie-lexical", "ccc"),            # then the lexical cwd, so `ccc` over `ddd`
            ("p-tie-null", "rrr"),               # a null last_seen is the oldest of a tie
        ])

    def test_r31_map_is_independent_of_the_status_filters(self):
        self.start_server()
        bodies = []
        with mock.patch.object(ops_views.time, "time", return_value=AGE_NOW):  # the server thread shares it
            for data in ({}, {"all_sessions": True}, {"dead_older_than_days": 1}, {"dead_older_than_days": 7}):
                code, raw, body = self.http("/v1/status", data=data)
                self.assertEqual(code, 200, raw)
                bodies.append(body)
        first = bodies[0]["projects"]
        self.assertEqual(first, [{"project_id": pid, "label": label} for pid, label in self.labels()])
        for body in bodies[1:]:
            self.assertEqual(body["projects"], first)
        # the filter does hide that project's only session, yet its label and entry stay
        filtered = bodies[-1]
        self.assertNotIn("old-only", [r["name"] for r in filtered["sessions"]])
        self.assertEqual({e["project_id"]: e["label"] for e in filtered["projects"]}["p-oldonly"], "keepme")
        self.assertEqual([e["project_id"] for e in filtered["hidden_dead_old"]], ["p-oldonly"])

    def test_r31_no_directory_path_or_origin_marker_reaches_the_body(self):
        self.start_server()
        code, raw, body = self.http("/v1/status")
        self.assertEqual(code, 200, raw)
        for marker in ("SECRETCWDP0001", "SECRETCWDP0002", "SECRETCWDP", "/s/x/aaa", "/h/win/labelwin",
                       "/o/keepme", "github.com", "host/x", "alpha.git"):
            self.assertNotIn(marker, raw)
        for entry in body["projects"]:
            self.assertNotIn("/", entry["label"])
        self.assertEqual(set(body["projects"][0]), {"project_id", "label"})

    def test_r31_missing_projects_table_or_origin_column_means_no_origin_labels(self):
        plain = sqlite3.connect(":memory:")
        plain.row_factory = sqlite3.Row
        self.addCleanup(plain.close)
        plain.executescript("CREATE TABLE sessions(name TEXT PRIMARY KEY, harness TEXT, native_id TEXT, cwd TEXT,"
                            " project_id TEXT, last_seen REAL);")
        plain.execute("INSERT INTO sessions VALUES('n1','h','n1','/w/one/repo','p1',NULL)")
        self.assertEqual(views.project_labels(plain), [{"project_id": "p1", "label": "repo"}])
        plain.executescript("CREATE TABLE projects(project_id TEXT PRIMARY KEY, file TEXT, seen_at REAL);"
                            "INSERT INTO projects VALUES('p1',NULL,1.0);"
                            "INSERT INTO sessions VALUES('n2','h','n2','/w/two/other','p2',NULL);")
        self.assertEqual(views.project_labels(plain), [{"project_id": "p1", "label": "repo"},
                                                       {"project_id": "p2", "label": "other"}])
        # no projects table and no sessions table at all: an empty map, not an error
        bare = sqlite3.connect(":memory:")
        bare.row_factory = sqlite3.Row
        self.addCleanup(bare.close)
        self.assertEqual(views.project_labels(bare), [])


class CwdNormalisationFixture(Base):
    """Review m1: a fixture where normalising `cwd.rstrip("/")` before the plurality count decides the winner.

    Two spellings of `/a/repo` against `/b/x` twice: counted raw that is three directories with the counts
    1, 1, 2, so `/b/x` wins and the label is `x`. Normalised it is two directories, two votes each, and the tie
    goes to the greatest maximum `last_seen` — the repo rows hold it — so the label is `repo`. The same fixture
    also carries an empty-string `project_id` (m5), which is no project and gets no map entry."""

    def setUp(self):
        super().setUp()
        self.conn.execute("INSERT INTO projects(project_id, file, seen_at, origin) VALUES(?,NULL,?,NULL)",
                          ("p-normalise", T))
        for name, cwd, last_seen in (("norm1", "/a/repo", 300.0), ("norm2", "/a/repo/", 250.0),
                                     ("norm3", "/b/x", 100.0), ("norm4", "/b/x", 100.0),
                                     ("norm-empty", "", 999.0)):
            self.conn.execute("INSERT INTO sessions(name, harness, native_id, socket, cwd, project_id,"
                              " last_model, model_source, last_seen) VALUES(?,?,?,NULL,?,?,NULL,NULL,?)",
                              (name, "custom-harness", "n-" + name, cwd, "p-normalise", last_seen))
        self.conn.commit()

    def labels(self):
        return [(e["project_id"], e["label"]) for e in views.project_labels(self.conn)]


class TestCwdNormalisation(CwdNormalisationFixture):
    def test_r31_trailing_slash_cwd_counts_as_one_directory(self):
        self.assertEqual(self.labels(), [("p-normalise", "repo")])

    def test_r31_empty_string_project_id_is_skipped(self):
        self.conn.execute("INSERT INTO projects(project_id, file, seen_at, origin) VALUES('',NULL,?,NULL)", (T,))
        self.conn.commit()
        self.assertEqual(self.labels(), [("p-normalise", "repo")])


# ---------------------------------------------------------------------------------------------- Task 3
# R3.1 R3/R16: the inbox age filter (`unanswered.hidden_old`) and the server-computed party kinds. The pin and
# candidate fixtures keep their bytes: the old pending message and every party-kind case live in the new
# fixtures below (plan review m2).
INBOX_NOW = 1790000000.0
DAY = 86400.0
KIND_ENUM = [None, "seat", "session"]


class InboxReadMixin:
    """The one `inbox()` of the three Task 3 fixtures: the operation call at the pinned `INBOX_NOW`."""

    def inbox(self, **args):
        with mock.patch.object(ops_views.time, "time", return_value=INBOX_NOW):
            return registry.call("inbox", self.conn, READER, args)


class InboxAgeFixture(InboxReadMixin, InboxFixture):
    """Task 3 (R3, AC4): a controlled, fully-rewritten message population for `unanswered.hidden_old`.

    Every timestamp is relative to `INBOX_NOW`, so the strict day cutoff is exact. Rows older than 600 s but
    younger than the cut-off are `stale` (eligible); a past `deadline_at` makes a row `expired` (eligible, and
    decided before the `updated_at` arithmetic, so a null `updated_at` is reachable); `expects_reply=0` is
    `fyi` and fresh rows are `unacked`, neither of which is eligible."""

    OLD = 22          # old eligible rows beyond the first 20
    NEW = 22          # new eligible rows beyond the first 20
    # with 7 days: hidden = 22 old + the old pending request + the old expired row
    HIDDEN_7 = OLD + 2
    # with 7 days: visible eligible = 22 new + mu + mn + edge + nullseen + future
    VISIBLE_7 = NEW + 5

    def setUp(self):
        super().setUp()
        # the base fixture's own rows, re-timed: mb (the block), mp (an old pending request), mu/mn (stale)
        for msg_id, updated in (("mq", INBOX_NOW - 100), ("mb", INBOX_NOW - 100), ("mp", INBOX_NOW - 8 * DAY),
                                ("mu", INBOX_NOW - 2000), ("mn", INBOX_NOW - 2000)):
            self.conn.execute("UPDATE messages SET created_at=?, updated_at=? WHERE msg_id=?",
                              (updated, updated, msg_id))
        rows = []  # (msg_id, conv, recipient, sender, created_at, updated_at, deadline_at, expects_reply)
        rows += [(f"old{i:02d}", "cb", "rcv", "snd", INBOX_NOW - 8 * DAY - i, INBOX_NOW - 8 * DAY - i, None, 1)
                 for i in range(self.OLD)]
        rows += [(f"new{i:02d}", "cb", "rcv", "snd", INBOX_NOW - 700 - i, INBOX_NOW - 700 - i, None, 1)
                 for i in range(self.NEW)]
        rows += [
            ("edge", "cb", "rcv", "snd", INBOX_NOW - 7 * DAY, INBOX_NOW - 7 * DAY, None, 1),   # equality survives
            # a future `updated_at` survives: it is never older than the cut-off (expired, so eligible)
            ("future", "cb", "rcv", "snd", INBOX_NOW - 900, INBOX_NOW + DAY, INBOX_NOW - 100, 1),
            # expired decides before any `updated_at` arithmetic, so a null timestamp reaches the filter
            ("nullseen", "cb", "rcv", "snd", INBOX_NOW - 9 * DAY, None, INBOX_NOW - 100, 1),
            ("old-expired", "cb", "rcv", "snd", INBOX_NOW - 9 * DAY, INBOX_NOW - 9 * DAY,
             INBOX_NOW - 200 * DAY, 1),
            # ineligible rows, all old enough to be counted if the eligibility test were wrong
            ("fyi-old", "cb", "rcv", "snd", INBOX_NOW - 40 * DAY, INBOX_NOW - 40 * DAY, None, 0),
            ("unacked-old", "cb", "rcv", "snd", INBOX_NOW - 40 * DAY, INBOX_NOW - 60, None, 1),
            ("answered-old", "cb", "rcv", "snd", INBOX_NOW - 40 * DAY, INBOX_NOW - 40 * DAY, None, 1),
        ]
        for msg_id, conv, recipient, sender, created, updated, deadline, expects in rows:
            self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                              " updated_at, deadline_at, expects_reply) VALUES(?,?,?,?,?,'sent',?,?,?,?)",
                              (msg_id, recipient, conv, sender, f"body {msg_id}", created, updated, deadline,
                               expects))
        self.conn.execute("UPDATE messages SET answered_by='ack' WHERE msg_id='answered-old'")


class TestInboxAgeContract(InboxAgeFixture):
    def test_r31_hidden_counts_only_eligible_rows_and_never_enters_more(self):
        filtered = self.inbox(older_than_days=7)
        self.assertEqual(registry.check(registry.get("inbox").output, filtered), [])
        self.assertEqual(filtered["now"], INBOX_NOW)
        # 22 old + the old pending request + the old expired row; fyi/unacked/answered are never counted
        self.assertEqual(filtered["unanswered"]["hidden_old"], self.HIDDEN_7)
        items = [i["msg_id"] for i in filtered["unanswered"]["items"]]
        self.assertEqual(len(items), 20)
        for hidden in (f"old{i:02d}" for i in range(self.OLD)):
            self.assertNotIn(hidden, items)
        self.assertNotIn("mp", items)
        # a hidden row is counted, never `more`: `more` is exactly the visible overflow
        self.assertEqual(filtered["unanswered"]["more"], self.VISIBLE_7 - 20)

    def test_r31_omitted_filter_returns_the_former_items_and_reports_zero(self):
        unfiltered = self.inbox()
        self.assertEqual(registry.check(registry.get("inbox").output, unfiltered), [])
        self.assertEqual(unfiltered["unanswered"]["hidden_old"], 0)
        items = [i["msg_id"] for i in unfiltered["unanswered"]["items"]]
        self.assertEqual(len(items), 20)
        self.assertIn("future", items)  # newest first, so the overflow is the old rows
        self.assertNotIn("old00", items)
        # every old row comes back in the overflow count, beside the visible ones
        self.assertEqual(unfiltered["unanswered"]["more"], self.HIDDEN_7 + self.VISIBLE_7 - 20)

    def test_r31_verdicts_are_never_age_filtered_and_an_old_pending_stays(self):
        # an old question answered with a blocking verdict: an open block whose every timestamp is old
        self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                          " updated_at, expects_reply, asks_verdict) VALUES('old-q','snd','cb','rcv',"
                          "'old question','sent',?,?,0,1)", (INBOX_NOW - 40 * DAY, INBOX_NOW - 40 * DAY))
        self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                          " updated_at, expects_reply, reply_to, verdict) VALUES('old-block','rcv','cb','snd',"
                          "'old blocking verdict','sent',?,?,0,'old-q','blocking')",
                          (INBOX_NOW - 40 * DAY, INBOX_NOW - 40 * DAY))
        filtered = self.inbox(older_than_days=1)
        verdicts = {i["msg_id"]: i for i in filtered["open_verdicts"]["items"]}
        # both shapes survive any age: the old block, the old pending request and the old question it answers
        self.assertEqual(set(verdicts), {"old-block", "old-q", "mb", "mp"})
        self.assertEqual((verdicts["mp"]["kind"], verdicts["old-q"]["kind"]), ("pending", "pending"))
        self.assertEqual(verdicts["old-block"]["kind"], "block")
        self.assertNotIn("mp", [i["msg_id"] for i in filtered["unanswered"]["items"]])  # hidden as unanswered
        self.assertNotIn("old-q", [i["msg_id"] for i in filtered["unanswered"]["items"]])
        self.assertEqual(len(filtered["open_verdicts"]["items"]), 4)

    def test_r31_bad_days_are_value_errors_before_any_adapter_probe(self):
        probes = []
        rec = Fake(model="live-model")
        orig = rec.is_alive
        rec.is_alive = lambda s: (probes.append(s["name"]), orig(s))[1]
        rec.is_mid_turn = lambda s: (probes.append("mid:" + s["name"]), False)[1]
        with mock.patch.object(protocol.adapters_module, "ADAPTERS", {"claude": rec, "codex": rec}):
            for bad in (0, -1, -86400, True, False, 1.5, 7.0, "7"):
                with self.subTest(bad=bad), self.assertRaises(ValueError):
                    self.inbox(older_than_days=bad)
            self.assertEqual(probes, [])
            self.assertEqual(self.inbox()["unanswered"]["hidden_old"], 0)  # the valid call still reaches them

    def test_r31_over_http_schema_hidden_old_and_400(self):
        self.start_server()
        with mock.patch.object(ops_views.time, "time", return_value=INBOX_NOW):
            code, raw, body = self.http("/v1/inbox", data={"older_than_days": 7})
        self.assertEqual(code, 200, raw)
        self.assertEqual(registry.check(registry.get("inbox").output, body), [])
        self.assertEqual(set(body), {"now", "open_verdicts", "unanswered"})
        self.assertEqual(set(body["unanswered"]), {"items", "more", "hidden_old"})
        self.assertEqual(body["unanswered"]["hidden_old"], self.HIDDEN_7)
        self.assertNotIn("old00", [i["msg_id"] for i in body["unanswered"]["items"]])
        for bad in ({"older_than_days": 0}, {"older_than_days": True}, {"older_than_days": 1.5},
                    {"older_than_days": "7"}):
            with self.subTest(bad=bad):
                self.assertEqual(self.http("/v1/inbox", data=bad)[0], 400)

    def test_r31_boundary_population_is_kept_beside_the_capped_head(self):
        """The three boundary rows are past the 20-row head here, so their survival is read from the counters:
        hiding any of them would raise `hidden_old` and shrink the visible population."""
        filtered = self.inbox(older_than_days=7)
        self.assertEqual(filtered["unanswered"]["hidden_old"], self.HIDDEN_7)
        self.assertEqual(len(filtered["unanswered"]["items"]) + filtered["unanswered"]["more"], self.VISIBLE_7)
        # a one-day read also hides the equality row, so 25 rows are hidden and one fewer is visible
        one_day = self.inbox(older_than_days=1)
        self.assertEqual(one_day["unanswered"]["hidden_old"], self.HIDDEN_7 + 1)
        self.assertEqual(len(one_day["unanswered"]["items"]) + one_day["unanswered"]["more"],
                         self.VISIBLE_7 - 1)


class InboxBoundaryFixture(InboxReadMixin, InboxFixture):
    """Task 3 (R3, AC4): a population small enough that every boundary row stays inside the 20-row head."""

    def setUp(self):
        super().setUp()
        for msg_id, created, updated, deadline in (
                ("edge", INBOX_NOW - 7 * DAY, INBOX_NOW - 7 * DAY, None),   # exactly at a 7-day cut-off
                ("future", INBOX_NOW - 900, INBOX_NOW + DAY, INBOX_NOW - 100),  # a future timestamp
                ("nullseen", INBOX_NOW - 9 * DAY, None, INBOX_NOW - 100),   # expired, no timestamp at all
                ("old", INBOX_NOW - 9 * DAY, INBOX_NOW - 9 * DAY, None)):   # the only age-hidden row
            self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                              " updated_at, deadline_at, expects_reply) VALUES(?,?,'cb','snd',?,'sent',?,?,?,1)",
                              (msg_id, "rcv", f"body {msg_id}", created, updated, deadline))


class TestInboxAgeBoundary(InboxBoundaryFixture):
    def test_r31_null_equal_and_future_times_stay_visible(self):
        out = self.inbox(older_than_days=7)
        self.assertEqual(registry.check(registry.get("inbox").output, out), [])
        items = {i["msg_id"]: i for i in out["unanswered"]["items"]}
        self.assertEqual(items["edge"]["updated_at"], INBOX_NOW - 7 * DAY)  # equality stays visible
        self.assertGreater(items["future"]["updated_at"], INBOX_NOW)        # a future stamp is never old
        self.assertIsNone(items["nullseen"]["updated_at"])                  # a null stamp is never age-hidden
        self.assertNotIn("old", items)
        self.assertEqual(out["unanswered"]["hidden_old"], 1)
        self.assertEqual(out["unanswered"]["more"], 0)

    def test_r31_omitted_and_one_day_reads_keep_the_same_three_rows(self):
        omitted = self.inbox()
        self.assertEqual(omitted["unanswered"]["hidden_old"], 0)
        self.assertIn("old", [i["msg_id"] for i in omitted["unanswered"]["items"]])
        one_day = self.inbox(older_than_days=1)
        items = {i["msg_id"]: i for i in one_day["unanswered"]["items"]}
        self.assertEqual(set(items) & {"edge", "future", "nullseen"}, {"future", "nullseen"})
        self.assertEqual(one_day["unanswered"]["hidden_old"], 2)  # old and the seven-day-old equality row


class InboxPartyFixture(InboxReadMixin, InboxFixture):
    """Task 3 (R3, AC4): one displayed party per kind, computed on the already displayed string.

    Seats come from a seeded custom installation seat, an alias, the shipped `CANONICAL_SEATS` list, and a
    project suffix; sessions from the three default-name prefixes; everything else is unknown and stays null.
    The party columns are written directly, so the display rule is the only thing left to decide."""

    ROWS = [  # (msg_id, sender, recipient)
        ("k-seat-prefixed", "claude-helper@p", "rcv"),   # an installation seat whose id starts with `claude-`
        ("k-seat-shipped", "code-writer@p", "rcv"),
        ("k-seat-custom", "review-note@p", "rcv"),
        ("k-seat-alias", "dev@p", "rcv"),
        ("k-seat-cross", "code-writer@qq", "rcv"),
        ("k-session-claude", "claude-abcd1234", "rcv"),
        ("k-session-codex", "codex-0123456789ab", "rcv"),
        ("k-session-pi", "pi-01234567", "rcv"),
        ("k-unknown", "custom-harness-row", "rcv"),
        ("k-plain-handle", "rcv", "snd"),
        ("k-recipient-seat", "snd", "code-writer@pb"),
        ("k-recipient-session", "snd", "pi-01234567"),
    ]

    def setUp(self):
        super().setUp()
        seed_config(self.conn, '[seats.review-note]\nnickname = "Review Note"\nposition = "Reviewer"\n\n'
                               '[seats.claude-helper]\nnickname = "Helper"\nposition = "Helper"\n')
        self.conn.execute("UPDATE sessions SET name='claude-abcd1234' WHERE name='lone'")
        for msg_id, sender, recipient in self.ROWS:
            self.conn.execute("INSERT INTO messages(msg_id, recipient, conv_id, sender, body, status, created_at,"
                              " updated_at, expects_reply) VALUES(?,?,'cb',?,?,'sent',?,?,1)",
                              (msg_id, recipient, sender, f"body {msg_id}", INBOX_NOW - 5000, INBOX_NOW - 5000))


class TestInboxPartyKinds(InboxPartyFixture):
    def test_r31_party_kind_values(self):
        # the `k-seat-alias` row pins display canonicalization only: through the operation `_display_parties` has
        # already rewritten the stored alias, so the canonical step itself is owned by `tests/test_views.py`
        # `test_r31_party_kind_is_a_pure_function_of_the_displayed_party`
        out = self.inbox()
        self.assertEqual(registry.check(registry.get("inbox").output, out), [])
        items = {i["msg_id"]: i for i in out["unanswered"]["items"]}
        expect = {
            "k-seat-prefixed": ("seat", None),   # the seat test runs before the session-prefix test
            "k-seat-shipped": ("seat", None),
            "k-seat-custom": ("seat", None),
            "k-seat-alias": ("seat", None),
            "k-seat-cross": ("seat", None),
            "k-session-claude": ("session", None),
            "k-session-codex": ("session", None),
            "k-session-pi": ("session", None),
            "k-unknown": (None, None),
            "k-plain-handle": (None, None),
            "k-recipient-seat": (None, "seat"),
            "k-recipient-session": (None, "session"),
        }
        for msg_id, kinds in expect.items():
            with self.subTest(msg_id=msg_id):
                self.assertEqual((items[msg_id]["sender_kind"], items[msg_id]["recipient_kind"]), kinds)

    def test_r31_kinds_use_the_displayed_party(self):
        out = self.inbox()
        items = {i["msg_id"]: i for i in out["unanswered"]["items"]}
        # the installation view has no project to shorten against, so the displayed address keeps its suffix
        # and the kind still strips that final `@project` before the seat test
        self.assertEqual(items["k-seat-shipped"]["sender"], "code-writer@p")
        self.assertEqual(items["k-seat-shipped"]["sender_kind"], "seat")
        self.assertEqual(items["k-seat-cross"]["sender"], "code-writer@qq")
        self.assertEqual(items["k-seat-cross"]["sender_kind"], "seat")
        self.assertEqual(items["k-seat-alias"]["sender"], "code-writer@p")  # canonical, then a seat
        self.assertEqual(items["k-recipient-seat"]["recipient"], "code-writer@pb")

    def test_r31_block_recipient_kind_is_null_and_no_requester_kind_exists(self):
        out = self.inbox()
        blocks = [i for i in out["open_verdicts"]["items"] if i["kind"] == "block"]
        self.assertEqual(len(blocks), 1)
        self.assertIsNone(blocks[0]["recipient_kind"])  # a block has no recipient field at all
        for item in out["open_verdicts"]["items"] + out["unanswered"]["items"]:
            with self.subTest(item=item["msg_id"]):
                self.assertNotIn("requester_kind", item)
        self.assertEqual(set(blocks[0]), BLOCK_KEYS)
        pending = [i for i in out["open_verdicts"]["items"] if i["kind"] == "pending"][0]
        self.assertEqual(set(pending), PENDING_KEYS)
        for item in out["unanswered"]["items"]:
            self.assertEqual(set(item), UNANSWERED_KEYS)

    def test_r31_party_kind_helper_maps_null_and_unknown_to_null(self):
        seats = config.effective(self.conn, None)["seats"]
        for party in (None, "", "custom-harness-row", "code-writer-x", "not-a-seat@pb"):
            with self.subTest(party=party):
                self.assertIsNone(views.party_kind(seats, party))
        self.assertEqual(views.party_kind(seats, "code-writer@anything"), "seat")
        self.assertEqual(views.party_kind(seats, "claude-abcd1234"), "session")

    def test_r31_nullable_enum_is_pinned_in_both_schemas(self):
        inbox = registry.get("inbox")
        verdict = inbox.output["properties"]["open_verdicts"]["properties"]["items"]["items"]
        unanswered = inbox.output["properties"]["unanswered"]["properties"]["items"]["items"]
        for item, name in ((verdict, "verdict"), (unanswered, "unanswered")):
            for field in ("sender_kind", "recipient_kind"):
                with self.subTest(item=name, field=field):
                    self.assertEqual(item["required"].count(field), 1)
                    prop = item["properties"][field]
                    self.assertEqual(sorted(map(repr, prop["enum"])), sorted(map(repr, KIND_ENUM)))
                    self.assertEqual(prop["type"], ["string", "null"])
                    self.assertEqual(set(prop), {"type", "enum"})
            self.assertNotIn("requester_kind", item["properties"])
            self.assertIs(item["additionalProperties"], False)
        self.assertEqual(inbox.input["properties"], {"older_than_days": {"type": "integer"}})


# ---------------------------------------------------------------------------------------------------------
# Task 4: the configured actor list beside unchanged competence evidence (spec R4; AC5)
# ---------------------------------------------------------------------------------------------------------
ACTOR_KEYS = {"id", "name", "model"}


class CompetenceActorFixture(HttpBase, HttpMixin):
    """Task 4 (R4, AC5): three recorded actors — `opus` is configured with a model, `ghost` has an event but
    is not configured, `nomodel` has an event and a configured body without a model — plus a seeded user-layer
    actor whose persona must never reach the body. The events are the same four as `TestCompetenceOperation`."""

    def setUp(self):
        super().setUp()
        for n, (actor, kind, model, result) in enumerate((
                ("opus", "declare", "m1", None),
                ("opus", "calibration", "m1", "pass"),
                ("ghost", "calibration", "gm", "pass"),
                ("nomodel", "calibration", "ev-model", "pass"))):
            _competence.insert_event(self.conn, _competence.new_event(
                machine="m", at=1000.0 + n, kind=kind, actor=actor, model=model, stack="py", tier="mid",
                source="decision", result=result, by="user"))
        self.conn.commit()
        seed_config(self.conn, '[actors.leaky-picker]\nname="Leaky Picker"\nmodel="vendor/model-9"\n'
                               'persona="SECRETPERSONA0001"\n')

    def call(self, **args):
        return registry.call("competence", self.conn, READER, args)

    def configured_ids(self):
        return list(config.effective(self.conn, None)["actors"])

    def body(self, **args):
        with mock.patch.object(_ops_records.time, "time", return_value=AGE_NOW):
            return self.call(**args)


class TestCompetenceActors(CompetenceActorFixture):
    def test_r31_competence_actors(self):
        """The exact configured list: one entry per effective actor id, in configuration order, three keys."""
        body = self.body()
        self.assertEqual(registry.check(registry.get("competence").output, body), [])
        self.assertEqual(set(body), {"now", "rows", "actors", "sync"})
        self.assertEqual([a["id"] for a in body["actors"]], self.configured_ids())
        for entry in body["actors"]:
            with self.subTest(entry=entry["id"]):
                self.assertEqual(set(entry), ACTOR_KEYS)
        by_id = {a["id"]: a for a in body["actors"]}
        self.assertEqual(by_id["opus"], {"id": "opus", "name": "Opus", "model": "claude-opus-5-5"})
        self.assertEqual(by_id["leaky-picker"], {"id": "leaky-picker", "name": "Leaky Picker",
                                                "model": "vendor/model-9"})
        # a seeded user actor follows the shipped defaults in configuration order
        self.assertEqual(body["actors"][-1]["id"], "leaky-picker")
        self.assertEqual(len(body["actors"]), len(self.configured_ids()))
        # `ghost` and `nomodel` produce evidence rows without being configured here
        self.assertNotIn("ghost", by_id)
        self.assertEqual({r["actor"] for r in body["rows"]}, {"opus", "ghost", "nomodel"})

    def test_r31_actors_order_and_name_model_fallbacks(self):
        """Missing/empty name falls back to the actor id and a missing model to null, never an error."""
        actors = {"no-name": {"model": "vendor/m1"}, "empty-name": {"name": "", "model": None},
                  "no-body": None, "opus": {"name": "Opus"}}
        with mock.patch.object(_ops_records.config, "effective", return_value={"actors": actors}):
            body = _registry.call("competence", self.conn, None, {})
        self.assertEqual([a["id"] for a in body["actors"]], list(actors))
        self.assertEqual(body["actors"], [
            {"id": "no-name", "name": "no-name", "model": "vendor/m1"},
            {"id": "empty-name", "name": "empty-name", "model": None},
            {"id": "no-body", "name": "no-body", "model": None},
            {"id": "opus", "name": "Opus", "model": None}])
        self.assertEqual(_registry.check(_registry.get("competence").output, body), [])
        # the same snapshot feeds the existing model map: the evidence row keeps the latest event's model
        self.assertEqual({r["actor"]: r["model"] for r in body["rows"]},
                         {"opus": "m1", "ghost": "gm", "nomodel": "ev-model"})

    def test_r31_actor_filter_filters_rows_only(self):
        full = self.body()
        # the expected model map comes from the configuration, not from the body under test
        models = {actor_id: (body or {}).get("model")
                  for actor_id, body in config.effective(self.conn, None)["actors"].items()}
        for actor in ("opus", "ghost", "nomodel"):
            with self.subTest(actor=actor):
                filtered = self.body(actor=actor)
                self.assertEqual([r["actor"] for r in filtered["rows"]], [actor])
                self.assertEqual(filtered["rows"],
                                 _competence.show_report(_competence.read_events(self.conn), models,
                                                         filtered["now"], actor=actor))
                self.assertEqual(filtered["actors"], full["actors"])  # the full list survives the filter
                self.assertEqual(_registry.check(_registry.get("competence").output, filtered), [])

    def test_r31_unconfigured_actor_event_and_unknown_actor_error_are_unchanged(self):
        body = self.body(actor="ghost")  # has an event, is not configured: allowed, rows only
        self.assertEqual([r["actor"] for r in body["rows"]], ["ghost"])
        self.assertNotIn("ghost", [a["id"] for a in body["actors"]])
        code, raw, error = self.http("/v1/competence", data={"actor": "nobody"})
        self.assertEqual(code, 400)
        self.assertIn("nobody", error["error"])
        self.assertEqual(self.http("/v1/competence", data={})[0], 200)

    def test_r31_no_events_and_the_old_ledger_keep_the_actor_list(self):
        # a second, migrated sibling ledger with the same configuration and no recorded event at all
        fresh = anjir.connect(os.path.join(self.tmp.name, "fresh.db"))
        self.addCleanup(fresh.close)
        seed_config(fresh, '[actors.leaky-picker]\nname="Leaky Picker"\nmodel="vendor/model-9"\n')
        empty = registry.call("competence", fresh, READER, {})
        self.assertEqual(empty["rows"], [])
        self.assertEqual([a["id"] for a in empty["actors"]], self.configured_ids())
        self.assertEqual(registry.check(registry.get("competence").output, empty), [])
        self.conn.execute("DROP TABLE competence_events")
        self.conn.commit()
        code, raw, old = self.http("/v1/competence", data={})
        self.assertEqual(code, 200, raw)
        self.assertEqual((old["rows"], [a["id"] for a in old["actors"]]), ([], self.configured_ids()))

    def test_r31_one_config_snapshot_serves_models_and_actors(self):
        real, seen = config.effective, []

        def counting(conn, project_id, *args, **kwargs):
            seen.append((project_id, args, kwargs))
            return real(conn, project_id, *args, **kwargs)

        with mock.patch.object(_ops_records.config, "effective", side_effect=counting):
            body = self.call()
        self.assertEqual(seen, [(None, (), {})])
        models = {a["id"]: a["model"] for a in body["actors"]}
        self.assertEqual(body["rows"], _competence.show_report(_competence.read_events(self.conn), models,
                                                               body["now"]))

    def test_r31_no_raw_config_field_reaches_the_body(self):
        code, raw, body = self.http("/v1/competence", data={})
        self.assertEqual(code, 200, raw)
        for marker in ("SECRETPERSONA0001", "persona", "sources", "selection", "hash", "ignored",
                       "roster_error", "diagnostics", "retained", "seats"):
            with self.subTest(marker=marker):
                self.assertNotIn(marker, raw)
        for entry in body["actors"]:
            self.assertEqual(set(entry), ACTOR_KEYS)

    def test_r31_schema_pins_the_closed_actor_item(self):
        output = registry.get("competence").output
        self.assertEqual(output["required"], ["now", "rows", "actors", "sync"])
        self.assertIs(output["additionalProperties"], False)
        schema = output["properties"]["actors"]
        self.assertEqual(schema["type"], "array")
        item = schema["items"]
        self.assertEqual(item["required"], ["id", "name", "model"])
        self.assertIs(item["additionalProperties"], False)
        self.assertEqual(item["properties"], {"id": {"type": "string"}, "name": {"type": "string"},
                                             "model": {"type": ["string", "null"]}})
        self.assertEqual(set(output["properties"]), {"now", "rows", "actors", "sync"})
        # the evidence rows keep their exact eleven fields
        cell = output["properties"]["rows"]["items"]
        self.assertEqual(set(cell["properties"]), {"actor", "stack", "tier", "model", "status", "score",
                                                   "events", "neutral", "age_days", "declared", "ceiling"})
        self.assertNotIn("actors", cell["properties"])

    def test_r31_all_three_reads_keep_the_read_token_write_and_pi_boundaries(self):
        from anjirlib.cli import operation
        for name in ("status", "inbox", "competence"):
            with self.subTest(op=name):
                self.assertEqual(_registry.get(name).kind, "read")
                self.assertEqual(_registry.get(name).principals, ("any",))
                self.assertEqual(self.req(f"/v1/{name}", {}, token=None)[0], 401)
        # re-asserts the existing reader-token write refusal, which the changed read operations do not affect
        self.assertEqual(self.http("/v1/send", data={"conv": "ca", "recipients": ["rcv"], "text": "x"})[0], 403)
        self.assertEqual(operation.ALLOWED_READS, ("health", "roster", "sessions", "whoami", "handoffs_list"))
        self.assertEqual(operation.ALLOWED_WRITES,
                         ("wrap", "claim", "handover_offer", "handover_accept", "handover_cancel"))
