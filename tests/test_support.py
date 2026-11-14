"""PX2 §3.1 guard tests for the map-driven facade guard and its frozen-scanner safety net.

The tests here call the guard through `type(anjir).__setattr__` / `__delattr__` with names taken from
`MOVED_NAME_OWNERS` at run time and never an F9 name as a literal, so the frozen F6/F7/F9 whole-suite
scanners stay byte-identical and green (plan Task 1 design review; T2/T4).
"""
import ast
import importlib
import unittest
import anjirlib.core.protocol as protocol
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import
from support import _MapFacadeGuard  # noqa: F401  underscore name skips the star import
from support import _REAL_HOME  # noqa: F401  underscore name skips the star import

# The frozen inventory constants (name -> defining test module). These are scanner inputs only; the sole
# ownership source is support.MOVED_NAME_OWNERS (invariant 3).
FROZEN_INVENTORY_FILES = {
    "MOVED_NAMES": "test_protocol.py",
    "SESSION_NAMES": "test_sessions.py",
    "PROTOCOL_NAMES": "test_sessions.py",
    "SEND_NAMES": "test_sessions.py",
    "NOTICE_NAMES": "test_notices.py",
    "F9_NAMES": "support.py",
    "F10_NAMES": "test_handoffs.py",
    "F11_NAMES": "test_handover.py",
}


# The documented owner alias -> dotted module, so the map values name the owning core module the way the
# suite already imports it (the frozen F9 test pins the `core_outbox` wording).
OWNER_MODULES = {
    "protocol": "anjirlib.core.protocol",
    "sessions": "anjirlib.core.sessions",
    "core_send": "anjirlib.core.send",
    "core_notices": "anjirlib.core.notices",
    "core_outbox": "anjirlib.core.outbox",
    "handoffs": "anjirlib.core.handoffs",
    "core_handover": "anjirlib.core.handover",
    "views": "anjirlib.core.views",
    "render": "anjirlib.cli.render",
    "cli_main": "anjirlib.cli.main",
    "adapters_module": "anjirlib.core.adapters",
    "db": "anjirlib.core.db",
    "core_roster": "anjirlib.core.roster",
    "occupancy": "anjirlib.core.occupancy",
}


def _inventory_value(filename, const):
    path = os.path.join(os.path.dirname(os.path.abspath(__file__)), filename)
    with open(path) as f:
        tree = ast.parse(f.read(), path)
    for node in tree.body:
        if isinstance(node, ast.Assign) and any(
                isinstance(t, ast.Name) and t.id == const for t in node.targets):
            return tuple(ast.literal_eval(node.value))
    raise AssertionError(f"{const} not found in {filename}")


def _inventory_union():
    union = set()
    for const, filename in FROZEN_INVENTORY_FILES.items():
        union |= set(_inventory_value(filename, const))
    return union


def _missing_map_keys(mapping, names):
    """The names with no owner in the map (a missing key)."""
    return sorted(n for n in names if n not in mapping)


def _owner_identity_violations(mapping, facade, owners):
    """For each mapped name, the owner string whose module object is not identity-equal to the facade's."""
    bad = []
    for name, owner in mapping.items():
        module = owners.get(owner)
        if module is None or getattr(facade, name, None) is not getattr(module, name, None):
            bad.append((name, owner))
    return bad


def _all_imports(tree):
    imported = set()
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            imported |= {a.name.split(".")[0] for a in node.names}
        elif isinstance(node, ast.ImportFrom) and node.module:
            imported.add(node.module.split(".")[0])
    return imported


def _module_level_imports(stmts):
    found = set()
    for node in stmts:
        if isinstance(node, ast.Import):
            found |= {a.name.split(".")[0] for a in node.names}
        elif isinstance(node, ast.ImportFrom) and node.module:
            found.add(node.module.split(".")[0])
        elif isinstance(node, ast.Try):
            subs = list(node.body) + list(node.orelse) + list(node.finalbody)
            for handler in node.handlers:
                subs += list(handler.body)
            found |= _module_level_imports(subs)
        elif isinstance(node, ast.If):
            found |= _module_level_imports(list(node.body) + list(node.orelse))
    return found


