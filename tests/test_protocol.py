"""anjir tests: TestHops, TestHopBudget, TestProtocolReplies, TestOpenBlocks, TestVerdictParse (FT)."""
import ast
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
import anjirlib.core.protocol as protocol

# F5 §2.1: the exact extraction move inventory, in facade-import order.
MOVED_NAMES = (
    "HOP_UNIT", "HOP_CEILING", "HARNESS_ENV_MARKERS", "STALE_RESERVED", "COUNTED",
    "by_user_allowed", "open_conversation", "get_conv", "_put_message", "mark_stale_reserved",
    "_participants", "reserve", "finish", "extend", "_check_scope", "claim_replies",
    "_block_cleared", "open_blocks", "adopt", "gate",  # F6: adoption/gate rules join protocol
)

class TestHops(Base):
    def setUp(self):
        super().setUp()
        protocol.open_conversation(self.conn, "c1", "p1", max_hops=3)

    def res(self, mid, rcpt="b"):
        return protocol.reserve(self.conn, "c1", mid, "a", rcpt, "body", None, "m", None)

    def test_reserve_until_cap(self):
        self.assertEqual([self.res(f"m{i}")[0] for i in range(4)], ["reserved"] * 3 + ["capped"])
        row = self.conn.execute("SELECT status, body FROM messages WHERE msg_id='m3'").fetchone()
        self.assertEqual((row["status"], row["body"]), ("capped", "body"))
        self.assertEqual(protocol.get_conv(self.conn, "c1")["state"], "capped")

    def test_unknown_conversation(self):
        with self.assertRaises(anjir.AnjirError) as e:
            protocol.reserve(self.conn, "nope", "m", "a", "b", "x", None, None, None)
        self.assertEqual(e.exception.code, 2)

    def test_duplicate_and_unknown(self):
        self.res("m1")
        self.assertEqual(self.res("m1")[0], "unknown")  # reserved row found again: crash window
        self.res("m2")
        protocol.finish(self.conn, "c1", "m2", "b", True, None)
        self.assertEqual(self.res("m2")[0], "duplicate")

    def test_concurrent_reserve_never_exceeds_cap(self):
        results = []
        def worker(n):
            c = anjir.connect(self.db)
            for i in range(5):
                results.append(protocol.reserve(c, "c1", f"t{n}-{i}", "a", "b", "x", None, None, None)[0])
            c.close()
        threads = [threading.Thread(target=worker, args=(n,)) for n in range(4)]
        [t.start() for t in threads]
        [t.join() for t in threads]
        self.assertEqual(results.count("reserved"), 3)
        self.assertEqual(protocol.get_conv(self.conn, "c1")["hops_used"], 3)

    def test_stale_reserved_becomes_unknown(self):
        self.res("m1")
        self.conn.execute("UPDATE messages SET updated_at=? WHERE msg_id='m1'", (time.time() - 400,))
        protocol.mark_stale_reserved(self.conn)
        self.assertEqual(self.conn.execute("SELECT status FROM messages WHERE msg_id='m1'").fetchone()[0], "unknown")
        self.assertEqual(protocol.get_conv(self.conn, "c1")["hops_used"], 1)  # hop stays consumed

    def test_peer_extension_once(self):
        for i in range(3):
            self.res(f"m{i}")
        self.assertEqual(protocol.extend(self.conn, "c1", "blocking: x", isatty=False, env={}), 6)
        self.assertEqual(self.res("m9")[0], "reserved")
        with self.assertRaises(anjir.AnjirError) as e:
            protocol.extend(self.conn, "c1", "again", isatty=False, env={})
        self.assertEqual(e.exception.code, 5)

    def test_extend_requires_reason(self):
        with self.assertRaises(anjir.AnjirError) as e:
            protocol.extend(self.conn, "c1", "  ", isatty=False, env={})
        self.assertEqual(e.exception.code, 2)

    def test_by_user_needs_tty_and_no_harness_env(self):
        for isatty, env in [(False, {}), (True, {"CLAUDE_CODE_MESSAGING_SOCKET": "/x"})]:
            with self.assertRaises(anjir.AnjirError) as e:
                protocol.extend(self.conn, "c1", "user", by_user=True, isatty=isatty, env=env)
            self.assertEqual(e.exception.code, 4)
        kinds = [r[0] for r in self.conn.execute("SELECT kind FROM events")]
        self.assertEqual(kinds.count("extend_refused_not_tty"), 2)
        self.assertEqual(protocol.extend(self.conn, "c1", "user", by_user=True, isatty=True, env={}), 6)


