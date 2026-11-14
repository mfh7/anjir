"""Shared test support for anjir (FT): imports, Base, fakes, fixtures and helpers moved verbatim from test_anjir.py."""
import contextlib, glob, io, json, os, shlex, shutil, socket, sqlite3, subprocess, sys, tempfile, threading, time, types, unittest
import urllib.error, urllib.request
from unittest import mock
from datetime import datetime

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))  # the repo root (FT/FR)
import anjir
import anjirlib.core.sessions as sessions_module

# F9 facade guard (plan revision 5 §"Code-review round 6 fix"): the sole F9_NAMES tuple, used by both this
# guard and the retained static scanner in test_outbox.py. The facade module's class is swapped for a
# types.ModuleType subclass so any patch mechanism that reaches attribute assignment or deletion of an F9
# moved name on `anjir` fails loudly and points at the owning core module. Installed once, idempotently.
F9_NAMES = ("OUTBOX_TTL", "REPORT_VERSION", "UUID_RE", "outbox_write", "_result", "write_delivery_report",
            "_drain_outbox", "_has_own_outbox", "_group_replies", "codex_stop", "_thread_may_use")

# PX2 §3.1 (forward rule §2.8): the sole machine-readable ownership source. Every key maps to the one
# extracted owner module that defines it; the frozen inventory union (F5..F11/F9) is a subset of this map,
# so later slices add only entries here. The map-driven guard below points an honest facade write at its
# owner; frozen scanners and inventories stay byte-identical and are inputs, never ownership sources.
MOVED_NAME_OWNERS = {
    "ADAPTERS": "adapters_module",
    "AUTO_KEY": "handoffs",
    "BUSY_NOTICE_AFTER": "core_notices",
    "CODEX_INJECTED_PREFIXES": "handoffs",
    "COUNTED": "protocol",
    "DELIM_CLOSE": "handoffs",
    "DELIM_OPEN": "handoffs",
    "HANDOFF_BODY_MAX": "handoffs",
    "HANDOFF_BODY_WARN": "handoffs",
    "HANDOFF_TITLE_MAX": "handoffs",
    "HANDOVER_ACCEPTED_POLL": "core_handover",
    "HANDOVER_ACCEPTED_WAIT": "core_handover",
    "HANDOVER_CHECK_BUDGET": "handoffs",
    "HANDOVER_CLAIM_STALE": "core_handover",
    "HANDOVER_NOTICE_AFTER": "core_handover",
    "HANDOVER_OPEN_ONLY": "core_handover",
    "HANDOVER_TAIL": "core_handover",
    "HARNESS_ENV_MARKERS": "protocol",
    "HOOK_MARK": "cli_main",
    "HOOK_NAMES": "cli_main",
    "HOP_CEILING": "protocol",
    "HOP_UNIT": "protocol",
    "LIST_DAYS": "handoffs",
    "LIST_MAX": "handoffs",
    "NOTICE_RATE": "core_notices",
    "NOTICE_SENDER": "core_notices",
    "OUTBOX_TTL": "core_outbox",
    "Pi": "adapters_module",
    "PiUnknownLiveness": "adapters_module",
    "REPORT_VERSION": "core_outbox",
    "SESSION_START_BUDGET": "handoffs",
    "SINCE_ERR": "views",
    "SINCE_RE": "views",
    "STALE_RESERVED": "protocol",
    "START_CHARS": "handoffs",
    "START_TOKENS": "handoffs",
    "TMUX_BIN": "handoffs",
    "UNDELIVERED_EVENTS": "views",
    "UUID_RE": "core_outbox",
    "_Timeout": "handoffs",
    "_accept_refusal": "core_handover",
    "_age": "handoffs",
    "_auto_name": "handoffs",
    "_bind_session": "sessions",
    "_block_cleared": "protocol",
    "_caller_ident": "cli_main",
    "_caller_name": "sessions",
    "_caller_row": "sessions",
    "_cancel_notice": "core_handover",
    "_cancel_offer": "core_handover",
    "_cc_chain": "handoffs",
    "_check_handoff": "handoffs",
    "_check_scope": "protocol",
    "_checkpoint": "db",
    "_claim": "handoffs",
    "_claim_seat_handoff_text": "handoffs",
    "_connect_any": "cli_main",
    "_conversation_lines": "cli_main",
    "_deadline": "handoffs",
    "_delim": "handoffs",
    "_deliver_from_anjir": "core_notices",
    "_deliver_seat_handoff": "handoffs",
    "_drain_outbox": "core_outbox",
    "_fit": "handoffs",
    "_fmt_full": "render",
    "_fmt_time": "render",
    "_group_replies": "core_outbox",
    "_handoff_key": "handoffs",
    "_handoff_source": "handoffs",
    "_handover_checks_safely": "core_handover",
    "_handover_notice": "core_handover",
    "_handover_recipient": "core_handover",
    "_handover_status": "cli_main",
    "_has_own_outbox": "core_outbox",
    "_ids": "cli_main",
    "_inject_handoff": "handoffs",
    "_inside": "handoffs",
    "_is_default_name": "views",
    "_key_label": "handoffs",
    "_list_lines": "handoffs",
    "_max_hops_error": "cli_main",
    "_needs_attention_lines": "cli_main",
    "_offer_file_text": "core_handover",
    "_offer_is_open": "core_handover",
    "_open_offer": "core_handover",
    "_open_verdicts_lines": "cli_main",
    "_parse_since": "views",
    "_participants": "protocol",
    "_pending_rows": "core_notices",
    "_put_message": "protocol",
    "_raise_timeout": "handoffs",
    "_resent": "views",
    "_result": "core_outbox",
    "_rows": "handoffs",
    "_safe": "core_notices",
    "_saved_text": "handoffs",
    "_scope": "views",
    "_seat_handoff": "handoffs",
    "_seat_of": "handoffs",
    "_seat_rebound": "core_handover",
    "_seat_state": "views",
    "_send_profile": "occupancy",
    "_session_dead": "sessions",
    "_tail": "handoffs",
    "_team_line": "cli_main",
    "_team_lines": "cli_main",
    "_thread_may_use": "core_outbox",
    "_tmux_pane": "handoffs",
    "_unanswered_lines": "cli_main",
    "_wait_for_claims": "core_handover",
    "_wait_for_logs": "core_notices",
    "adopt": "protocol",
    "by_user_allowed": "protocol",
    "caller_session": "sessions",
    "cc_messages": "handoffs",
    "claim_replies": "protocol",
    "claim_text": "handoffs",
    "codex_messages": "handoffs",
    "codex_stop": "core_outbox",
    "conditions": "core_notices",
    "connect": "db",
    "delivery_state": "core_send",
    "extend": "protocol",
    "finish": "protocol",
    "flush_notices": "core_notices",
    "gate": "protocol",
    "get_conv": "protocol",
    "get_session": "sessions",
    "handover_accept": "core_handover",
    "handover_cancel": "core_handover",
    "handover_checks": "core_handover",
    "handover_offer": "core_handover",
    "inbox_text": "cli_main",
    "install_hooks": "cli_main",
    "lineage_swap": "handoffs",
    "load_roster": "core_roster",
    "log_text": "cli_main",
    "main": "cli_main",
    "mark_stale_reserved": "protocol",
    "note_venv_was_broken": "cli_main",
    "notify_codex_seen": "core_notices",
    "open_blocks": "protocol",
    "open_conversation": "protocol",
    "open_handoffs": "handoffs",
    "open_messages": "core_notices",
    "outbox_write": "core_outbox",
    "pane_key": "handoffs",
    "pending_notices": "core_notices",
    "pi_delivery_state": "adapters_module",
    "pred_tail": "handoffs",
    "project_id": "sessions",
    "record_notices": "core_notices",
    "register_claude": "sessions",
    "register_pi": "sessions",
    "reply_state": "views",
    "reserve": "protocol",
    "resolve_resend": "core_send",
    "roster_text": "cli_main",
    "send": "core_send",
    "session_by_native": "sessions",
    "session_start": "handoffs",
    "session_start_main": "handoffs",
    "standup_text": "cli_main",
    "start_text": "handoffs",
    "start_watcher": "core_notices",
    "status_text": "cli_main",
    "tokens": "handoffs",
    "upsert_session": "sessions",
    "venv_marker": "cli_main",
    "version": "cli_main",
    "waive": "core_notices",
    "watch": "core_notices",
    "watch_lock": "cli_main",
    "whoami": "cli_main",
    "wrap_main": "cli_main",
    "write_delivery_report": "core_outbox",
    "write_handoff": "handoffs",
}

