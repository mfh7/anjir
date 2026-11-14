"""anjir tests: TestAdapters, TestCodexSawInTurn, TestDeliveryParsers, TestDeliveryState, TestPermissionMode
(FT; F4 moves direct adapter coverage onto anjirlib.core.adapters)."""
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
from anjirlib.core import adapters
import ast
import tempfile

class TestAdapters(Base):
    def setUp(self):
        super().setUp()
        os.environ["CLAUDE_HOME"] = os.path.join(self.tmp.name, "claude")
        os.environ["CODEX_HOME"] = os.path.join(self.tmp.name, "codex")

    def write(self, path, objs):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w") as f:
            f.write("\n".join(json.dumps(o) for o in objs) + "\n")

    def test_claude_model_from_transcript(self):
        self.write(os.path.join(os.environ["CLAUDE_HOME"], "projects", "-x", "sid1.jsonl"),
                   [{"type": "assistant", "message": {"model": "claude-sonnet-5"}},
                    {"type": "assistant", "message": {"model": "<synthetic>"}},
                    {"type": "assistant", "message": {"model": "claude-opus-5"}},
                    {"type": "user", "message": {}}])
        self.assertEqual(adapters.Claude.current_model({"native_id": "sid1"}), "claude-opus-5")
        self.assertIsNone(adapters.Claude.current_model({"native_id": "none"}))

    def test_codex_model_and_turn_start(self):
        tid = "01a0c6d4-dd40-7472-85b5-d6294e240f66"
        self.write(os.path.join(os.environ["CODEX_HOME"], "sessions", "2026", "09", "22", f"rollout-x-{tid}.jsonl"),
                   [{"timestamp": "2026-09-22T02:09:20.000Z", "type": "event_msg",
                     "payload": {"type": "task_started", "turn_id": "t1"}},
                    {"type": "turn_context", "payload": {"model": "gpt-5.6-terra", "turn_id": "t1"}}])
        self.assertEqual(adapters.Codex.current_model({"native_id": tid}), "gpt-5.6-terra")
        started = adapters.Codex.turn_started_at(tid, "t1")
        self.assertAlmostEqual(started, datetime.fromisoformat("2026-09-22T02:09:20+00:00").timestamp())
        self.assertIsNone(adapters.Codex.turn_started_at(tid, "t2"))

    def test_claude_mid_turn_from_transcript(self):  # spec §5, Fable N-2; format checked 2026-09-23
        p = os.path.join(os.environ["CLAUDE_HOME"], "projects", "-x", "sid2.jsonl")
        self.write(p, [{"type": "assistant", "message": {"model": "m", "stop_reason": "tool_use", "content": []}},
                       {"type": "user", "message": {"content": [{"type": "tool_result"}]}}])
        self.assertTrue(adapters.Claude.is_mid_turn({"native_id": "sid2"}))
        self.write(p, [{"type": "user", "message": {"content": "hi"}},
                       {"type": "assistant", "message": {"model": "m", "stop_reason": "end_turn", "content": []}},
                       {"type": "system", "subtype": "x"}])
        self.assertFalse(adapters.Claude.is_mid_turn({"native_id": "sid2"}))
        self.assertIsNone(adapters.Claude.is_mid_turn({"native_id": "missing"}))

    def test_codex_mid_turn_from_rollout(self):
        tid = "01a0c6d4-0000-7000-8000-000000000001"
        p = os.path.join(os.environ["CODEX_HOME"], "sessions", "2026", "09", "23", f"rollout-x-{tid}.jsonl")
        ev = lambda t: {"type": "event_msg", "payload": {"type": t}}
        self.write(p, [ev("task_started"), ev("task_complete"), ev("task_started")])
        self.assertTrue(adapters.Codex.is_mid_turn({"native_id": tid}))
        self.write(p, [ev("task_started"), ev("turn_aborted")])
        self.assertFalse(adapters.Codex.is_mid_turn({"native_id": tid}))

    def test_mid_turn_is_false_when_transcript_is_old(self):  # review I2
        p = os.path.join(os.environ["CLAUDE_HOME"], "projects", "-x", "sid3.jsonl")
        self.write(p, [{"type": "user", "message": {"content": [{"type": "tool_result"}]}}])
        old = time.time() - adapters.STALE_AFTER - 5
        os.utime(p, (old, old))
        self.assertFalse(adapters.Claude.is_mid_turn({"native_id": "sid3"}))
        tid = "01a0c6d4-0000-7000-8000-000000000003"
        r = os.path.join(os.environ["CODEX_HOME"], "sessions", "2026", "09", "24", f"rollout-x-{tid}.jsonl")
        self.write(r, [{"type": "event_msg", "payload": {"type": "task_started"}}])
        os.utime(r, (old, old))
        self.assertFalse(adapters.Codex.is_mid_turn({"native_id": tid}))

    def test_claude_deliver_over_socket(self):
        # PX8 §14/AC14: an owned short fixture root (the run area inside a seat) instead of /tmp; a bind
        # failure is a test failure, never a platform exemption, and cleanup removes this file only.
        path = fixture_socket(os.path.join(fixture_root(self, "adapters"), "deliver.sock"))
        srv = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        srv.bind(path)
        self.addCleanup(lambda: os.path.exists(path) and os.unlink(path))
        srv.listen(1)
        got = []
        t = threading.Thread(target=lambda: got.append(srv.accept()[0].recv(65536)))
        t.start()
        s = {"native_id": "x", "socket": path}
        self.assertTrue(adapters.Claude.is_alive(s))
        adapters.Claude.deliver(s, "hello")
        t.join(5)
        srv.close()
        os.unlink(path)
        self.assertEqual(json.loads(got[0]), {"type": "user", "message": {"role": "user", "content": "hello"}})
        self.assertFalse(adapters.Claude.is_alive(s))

    def test_codex_is_alive_lsof_timeout_is_anjir_error(self):  # I4: a hung lsof, not a silent "dead"
        tid = "01a0c6d4-dd40-7472-85b5-d6294e240f66"
        self.write(os.path.join(os.environ["CODEX_HOME"], "sessions", "2026", "09", "22", f"rollout-x-{tid}.jsonl"),
                   [{"timestamp": "2026-09-22T02:09:20.000Z", "type": "event_msg",
                     "payload": {"type": "task_started", "turn_id": "t1"}}])
        def boom(*a, **k):
            raise subprocess.TimeoutExpired(cmd="lsof", timeout=5)
        with mock.patch("anjirlib.core.adapters.subprocess.run", boom):
            with self.assertRaises(adapters.AnjirError) as cm:
                adapters.Codex.is_alive({"native_id": tid})
        self.assertIn("lsof timeout", str(cm.exception))

    def test_codex_deliver_timeout_is_anjir_error(self):
        def boom(*a, **k):
            raise subprocess.TimeoutExpired(a[0], k.get("timeout"))
        orig, adapters.subprocess.run = adapters.subprocess.run, boom
        try:
            with self.assertRaises(adapters.AnjirError):
                adapters.Codex.deliver({"native_id": "x", "socket": None}, "hi")
        finally:
            adapters.subprocess.run = orig