class TestHopBudget(Base):
    def setUp(self):
        super().setUp()
        for name in ("a", "b", "c", "d", "e", "f", "g"):
            self.conn.execute("INSERT INTO sessions(name, harness, native_id) VALUES(?,?,?)", (name, "claude", name))

    def cap(self, conv="c1"):
        c = protocol.get_conv(self.conn, conv)
        return c["max_hops"] * c["batches_granted"]

    def test_auto_base_grows_with_participants(self):  # spec §4 rule 1
        protocol.open_conversation(self.conn, "c1", None)
        self.assertEqual(protocol.reserve(self.conn, "c1", "m1", "a", "b", "x", None, None, None)[2], 6)
        self.assertEqual(protocol.reserve(self.conn, "c1", "m2", "a", "c", "x", None, None, None)[2], 12)
        for i, r in enumerate(("d", "e", "f", "g")):
            protocol.reserve(self.conn, "c1", f"n{i}", "a", r, "x", None, None, None)
        self.assertEqual(self.cap(), 30)  # 7 participants: min(30, 6*6)

    def test_auto_base_never_shrinks_and_explicit_is_fixed(self):
        protocol.open_conversation(self.conn, "c1", None)
        protocol.reserve(self.conn, "c1", "m1", "a", "b", "x", None, None, None)
        protocol.reserve(self.conn, "c1", "m2", "a", "c", "x", None, None, None)
        protocol.reserve(self.conn, "c1", "m3", "a", "b", "x", None, None, None)
        self.assertEqual(self.cap(), 12)
        protocol.open_conversation(self.conn, "c2", None, max_hops=4)
        protocol.reserve(self.conn, "c2", "k1", "a", "b", "x", None, None, None)
        protocol.reserve(self.conn, "c2", "k2", "a", "c", "x", None, None, None)
        self.assertEqual(self.cap("c2"), 4)

    def test_extension_adds_a_batch_of_current_base(self):  # spec §4 rule 3
        protocol.open_conversation(self.conn, "c1", None)
        protocol.reserve(self.conn, "c1", "m1", "a", "b", "x", None, None, None)
        protocol.reserve(self.conn, "c1", "m2", "a", "c", "x", None, None, None)
        self.assertEqual(protocol.extend(self.conn, "c1", "more"), 24)

    def test_unregistered_and_failed_outbox_names_do_not_count(self):  # spec §4 terms, Fable N-1
        protocol.open_conversation(self.conn, "c1", None)
        protocol._put_message(self.conn, "u1", "typo-name", "c1", "a", "x", None, None, None, "sent", 1, 1)
        protocol._put_message(self.conn, "u2", "c", "c1", "a", "x", None, None, None, "outbox_failed", 1)
        self.assertEqual(protocol.reserve(self.conn, "c1", "m1", "a", "b", "x", None, None, None)[2], 6)
        self.assertEqual(protocol.reserve(self.conn, "c1", "m2", "a", "c", "x", None, None, None)[2], 12)

    def test_fanout_grows_before_the_first_recipient(self):  # review M3
        protocol.open_conversation(self.conn, "c1", None)
        caps = [protocol.reserve(self.conn, "c1", "m1", "a", r, "x", None, None, None, extra=["b", "c"])[2]
                for r in ("b", "c")]
        self.assertEqual(caps, [12, 12])

    def test_growth_reopens_a_capped_conversation(self):  # review M4
        protocol.open_conversation(self.conn, "c1", None)
        for i in range(7):
            protocol.reserve(self.conn, "c1", f"m{i}", "a", "b", "x", None, None, None)
        self.assertEqual(protocol.get_conv(self.conn, "c1")["state"], "capped")
        self.assertEqual(protocol.reserve(self.conn, "c1", "n", "a", "c", "x", None, None, None)[0], "reserved")
        self.assertEqual(protocol.get_conv(self.conn, "c1")["state"], "open")


class TestProtocolReplies(Base):
    def test_claim_replies(self):
        protocol.open_conversation(self.conn, "c1", "p")
        for mid, rcpt in [("m-a", "codex"), ("m-b", "other")]:
            protocol.reserve(self.conn, "c1", mid, "cc", rcpt, "q", None, None, None)
            protocol.finish(self.conn, "c1", mid, rcpt, True, None)
        valid, invalid = protocol.claim_replies(self.conn, ["m-a", "m-b", "m-x"], "codex", "m-r")
        self.assertEqual(valid, [{"msg_id": "m-a", "conv_id": "c1", "sender": "cc", "deadline_at": None}])
        self.assertEqual(invalid, ["m-b", "m-x"])
        self.assertEqual(protocol.claim_replies(self.conn, ["m-a"], "codex", "m-r2")[1], ["m-a"])  # already answered


