"""anjir tests: F6 TestSessionsExtraction (structural proofs) plus the register_claude adapter pass-through.

The four methods here are the whole step-(a) count increase (492 -> 496). They prove the session ledger
move is an exact facade re-export, that the reserved name still equals the facade's NOTICE_SENDER, that
every whole-suite patch of `project_id`/`ADAPTERS` meets the reached-SUT rule, and that the five facade
paths that reach a moved adapters-taking function forward the facade adapter map.
"""
import ast
import contextlib, io
import importlib.util
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
import anjirlib.core.sessions as sessions
import anjirlib.core.protocol as protocol
import anjirlib.core.send as core_send
import anjirlib.core.handoffs as handoffs

# The exact F6 session move inventory, and the F6 protocol additions.
SESSION_NAMES = ("project_id", "get_session", "session_by_native", "upsert_session", "_bind_session",
                 "_session_dead", "register_claude", "caller_session", "_caller_row", "_caller_name")
PROTOCOL_NAMES = ("adopt", "gate")
# The exact F7 send move inventory.
SEND_NAMES = ("delivery_state", "send", "resolve_resend")
# The five CLI-through-`main` send paths retargeted to core send's adapter seam.
CORE_SEND_ADAPTER_TESTS = (
    "TestSendScopeCli.send",
    "TestVerdictSend.test_cli_verdict_flags",
    "TestHandoverWiring.test_a_failing_check_never_breaks_the_command_and_is_recorded",
    "TestHandoverWiring.test_send_runs_the_checks",
    "TestWatcher.test_cli_send_starts_watcher_unless_fyi",
)
# Per-test allowed `anjir.<name>` collaborator stubs for the F7 send scanner (plan review note 2). A stub
# drives `anjir.main`; it is not a reached moved SUT. Empty since F13: `send` left the facade. Every listed
# test must really patch each allowed name (asserted below).
FACADE_SEND_STUBS = {}

# Whole-suite classification of every `project_id` patch target, by enclosing test's qualified class.method.
# A reached core.sessions/protocol function takes `sessions.project_id`; a facade function that computes a
# project itself keeps `anjir.project_id`.
PROJECT_FACADE_TESTS = {
    "TestVerdictVisibility.test_status_open_verdicts",
    "TestRosterStatus.test_seat_line_shows_nickname_and_position",
    "TestRosterStatus.test_invalid_roster_shows_one_warning_and_plain_names",  # dual: status_text facade
    "TestStandup.out",  # helper: standup_text computes its own facade project
    "TestStandup.test_needs_attention_matches_status_helpers",
    "TestStandup.test_cli_standup",
}
PROJECT_SESSION_TESTS = {
    "TestGate.gate",
    "TestB2bReviewFixes.test_gate_cli_refusal_uses_exit_code_10",
    "TestRosterStatus.test_invalid_roster_shows_one_warning_and_plain_names",  # dual: core gate
    "TestSessionsExtraction.test_register_claude_facade_adapter_pass_through",
}
# The three outbox codex_stop cases rebind sessions.project_id (Assign form), never anjir.
OUTBOX_SESSION_TESTS = (
    "TestCodexStop.test_outbox_new_opens_conversation",
    "TestCodexStop.test_outbox_new_unknown_recipient_fails_without_opening",
    "TestCodexStop.test_outbox_new_recipient_in_other_project_fails_without_opening",
)