# PX2 §3.1: the exact facade-resolved exemption set. This name is still read as a bare global by at least one
# function defined in anjir.py (checked by AST in tests/test_support.py), so the frozen F6/F7/F8 facade
# allow-lists legitimately admit a facade patch of it. The guard permits set/delete of exactly these names and
# rejects every other mapped name. F13: only `project_id` is still read as a bare global in `anjir.py` (by
# `doctor`); `register_claude` and `send` left with `main`. A later slice must not keep an exemption without a
# bare-global reader.
FACADE_RESOLVED_EXEMPTIONS = {"project_id"}


class _MapFacadeGuard(types.ModuleType):
    def __setattr__(self, name, value):
        if name in MOVED_NAME_OWNERS and name not in FACADE_RESOLVED_EXEMPTIONS:
            raise AssertionError(
                f"moved name {name!r} must be patched on {MOVED_NAME_OWNERS[name]}.{name}")
        super().__setattr__(name, value)

    def __delattr__(self, name):
        if name in MOVED_NAME_OWNERS and name not in FACADE_RESOLVED_EXEMPTIONS:
            raise AssertionError(
                f"moved name {name!r} must be patched on {MOVED_NAME_OWNERS[name]}.{name}")
        super().__delattr__(name)


if not isinstance(anjir, _MapFacadeGuard):
    anjir.__class__ = _MapFacadeGuard