class TestOpenBlocks(VBase):
    def blocks(self, requester="cc"):
        return [x["msg_id"] for x in protocol.open_blocks(self.conn, requester=requester)]

    def test_block_clears_only_on_ok_to_later_verdict_request(self):
        q, b = self.blocked()
        self.assertEqual(self.blocks(), [b])
        r = self.send("cc", "terra", "revision", reply_to=[b])
        self.mark(r, asks_verdict=1)
        ok = self.send("terra", "cc", "OK", reply_to=[r])
        self.mark(ok, verdict="ok")
        self.assertEqual(self.blocks(), [])

    def test_ok_to_later_plain_message_does_not_clear(self):  # spec §4, Terra rev 2 blocking
        q, b = self.blocked()
        d = self.send("cc", "terra", "is format X clear?", reply_to=[b])
        ok = self.send("terra", "cc", "OK", reply_to=[d])
        self.mark(ok, verdict="ok")
        self.assertEqual(self.blocks(), [b])

    def test_ok_to_earlier_request_does_not_clear(self):
        q1 = self.send("cc", "terra", "req 1")
        q2 = self.send("cc", "terra", "req 2")
        self.mark(q1, asks_verdict=1)
        self.mark(q2, asks_verdict=1)
        b = self.send("terra", "cc", "blocking: x", reply_to=[q1])
        self.mark(b, verdict="blocking")
        ok = self.send("terra", "cc", "OK", reply_to=[q2])
        self.mark(ok, verdict="ok")
        self.assertEqual(self.blocks(), [b])

    def test_waived_and_adopted(self):
        q, b = self.blocked()
        self.mark(b, verdict_waived=1)
        self.assertEqual(self.blocks(), [])
        self.mark(b, verdict_waived=0, verdict_adopted_by="fab")
        self.assertEqual(self.blocks("fab"), [b])
        self.assertEqual(self.blocks("cc"), [])

    def test_two_blocks_are_tracked_and_both_clear(self):
        q1, b1 = self.blocked()
        q2 = self.send("cc", "terra", "second")
        b2 = self.send("terra", "cc", "blocking: y", reply_to=[q2])
        self.mark(b2, verdict="blocking")
        self.assertEqual(self.blocks(), [b1, b2])
        r = self.send("cc", "terra", "revision for both")
        self.mark(r, asks_verdict=1)
        ok = self.send("terra", "cc", "OK", reply_to=[r])
        self.mark(ok, verdict="ok")
        self.assertEqual(self.blocks(), [])

    def test_cc_recipient_is_not_blocked(self):  # Fable plan N-8
        q = self.send("cc", "terra", "please review")
        b = self.send("terra", ["cc", "fab"], "blocking: fix x", reply_to=[q])
        self.mark(b, verdict="blocking")
        self.assertEqual((self.blocks("cc"), self.blocks("fab")), ([b], []))


class TestVerdictParse(Base):
    def test_columns_and_migration(self):
        want = {"asks_verdict", "verdict", "verdict_superseded_by", "verdict_waived", "verdict_adopted_by"}
        self.assertTrue(want <= {r[1] for r in self.conn.execute("PRAGMA table_info(messages)")})
        path = os.path.join(self.tmp.name, "b2a.db")
        old = sqlite3.connect(path)
        old.executescript(anjir.SCHEMA.replace(B2B_COLS, ""))
        old.commit(); old.close()
        rw = anjir.connect(path)
        self.assertTrue(want <= {r[1] for r in rw.execute("PRAGMA table_info(messages)")})
        rw.close()