# Every `anjir.ADAPTERS` patch that is a reached facade read, with its reached facade function.
FACADE_ADAPTER_TESTS = {
    "TestB2bReviewFixes.test_gate_cli_refusal_uses_exit_code_10": "gate",
    "TestProfileDelivery.register": "register",
    "TestProfileDelivery.test_register_without_name_delivers_nothing": "register",
    "TestProfileDelivery.test_name_command_delivers_profile": "name",
    "TestSeatInheritance.test_new_holder_of_a_seat_inherits_the_open_block": "register",
    "TestStandup.test_cli_standup": "standup",
    "TestHandoverOffer.test_cli_offer_starts_the_senders_watcher_and_cancel": "handover",
    "TestHandoverAccept.test_a_failing_check_after_the_commit_still_reports_the_new_seat": "handover",
    "TestHandoverAccept.test_cli_accept": "handover",
    "TestHandoverWiring.test_stranded_claim_reclaimed_by_register": "register",
    # F7: these two are required dual patches: they reach facade register/send for the handover checks plus
    # core send's moved adapter seam, so each keeps its facade patch and is labelled for its facade function.
    "TestHandoverWiring.test_a_failing_check_never_breaks_the_command_and_is_recorded": "register",
    "TestHandoverWiring.test_send_runs_the_checks": "handover",
    # F11: the offer/accept/check integration drives the real facade flow while the core handover module
    # receives the facade adapter map through the pass-through.
    "TestHandoverStructural.test_f11_offer_accept_check_integration": "handover",
    "TestSeatHandoff.test_register_name_delivers_and_claims": "register",
    "TestSeatHandoff.test_failed_delivery_leaves_it_open": "register",
    "TestSeatHandoff.test_name_command_delivers_to_codex": "name",
    "TestSeatHandoff.test_register_without_name_never_delivers": "register",
    # F10: the structural route test drives the real facade `register --name` with the facade adapter map.
    "TestHandoffsStructural.test_f10_facade_and_f9_core_routes": "register",
    # F8: the default-binding control replaces the facade map with a raising map while patching core.notices.
    "TestNoticesStructural.test_notices_start_watcher_spawn_is_byte_identical": "notices default adapter guard",
    # F7: the send operation's real-map guard patches the facade map to raise and proves the core default is used.
    "TestApiSessions.test_send_operation_uses_core_default_adapter_map": "send operation guard",
    # This file's own pass-through test deliberately patches the facade map to prove the five pass-throughs.
    "TestSessionsExtraction.test_register_claude_facade_adapter_pass_through": "gate/adopt/register",
    # PX2 Task 6: the context CLI and the gate CLI both reach the facade map; the gate CLI runs the real
    # `gate(...)` with the facade adapters, and the context CLI reads only the facade map for its identity.
    "TestContext.line": "context",
    "TestGateCli.run_gate": "gate",
}


def _walk_with_enclosing(tree):
    """Yield (node, enclosing test-function name or None, enclosing class name or None, filename)."""
    out = []

    def visit(node, fn, cls):
        for child in ast.iter_child_nodes(node):
            cfn, ccls = fn, cls
            if isinstance(child, (ast.FunctionDef, ast.AsyncFunctionDef)):
                cfn = child.name
            elif isinstance(child, ast.ClassDef):
                ccls = child.name
            out.append((child, cfn, ccls))
            visit(child, cfn, ccls)

    visit(tree, None, None)
    return out


class _RecordingFake(Fake):
    """Fake adapter that records the adapters map it was handed, to prove facade/core pass-through identity."""
    def __init__(self, adapters_map=None, **kw):
        super().__init__(**kw)
        self.adapters_map = adapters_map
        self.received = []

    def is_alive(self, s):
        self.received.append(self.adapters_map)
        self.calls += 1
        return super().is_alive(s)


def _bound_names(targets):
    found = set()
    for t in targets:
        if isinstance(t, ast.Name):
            found.add(t.id)
        elif isinstance(t, (ast.Tuple, ast.List)):
            found |= _bound_names(t.elts)
    return found


def _attr_targets(targets):
    """Every `<Name>.<attr>` attribute target, walking Tuple/List elements recursively like _bound_names."""
    found = []
    for t in targets:
        if isinstance(t, ast.Attribute) and isinstance(t.value, ast.Name):
            found.append(t)
        elif isinstance(t, (ast.Tuple, ast.List)):
            found += _attr_targets(t.elts)
    return found