from anjirlib.core import roster as core_roster
import anjirlib.core.notices
import anjirlib.core.occupancy as occupancy
import anjirlib.core.protocol as protocol

# PX4 R1/R2: the single shared test-environment seam. `unittest.TestCase.run` is wrapped once at import so
# every test — a `Base` subclass or a direct `unittest.TestCase` — has inherited harness identity, the seat
# tag, and tmux addressing removed before its setup/body, and restored to the exact prior value-or-absence.
# Marker names come from the production tuple; ANJIR_SEAT_RUN and TMUX/TMUX_PANE are separate isolation inputs
# and are never added to `protocol.HARNESS_ENV_MARKERS`. The import-time seat context below remains available
# only to socket-fixture selection, so product hook code still sees the cleared tag.
# SO2a Task 1: the seam also gives every test a per-method temporary HOME/ANJIR_HOME/ANJIR_PI_HOME under
# `.devrun/so2/` and clears the installation overrides (ANJIR_DB/ANJIR_VENV/CLAUDE_HOME/CODEX_HOME) before
# setup, so no test can read the user's live home or served database. A marker a test sets inside its body is
# untouched until the normal restoration. The global tempfile root is left alone: `Base.tmp` stays outside
# the clone so git-based fixtures (`test_db`, `test_cli`, `test_foundation`) still see no enclosing repo;
# fixtures that need a short socket root (PI sockets) use `fixture_root`; `so2_short_root` is left to
# `test_config_cli_so2a`.
_ISOLATED_ENV_NAMES = protocol.HARNESS_ENV_MARKERS + ("ANJIR_SEAT_RUN", "TMUX", "TMUX_PANE")
_ISOLATED_CLEARED_NAMES = ("ANJIR_DB", "ANJIR_VENV", "CLAUDE_HOME", "CODEX_HOME")
_ISOLATED_HOME_NAMES = ("HOME", "ANJIR_HOME", "ANJIR_PI_HOME")
_SO2_RUN_ROOT = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), ".devrun", "so2")
_SO2_SOCKET_ROOT = os.path.join(_SO2_RUN_ROOT, "s")
_REAL_HOME = os.path.expanduser("~")  # captured before the run wrapper installs any isolated HOME
# A test simulating a different seat area must override this support context as well as its environment;
# patching TMPDIR alone intentionally does not redirect a real suite's retained fixture area.
_SUITE_SEAT_CONTEXT = ((os.environ.get("ANJIR_SEAT_RUN"), os.environ.get("TMPDIR"))
                       if os.environ.get("ANJIR_SEAT_RUN") and os.environ.get("TMPDIR") else None)
_ORIGINAL_TESTCASE_RUN = unittest.TestCase.run


def so2_short_root(prefix="pi-"):
    """SO2a Task 1: a per-fixture root under `.devrun/so2/s` returned relative to the implementation root.

    This checkout's absolute path is long, so a socket bound at `<root>/pi/<native_id>/anjir.sock` would
exceed the ~104-byte AF_UNIX limit if the root were absolute. Returning the path relative to the current
    working directory keeps the bind string short; the suite always runs from the implementation root.
    """
    os.makedirs(_SO2_SOCKET_ROOT, exist_ok=True)
    return os.path.relpath(tempfile.mkdtemp(dir=_SO2_SOCKET_ROOT, prefix=prefix), os.getcwd())


# PX8 §14 (R16/R17, AC14): the suite's short socket fixture root. AF_UNIX `sun_path` is 104 bytes
# including the terminating NUL, so every fixture endpoint is byte-checked against 103 before a bind.
SUN_PATH_MAX = 103
FIXTURE_COMPONENT_MAX = 9  # the mkdtemp component, slash included (spec §14's command convention)
FIXTURE_SUFFIX_MAX = 51  # the outside-seat suffix budget (spec §14: 43 + 9 + 51 = 103)


def in_seat():
    """Whether fixture selection has a seat area (the inherited context survives hook isolation)."""
    return bool(_SUITE_SEAT_CONTEXT or (os.environ.get("ANJIR_SEAT_RUN") and os.environ.get("TMPDIR")))