def _support_import_violation(tree):
    """True when a module imports `anjir`/`anjirlib` but not `support` at module initialization."""
    if not (_all_imports(tree) & {"anjir", "anjirlib"}):
        return False
    return "support" not in _module_level_imports(tree.body)


def _bare_global_readers(source, name):
    """Functions defined in `source` that read `name` as a bare global (ast.Name load, not an attribute)."""
    tree = ast.parse(source)
    readers = []
    for node in tree.body:
        if not isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            continue
        for sub in ast.walk(node):
            if isinstance(sub, ast.Name) and isinstance(sub.ctx, ast.Load) and sub.id == name:
                readers.append(node.name)
                break
    return readers


class TestFacadeGuardMap(unittest.TestCase):
    """Point 1: the map is the sole ownership source and the guard enforces it."""

    def test_inventory_union_is_subset_of_map(self):
        """Every frozen inventory name has a map entry; a missing key is reported, not tolerated."""
        missing = _missing_map_keys(MOVED_NAME_OWNERS, _inventory_union())
        self.assertEqual(missing, [], f"frozen inventory names without a map owner: {missing}")
        # mutation control: a name that is not in the map must be reported by the same detector.
        self.assertIn("no_such_moved_name", _missing_map_keys(MOVED_NAME_OWNERS, ["no_such_moved_name"]))

    def test_each_map_owner_defines_and_facade_reexports(self):
        """Every map owner really defines the name and `anjir` re-exports that exact object."""
        owners = {alias: importlib.import_module(dotted) for alias, dotted in OWNER_MODULES.items()}
        bad = _owner_identity_violations(MOVED_NAME_OWNERS, anjir, owners)
        self.assertEqual(bad, [], f"map/owner identity failures: {bad}")
        # mutation control: a wrong owner for a real name must be caught by the same detector.
        wrong = {"send": "protocol"}
        self.assertTrue(_owner_identity_violations(wrong, anjir, owners))

    def test_guard_install_is_once_and_idempotent(self):
        """The facade carries the guard class and re-installing it changes nothing."""
        self.assertIs(type(anjir), _MapFacadeGuard)
        before = type(anjir)
        if not isinstance(anjir, _MapFacadeGuard):
            anjir.__class__ = _MapFacadeGuard
        self.assertIs(type(anjir), before)

    def test_mapped_set_is_rejected_with_name_and_owner(self):
        """A set of any mapped, non-exempt name raises, naming both the name and its owner."""
        name = sorted(n for n in MOVED_NAME_OWNERS if n not in FACADE_RESOLVED_EXEMPTIONS)[0]
        owner = MOVED_NAME_OWNERS[name]
        with self.assertRaises(AssertionError) as e:
            type(anjir).__setattr__(anjir, name, object())
        self.assertIn(name, str(e.exception))
        self.assertIn(owner, str(e.exception))
        self.assertIs(getattr(anjir, name), getattr(importlib.import_module(OWNER_MODULES[owner]), name))

    def test_mapped_delete_is_rejected_with_name_and_owner(self):
        """A delete of any mapped, non-exempt name raises, naming both the name and its owner."""
        name = sorted(n for n in MOVED_NAME_OWNERS if n not in FACADE_RESOLVED_EXEMPTIONS)[1]
        owner = MOVED_NAME_OWNERS[name]
        with self.assertRaises(AssertionError) as e:
            type(anjir).__delattr__(anjir, name)
        self.assertIn(name, str(e.exception))
        self.assertIn(owner, str(e.exception))
        self.assertIs(getattr(anjir, name), getattr(importlib.import_module(OWNER_MODULES[owner]), name))

    def test_unmapped_assignment_preserves_normal_behavior(self):
        """An unmapped name takes the ordinary module behavior (set then delete), no guard error."""
        name = "px2_unmapped_probe"
        self.assertNotIn(name, MOVED_NAME_OWNERS)
        marker = object()
        type(anjir).__setattr__(anjir, name, marker)
        self.assertIs(vars(anjir)[name], marker)
        type(anjir).__delattr__(anjir, name)
        self.assertNotIn(name, vars(anjir))

    def test_missing_map_key_fails(self):
        """A frozen name without a map entry fails the subset check, so a future slice cannot forget one."""
        probe = _missing_map_keys(dict(MOVED_NAME_OWNERS), _inventory_union() | {"AUTO_KEY_UNMAPPED"})
        self.assertIn("AUTO_KEY_UNMAPPED", probe)
        # and the empty-missing case is what the real inventory must satisfy.
        self.assertEqual(_missing_map_keys(MOVED_NAME_OWNERS, _inventory_union()), [])

    def test_wrong_map_owner_fails(self):
        """A mapped name pointed at the wrong owner fails the identity check."""
        owners = {alias: importlib.import_module(dotted) for alias, dotted in OWNER_MODULES.items()}
        wrong = dict(MOVED_NAME_OWNERS)
        name = sorted(wrong)[0]
        wrong[name] = "protocol" if wrong[name] != "protocol" else "sessions"
        self.assertTrue(_owner_identity_violations(wrong, anjir, owners))

    def test_missing_support_import_fails(self):
        """A test module importing anjir/anjirlib without support violates the import rule."""
        bad = ast.parse("import anjir\n")
        self.assertTrue(_support_import_violation(bad))
        good = ast.parse("import anjir\nimport support\n")
        self.assertFalse(_support_import_violation(good))
        # a nested import must not satisfy the module-initialization rule.
        nested = ast.parse("import anjir\ndef _load():\n    import support\n")
        self.assertTrue(_support_import_violation(nested))

    def test_unguarded_facade_assignment_fails(self):
        """A facade module without the guard accepts a mapped write; the guarded facade rejects it."""
        name = sorted(n for n in MOVED_NAME_OWNERS if n not in FACADE_RESOLVED_EXEMPTIONS)[2]
        plain = types.ModuleType("px2_plain_facade")
        type(plain).__setattr__(plain, name, object())  # no guard: silently accepted
        self.assertIn(name, vars(plain))
        with self.assertRaises(AssertionError):
            type(anjir).__setattr__(anjir, name, object())

    def test_whole_test_import_rule_has_only_named_exemptions(self):
        """Every discovered test module importing anjir/anjirlib imports support, except the two loaders."""
        exempt = {"test_atria_usage.py", "test_quota.py"}
        test_dir = os.path.dirname(os.path.abspath(__file__))
        for fname in sorted(f for f in os.listdir(test_dir) if f.startswith("test_") and f.endswith(".py")):
            with open(os.path.join(test_dir, fname)) as f:
                tree = ast.parse(f.read(), fname)
            imported = _all_imports(tree)
            with self.subTest(file=fname):
                if fname in exempt:
                    self.assertNotIn("anjir", imported)
                    self.assertNotIn("anjirlib", imported)
                else:
                    self.assertFalse(_support_import_violation(tree),
                                     f"{fname} imports anjir/anjirlib but not support at module init")

    def test_exact_exemption_set_is_map_subset(self):
        """The exemption set is exactly the one remaining approved name and a subset of the map."""
        self.assertEqual(FACADE_RESOLVED_EXEMPTIONS, {"project_id"})
        self.assertEqual(FACADE_RESOLVED_EXEMPTIONS - set(MOVED_NAME_OWNERS), set())
        # exempt names are not blocked; the guard lets a set-and-delete round-trip through.
        for name in sorted(FACADE_RESOLVED_EXEMPTIONS):
            with self.subTest(name=name):
                saved = vars(anjir)[name]
                marker = object()
                type(anjir).__setattr__(anjir, name, marker)
                self.assertIs(vars(anjir)[name], marker)
                type(anjir).__setattr__(anjir, name, saved)
                self.assertIs(vars(anjir)[name], saved)

    def test_each_exemption_has_bare_global_reader(self):
        """Every exempt name is still read as a bare global by at least one function defined in anjir.py."""
        with open(anjir.__file__) as f:
            source = f.read()
        for name in sorted(FACADE_RESOLVED_EXEMPTIONS):
            with self.subTest(name=name):
                self.assertTrue(_bare_global_readers(source, name),
                                f"exempt name {name!r} has no anjir.py bare-global reader")
        # the T4 mutant: a mapped name no anjir.py function reads has no reader.
        self.assertEqual(_bare_global_readers(source, "AUTO_KEY"), [])

    def test_guard_test_calls_do_not_use_f9_literal_forms(self):
        """This guard test itself never patches a moved name through a literal facade form."""
        path = os.path.abspath(__file__)
        with open(path) as f:
            tree = ast.parse(f.read(), path)
        for node in ast.walk(tree):
            if isinstance(node, ast.Call):
                fn = node.func
                attr = fn.attr if isinstance(fn, ast.Attribute) else None
                # mock.patch.object(anjir, "<literal>", ...) is forbidden here.
                if attr == "object" and node.args and isinstance(node.args[0], ast.Name) \
                        and node.args[0].id == "anjir":
                    self.fail("guard tests must take names from the map, not a literal facade patch")
                if attr == "patch" or (isinstance(fn, ast.Name) and fn.id == "patch"):
                    for arg in node.args:
                        if isinstance(arg, ast.Constant) and isinstance(arg.value, str) \
                                and arg.value.startswith("anjir."):
                            self.fail(f"literal facade patch form {arg.value!r} in the guard tests")
            if isinstance(node, (ast.Assign, ast.AnnAssign)):
                targets = node.targets if isinstance(node, ast.Assign) else [node.target]
                for sub in ast.walk(ast.Module(body=targets, type_ignores=[])):
                    if isinstance(sub, ast.Attribute) and isinstance(sub.value, ast.Name) \
                            and sub.value.id == "anjir" and sub.attr in MOVED_NAME_OWNERS:
                        self.fail(f"direct facade rebind of a moved name `anjir.{sub.attr}` "
                                  "in the guard tests")