class TestProtocolExtraction(Base):
    """F5 structural proofs: the 18-name move is an exact facade re-export with no duplicate
    implementation and no facade patch target; protocol's DB collaborators stay late-bound."""

    def test_facade_reexports_protocol_objects(self):
        for name in MOVED_NAMES:
            with self.subTest(name=name):
                self.assertIs(getattr(anjir, name), getattr(protocol, name))

    def test_no_protocol_definition_or_facade_patch_target(self):
        """No moved name is defined in anjir.py, and no test patches a moved name on the facade.
        Deliberate limit: dynamic mock.patch.object(anjir, k, v) keys are not statically knowable;
        the current dynamic keys (test_handoffs.py) are not moved names."""
        def bound_names(targets):
            found = set()
            for t in targets:
                if isinstance(t, ast.Name):
                    found.add(t.id)
                elif isinstance(t, (ast.Tuple, ast.List)):
                    found |= bound_names(t.elts)
            return found

        def module_bindings(stmts):
            """Bindings in top-level statements, incl. nested try/if bodies but not new scopes."""
            found = []
            for node in stmts:
                if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                    found.append((node, {node.name}))
                elif isinstance(node, ast.Assign):
                    found.append((node, bound_names(node.targets)))
                elif isinstance(node, ast.AnnAssign) and node.value is not None:
                    found.append((node, bound_names([node.target])))
                elif isinstance(node, ast.Try):
                    for sub in (node.body, node.orelse, node.finalbody):
                        found += module_bindings(sub)
                    for handler in node.handlers:
                        found += module_bindings(handler.body)
                elif isinstance(node, ast.If):
                    found += module_bindings(node.body)
                    found += module_bindings(node.orelse)
            return found

        with open(anjir.__file__) as f:
            tree = ast.parse(f.read(), anjir.__file__)
        for node, names in module_bindings(tree.body):
            clash = sorted(names & set(MOVED_NAMES))
            with self.subTest(node=getattr(node, "name", type(node).__name__)):
                self.assertEqual(clash, [], f"anjir.py redefines moved name(s): {clash}")

        test_dir = os.path.dirname(os.path.abspath(__file__))
        for fname in sorted(os.listdir(test_dir)):
            if not (fname.startswith("test_") and fname.endswith(".py")):
                continue
            path = os.path.join(test_dir, fname)
            with open(path) as f:
                src = f.read()
            tree = ast.parse(src, path)
            for node in ast.walk(tree):
                if not isinstance(node, ast.Call):
                    continue
                fn = node.func
                attr = fn.attr if isinstance(fn, ast.Attribute) else None
                if isinstance(fn, ast.Attribute) and attr == "object":
                    # mock.patch.object(anjir, "<moved-name>", ...)
                    if len(node.args) >= 2 and isinstance(node.args[0], ast.Name) \
                            and node.args[0].id == "anjir" \
                            and isinstance(node.args[1], ast.Constant) and isinstance(node.args[1].value, str):
                        with self.subTest(file=fname, target=node.args[1].value):
                            self.assertNotIn(node.args[1].value, MOVED_NAMES,
                                             "facade patch target for a moved name")
                # mock.patch("anjir.<moved-name>") / patch("anjir.<moved-name>")
                if attr == "patch" or (isinstance(fn, ast.Name) and fn.id == "patch"):
                    for arg in node.args:
                        if isinstance(arg, ast.Constant) and isinstance(arg.value, str) \
                                and arg.value.startswith("anjir."):
                            with self.subTest(file=fname, target=arg.value):
                                self.assertNotIn(arg.value[len("anjir."):], MOVED_NAMES,
                                                 "literal facade patch target for a moved name")

    def test_protocol_db_collaborators_are_late_bound_and_imports_are_closed(self):
        """protocol resolves db.event at call time and imports only stdlib, core.db and core.errors."""
        seen = []
        real_event = protocol.db.event
        with mock.patch.object(protocol.db, "event", side_effect=lambda *a, **k: seen.append(a[1:])):
            protocol.open_conversation(self.conn, "c1", "p")
        self.assertEqual([s[0] for s in seen], ["conv_open"])
        row = self.conn.execute("SELECT kind FROM events WHERE kind='conv_open'").fetchone()
        self.assertIsNone(row)  # the late-bound patched event recorded nothing in the DB
        self.assertIs(protocol.db.event, real_event)  # patched on the module, not captured by the function

        with open(protocol.__file__) as f:
            tree = ast.parse(f.read(), protocol.__file__)
        for node in ast.walk(tree):
            if isinstance(node, ast.ImportFrom):
                with self.subTest(module=node.module):
                    self.assertNotEqual(node.module, "anjirlib.core.db",
                                        "protocol must not from-import db collaborators")
            if isinstance(node, (ast.Import, ast.ImportFrom)):
                modules = [node.module] if isinstance(node, ast.ImportFrom) else [a.name for a in node.names]
                for mod in modules:
                    root = (mod or "").split(".")[0]
                    with self.subTest(module=mod):
                        self.assertIn(root, sys.stdlib_module_names | {"anjirlib"},
                                      f"non-stdlib import in protocol: {mod}")
                    if root == "anjirlib":
                        with self.subTest(module=mod):
                            self.assertIn(mod, {"anjirlib.core.db", "anjirlib.core.errors",
                                                "anjirlib.core.sessions", "anjirlib.core.adapters"},
                                          f"forbidden anjirlib back-edge in protocol: {mod}")


if __name__ == "__main__":
    unittest.main()