def fixture_socket(path, what="fixture socket"):
    """Byte-check one fixture endpoint against the AF_UNIX budget before any bind (spec §14).

    The complete path is always checked against 103 bytes. Inside a seat the run area is the root, so the
    suffix below it must also fit the spec's 51-byte budget (43-byte area + 51 = 94); outside a seat the
    mkdtemp component carries that part of the budget instead (`fixture_root` checks it).
    """
    size = len(os.fsencode(path))
    if size > SUN_PATH_MAX:
        raise AssertionError(f"{what} {path!r} is {size} bytes; the sun_path budget is {SUN_PATH_MAX}")
    if in_seat():
        area_dir = _SUITE_SEAT_CONTEXT[1] if _SUITE_SEAT_CONTEXT else os.environ["TMPDIR"]
        area = os.fsencode(os.path.realpath(area_dir).rstrip("/"))
        suffix = os.fsencode(path)[len(area):]
        # The 103-byte check above already bounds this; naming the remaining budget keeps the diagnostic useful
        # when a fixture root moves (spec §14's in-seat example is a 43-byte area plus a 51-byte suffix).
        if len(suffix) > SUN_PATH_MAX - len(area) - 1:
            raise AssertionError(f"{what} {path!r} has a {len(suffix)}-byte suffix below the run area; the "
                                 f"budget is {SUN_PATH_MAX - len(area) - 1}")
    return path


def fixture_tmpdir():
    """The seat's TMPDIR when set (the run area inside a seat), else the platform temp directory."""
    return os.environ.get("TMPDIR") or tempfile.gettempdir()


def fixture_root(case, tag=""):
    """The owned short fixture root for a socket-bearing test (spec §14, AC14).

    Inside a seat (`ANJIR_SEAT_RUN` and `TMPDIR` both set) the root is the run area itself: no extra random
    parent, no extra child directory, and cleanup never removes the area (only each fixture's own socket/file,
    which the tests register individually). The distinct fixture identity is then the socket/file suffix, which
    `fixture_socket` byte-checks against the remaining budget. `tag` names the fixture in the outside-seat
    branch's diagnostics only. Outside a seat a short `tempfile.mkdtemp(prefix='', dir=TMPDIR)` is used, its
    9-byte component is checked before anything binds, and cleanup removes that whole owned directory.
    """
    if in_seat():
        return os.path.realpath(_SUITE_SEAT_CONTEXT[1] if _SUITE_SEAT_CONTEXT else os.environ["TMPDIR"])
    root = tempfile.mkdtemp(prefix="", dir=fixture_tmpdir())
    component = os.sep + os.path.basename(root)
    if len(os.fsencode(component)) > FIXTURE_COMPONENT_MAX:
        shutil.rmtree(root, ignore_errors=True)
        raise AssertionError(f"fixture {tag or 'root'}: component {component!r} exceeds "
                             f"{FIXTURE_COMPONENT_MAX} bytes")
    case.addCleanup(shutil.rmtree, root, True)
    return root


def fixture_child(case, root, *names):
    """One fixture-specific child of a fixture root, cleaned up per owned child only (spec §14, AC14).

    Inside a seat the root is the run area, which is never removed: only this fixture's own child subtree is
    cleared first (so a previous test in the same area leaves nothing behind) and removed afterwards. Outside a
    seat the whole mkdtemp root already belongs to this test, so the child needs no separate cleanup.
    """
    path = os.path.join(root, *names)
    if in_seat():
        shutil.rmtree(path, ignore_errors=True)

        def remove_owned():
            shutil.rmtree(path, ignore_errors=True)
            # The fixture-owned intermediate (`pi/`) is removed only once empty, and never the area itself.
            parent = os.path.dirname(path)
            if parent != os.path.realpath(root):
                try:
                    os.rmdir(parent)
                except OSError:
                    pass

        case.addCleanup(remove_owned)
    return path


# PX8 Task 11 (R15/AC12): the seat-hook poison doubles. A hook entry point swallows exceptions by contract
# (`handoffs.session_start_main` catches `BaseException`), so a raised poison alone could be hidden; every
# access is therefore *recorded* before it raises, and the recorded list is the assertion channel: a hook that
# touched stdin, the database, an adapter or its clock is caught even when its caller swallowed the error.
class _PoisonAccess:
    """A poison double: every attribute, item or call access is appended to `log`, then raises AssertionError."""

    def __init__(self, log, label):
        object.__setattr__(self, "_log", log)
        object.__setattr__(self, "_label", label)

    def _hit(self, what):
        self._log.append(f"{self._label}{what}")
        raise AssertionError(f"seat hook touched {self._label}{what}")

    def __getattr__(self, name):
        self._hit("." + name)

    def __getitem__(self, key):
        self._hit(f"[{key!r}]")

    def __call__(self, *args, **kwargs):
        self._hit("()")

    def __bool__(self):
        # Evaluating the object is itself an access: `adapters or DEFAULT` and `stdin or sys.stdin` both read the
        # caller-supplied object, so a hook that reaches either expression has touched it.
        self._hit(".__bool__")


@contextlib.contextmanager
def _seat_tag(value):
    """Set `ANJIR_SEAT_RUN` to VALUE for the block; VALUE None removes it (the unset case). Restored after."""
    if value is None:
        with mock.patch.dict(os.environ):
            os.environ.pop("ANJIR_SEAT_RUN", None)
            yield
    else:
        with mock.patch.dict(os.environ, {"ANJIR_SEAT_RUN": value}):
            yield