# PX4 R4/AC1/AC2, SO2a Task 1 R1/R12: the shared run boundary removes every production marker name plus the
# separate seat-tag and TMUX/TMUX_PANE isolation inputs before Base or direct `unittest.TestCase` setup, points
# HOME/ANJIR_HOME/ANJIR_PI_HOME at per-method temporary roots under `.devrun/so2/`, clears the installation
# overrides, and restores the exact prior value-or-absence afterwards. Fixture selection retains only the
# import-time seat context, so socket fixtures can use the seat area while product hook code sees no tag. Marker
# values are derived by iterating `protocol.HARNESS_ENV_MARKERS` (never copied literals); only the socket path is
# pinned so it names no socket. The outer test drives both nested paths through `case.run(result)` to prove the
# shared `TestCase.run` wrapper, not Base alone.
class TestSharedEnvironmentIsolation(unittest.TestCase):
    """R4: inherited harness/tmux environment is absent before product behavior and restored after cleanup."""

    def _sentinels(self):
        sentinels = {protocol.HARNESS_ENV_MARKERS[0]: "/tmp/px4-no-socket"}
        for i, name in enumerate(protocol.HARNESS_ENV_MARKERS[1:], start=1):
            sentinels[name] = f"px4-marker-{i}"
        sentinels["ANJIR_SEAT_RUN"] = "r-ffffffffffff"
        sentinels["TMUX"] = "/tmp/px4-tmux,1,0"
        sentinels["TMUX_PANE"] = "%999"
        return sentinels

    def test_shared_isolation_for_base_and_direct_paths(self):
        sentinels = self._sentinels()
        names = protocol.HARNESS_ENV_MARKERS + ("ANJIR_SEAT_RUN", "TMUX", "TMUX_PANE")
        cleared = ("ANJIR_DB", "ANJIR_VENV", "CLAUDE_HOME", "CODEX_HOME")
        homes = ("HOME", "ANJIR_HOME", "ANJIR_PI_HOME")
        # One state proves every name is cleared; the other keeps a prior absence under restoration test.
        states = (
            ("all-present", sentinels),
            ("socket-absent", {n: sentinels[n] for n in names if n != names[0]}),
        )
        checker = self

        def _assert_absent(label, where, product_ran=False):
            # before/within product behavior every marker and both tmux names must be absent.
            checker.assertEqual({n: None for n in names}, {n: os.environ.get(n) for n in names},
                                f"{label} {where} saw a non-isolated environment")
            # SO2a Task 1: before product behavior the installation overrides are cleared.
            # (`Base` deliberately sets ANJIR_DB/CLAUDE_HOME/CODEX_HOME, so only the pre-setup
            # assertion proves the seam; the homes stay under `.devrun/so2/` in both phases.)
            if not product_ran:
                checker.assertEqual({n: None for n in cleared}, {n: os.environ.get(n) for n in cleared},
                                    f"{label} {where} saw a non-isolated installation override")
            for name in homes:
                value = os.environ.get(name)
                checker.assertTrue(value, f"{label} {where} has no isolated {name}")
                checker.assertIn(".devrun/so2/", os.path.join(value, ""),
                                 f"{label} {where} {name} is not under .devrun/so2")
            checker.assertNotEqual(os.environ.get("HOME"), _REAL_HOME,
                                   f"{label} {where} HOME is the real home")

        class _Probe(unittest.TestCase):
            def test_body(self):
                # product behavior: anjir.connect must see no inherited marker/tmux values.
                _assert_absent("direct", "body")
                with tempfile.TemporaryDirectory() as tmp:
                    # SO2a Fix 9 (finding 2): the probe's connection is closed by the probe; the assertion
                    # on the returned connection is unchanged.
                    conn = anjir.connect(os.path.join(tmp, "state.db"))
                    try:
                        self.assertTrue(conn)
                    finally:
                        conn.close()

        class _BaseProbe(Base):
            def test_body(self):
                _assert_absent("base", "body", product_ran=True)
                # Base.setUp already ran product behavior (`anjir.connect`); assert again in the body.

        for label, cls in (("base", _BaseProbe), ("direct", _Probe)):
            def setUp(_self, _label=label, _super=cls.__mro__[1].setUp):
                _assert_absent(_label, "setUp")  # before this nested setup's product behavior
                _super(_self)

            cls.setUp = setUp

        try:
            for state, restored in states:
                for n in names + cleared + homes:
                    os.environ.pop(n, None)
                os.environ.update(restored)
                before = {n: os.environ.get(n) for n in names + cleared + homes}
                for label, cls in (("base", _BaseProbe), ("direct", _Probe)):
                    with self.subTest(state=state, path=label):
                        nested = cls("test_body")
                        result = unittest.TestResult()
                        nested.run(result)
                        self.assertEqual([], result.errors + result.failures,
                                         f"{label} nested case did not pass: {result.errors + result.failures}")
                        # after nested cleanup every name has its exact prior value or absence again.
                        self.assertEqual(before,
                                         {n: os.environ.get(n) for n in names + cleared + homes},
                                         f"{state} {label} did not restore the prior environment")
        finally:
            for n in names + cleared + homes:
                os.environ.pop(n, None)

    def test_inherited_seat_context_selects_area_for_real_socket_fixtures(self):
        """Hook isolation must not make the three real fixture setUps allocate mkdtemp roots."""
        area = tempfile.mkdtemp(prefix="", dir=os.environ["TMPDIR"])
        self.addCleanup(shutil.rmtree, area, True)
        home = os.path.join(area, "home")
        os.mkdir(home)
        code = '''import os, sys, unittest
sys.path.insert(0, os.path.join(os.getcwd(), "tests"))
from test_pi_adapter import PiBase
from test_send import TestPiSend
from test_pi_register import PiRegBase
area = os.path.realpath(os.environ["TMPDIR"])
for parent in (PiBase, TestPiSend, PiRegBase):
    class Probe(parent):
        def runTest(self):
            self.assertEqual(os.path.realpath(self.root), area)
    result = unittest.TestResult()
    Probe().run(result)
    print(parent.__name__, not (result.errors or result.failures))
    if result.errors or result.failures: raise SystemExit(1)
'''
        env = {**os.environ, "TMPDIR": area + "/", "HOME": home,
               "ANJIR_SEAT_RUN": "r-ffffffffffff"}
        proc = subprocess.run([sys.executable, "-c", code], cwd=os.path.dirname(os.path.dirname(__file__)),
                              env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=90)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(proc.stdout.splitlines(), ["PiBase True", "TestPiSend True", "PiRegBase True"])


if __name__ == "__main__":
    unittest.main()