def _dotted(node):
    """The dotted name of a Name/Attribute chain, or None."""
    parts = []
    while isinstance(node, ast.Attribute):
        parts.append(node.attr)
        node = node.value
    if isinstance(node, ast.Name):
        parts.append(node.id)
        return ".".join(reversed(parts))
    return None


def _patch_targets(node, ctx):
    """Yield (module, attribute) for every patch target in `node` (ast.Call after the F6 recursive walk)."""
    fn = node.func
    attr = fn.attr if isinstance(fn, ast.Attribute) else None
    # mock.patch.object(<module>, "<name>", ...)
    if attr == "object" and len(node.args) >= 2 and isinstance(node.args[1], ast.Constant) \
            and isinstance(node.args[1].value, str):
        mod = _dotted(node.args[0])
        if mod is not None:
            yield mod, node.args[1].value
    # mock.patch("<module>.<name>") / patch("<module>.<name>")
    if attr == "patch" or (isinstance(fn, ast.Name) and fn.id == "patch"):
        for arg in node.args:
            if isinstance(arg, ast.Constant) and isinstance(arg.value, str) and "." in arg.value:
                mod, _, name = arg.value.rpartition(".")
                yield mod, name


class TestSessionsExtraction(VBase):
    """F6 structural proofs for the sessions extraction (spec §3, §5)."""

    def _module_bindings(self, path):
        with open(path) as f:
            tree = ast.parse(f.read(), path)
        found = []
        for node in tree.body:
            if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                found.append((node, {node.name}))
            elif isinstance(node, ast.Assign):
                found.append((node, _bound_names(node.targets)))
            elif isinstance(node, ast.AnnAssign) and node.value is not None:
                found.append((node, _bound_names([node.target])))
            elif isinstance(node, ast.Try):
                for sub in (node.body, node.orelse, node.finalbody):
                    for n in sub:
                        if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                            found.append((n, {n.name}))
                        elif isinstance(n, ast.Assign):
                            found.append((n, _bound_names(n.targets)))
                for handler in node.handlers:
                    for n in handler.body:
                        if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                            found.append((n, {n.name}))
                        elif isinstance(n, ast.Assign):
                            found.append((n, _bound_names(n.targets)))
            elif isinstance(node, ast.If):
                for sub in (node.body, node.orelse):
                    for n in sub:
                        if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                            found.append((n, {n.name}))
                        elif isinstance(n, ast.Assign):
                            found.append((n, _bound_names(n.targets)))
        return found

    def test_sessions_facade_reexports_by_identity_and_has_no_definitions(self):
        """Every moved name is the identical object in the facade and core, with no facade definition/binding.

        Mutation: restore `def get_session` or wrap `gate` in anjir.py -> this must fail.
        """
        for name in SESSION_NAMES:
            with self.subTest(name=name):
                self.assertIs(getattr(anjir, name), getattr(sessions, name))
        for name in PROTOCOL_NAMES:
            with self.subTest(name=name):
                self.assertIs(getattr(anjir, name), getattr(protocol, name))
        moved = set(SESSION_NAMES) | set(PROTOCOL_NAMES)
        for node, names in self._module_bindings(anjir.__file__):
            clash = sorted(names & moved)
            with self.subTest(node=getattr(node, "name", type(node).__name__)):
                self.assertEqual(clash, [], f"anjir.py redefines moved name(s): {clash}")

    def test_notice_sender_value_matches_facade(self):
        """sessions' private reserved value equals the facade NOTICE_SENDER, and sessions never imports the facade.

        Mutation: change either literal to "notices" -> this must fail.
        """
        self.assertEqual(sessions._RESERVED_SENDER, anjir.NOTICE_SENDER)
        with open(sessions.__file__) as f:
            tree = ast.parse(f.read(), sessions.__file__)
        for node in ast.walk(tree):
            if isinstance(node, ast.Import):
                for a in node.names:
                    with self.subTest(module=a.name):
                        self.assertNotEqual(a.name.split(".")[0], "anjir",
                                            "sessions must not import the facade")
            if isinstance(node, ast.ImportFrom):
                with self.subTest(module=node.module):
                    self.assertNotEqual((node.module or "").split(".")[0], "anjir",
                                        "sessions must not import the facade")

    def test_f6_patch_targets_and_mutation_controls(self):
        """Whole-suite AST classification of every project_id/ADAPTERS patch by reached SUT, plus import rules.

        Mutations this rejects: a wrong project_id target for a core path, a dead facade target in the outbox
        cases, a removed roster dual patch, a forbidden sessions/protocol import, and a moved facade patch target.
        """
        test_dir = os.path.dirname(os.path.abspath(__file__))
        proj_hits = {}   # (module-name, enclosing) -> set of patched attribute names
        adapters_hits = {}  # enclosing -> set of modules
        assigned = {}  # enclosing -> set of (module, name) assigned/rebound
        assigned_adapters = {}  # enclosing -> set of modules an ADAPTERS target was rebound on
        for fname in sorted(os.listdir(test_dir)):
            if not (fname.startswith("test_") and fname.endswith(".py")):
                continue
            path = os.path.join(test_dir, fname)
            with open(path) as f:
                tree = ast.parse(f.read(), path)
            for node, fn, cls, in ((n, f_, c_) for n, f_, c_ in _walk_with_enclosing(tree)):
                if isinstance(node, ast.Call):
                    for mod, name in _patch_targets(node, None):
                        key = f"{cls}.{fn}" if cls else (fn or "")
                        if name == "project_id":
                            proj_hits.setdefault(key, set()).add(mod)
                        if name == "ADAPTERS":
                            adapters_hits.setdefault(key, set()).add(mod)
                if isinstance(node, (ast.Assign, ast.AnnAssign)):
                    # Walk Tuple/List targets recursively, the way _bound_names does: `orig, x.project_id = ...`
                    # binds x.project_id too. Record every attribute target regardless of nesting.
                    targets = node.targets if isinstance(node, ast.Assign) else [node.target]
                    for t in _attr_targets(targets):
                        key = f"{cls}.{fn}" if cls else (fn or "")
                        assigned.setdefault(key, set()).add((t.value.id, t.attr))
                        if t.attr == "ADAPTERS":
                            assigned_adapters.setdefault(key, set()).add(t.value.id)

        # 1. Every facade project_id patch must belong to an allowed facade/dual enclosing test.
        for key, mods in proj_hits.items():
            if "anjir" in mods:
                with self.subTest(key=key):
                    self.assertIn(key, PROJECT_FACADE_TESTS, f"unclassified facade project_id patch in {key}")
        # 2. Every core-path project_id patch must include sessions and never a wrong module; the dual roster
        #    test is allowed to patch both because it reaches both calls.
        for key in set(proj_hits) & PROJECT_SESSION_TESTS:
            with self.subTest(key=key):
                self.assertIn("sessions", proj_hits[key])
                allowed = {"sessions"} | ({"anjir"} if key ==
                                          "TestRosterStatus.test_invalid_roster_shows_one_warning_and_plain_names"
                                          else set())
                self.assertEqual(proj_hits[key] - allowed, set(),
                                 "core.sessions/protocol paths must patch sessions.project_id")
        # 3. The three outbox codex_stop cases patch sessions.project_id (via Assign rebinding), never anjir.
        for key in OUTBOX_SESSION_TESTS:
            with self.subTest(key=key):
                self.assertIn(("sessions", "project_id"), assigned.get(key, set()),
                              "outbox codex_stop must rebind sessions.project_id")
                self.assertNotIn(("anjir", "project_id"), assigned.get(key, set()),
                                 "dead facade project_id rebinding in the outbox cases")
        # 4. The one roster status dual seam patches both.
        dual = "TestRosterStatus.test_invalid_roster_shows_one_warning_and_plain_names"
        with self.subTest(key=dual):
            self.assertEqual(proj_hits.get(dual, set()), {"anjir", "sessions"})
        # 4b. The TestGate.gate helper must target sessions.project_id (never the facade).
        with self.subTest(key="TestGate.gate"):
            self.assertEqual(proj_hits.get("TestGate.gate", set()), {"sessions"})
        # 5. ADAPTERS patches: only the enumerated reached facade seams may use anjir.ADAPTERS.
        for key, mods in adapters_hits.items():
            if "anjir" in mods:
                with self.subTest(key=key):
                    self.assertIn(key, FACADE_ADAPTER_TESTS, f"unclassified facade ADAPTERS patch in {key}")
            for mod in mods - {"anjir"}:
                parts = mod.split(".")  # normalise e.g. self.core_sessions.adapters_module
                with self.subTest(key=key, mod=mod):
                    self.assertEqual(parts[-1], "adapters_module")
                    self.assertIn(parts[-2], {"sessions", "core_sessions", "protocol", "core_notices",
                                              "send", "core_send", "handoffs", "core_handoffs",
                                              "handover", "core_handover", "outbox", "core_outbox"})
        # 5b. Every ADAPTERS assignment rebind (`orig, x.ADAPTERS = ...`) must also be a valid facade seam.
        for key, mods in assigned_adapters.items():
            for mod in mods:
                with self.subTest(key=key, mod=mod):
                    if mod == "anjir":
                        self.assertIn(key, FACADE_ADAPTER_TESTS,
                                      f"unclassified facade ADAPTERS rebind in {key}")
                    else:
                        self.assertIn(mod, {"sessions", "core_sessions", "protocol", "send", "core_send",
                                            "handoffs", "core_handoffs", "handover", "core_handover",
                                            "outbox", "core_outbox"})
        # 6. moved adopt/gate are never a facade patch target (literal or object form).
        for fname in sorted(os.listdir(test_dir)):
            if not (fname.startswith("test_") and fname.endswith(".py")):
                continue
            with open(os.path.join(test_dir, fname)) as f:
                tree = ast.parse(f.read(), fname)
            for node in ast.walk(tree):
                if isinstance(node, ast.Call):
                    for mod, name in _patch_targets(node, None):
                        with self.subTest(file=fname, target=f"{mod}.{name}"):
                            self.assertFalse(mod == "anjir" and name in PROTOCOL_NAMES,
                                             "moved adopt/gate must not be patched on the facade")
        # 7. sessions imports only stdlib + adapters/db/errors; protocol imports exactly its four modules.
        with open(sessions.__file__) as f:
            stree = ast.parse(f.read(), sessions.__file__)
        for node in ast.walk(stree):
            if isinstance(node, (ast.Import, ast.ImportFrom)):
                mods = [a.name for a in node.names] if isinstance(node, ast.Import) else [node.module or ""]
                for mod in mods:
                    with self.subTest(sessions_import=mod):
                        root = mod.split(".")[0]
                        self.assertIn(root, sys.stdlib_module_names | {"anjirlib"},
                                      f"non-stdlib import in sessions: {mod}")
                        if root == "anjirlib":
                            self.assertIn(mod, {"anjirlib.core.adapters", "anjirlib.core.db",
                                                "anjirlib.core.errors"})
        with open(protocol.__file__) as f:
            ptree = ast.parse(f.read(), protocol.__file__)
        seen = {}
        for node in ast.walk(ptree):
            if isinstance(node, ast.Import):
                for a in node.names:
                    if a.name.startswith("anjirlib."):
                        seen[a.name] = a.asname
            if isinstance(node, ast.ImportFrom) and (node.module or "").startswith("anjirlib."):
                seen[node.module] = None
        # exact module import plan and their aliases (design §2/§3, Opus 4)
        self.assertEqual(seen, {"anjirlib.core.adapters": "adapters_module",
                                "anjirlib.core.db": "db",
                                "anjirlib.core.errors": None,
                                "anjirlib.core.sessions": "sessions"})

    def test_send_facade_reexports_by_identity_and_has_no_definitions(self):
        """Every moved send name is the identical object in the facade and core, with no facade definition.

        Mutation: restore `def send` in anjir.py -> this must fail.
        """
        for name in SEND_NAMES:
            with self.subTest(name=name):
                self.assertIs(getattr(anjir, name), getattr(core_send, name))
        moved = set(SEND_NAMES)
        for node, names in self._module_bindings(anjir.__file__):
            clash = sorted(names & moved)
            with self.subTest(node=getattr(node, "name", type(node).__name__)):
                self.assertEqual(clash, [], f"anjir.py redefines moved name(s): {clash}")

    def test_send_import_graph_and_patch_targets(self):
        """send.py imports only its stated collaborators, and no reached moved SUT keeps a facade patch/rebind.

        A facade `anjir.<send name>` patch or tuple/list rebind is rejected unless its enclosing test's fully
        qualified name is in FACADE_SEND_STUBS with that name allowed. The five retargeted CLI send paths must
        patch core send's adapter seam; the three removed facade map keys must be gone; the two handover dual
        patches keep their facade keys. Every listed stub test must really patch its allowed name.

        Mutations: `import anjir` in send.py, or a tuple/list rebind of `anjir.send` in a test outside
        FACADE_SEND_STUBS -> this must fail.
        """
        with open(core_send.__file__) as f:
            stree = ast.parse(f.read(), core_send.__file__)
        seen = {}
        for node in ast.walk(stree):
            if isinstance(node, ast.Import):
                for a in node.names:
                    with self.subTest(module=a.name):
                        self.assertNotEqual(a.name.split(".")[0], "anjir", "send.py must not import the facade")
                    if a.name.startswith("anjirlib."):
                        seen[a.name] = a.asname
            if isinstance(node, ast.ImportFrom):
                with self.subTest(module=node.module):
                    self.assertNotEqual((node.module or "").split(".")[0], "anjir",
                                        "send.py must not import the facade")
                if (node.module or "").startswith("anjirlib."):
                    seen[node.module] = None
        # exact module import plan and their aliases; no facade, notices, API/HTTP or F8+ import.
        self.assertEqual(seen, {"anjirlib.core.adapters": "adapters_module",
                                "anjirlib.core.db": "db",
                                "anjirlib.core.envelope": "envelope_module",
                                "anjirlib.core.errors": None,
                                "anjirlib.core.protocol": "protocol",
                                "anjirlib.core.sessions": "sessions"})

        test_dir = os.path.dirname(os.path.abspath(__file__))
        core_seams = {}       # enclosing -> set of core-send seam modules patched
        facade_hits = {}      # enclosing -> set of moved facade names patched/rebound
        stubbed = {}          # enclosing -> set of moved facade names stubbed (allowed set members)
        for fname in sorted(os.listdir(test_dir)):
            if not (fname.startswith("test_") and fname.endswith(".py")):
                continue
            with open(os.path.join(test_dir, fname)) as f:
                tree = ast.parse(f.read(), fname)
            for node, fn, cls in _walk_with_enclosing(tree):
                key = f"{cls}.{fn}" if cls else (fn or "")
                if isinstance(node, ast.Call):
                    for mod, name in _patch_targets(node, None):
                        parts = mod.split(".")
                        if len(parts) >= 2 and parts[-1] == "adapters_module" and parts[-2] in ("send", "core_send"):
                            core_seams.setdefault(key, set()).add(mod)
                        if name in SEND_NAMES:
                            if mod == "anjir":
                                (stubbed if name in FACADE_SEND_STUBS.get(key, set()) else facade_hits) \
                                    .setdefault(key, set()).add(name)
                if isinstance(node, (ast.Assign, ast.AnnAssign)):
                    targets = node.targets if isinstance(node, ast.Assign) else [node.target]
                    for t in _attr_targets(targets):
                        if t.value.id == "anjir" and t.attr in SEND_NAMES:
                            (stubbed if t.attr in FACADE_SEND_STUBS.get(key, set()) else facade_hits) \
                                .setdefault(key, set()).add(t.attr)
        # every listed stub test really patches each allowed name.
        for key, allowed in FACADE_SEND_STUBS.items():
            with self.subTest(stub=key):
                self.assertEqual(stubbed.get(key, set()), set(allowed),
                                 f"{key} must patch exactly {sorted(allowed)} on the facade")
        # no reached moved send SUT keeps a facade patch/rebind.
        for key, names in facade_hits.items():
            with self.subTest(key=key):
                self.assertEqual(names, set(), f"moved send SUT patched on the facade in {key}")
        # the five retargeted CLI send paths each patch core send's adapter seam.
        for key in CORE_SEND_ADAPTER_TESTS:
            with self.subTest(key=key):
                self.assertIn("core_send.adapters_module", core_seams.get(key, set()))
        # the three stale facade map keys are gone; the two handover dual patches keep their facade keys.
        for gone in ("TestVerdictSend.test_cli_verdict_flags", "TestSendScopeCli.send",
                     "TestWatcher.test_cli_send_starts_watcher_unless_fyi"):
            with self.subTest(gone=gone):
                self.assertNotIn(gone, FACADE_ADAPTER_TESTS)
        self.assertEqual(FACADE_ADAPTER_TESTS["TestHandoverWiring.test_a_failing_check_never_breaks_the_command_and_"
                                               "is_recorded"], "register")
        self.assertEqual(FACADE_ADAPTER_TESTS["TestHandoverWiring.test_send_runs_the_checks"], "handover")

    def test_send_sibling_boundary_and_late_bound_default(self):
        """send.py never imports notices, and a no-argument send reads core ADAPTERS at call time.

        Mutation: add `import anjirlib.core.notices` to send.py, or freeze `adapters_module.ADAPTERS` in a
        definition-time default -> this must fail.
        """
        with open(core_send.__file__) as f:
            tree = ast.parse(f.read(), core_send.__file__)
        for node in ast.walk(tree):
            if isinstance(node, ast.Import):
                for a in node.names:
                    with self.subTest(module=a.name):
                        self.assertNotEqual(a.name, "anjirlib.core.notices")
            if isinstance(node, ast.ImportFrom):
                with self.subTest(module=node.module):
                    self.assertNotEqual(node.module, "anjirlib.core.notices")
        # the default adapter map must be looked up late, never captured at definition time.
        rec = _RecordingFake()
        recmap = {"claude": rec, "codex": rec}
        rec.adapters_map = recmap
        with mock.patch.object(core_send.adapters_module, "ADAPTERS", recmap):
            mid, res = core_send.send(self.conn, "c1", "cc", ["terra"], "q")  # no adapters argument
        self.assertEqual(res, {"terra": "sent"})
        self.assertTrue(rec.received)
        self.assertTrue(all(m is recmap for m in rec.received),
                        "a no-argument send must read core send's ADAPTERS at call time")
        if importlib.util.find_spec("anjirlib.core.notices") is not None:  # F8 present on the combined tree
            import anjirlib.core.notices as notices
            self.assertIs(notices._delivery_state_callback, anjir.delivery_state)
            self.assertIs(anjir.delivery_state, core_send.delivery_state)

    def test_register_claude_facade_adapter_pass_through(self):
        """The four facade paths reaching a moved adapters-taking function pass the facade adapter map.

        Mutations: remove any one facade `adapters=ADAPTERS` keyword, or bind a core default at definition
        time; the recording/keyword assertion for that path fails.
        """
        # session_start and CLI register: mock the still-facade register_claude seam.
        for argv in (["register"], ["register", "--name", "tt"]):
            rec = mock.Mock(return_value="cc")
            with mock.patch.object(sessions.adapters_module, "ADAPTERS", self.ad), \
                 mock.patch.object(sessions, "register_claude", rec), \
                 mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "sid"}), \
                 contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(anjir.main(argv), 0)
            with self.subTest(argv=argv):
                self.assertEqual(rec.call_args.kwargs, {"adapters": self.ad})

        # session_start (the hook path) moved to core.handoffs: it must reach the sessions seam with the
        # handoffs module's late adapter map.
        rec = mock.Mock(return_value="claude-s1")
        payload = {"session_id": "s1", "cwd": "/w", "source": "startup", "transcript_path": None}
        with mock.patch.object(handoffs.adapters_module, "ADAPTERS", self.ad), \
             mock.patch.object(handoffs.sessions, "register_claude", rec):
            anjir.session_start(self.conn, "claude", payload, {}, [])
        self.assertEqual(rec.call_args.kwargs, {"adapters": self.ad})

        # One open block whose requester (cc, native id "sid") is definitely dead and whose caller is a
        # different live session (fab, "fid"), so real gate/adopt must probe the requester's liveness.
        q, b = self.blocked()
        self.conn.execute("UPDATE conversations SET project_id='p' WHERE id='c1'")
        self.conn.execute("UPDATE sessions SET project_id='p'")

        # protocol.gate and protocol.adopt without adapters resolve protocol.adapters_module.ADAPTERS at call
        # time; a recording fake there must actually receive a liveness call for each.
        for name, call in (("gate", lambda: protocol.gate(self.conn, "/r",
                                                          env={"CLAUDE_CODE_SESSION_ID": "fid"})),
                           ("adopt", lambda: protocol.adopt(self.conn, b, "fab", env={}))):
            fakep = _RecordingFake(dead={"sid"})
            with mock.patch.object(protocol.adapters_module, "ADAPTERS", {"claude": fakep, "codex": fakep}), \
                 mock.patch.object(sessions, "project_id", return_value="p"):
                with self.subTest(name=name):
                    call()
                    self.assertGreater(fakep.calls, 0, f"{name} must probe through its default adapter map")

        # CLI gate and adopt: the facade pass-through must forward the facade map into the recording fake.
        # A fresh open block: the protocol.adopt arm above already adopted the earlier one.
        q2, b2 = self.blocked()
        rec = _RecordingFake(dead={"sid"})  # requester cc's native id is definitely dead
        recmap = {"claude": rec, "codex": rec}
        rec.adapters_map = recmap
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        for argv, want_rc in ((["gate"], 10), (["adopt", "--block", b2], 0)):
            rec.received, rec.calls = [], 0
            with mock.patch.object(sessions, "project_id", return_value="p"), \
                 mock.patch.object(sessions.adapters_module, "ADAPTERS", recmap), \
                 mock.patch.dict(os.environ, {"CLAUDE_CODE_SESSION_ID": "fid"}):
                rc = anjir.main(argv)
            with self.subTest(argv=argv):
                self.assertGreater(rec.calls, 0, f"{argv} must probe the dead requester's liveness")
                self.assertTrue(rec.received)
                self.assertTrue(all(m is recmap for m in rec.received),
                                "the facade map identity must reach the moved function")
                self.assertEqual(rc, want_rc)

        # CLI name: real upsert_session must liveness-probe the requested name's live holder through the
        # facade pass-through (the recording fake sees the facade map, not a core default).
        sdir = os.path.join(os.environ["CODEX_HOME"], "sessions", "x")
        os.makedirs(sdir, exist_ok=True)
        with open(os.path.join(sdir, "rollout-2026-x-t9.jsonl"), "w") as f:
            f.write("")
        anjir.upsert_session(self.conn, "taken", "codex", "other-thread", None, "/w", None, "t", adapters=self.ad)
        rec.received, rec.calls = [], 0
        with mock.patch.object(sessions.adapters_module, "ADAPTERS", recmap), contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(anjir.main(["name", "--codex-thread", "t9", "taken"]), 2)
        self.assertGreater(rec.calls, 0, "CLI name must probe the requested name's live holder")
        self.assertTrue(all(m is recmap for m in rec.received),
                        "the facade map identity must reach the moved upsert_session")