def _run_with_isolated_environment(case, result=None):
    """Snapshot, remove/set, run the original `TestCase.run`, and restore every touched name."""
    touched = _ISOLATED_ENV_NAMES + _ISOLATED_CLEARED_NAMES + _ISOLATED_HOME_NAMES
    saved = {name: os.environ.get(name) for name in touched}
    os.makedirs(_SO2_RUN_ROOT, exist_ok=True)
    root = tempfile.mkdtemp(dir=_SO2_RUN_ROOT, prefix="run-")
    try:
        for name in _ISOLATED_ENV_NAMES + _ISOLATED_CLEARED_NAMES:
            os.environ.pop(name, None)
        home = os.path.join(root, "home")
        os.makedirs(home)
        os.environ["HOME"] = home
        os.environ["ANJIR_HOME"] = os.path.join(root, "anjir-home")
        os.environ["ANJIR_PI_HOME"] = os.path.join(root, "pi-home")
        # PX8 §14 merge: TMPDIR stays the suite's own short, git-free directory (PX8 pins it outside every git
        # tree and byte-budgets socket fixtures below it), so the SO2a per-test `.devrun/so2` TMPDIR is not set.
        return _ORIGINAL_TESTCASE_RUN(case, result)
    finally:
        shutil.rmtree(root, ignore_errors=True)
        for name, value in saved.items():
            if value is None:
                os.environ.pop(name, None)
            else:
                os.environ[name] = value


unittest.TestCase.run = _run_with_isolated_environment


def _old_usr_python3():
    """Path to /usr/bin/python3 when it exists and predates our 3.12 floor, else None (skips the guard test)."""
    path = "/usr/bin/python3"
    if not os.path.exists(path):
        return None
    try:
        out = subprocess.run([path, "-c", "import sys; print(sys.version_info[0], sys.version_info[1])"],
                             capture_output=True, text=True, timeout=10, check=True)
        major, minor = (int(x) for x in out.stdout.split())
    except Exception:
        return None
    return path if (major, minor) < (3, 12) else None


_OLD_USR_PY3 = _old_usr_python3()


def empty_defaults():
    """SO2a Task 5 test-only helper: an empty valid shipped-defaults object for fixtures that intentionally
    need an empty installation (snapshot tests). Patches the codec loader locally, never a runtime override."""
    return mock.patch("anjirlib.core.config_codec.load_defaults",
                      return_value={"version": "0.0.0", "entities": []})


def seed_config(conn, text="", *, replace=True):
    """SO2a Task 5/6 test-only helper: seed the served sibling `config.db` user layer from first-cut roster
    text, so roster-backed fixtures keep working after the runtime cutover.

    The retired `roster.toml` is no longer a runtime source; this helper writes the **user** rows through the
    guarded `config_store.apply` engine (Task 6) under a test-only terminal-authority patch. The authority
    patch and the removal-guard bypass are confined to this helper (never a marker weakening, never a
    production bypass): a fixture seeds the user layer for the scenario it is about to construct, and the
    removal/reference guards are product behavior asserted by q21/q22, not by fixture setup. An empty `text`
    seeds no user rows (defaults remain available). It requires a served file-backed connection.
    """
    import tomllib
    from anjirlib.core import config_codec, config_store, paths, protocol, roster as core_roster

    path = paths.config_file(conn)
    assert path is not None, "seed_config needs a served file-backed connection"
    defaults = config_codec.load_defaults()
    roster_path = os.path.join(os.path.dirname(path), "roster.toml")
    entities = []
    if text:
        try:
            # The first-cut parser reads `[team]` from the file itself, so write the retired sibling first;
            # it stays only as a parser-test input and is never a runtime source.
            with open(roster_path, "w", encoding="utf-8") as handle:
                handle.write(text)
            parsed = core_roster._configuration_from_data(roster_path, tomllib.loads(text))
            entities = config_store._records_from_parsed(parsed, layer="seed", defaults=defaults)
        except (tomllib.TOMLDecodeError, core_roster.RosterError, config_codec.AnjirError):
            # SO2a §3.4: an invalid roster is never a runtime source; a test writing one keeps the last
            # valid user layer (the file itself is still written for the parser tests).
            return
    with mock.patch.object(protocol, "by_user_allowed", return_value=True), \
            mock.patch.object(config_store, "_removal_guards", return_value=None):
        config_store.apply(conn, entities, replace=replace, event="config_import",
                           detail={"path": roster_path, "seed": True})