class TestCodexSawInTurn(Base):
    def setUp(self):
        super().setUp()
        self.thread = "01a0c6d4-dd40-7472-85b5-d6294e240f66"

    def rollout(self, records):
        d = os.path.join(os.environ["CODEX_HOME"], "sessions", "2026", "09", "25")
        os.makedirs(d, exist_ok=True)
        with open(os.path.join(d, f"rollout-2026-09-25T13-00-00-{self.thread}.jsonl"), "w") as f:
            for ts, typ, text in records:
                f.write(json.dumps({"timestamp": ts, "type": "response_item",
                                    "payload": {"type": typ, "output": [{"type": "input_text", "text": text}]}}) + "\n")

    def test_saw_in_turn_reads_tool_outputs_after_the_turn_start(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        body = "shared body text"
        self.rollout([("2026-09-25T05:59:00.000Z", "custom_tool_call_output", "old m-aaaaaaaaaaaa"),
                      ("2026-09-25T06:04:07.617Z", "custom_tool_call_output", "inbox m-bbbbbbbbbbbb from=pm"),
                      ("2026-09-25T06:05:00.000Z", "function_call_output", "log m-cccccccccccc"),
                      ("2026-09-25T06:06:00.000Z", "custom_tool_call_output", body)])
        self.assertTrue(adapters.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb", body))
        self.assertTrue(adapters.Codex.saw_in_turn(self.thread, since, "m-cccccccccccc", body))
        self.assertFalse(adapters.Codex.saw_in_turn(self.thread, since, "m-aaaaaaaaaaaa", body))  # id before the turn

    def test_saw_in_turn_needs_the_exact_id(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        self.rollout([("2026-09-25T06:04:07.617Z", "custom_tool_call_output", "m-bbbbbbbbbbbbX full body text")])
        self.assertFalse(adapters.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb", "full body text"))

    def test_saw_in_turn_skips_a_bad_line_and_needs_a_clean_left_edge(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        self.rollout([("2026-09-25T06:04:07.617Z", "custom_tool_call_output", "xm-bbbbbbbbbbbb full body text")])
        self.assertFalse(adapters.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb", "full body text"))
        path = adapters.Codex.rollout(self.thread)
        with open(path, "a") as f:
            f.write('{"broken m-bbbbbbbbbbbb\n')
            f.write(json.dumps({"timestamp": "2026-09-25T06:05:00.000Z", "type": "response_item",
                                "payload": {"type": "function_call_output", "output": "see m-bbbbbbbbbbbb"}}) + "\n")
        self.assertTrue(adapters.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb", "full body text"))

    def test_saw_in_turn_ignores_assistant_text_and_missing_rollouts(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        self.rollout([("2026-09-25T06:04:07.617Z", "message", "m-bbbbbbbbbbbb full body text")])
        self.assertFalse(adapters.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb", "full body text"))
        self.assertFalse(adapters.Codex.saw_in_turn("no-such-thread", since, "m-bbbbbbbbbbbb", "full body text"))

    def test_saw_in_turn_needs_id_and_body_but_they_may_be_in_different_outputs(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        self.rollout([("2026-09-25T06:04:07.617Z", "custom_tool_call_output", "inbox m-bbbbbbbbbbbb from=pm"),
                      ("2026-09-25T06:05:00.000Z", "function_call_output", "full body text here")])
        self.assertTrue(adapters.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb", "full body text here"))

    def test_saw_in_turn_false_when_only_a_120_char_body_prefix_is_seen(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        full = "y" * 200
        self.rollout([("2026-09-25T06:04:07.617Z", "custom_tool_call_output",
                      f"inbox m-bbbbbbbbbbbb from=pm body={full[:120]}")])
        self.assertFalse(adapters.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb", full))

    def test_saw_in_turn_false_when_body_seen_but_id_absent(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        self.rollout([("2026-09-25T06:04:07.617Z", "custom_tool_call_output", "full body text here")])
        self.assertFalse(adapters.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb", "full body text here"))

    def test_saw_in_turn_true_when_id_follows_a_real_newline_in_the_output(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        self.rollout([("2026-09-25T06:04:07.617Z", "custom_tool_call_output",
                      "some preceding line\nm-bbbbbbbbbbbb full body text")])
        self.assertTrue(adapters.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb", "full body text"))

    def test_saw_in_turn_survives_invalid_utf8_in_a_line(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        self.rollout([("2026-09-25T06:04:07.617Z", "custom_tool_call_output", "m-bbbbbbbbbbbb full body text")])
        with open(adapters.Codex.rollout(self.thread), "ab") as f:
            f.write(b"\xff\xfe garbage not json\n")
        self.assertTrue(adapters.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb", "full body text"))

    def test_saw_in_turn_empty_body_is_always_false(self):
        since = datetime.fromisoformat("2026-09-25T06:00:00+00:00").timestamp()
        self.rollout([("2026-09-25T06:04:07.617Z", "custom_tool_call_output", "m-bbbbbbbbbbbb")])
        self.assertFalse(adapters.Codex.saw_in_turn(self.thread, since, "m-bbbbbbbbbbbb", ""))


class TestDeliveryParsers(Base):
    H = "[anjir conv=c1 msg_id=m-1 "

    def test_claude_states(self):
        st = adapters.claude_delivery_state
        self.assertIsNone(st([], self.H))
        self.assertEqual(st([c_enqueue(self.H)], self.H), "queued")
        self.assertEqual(st([c_enqueue(self.H), C_DEQUEUE, c_user(self.H)], self.H), "busy")
        self.assertEqual(st([c_enqueue(self.H), C_DEQUEUE, c_user(self.H), C_END], self.H), "seen")

    def test_claude_end_turn_of_an_earlier_turn_does_not_count(self):  # spec §4, Fable N-2
        objs = [c_enqueue(self.H), C_END, C_DEQUEUE, c_user(self.H)]
        self.assertEqual(adapters.claude_delivery_state(objs, self.H), "busy")

    def test_claude_ignores_non_delivery_lines(self):  # spec §4 rev 3
        tool_use = {"type": "assistant", "message": {"stop_reason": "tool_use", "content": [
            {"type": "tool_use", "input": {"command": "anjir send --reply-to m-1 " + self.H}}]}}
        tool_result = {"type": "user", "message": {"role": "user", "content": [
            {"type": "tool_result", "content": self.H}]}}
        other = {"type": "user", "message": {"role": "user",
                                             "content": CLAUDE_PREFIX + "[anjir conv=c1 msg_id=m-2 reply_to=m-1]"}}
        self.assertIsNone(adapters.claude_delivery_state([tool_use, tool_result, other, C_END], self.H))

    def test_codex_states(self):
        st = adapters.codex_delivery_state
        self.assertEqual(st([x_user(self.H)], self.H), "busy")
        self.assertEqual(st([x_user(self.H), X_DONE], self.H), "seen")

    def test_codex_ignores_events_and_task_complete_payload(self):  # spec §4 rev 3 (Terra's rollout)
        item = {"type": "event_msg", "payload": {"type": "item_completed", "item": {"text": self.H}}}
        done = {"type": "event_msg", "payload": {"type": "task_complete",
                                                 "last_agent_message": "[reply_to=m-1] " + self.H}}
        self.assertIsNone(adapters.codex_delivery_state([item, done], self.H))


class TestDeliveryState(Base):
    H = "[anjir conv=c1 msg_id=m-1 "

    def setup_msg(self, offset):
        logdir = os.path.join(self.tmp.name, "logs"); os.makedirs(logdir)
        ad = FakeLog(logdir)
        ads = {"claude": ad, "codex": ad}
        anjir.upsert_session(self.conn, "fab", "claude", "fid", None, "/w", None, "t", adapters=ads)
        anjir.open_conversation(self.conn, "c1", None)
        anjir._put_message(self.conn, "m-1", "fab", "c1", "cc", "q", None, None, None, "sent", 1)
        self.conn.execute("UPDATE messages SET recipient_log_offset=? WHERE msg_id='m-1'", (offset,))
        return ads, os.path.join(logdir, "fid.jsonl")

    def test_delivery_state_reads_from_offset(self):
        ads, path = self.setup_msg(0)
        with open(path, "w") as f:
            f.write(jl(c_enqueue(self.H), C_DEQUEUE, c_user(self.H), C_END))
        m = self.conn.execute("SELECT * FROM messages WHERE msg_id='m-1'").fetchone()
        self.assertEqual(anjir.delivery_state(self.conn, m, ads), "seen")
        self.conn.execute("UPDATE messages SET recipient_log_offset=? WHERE msg_id='m-1'", (os.path.getsize(path),))
        m = self.conn.execute("SELECT * FROM messages WHERE msg_id='m-1'").fetchone()
        self.assertIsNone(anjir.delivery_state(self.conn, m, ads))  # nothing after the offset yet

    def test_offset_beyond_size_scans_from_zero(self):  # review focus 3
        ads, path = self.setup_msg(10 ** 6)
        with open(path, "w") as f:
            f.write(jl(c_enqueue(self.H)))
        m = self.conn.execute("SELECT * FROM messages WHERE msg_id='m-1'").fetchone()
        self.assertEqual(anjir.delivery_state(self.conn, m, ads), "queued")

    def test_no_offset_or_no_log_path_means_unknown(self):
        ads, path = self.setup_msg(None)
        m = self.conn.execute("SELECT * FROM messages WHERE msg_id='m-1'").fetchone()
        self.assertIsNone(anjir.delivery_state(self.conn, m, ads))
        self.assertIsNone(anjir.delivery_state(self.conn, m, {"claude": Fake(), "codex": Fake()}))


class TestPermissionMode(Base):
    def transcript(self, sid, *objs):
        d = os.path.join(os.environ["CLAUDE_HOME"], "projects", "p")
        os.makedirs(d, exist_ok=True)
        with open(os.path.join(d, f"{sid}.jsonl"), "w") as f:
            f.write("".join(json.dumps(o) + "\n" for o in objs))

    def test_last_user_record_with_the_field_wins(self):
        self.transcript("s1", {"type": "user", "permissionMode": "plan"}, {"type": "assistant", "message": {}},
                        {"type": "user", "permissionMode": "auto"}, {"type": "user", "message": {"content": []}})
        self.assertEqual(adapters.Claude.permission_mode({"native_id": "s1"}), "auto")

    def test_no_field_or_no_transcript_is_none(self):
        self.transcript("s2", {"type": "user", "message": {"content": "hi"}}, {"type": "assistant", "message": {}})
        self.assertIsNone(adapters.Claude.permission_mode({"native_id": "s2"}))
        self.assertIsNone(adapters.Claude.permission_mode({"native_id": "missing"}))


class TestF4Extraction(Base):
    """F4 structural proof: facade identity, no duplicate definition, and adapters' import boundary."""

    MOVED = ("STALE_AFTER", "_home", "_newest", "_scan_back", "_read_from", "claude_delivery_state",
             "codex_delivery_state", "DELIVERY_PARSERS", "Claude", "_decode_output_text", "Codex", "_log_size",
             "_socket_accepts", "_alive_cached", "ADAPTERS", "pi_delivery_state", "Pi", "PiUnknownLiveness")

    def _tree(self, path):
        with open(path, encoding="utf-8") as f:
            return ast.parse(f.read(), filename=path)

    def _definitions(self, node):
        """Every definition name reachable in NODE's statement lists, recursively (guarded bodies included)."""
        found = set()

        def walk(stmts):
            for st in stmts:
                if isinstance(st, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                    found.add(st.name)
                elif isinstance(st, ast.Assign):
                    for t in st.targets:
                        if isinstance(t, ast.Name):
                            found.add(t.id)
                elif isinstance(st, ast.AnnAssign) and isinstance(st.target, ast.Name):
                    found.add(st.target.id)
                for field, value in ast.iter_fields(st):
                    if field in ("body", "orelse", "finalbody"):
                        if isinstance(value, list):
                            walk(value)
                    elif field == "handlers":
                        for h in value:
                            walk(h.body)

        walk(node.body)
        return found

    def test_f4_facade_reexports_are_identical(self):
        for name in self.MOVED:
            with self.subTest(name=name):
                self.assertIs(getattr(anjir, name), getattr(adapters, name))

    def test_f4_move_has_no_facade_definition_or_backedge(self):
        root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        facade = self._definitions(self._tree(os.path.join(root, "anjir.py")))
        duplicated = sorted(set(self.MOVED) & facade)
        self.assertEqual(duplicated, [], f"moved names still defined in anjir.py: {duplicated}")

        adapter_tree = self._tree(os.path.join(root, "anjirlib", "core", "adapters.py"))
        for node in ast.walk(adapter_tree):
            if isinstance(node, ast.Import):
                for alias in node.names:
                    self.assertIn(alias.name.split(".")[0], sys.stdlib_module_names, alias.name)
            elif isinstance(node, ast.ImportFrom):
                if node.level:
                    self.fail(f"relative import in adapters.py: level {node.level} module {node.module}")
                if node.module == "anjirlib.core.errors":
                    self.assertEqual([a.name for a in node.names], ["AnjirError"])
                    continue
                if node.module == "anjirlib.core" and [a.name for a in node.names] == ["paths"]:
                    # SO2a R1/AC5: the one sanctioned pure path-service dependency (exact import form).
                    continue
                self.assertIn(node.module.split(".")[0], sys.stdlib_module_names, node.module)

    def test_codex_deliver_uses_adapter_subprocess_collaborator(self):
        fake = mock.Mock(return_value=mock.Mock(returncode=0, stdout="Queued message\n", stderr=""))
        with mock.patch("anjirlib.core.adapters.subprocess.run", fake):
            adapters.Codex.deliver({"native_id": "THREAD", "socket": None}, "TEXT")
        fake.assert_called_once_with(["codex", "queue", "--thread", "THREAD", "--message", "TEXT"],
                                     stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=10)


if __name__ == "__main__":
    unittest.main()