class Base(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = os.path.join(self.tmp.name, "state.db")
        # C1 (Fable N-4): every test uses its own database path, so load_roster() never reads the user's real
        # ~/.anjir/roster.toml; patch.dict restores the whole environment when the test ends. SO2a Task 1:
        # the per-test environment patch and the isolated homes are installed *before* the first connect.
        env = mock.patch.dict(os.environ, {"ANJIR_DB": self.db})
        env.start()
        self.addCleanup(env.stop)
        # never read the real machine's transcripts/rollouts while testing
        self._prev_homes = {k: os.environ.get(k) for k in ("CLAUDE_HOME", "CODEX_HOME")}
        self.addCleanup(self._restore_homes)
        for k in ("CLAUDE_HOME", "CODEX_HOME"):
            os.environ[k] = os.path.join(self.tmp.name, k.split("_")[0].lower())
        self.conn = anjir.connect(self.db)
        # B2a: never start a real detached watcher from a unit test. F8: start_watcher moved to
        # anjirlib.core.notices, so the shared patch targets the core seam (no create=True: a misspelt
        # target must fail rather than be created silently).
        p = mock.patch.object(anjirlib.core.notices, "start_watcher")
        self.start_watcher = p.start()
        self.addCleanup(p.stop)

    def _restore_homes(self):
        for k, v in self._prev_homes.items():
            if v is None:
                os.environ.pop(k, None)
            else:
                os.environ[k] = v

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()


class Fake:
    """Adapter double: records deliveries; alive/model/failure configurable per native_id."""
    def __init__(self, model="fake-model", dead=(), fail=(), conn_err=()):
        self.sent, self.model, self.dead, self.fail, self.conn_err = [], model, set(dead), set(fail), set(conn_err)
        self.calls = 0

    busy = frozenset()

    def is_mid_turn(self, s):
        return s["native_id"] in self.busy

    def current_model(self, s):
        return self.model

    def is_alive(self, s):
        return s["native_id"] not in self.dead

    def deliver(self, s, text):
        self.calls += 1
        if s["native_id"] in self.conn_err:
            raise ConnectionRefusedError("refused")
        if s["native_id"] in self.fail:
            raise anjir.AnjirError("codex queue failed: x")
        self.sent.append((s["native_id"], text))


class FakeCodex(Fake):
    def __init__(self, started=None, **kw):
        super().__init__(**kw)
        self.started = started
        self.saw = False
        self.saw_calls = []

    def turn_started_at(self, thread, turn_id):
        return self.started

    def saw_in_turn(self, thread, since, msg_id, body):
        self.saw_calls.append((thread, since, msg_id, body))
        return self.saw


B2A_COLS = "\n  deadline_at REAL, late INTEGER NOT NULL DEFAULT 0, recipient_log_offset INTEGER, kind TEXT NOT NULL DEFAULT 'message',"


CLAUDE_PREFIX = "Another Claude session sent a message:\n"


class FakeLog(Fake):
    """Fake adapter whose sessions have a harness log file: <dir>/<native_id>.jsonl."""
    def __init__(self, logdir, **kw):
        super().__init__(**kw)
        self.logdir = logdir

    def log_path(self, s):
        return os.path.join(self.logdir, s["native_id"] + ".jsonl")


def jl(*objs):
    return "".join(json.dumps(o) + "\n" for o in objs)


def c_enqueue(h):
    return {"type": "queue-operation", "operation": "enqueue", "content": h + " rest"}


def c_user(h):
    return {"type": "user", "message": {"role": "user", "content": CLAUDE_PREFIX + h + " rest"}}


C_DEQUEUE = {"type": "queue-operation", "operation": "dequeue", "timestamp": "t", "sessionId": "s"}


C_END = {"type": "assistant", "message": {"stop_reason": "end_turn", "content": []}}


def x_user(h):
    return {"type": "response_item", "payload": {"type": "message", "role": "user",
                                                 "content": [{"type": "input_text", "text": h + " rest"}]}}


X_DONE = {"type": "event_msg", "payload": {"type": "task_complete", "turn_id": "u"}}


class FakeCodexLog(FakeLog):
    def __init__(self, logdir, started=None, **kw):
        super().__init__(logdir, **kw)
        self.started = started

    def turn_started_at(self, thread, turn_id):
        return self.started


B2B_COLS = ("\n  asks_verdict INTEGER NOT NULL DEFAULT 0, verdict TEXT, verdict_superseded_by TEXT,"
            " verdict_waived INTEGER NOT NULL DEFAULT 0, verdict_adopted_by TEXT,")


def in_project_p():
    """SO Task 7: a CLI `register`/`name` under these fixtures binds in the fixture project `p`. The
    §3.4 id grammar needs at least two characters, so `p` remains a direct-SQL fixture id (Task 6)
    and the resolver is patched the way the Task 6 party fixtures already pin projects."""
    return mock.patch.object(sessions_module, "resolve_project", return_value="p")


class VBase(Base):
    """Sessions cc (claude sid), fab (claude fid), terra (codex t1) in project p; conversation c1 (cap 12)."""
    def setUp(self):
        super().setUp()
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("fab", "claude", "fid"), ("terra", "codex", "t1")]:
            sock = f"/tmp/anjir-vbase-{name}.sock" if h == "claude" else None  # a socket-less Claude row is "?" (N-2)
            anjir.upsert_session(self.conn, name, h, nid, sock, "/w", None, "t", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        anjir.open_conversation(self.conn, "c1", "p", max_hops=12)

    def project_p(self):
        return in_project_p()

    def write_roster(self, text):
        # SO2a Task 5: roster.toml is no longer a runtime source. The parser tests still read the file;
        # runtime fixtures seed the served sibling config.db user layer instead.
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            f.write(text)
        seed_config(self.conn, text)

    def send(self, frm, to, text, conv="c1", **kw):
        return anjir.send(self.conn, conv, frm, to if isinstance(to, list) else [to], text, adapters=self.ad, **kw)[0]

    def row(self, mid, rcpt):
        return self.conn.execute("SELECT * FROM messages WHERE msg_id=? AND recipient=?", (mid, rcpt)).fetchone()

    def mark(self, mid, **cols):
        for k, v in cols.items():
            self.conn.execute(f"UPDATE messages SET {k}=? WHERE msg_id=?", (v, mid))

    def blocked(self):
        """cc asks terra; terra answers blocking. Returns (question, block)."""
        q = self.send("cc", "terra", "please review")
        b = self.send("terra", "cc", "blocking: fix x", reply_to=[q])
        self.mark(b, verdict="blocking")
        return q, b

    def blocks(self, requester="cc"):
        return [x["msg_id"] for x in anjir.open_blocks(self.conn, requester=requester)]


class RBase(Base):
    """C1 (SO Task 12): sessions cc (claude), terra (codex) in project p; ANJIR_DB set so the served roster is
    found. `take_seat` gives a session an active occupancy so the §3.12 effective-project views (roster/whoami/
    status/standup) resolve a seat through the party view rather than `sessions.name == seat`."""
    def setUp(self):
        super().setUp()
        os.environ["ANJIR_DB"] = self.db
        self.addCleanup(os.environ.pop, "ANJIR_DB")
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        for name, h, nid in [("cc", "claude", "sid"), ("terra", "codex", "t1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))

    def take_seat(self, handle, seat):
        """§3.6: give the session an active occupancy at `seat@p`, so the seat is reached by party lookup."""
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, handle), seat, None, "register")

    def project_p(self):
        return in_project_p()

    def write_roster(self, text):
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            f.write(text)
        seed_config(self.conn, text)


class HFake(FakeCodex):
    """C3: FakeCodex (so codex_stop works) plus a Claude permission mode per native id, default auto."""
    def __init__(self, **kw):
        super().__init__(**kw)
        self.modes = {}

    def permission_mode(self, s):
        return self.modes.get(s["native_id"], "auto")


class HBase(Base):
    """C3 (SO Task 10): holder handle `claude-aaaa1111` holds seat address `pm@p`; receiver handle
    `claude-bbbb2222` (claude bbbb2222-rx) is ready; `claude-cccc3333` (claude cccc3333-fab) is a backup;
    terra (codex t1). A served roster.toml is written beside the ledger, so `config.effective` reads it."""
    SEATS = {"pm": {"nickname": "Om Pusing", "position": "PM", "character": None, "duties": None,
                    "profile": "You are the PM."}}

    def setUp(self):
        super().setUp()
        self.fake = HFake(started=time.time() - 60)
        self.ad = {"claude": self.fake, "codex": self.fake}
        p0 = in_project_p()  # binds resolve to fixture project p
        p0.start()
        self.addCleanup(p0.stop)
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as handle:
            handle.write('[seats.pm]\nnickname = "Om Pusing"\nposition = "PM"\nprofile = "You are the PM."\n'
                         '[seats.ba]\nnickname = "B A"\nposition = "BA"\n')
        seed_config(self.conn, '[seats.pm]\nnickname = "Om Pusing"\nposition = "PM"\nprofile = "You are the PM."\n'
                              '[seats.ba]\nnickname = "B A"\nposition = "BA"\n')
        for name, h, nid in [("claude-aaaa1111", "claude", "aaaa1111-pm"),
                             ("claude-bbbb2222", "claude", "bbbb2222-rx"),
                             ("fab", "claude", "cccc3333-fab"), ("terra", "codex", "t1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
            # SO Task 6 D12: a project-scoped send needs a non-null project, so the fixture is project p.
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        # SO Task 10: the pm seat is an active occupancy of the holder handle, not a session name.
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, "claude-aaaa1111"), "pm", None,
                             "register")
        # F3: `_roster_or_warn` (called by status_text) moved to core.roster, so it resolves load_roster there.
        # F13: the facade `load_roster` patch is gone; moved `_send_profile` reads `core_roster.load_roster`.
        p2 = mock.patch.object(core_roster, "load_roster", return_value=self.SEATS)
        p2.start()
        self.addCleanup(p2.stop)
        self.file = os.path.join(self.tmp.name, "remember.md")
        with open(self.file, "w") as f:
            f.write("notes\n")

    def env(self, nid):
        return {"CODEX_THREAD_ID": nid} if nid == "t1" else {"CLAUDE_CODE_SESSION_ID": nid}

    def offer(self, **kw):
        return anjir.handover_offer(self.conn, "pm", self.file, env=self.env("aaaa1111-pm"), **kw)

    def open_offer(self):
        return self.conn.execute("SELECT * FROM handovers WHERE seat='project-manager@p' AND state='open'").fetchone()

    def occ(self, native, harness="claude"):
        return self.conn.execute("SELECT * FROM occupancies WHERE harness=? AND native_id=? AND state='active'"
                                 " ORDER BY started_at DESC, rowid DESC LIMIT 1", (harness, native)).fetchone()

    def take_seat(self, handle, seat, native=None):
        """§3.6: occupy an address for a session, ending the current holder's occupancy first (a simulated
        rebound). Binds the handle when it has no row yet."""
        self.conn.execute("UPDATE occupancies SET state='ended', ended_reason='rebound'"
                          " WHERE seat=? AND state='active'", (occupancy.canonical_seat(seat),))
        if sessions_module.find_session(self.conn, handle) is None:
            anjir.upsert_session(self.conn, handle, "claude", native or handle, None, "/w", None, "t",
                                 adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (handle,))
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, handle), seat, None, "register")

    def sent_to(self, nid):
        return [t for n, t in self.fake.sent if n == nid]

    def events(self, kind):
        return [json.loads(r[0]) for r in self.conn.execute("SELECT detail FROM events WHERE kind=? ORDER BY id",
                                                             (kind,))]


class WBase(Base):
    """C4 (SO Task 10): cc (claude sid) and terra (codex t1) in project p; `self.roster` writes the served
    roster.toml beside the ledger, so both `config.effective` and `core_roster` see the same seats."""
    def setUp(self):
        super().setUp()
        self.fake = Fake()
        self.ad = {"claude": self.fake, "codex": self.fake}
        p0 = in_project_p()
        p0.start()
        self.addCleanup(p0.stop)
        for name, h, nid in [("cc", "claude", "sid"), ("terra", "codex", "t1")]:
            anjir.upsert_session(self.conn, name, h, nid, None, "/w", None, "t", adapters=self.ad)
            self.conn.execute("UPDATE sessions SET project_id='p' WHERE name=?", (name,))
        self._roster = {}
        self._write_roster()
        # F3: `_roster_or_warn` (called by status_text) moved to core.roster, so it resolves load_roster there.
        # F13: the facade `load_roster` patch is gone; moved `_send_profile` reads `core_roster.load_roster`.
        p2 = mock.patch.object(core_roster, "load_roster", side_effect=lambda *a, **k: self._roster)
        p2.start()
        self.addCleanup(p2.stop)
        self.cwd = os.getcwd()

    @property
    def roster(self):
        return self._roster

    @roster.setter
    def roster(self, value):
        self._roster = value
        self._write_roster()

    def _write_roster(self):
        with open(os.path.join(self.tmp.name, "roster.toml"), "w") as f:
            for seat, data in self._roster.items():
                f.write(f"[seats.{seat}]\nnickname = {data['nickname']!r}\nposition = {data['position']!r}\n")
        text = "".join(f"[seats.{seat}]\nnickname = {data['nickname']!r}\nposition = {data['position']!r}\n"
                       for seat, data in self._roster.items())
        seed_config(self.conn, text)

    def take_seat(self, handle, seat):
        """§3.6: give the session an active occupancy at `seat@p` (the handoff key's address)."""
        with anjir.tx(self.conn):
            occupancy.occupy(self.conn, anjir.get_session(self.conn, handle), seat, None, "register")

    def run_main(self, argv, body="", env=None):
        e = {k: v for k, v in os.environ.items() if k not in ("CODEX_THREAD_ID", "CLAUDE_CODE_SESSION_ID")}
        e.update(env if env is not None else {"CLAUDE_CODE_SESSION_ID": "sid"})
        out, err = io.StringIO(), io.StringIO()
        with mock.patch.dict(os.environ, e, clear=True), mock.patch.object(sys, "stdin", io.StringIO(body)), \
             contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = anjir.main(argv)
        return rc, out.getvalue(), err.getvalue()

    def rows(self):
        return self.conn.execute("SELECT * FROM handoffs ORDER BY created_at, rowid").fetchall()

    def transcript(self, sid, final="DONE-MARKER"):
        d = os.path.join(os.environ["CLAUDE_HOME"], "projects", "p")
        os.makedirs(d, exist_ok=True)
        path = os.path.join(d, f"{sid}.jsonl")
        with open(path, "w") as f:
            f.write(json.dumps({"type": "user", "uuid": "u1", "parentUuid": None, "origin": {"kind": "human"},
                                "message": {"role": "user", "content": "please do X"}}) + "\n")
            f.write(json.dumps({"type": "assistant", "uuid": "a1", "parentUuid": "u1",
                                "message": {"role": "assistant", "content": [{"type": "text", "text": final}]}}) + "\n")
        return path
