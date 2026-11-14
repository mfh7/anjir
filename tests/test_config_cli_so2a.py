"""SO2a Task 9: the terminal configuration CLI (R6, R7, R8, R10, R12; AC25, AC26, AC27).

Every fixture lives under the shared per-method `.devrun/so2/` isolation (`tests/support.py`); no test here
reads the user's live home, served store or Pi root. The CLI is driven through `anjir.main` (the real parser
and dispatch) and through `anjirlib.cli.config.run` where a poisoned seam must prove ordering.
"""
import contextlib
import io
import json
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import threading
import tomllib
import unittest
import urllib.error
import urllib.request
from unittest import mock
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
import anjir
import anjirlib.cli.main as cli_main
import anjirlib.core.adapters as adapters_module
import anjirlib.core.config as config
import anjirlib.core.config_codec as config_codec
import anjirlib.core.config_store as config_store
import anjirlib.core.db as db
import anjirlib.core.envelope as core_envelope
import anjirlib.core.identity as identity
import anjirlib.core.occupancy as occupancy
import anjirlib.core.paths as paths
import anjirlib.core.protocol as protocol
import anjirlib.core.send as core_send
import anjirlib.core.sessions as sessions
from anjirlib.api import registry
from anjirlib.core.errors import AnjirError

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
REFUSAL = "config writes need the user's terminal (AD8)"
READONLY_FIX = "config.db missing or not migrated; run any anjir command outside the sandbox once"
VERIFY_FROZEN = os.path.join(REPO_ROOT, "scripts", "verify_frozen_items.py")

# AC30: the production functions that may name or read the retired `roster.toml`. Every entry is a
# documented non-runtime use: the pure first-cut parser module, the one-time version-0 import, the explicit
# terminal `import-roster` command, the stat-only doctor finding, the codec's legacy import and one
# compatibility path helper that reads nothing. No effective/occupancy/views/CLI read is here.
RETIRED_ROSTER_ALLOWED = {
    ("anjirlib/core/roster.py", "roster_path"),
    ("anjirlib/core/roster.py", "_read_roster_file"),
    ("anjirlib/core/roster.py", "_load_configuration"),
    ("anjirlib/core/roster.py", "load_roster"),
    ("anjirlib/core/roster.py", "_roster_or_warn"),
    ("anjirlib/core/roster.py", "team_name"),
    ("anjirlib/core/config_codec.py", "load_roster"),
    ("anjirlib/core/config_store.py", "_import"),
    ("anjirlib/core/config_store.py", "ensure"),
    ("anjirlib/core/config_store.py", "_report_skipped"),  # one diagnostic line, reads nothing
    ("anjirlib/core/config.py", "import_roster"),
    ("anjirlib/core/config.py", "doctor_findings"),
    ("anjirlib/core/seat_recorder.py", "_served_roster_path"),
}
# AC30: the only production call sites of the served-store snapshot reader. `effective` (and the helpers
# built on it) is the sole production seat/actor seam; `cli/config.py` reads the user layer to export it.
SNAPSHOT_READ_ALLOWED = {
    ("anjirlib/core/db.py", "connect"),  # startup readiness/initialization (§3.2), not a seat/actor read
    ("anjirlib/core/config_store.py", "ensure"),  # its own readiness path
    ("anjirlib/core/config_store.py", "read"),  # the snapshot reader itself
    ("anjirlib/core/config_store.py", "automatic_import_outcome"),  # its automatic-outcome seam (Fix 8)
    ("anjirlib/core/config.py", "effective"),
    ("anjirlib/core/config.py", "_user_layer"),
    ("anjirlib/core/config.py", "doctor_findings"),
    ("anjirlib/cli/config.py", "_cmd_export"),
    ("anjirlib/core/sync.py", "local_records"),  # SYNC R9: the user layer, read-only, to publish a seat snapshot
}


def _cli_config():
    """Import the new module at call time: the RED run must discover one method and fail for the missing
    module, never zero tests from a module-level import accident."""
    import anjirlib.cli.config as module
    return module


def _pi_delivery_state(conn, message_row):
    """The production delivery-state read for one stored message through the real adapter registry (the
    same call `views.reply_state` makes), so the queued/busy/seen/unmatched mapping is the product's."""
    return core_send.delivery_state(conn, message_row, adapters_module.ADAPTERS)


# --------------------------------------------------------------------------- fixture records
def _record(kind, entity_id, body, *, base=None, legacy_seat=None):
    return {"kind": kind, "id": entity_id, "body": body, "base": base, "legacy_seat": legacy_seat}


def _seat(seat_id, *, position, nickname=None, character=None, duties=None, profile=None,
          expertise=None, actors=None, base=None):
    return _record("seat", seat_id, {"position": position, "nickname": nickname, "character": character,
                                     "duties": duties, "profile": profile,
                                     "expertise": list(expertise or []), "actors": list(actors or [])},
                   base=base)


def _actor(actor_id, *, name, model="provider/model-1", persona="", base=None):
    return _record("actor", actor_id, {"name": name, "model": model, "persona": persona}, base=base)


def _setting(value, base=None):
    return _record("setting", "team.name", {"value": value}, base=base)


# A small immutable default release: the shipped seats are replaced only by this fixture's patch.
DEFAULTS = {
    "version": "9.9.9",
    "entities": [
        _seat("alpha", position="Alpha Role", nickname="Alpha", actors=[]),
        _seat("beta", position="Beta Role", nickname="Beta", actors=["d-actor"]),
        _actor("d-actor", name="Default Actor", model="provider/model-1", persona="d"),
        _setting("Default Team"),
    ],
}

USER_ENTITIES = [
    _seat("alpha", position="Alpha Role", nickname="Alpha", character="alpha persona", duties="x",
          profile="p", expertise=["a"], actors=["u-actor"], base="alpha@9.9.9"),
    _seat("gamma", position="Gamma Role", nickname="Gamma", actors=["u-actor"]),
    _actor("u-actor", name="User Actor", model="provider/model-2", persona="u\n"),
    _setting("User Team"),
]

# Exact human `show` entity lines (§3.5): kind, ID, source label, canonical compact sorted-key body JSON.
# ROSTER R6: every effective seat also carries division, reports_to and allowed_models (filled when absent).
SHOW_SEAT_ALPHA = ('seat alpha source=user override of alpha@9.9.9 {"actors":["u-actor"],"allowed_models":[],'
                   '"character":"alpha persona","division":null,"duties":"x","expertise":["a"],'
                   '"nickname":"Alpha","position":"Alpha Role","profile":"p","reports_to":null}')
SHOW_SEAT_BETA = ('seat beta source=default {"actors":["d-actor"],"allowed_models":[],"character":null,'
                  '"division":null,"duties":null,"expertise":[],"nickname":"Beta","position":"Beta Role",'
                  '"profile":null,"reports_to":null}')
SHOW_ACTOR_DEFAULT = ('actor d-actor source=default {"model":"provider/model-1","name":"Default Actor",'
                      '"persona":"d"}')
SHOW_ACTOR_USER = 'actor u-actor source=user {"model":"provider/model-2","name":"User Actor","persona":"u\\n"}'
SHOW_SETTING = ('setting team.name source=user override of team.name@9.9.9 {"value":"User Team"}')

PROJECT_TEXT = 'schema = 1\nid = "pcli"\nseats = ["alpha", "beta", "ghost"]\n'

# q29's explicit project selection: the recorded pointer names the configuration-backed Pi seat.
PI_PROJECT_ID = "pq29"
PI_PROJECT_TEXT = 'schema = 1\nid = "pq29"\nseats = ["q29seat"]\nactors = ["q29actor"]\n'
PI_ROSTER_TEXT = ('[seats.q29seat]\nposition = "Q29 Role"\nnickname = "Q29"\nactors = ["q29actor"]\n\n'
                  '[actors.q29actor]\nname = "Q29 Actor"\nmodel = "prov/q29"\npersona = "q29 persona\\n"\n')

ROSTER_TEXT = '''[team]
name = "Roster Team"
[seats.rosterseat]
position = "Roster Role"
nickname = "Roster Nick"
'''


def _inside_work_tree(path):
    """SO2a Fix 5: True when `path` sits inside a git work tree, proved by a bounded `git rev-parse
    --show-toplevel` that succeeds there. The probe never reads the user's global git configuration and
    a missing git is not a work tree (the product's own discovery would find none either)."""
    try:
        probe = subprocess.run(["git", "rev-parse", "--show-toplevel"], cwd=path, timeout=10,
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    except OSError:
        return False
    return probe.returncode == 0


def _system_temp_root():
    """`tempfile.gettempdir()` as if TMPDIR/TEMP/TMP were unset: the OS default temporary root."""
    saved = tempfile.tempdir
    saved_env = {name: os.environ.pop(name, None) for name in ("TMPDIR", "TEMP", "TMP")}
    try:
        tempfile.tempdir = None
        return os.path.realpath(tempfile.gettempdir())
    finally:
        tempfile.tempdir = saved
        for name, value in saved_env.items():
            if value is not None:
                os.environ[name] = value


def _non_git_root(preferred, prefix="anjir-project-"):
    """SO2a Fix 5: a fresh temporary root proved to sit outside every git work tree.

    §3.4 enforces the git-index rule only for a project file inside a work tree, so a project fixture
    created under a work tree is refused by the product (`... is not in the git index`) whenever TMPDIR
    points inside a checkout. Each candidate is accepted only when `git rev-parse --show-toplevel`
    (`timeout=10`) fails in it: the test temp root first, then the OS default temporary root (TMPDIR,
    TEMP and TMP ignored) when the test temp root is itself inside a work tree. A run with no
    non-git temporary root available fails here as a fixture error, never as a product outcome.
    """
    for base in (os.path.realpath(preferred), _system_temp_root()):
        if base and not _inside_work_tree(base):
            return tempfile.mkdtemp(dir=base, prefix=prefix)
    raise AssertionError(f"no temporary root outside a git work tree (tried {preferred!r})")


class _Stdin:
    """A stdin double: `isatty` is the terminal authority input, any read is a product failure."""

    def __init__(self, tty):
        self._tty = tty
        self.reads = 0

    def isatty(self):
        return self._tty

    def read(self, *args, **kwargs):
        self.reads += 1
        raise AssertionError("the config subtree must never read stdin")

    def readline(self, *args, **kwargs):
        self.reads += 1
        raise AssertionError("the config subtree must never read stdin")


class _NoAdapters(dict):
    """A §3.6 read spy: any adapter lookup from the configuration read is a product failure."""

    def __getitem__(self, key):
        raise AssertionError(f"config_show consulted adapter {key!r}")

    def get(self, key, default=None):
        raise AssertionError(f"config_show consulted adapter {key!r}")


class TestConfigCliSO2a(unittest.TestCase):
    def setUp(self):
        self.root = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.root, ignore_errors=True)
        self.served = os.path.join(self.root, "served")
        os.makedirs(self.served)
        self.state = os.path.join(self.served, "state.db")
        self.config_path = os.path.join(self.served, "config.db")
        self.env = mock.patch.dict(os.environ, {"ANJIR_DB": self.state})
        self.env.start()
        self.addCleanup(self.env.stop)
        self.defaults = mock.patch.object(config_codec, "load_defaults",
                                          side_effect=lambda: json.loads(json.dumps(DEFAULTS)))
        self.defaults.start()
        self.addCleanup(self.defaults.stop)
        self.stdin = _Stdin(tty=False)
        self.stdin_patch = mock.patch.object(sys, "stdin", self.stdin)
        self.stdin_patch.start()
        self.addCleanup(self.stdin_patch.stop)

    # ------------------------------------------------------------------ helpers
    def _connect(self):
        return db.connect(self.state)

    def _seed(self, entities=USER_ENTITIES, *, replace=False):
        """Seed the user layer through the guarded engine under a test-only authority patch."""
        conn = self._connect()
        try:
            with mock.patch.object(protocol, "by_user_allowed", return_value=True):
                return config_store.apply(conn, entities, replace=replace, event="config_import")
        finally:
            conn.close()

    def _project_dir(self, text=PROJECT_TEXT, name="proj"):
        # SO2a Fix 5: the project root is proved to sit outside any git work tree (see `_non_git_root`),
        # so §3.4's git-index rule never turns this fixture into a product refusal; it is the fixture's
        # own temporary root when TMPDIR is outside a checkout.
        if not _inside_work_tree(self.root):
            root = self.root
        else:
            root = _non_git_root(self.root)
            self.addCleanup(shutil.rmtree, root, ignore_errors=True)
        directory = os.path.join(root, name)
        os.makedirs(os.path.join(directory, ".anjir"), exist_ok=True)
        with open(os.path.join(directory, ".anjir", "project.toml"), "w", encoding="utf-8") as handle:
            handle.write(text)
        return directory

    def _run(self, argv, *, cwd=None, tty=False, env=None):
        """Run `anjir <argv>` capturing stdout/stderr; returns `(rc, stdout, stderr)`."""
        out, err = io.StringIO(), io.StringIO()
        self.stdin._tty = tty
        previous = os.getcwd()
        stack = mock.patch.dict(os.environ, env or {})
        try:
            with stack, contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                if cwd is not None:
                    os.chdir(cwd)
                rc = anjir.main(list(argv))
        finally:
            os.chdir(previous)
            self.stdin._tty = False
        return rc, out.getvalue(), err.getvalue()

    def _tree(self, directory):
        out = {}
        for base, _dirs, files in os.walk(directory):
            for name in sorted(files):
                full = os.path.join(base, name)
                with open(full, "rb") as handle:
                    out[os.path.relpath(full, directory)] = handle.read()
        return out

    def _config_ledger(self):
        """The configuration rows/events only: a read may open the state file, it may never change config."""
        return self._ledger()

    def _ledger(self):
        conn = sqlite3.connect(self.config_path, isolation_level=None)
        try:
            rows = conn.execute("SELECT kind,id,body,base,legacy_seat,ordinal,updated_by FROM entities"
                                " ORDER BY kind,ordinal").fetchall()
            events = conn.execute("SELECT kind,detail FROM config_events ORDER BY id").fetchall()
            version = conn.execute("PRAGMA user_version").fetchone()[0]
            return version, rows, events
        finally:
            conn.close()

    def _assert_one_diagnostic(self, rc, out, err, *, code=2):
        self.assertEqual(rc, code)
        self.assertEqual(out, "")
        lines = err.splitlines()
        self.assertEqual(len(lines), 1, err)
        self.assertTrue(lines[0].startswith("anjir"), lines[0])
        return lines[0]

    # ------------------------------------------------------------------ q25
    def test_q25_show_outputs(self):
        """AC25: exact human/JSON show order/layers/base/selection/hash; cwd resolve_project; a malformed
        pointer exits 2; the wire result carries no retired-file error."""
        self._seed()
        project = self._project_dir()

        rc, out, err = self._run(["config", "show"], cwd=project)
        self.assertEqual((rc, err), (0, ""), err)
        lines = out.splitlines()
        expected = ["project pcli", SHOW_SEAT_ALPHA, SHOW_SEAT_BETA, SHOW_ACTOR_DEFAULT, SHOW_ACTOR_USER,
                    SHOW_SETTING, "ignored seat ghost"]
        self.assertEqual(lines[:len(expected)], expected)
        self.assertEqual(len(lines), len(expected) + 1, lines)
        # the hash line is the last line and equals the effective hash (no suffix, no metadata)
        conn = self._connect()
        try:
            data = config.show_data(conn, "pcli")
        finally:
            conn.close()
        self.assertEqual(lines[-1], f"hash {data['hash']}")
        self.assertRegex(data["hash"], r"^[0-9a-f]{16}$")
        # gamma is a user-only seat but the project selection excludes it: it is not displayed
        self.assertEqual(sorted(data["seats"]), ["alpha", "beta"])
        self.assertEqual(data["sources"]["seat"],
                         {"alpha": {"layer": "user", "base": "alpha@9.9.9"},
                          "beta": {"layer": "default", "base": None}})
        self.assertEqual(data["selection"], {"schema": 1, "id": "pcli",
                                             "seats": ["alpha", "beta", "ghost"]})

        rc, out, err = self._run(["config", "show", "--json"], cwd=project)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertTrue(out.endswith("\n") and out.count("\n") == 1, out)
        payload = json.loads(out)
        self.assertEqual(sorted(payload), ["actors", "hash", "ignored", "project_id", "schema",
                                           "seats", "selection", "sources", "team"])
        self.assertNotIn("roster_error", payload)
        self.assertEqual(payload, data)
        self.assertEqual(payload["project_id"], "pcli")
        self.assertEqual(payload["team"], "User Team")
        self.assertEqual(payload["ignored"], [{"kind": "seat", "id": "ghost"}])
        # project selection comes from the cwd through sessions.resolve_project, never a fallback
        self.assertEqual(payload["selection"]["id"], "pcli")
        # team is displayed as setting team.name when present (already asserted in the human lines)

        # a malformed project pointer keeps existing behavior: exit 2, one diagnostic, empty stdout
        bad = self._project_dir('schema = 2\nid = "pcli"\n', name="bad")
        rc, out, err = self._run(["config", "show"], cwd=bad)
        line = self._assert_one_diagnostic(rc, out, err)
        self.assertIn("project.toml", line)

    # ------------------------------------------------------------------ q26
    def test_q26_command_matrix(self):
        """AC26: the real parser/dispatch for all seven arms, exact success lines/counts and diff JSON; bad
        arguments exit 2 with one stderr diagnostic and empty stdout; reads initialize a missing/version-0
        store on a writable open regardless of authority, a read-only readiness refusal is the exact fix,
        and authorized writes then initialize."""
        cli_config = _cli_config()
        # the two §3.5 interfaces: `add_parser(subparsers)` and `run(args) -> int`
        self.assertTrue(callable(cli_config.add_parser))
        self.assertTrue(callable(cli_config.run))
        # (a) grammar: a bare `config`, an unknown flag, a missing/unknown KIND/ID, a missing path/flag
        for argv in (["config"], ["config", "--help"], ["config", "-h"], ["config", "show", "--bogus"],
                     ["config", "show", "extra"], ["config", "export"], ["config", "import"],
                     ["config", "rm"], ["config", "rm", "bogus", "x"], ["config", "rm", "seat"],
                     ["config", "diff", "seat"], ["config", "reset", "seat"],
                     ["config", "import", "DIR", "--force"], ["config", "rm", "seat", "x", "--force"],
                     ["config", "reset", "seat", "x", "--force"],
                     ["config", "import-roster", "a", "b"],
                     # Fix 11: an abbreviated flag is not in the exact §3.5 grammar (no parser abbreviates)
                     ["config", "show", "--j"], ["config", "import", "DIR", "--rep"],
                     ["config", "import-roster", "--for"]):
            with self.subTest(argv=argv):
                rc, out, err = self._run(argv)
                self._assert_one_diagnostic(rc, out, err)
                self.assertEqual(self.stdin.reads, 0)
        self.assertFalse(os.path.exists(self.config_path))  # a refused grammar never connects
        # Fix 12: the same three abbreviated spellings must be refused by the parser itself. `_run` defaults
        # to tty=False, so an accepted `import DIR --rep` or `import-roster --for` would reach the
        # terminal-authority refusal, which also gives exit 2, one diagnostic and empty stdout; the CLI
        # outcome alone cannot tell a parser refusal from an authority refusal.
        for argv in (["config", "show", "--j"], ["config", "import", "DIR", "--rep"],
                     ["config", "import-roster", "--for"]):
            with self.subTest(parser_refusal=argv):
                with self.assertRaises(cli_config._Usage):
                    cli_config._grammar().parse_args(argv[1:])

        # (b) read arms initialize a missing store on a writable open, even in a harness session
        harness = {"CLAUDE_CODE_SESSION_ID": "sid"}
        rc, out, err = self._run(["config", "show", "--json"], env=harness)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertTrue(os.path.exists(self.config_path))
        self.assertEqual(self._ledger()[0], 1)
        # a version-0 config file is initialized by the same writable read
        os.remove(self.config_path)
        raw = sqlite3.connect(self.config_path, isolation_level=None)
        raw.execute("PRAGMA user_version=0")
        raw.close()
        rc, out, err = self._run(["config", "export", os.path.join(self.root, "export-empty")],
                                 env=harness)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertEqual(self._ledger()[0], 1)

        # (c) read-only readiness: exit 2 with the exact §3.2 fix, one diagnostic, no writes at all
        ro_dir = os.path.join(self.root, "readonly")
        os.makedirs(ro_dir)
        ro_state = os.path.join(ro_dir, "state.db")
        raw = sqlite3.connect(ro_state, isolation_level=None)
        raw.executescript(db.SCHEMA)
        raw.execute("PRAGMA user_version=2")
        raw.commit()
        raw.close()
        os.chmod(ro_state, 0o444)
        self.addCleanup(os.chmod, ro_state, 0o644)
        before = self._tree(ro_dir)
        real_connect = db.connect
        for argv in (["config", "show"], ["config", "export", os.path.join(self.root, "never")],
                     ["config", "diff", "seat", "alpha"]):
            with self.subTest(argv=argv):
                # main's convention: a writable attempt first, then a real read-only connection, so the
                # readiness refusal comes from db.connect(readonly=True) and never from a raw connection
                calls = []
                with mock.patch.object(db, "connect", side_effect=lambda *a, **kw: calls.append(kw) or
                                       real_connect(*a, **kw)):
                    rc, out, err = self._run(argv, env={"ANJIR_DB": ro_state})
                line = self._assert_one_diagnostic(rc, out, err)
                self.assertEqual(line, f"anjir: {READONLY_FIX}")
                self.assertEqual(calls[-1], {"readonly": True}, calls)
                self.assertEqual(self._tree(ro_dir), before)
        self.assertFalse(os.path.exists(os.path.join(ro_dir, "config.db")))
        self.assertFalse(os.path.exists(os.path.join(self.root, "never")))

        # (d) write arms: authority refusal precedes connection/initialization; an authorized caller
        # then initializes the same missing store on a writable path
        missing_state = os.path.join(self.root, "write-served", "state.db")
        for argv in (["config", "import", os.path.join(self.root, "nodir")],
                     ["config", "rm", "seat", "alpha"], ["config", "reset", "seat", "alpha"],
                     ["config", "import-roster"]):
            with self.subTest(argv=argv):
                with mock.patch.object(db, "connect", side_effect=AssertionError("connect before authority")):
                    rc, out, err = self._run(argv, env={"ANJIR_DB": missing_state})
                line = self._assert_one_diagnostic(rc, out, err)
                self.assertEqual(line, f"anjir: {REFUSAL}")
        self.assertFalse(os.path.exists(missing_state))

        # (e) authorized writes: the missing store initializes, then every success line/count is exact
        os.remove(self.config_path)
        self._seed()  # initializes the store and seeds the user layer
        export_dir = os.path.join(self.root, "exported")
        rc, out, err = self._run(["config", "export", export_dir], tty=True)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertEqual(out, f"exported configuration to {export_dir}\n")
        self.assertEqual(sorted(os.listdir(export_dir)),
                         ["actors", "manifest.toml", "seats.toml", "settings.toml"])
        # the success line echoes DIR exactly as given (a relative DIR stays relative)
        rc, out, err = self._run(["config", "export", "relative-export"], cwd=self.root, tty=True)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertEqual(out, "exported configuration to relative-export\n")
        self.assertTrue(os.path.isdir(os.path.join(self.root, "relative-export")))
        # export holds the user layer only (gamma is user-only and present; a default seat is not)
        with open(os.path.join(export_dir, "manifest.toml"), encoding="utf-8") as handle:
            manifest = handle.read()
        self.assertIn('seats = ["alpha", "gamma"]', manifest)

        rc, out, err = self._run(["config", "import", export_dir], tty=True)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertEqual(out, "imported configuration: seat=2 actor=1 setting=1 removed=0\n")

        rc, out, err = self._run(["config", "diff", "seat", "alpha"])
        self.assertEqual((rc, err), (0, ""), err)
        conn = self._connect()
        try:
            expected = config.diff_data(conn, "seat", "alpha")
        finally:
            conn.close()
        self.assertEqual(out, json.dumps(expected, indent=2, sort_keys=True, ensure_ascii=False) + "\n")
        self.assertEqual(sorted(expected), ["base", "default", "id", "kind", "user"])
        self.assertNotEqual(expected["default"], expected["user"])

        rc, out, err = self._run(["config", "reset", "seat", "alpha"], tty=True)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertEqual(out, "reset seat alpha\n")
        rc, out, err = self._run(["config", "rm", "seat", "gamma"], tty=True)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertEqual(out, "removed seat gamma\n")
        # a repeated rm has no user row: refusal, not a silent success
        rc, out, err = self._run(["config", "rm", "seat", "gamma"], tty=True)
        self._assert_one_diagnostic(rc, out, err)

        # import-roster: the default source is the served sibling; retry needs --force once successful
        with open(os.path.join(self.served, "roster.toml"), "w", encoding="utf-8") as handle:
            handle.write(ROSTER_TEXT)
        rc, out, err = self._run(["config", "import-roster"], tty=True)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertEqual(out, "imported roster: seat=1 actor=1 setting=1\n")
        rc, out, err = self._run(["config", "import-roster"], tty=True)
        self.assertIn("roster already imported; use --force", self._assert_one_diagnostic(rc, out, err))
        rc, out, err = self._run(["config", "import-roster", os.path.join(self.served, "roster.toml"),
                                  "--force"], tty=True)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertEqual(out, "imported roster: seat=1 actor=1 setting=1\n")
        rc, out, err = self._run(["config", "import-roster", os.path.join(self.root, "gone.toml")],
                                 tty=True)
        self._assert_one_diagnostic(rc, out, err)
        # an invalid import directory is one diagnostic, never a traceback or a partial store
        bad = os.path.join(self.root, "bad-import")
        os.makedirs(bad)
        before = self._tree(self.served)
        rc, out, err = self._run(["config", "import", bad], tty=True)
        self._assert_one_diagnostic(rc, out, err)
        self.assertEqual(self._tree(self.served), before)
        self.assertEqual(self.stdin.reads, 0)

        # SO2a Fix 9 (finding 2): every connection `anjir.main` opens is closed before `main` returns, on
        # success and on every error path, and never before a long-running consumer is done with it. The
        # regression records every connection object the CLI creates (a `sqlite3.connect` wrapper) and
        # asserts each one is closed; a ResourceWarning check (with `always` and an explicit `gc.collect()`
        # after each command) is the second, interpreter-independent observation: on 3.12 the warning is not
        # emitted at collection, so the recorded-object assertion is what keeps this test load-bearing there.
        class _RecordedConnection(sqlite3.Connection):
            """A real connection that remembers whether it was closed."""
            _fix9_closed = False

            def close(self):
                self._fix9_closed = True
                super().close()

        import gc
        import warnings

        real_connect = sqlite3.connect
        created = []

        def recording_connect(*args, **kwargs):
            kwargs.setdefault("factory", _RecordedConnection)
            conn = real_connect(*args, **kwargs)
            created.append(conn)
            return conn

        def run_and_collect(argv, *, env=None, tty=False):
            del created[:]
            with mock.patch.object(sqlite3, "connect", recording_connect):
                rc, out, err = self._run(argv, env=env, tty=tty)
            self.assertTrue(created, f"{argv}: the command opened no connection to observe")
            leaked = [c for c in created if not c._fix9_closed]
            self.assertEqual(len(leaked), 0,
                             f"{argv}: main returned with {len(leaked)} unclosed connection(s)")
            # Drop our own references first, so the warning observation below is not masked by the record
            # list still holding the objects (3.15 prints `unclosed database` when a leaked connection is
            # collected; 3.12 does not, which is why the closed-object assertion above is the load-bearing
            # one there).
            del leaked
            del created[:]
            with warnings.catch_warnings(record=True) as caught:
                warnings.simplefilter("always", ResourceWarning)
                gc.collect()
            unclosed = [w for w in caught if issubclass(w.category, ResourceWarning)
                        and "unclosed database" in str(w.message)]
            self.assertEqual(unclosed, [],
                             f"{argv}: an unclosed database was collected: "
                             f"{[str(w.message) for w in unclosed]}")
            return rc, out, err

        # (a) the generic path: a `register` success (with a session marker, so the seat/profile arm runs
        #     too) and its exit-2 error (the `--harness pi` arm refuses before any stdin read)
        rc, out, err = run_and_collect(["register"], env={"CLAUDE_CODE_SESSION_ID": "fix9-sid"})
        self.assertEqual(rc, 0, err)
        rc, out, err = run_and_collect(["register", "--harness", "pi"])
        self.assertEqual(rc, 2, err)
        self.assertEqual(err.count("\n"), 1, err)
        self.assertIn("register --harness pi needs PI_SESSION_ID", err)
        # (b) doctor, through its own connection (its exit code depends on this machine's hooks and venv, so
        #     only the connection lifetime is asserted here, never the doctor verdict)
        rc, out, err = run_and_collect(["doctor"])
        self.assertIn(rc, (0, 1), err)
        self.assertNotIn("Traceback", err)
        # (c) a config arm (the config subtree owns and closes its own connection)
        rc, out, err = run_and_collect(["config", "show", "--json"])
        self.assertEqual((rc, err), (0, ""), err)

    # ------------------------------------------------------------------ q27
    def test_roster_acknowledge(self):
        """ROSTER R8/AC8: terminal-only `config acknowledge KIND ID` clears one entity's base-changed warning
        for the current default version, changes nothing else, is idempotent and warns again on the next
        version; diff and doctor stay read-only; every bad request refuses without a write."""
        stale = [_seat("alpha", position="Alpha Role", nickname="Alpha", actors=["u-actor"], base="alpha@9.0.0"),
                 _seat("beta", position="Beta Role", nickname="Beta", actors=["d-actor"], base="beta@9.0.0"),
                 _seat("gamma", position="Gamma Role", nickname="Gamma", actors=["u-actor"]),
                 _actor("u-actor", name="User Actor", model="provider/model-2", persona="u\n")]
        self._seed(stale)

        def warned():
            conn = self._connect()
            try:
                return sorted(f["detail"].split(" was overridden")[0] for f in config.doctor_findings(conn)
                              if f["kind"] == "base-changed")
            finally:
                conn.close()

        def snapshot():
            version, rows, events = self._ledger()
            return version, [r[:3] + r[4:] for r in rows], [e for e in events if e[0] != "config_acknowledge"]

        self.assertEqual(warned(), ["seat alpha", "seat beta"])
        start = self._ledger()
        # diff and doctor are reads: they never acknowledge
        rc, out, err = self._run(["config", "diff", "seat", "alpha"], tty=True)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertEqual(warned(), ["seat alpha", "seat beta"])
        self.assertEqual(self._ledger(), start)
        # without the user's terminal: the authority refusal, no write
        rc, out, err = self._run(["config", "acknowledge", "seat", "alpha"])
        self.assertEqual(self._assert_one_diagnostic(rc, out, err), f"anjir: {REFUSAL}")
        self.assertEqual(self._ledger(), start)
        # missing, shipped-without-override, user-only (no default), unknown setting and retired names refuse
        for argv in (["seat", "zzz"], ["actor", "d-actor"], ["seat", "gamma"], ["actor", "u-actor"],
                     ["setting", "team.name"], ["seat", "reviewer"]):
            with self.subTest(argv=argv):
                rc, out, err = self._run(["config", "acknowledge", *argv], tty=True)
                self._assert_one_diagnostic(rc, out, err)
                self.assertEqual(self._ledger(), start)
        for argv in (["config", "acknowledge"], ["config", "acknowledge", "seat"],
                     ["config", "acknowledge", "bogus", "x"], ["config", "acknowledge", "seat", "alpha", "--all"]):
            with self.subTest(argv=argv):
                rc, out, err = self._run(argv, tty=True)
                self._assert_one_diagnostic(rc, out, err)
                self.assertEqual(self._ledger(), start)

        before = snapshot()
        rc, out, err = self._run(["config", "acknowledge", "seat", "alpha"], tty=True)
        self.assertEqual((rc, out, err), (0, "acknowledged seat alpha at default version 9.9.9\n", ""))
        self.assertEqual(warned(), ["seat beta"], "only the addressed entity stops warning")
        after = self._ledger()
        rows = {row[1]: row for row in after[1]}
        self.assertEqual(rows["alpha"][3], "alpha@9.9.9")
        self.assertEqual(rows["beta"][3], "beta@9.0.0")
        # body, actors, ownership, authority column and every provenance event are byte-equivalent
        self.assertEqual(snapshot()[1:], before[1:])
        self.assertEqual(snapshot()[0], 1)
        self.assertEqual([e[0] for e in after[2]][len(start[2]):], ["config_acknowledge"])
        detail = json.loads(after[2][-1][1])
        self.assertEqual((detail["kind"], detail["id"], detail["version"], detail["acknowledged"]),
                         ("seat", "alpha", "9.9.9", ["alpha"]))
        # repeating is harmless: no row changes, the entity stays quiet
        rc, out, err = self._run(["config", "acknowledge", "seat", "alpha"], tty=True)
        self.assertEqual((rc, out, err), (0, "acknowledged seat alpha at default version 9.9.9\n", ""))
        self.assertEqual(self._ledger()[1], after[1])
        self.assertEqual(warned(), ["seat beta"])
        # the next shipped default version warns again
        with mock.patch.dict(DEFAULTS, {"version": "10.0.0"}):
            self.assertEqual(warned(), ["seat alpha", "seat beta"])
            rc, out, err = self._run(["config", "acknowledge", "seat", "beta"], tty=True)
            self.assertEqual((rc, out), (0, "acknowledged seat beta at default version 10.0.0\n"))
            self.assertEqual(warned(), ["seat alpha"])
        self.assertEqual(warned(), ["seat beta"])  # back on 9.9.9: alpha@9.9.9 matches, beta@10.0.0 does not

    def test_q27_authority(self):
        """AC27: every explicit write under non-TTY and each PI1 harness marker refuses before the marker,
        connection, store initialization or any import input read; the core helper refuses a bypass
        attempt too; a TTY without markers succeeds; reads (including a harness export of every user
        persona) are allowed; no flag bypasses authority."""
        self._seed()
        # SO2a Fix 5 (finding 9): a second user actor, so the export below pins "every user persona" as a
        # set instead of coinciding with the single actor this fixture happened to seed.
        self._seed([_actor("u-actor2", name="Second User Actor", model="provider/model-3", persona="u2\n")])
        before = self._tree(self.served)
        config_before = self._config_ledger()
        import_dir = os.path.join(self.root, "authority-import")
        os.makedirs(import_dir)
        writes = (["config", "import", import_dir], ["config", "rm", "seat", "alpha"],
                  ["config", "reset", "seat", "alpha"], ["config", "acknowledge", "seat", "alpha"],
                  ["config", "import-roster", os.path.join(self.root, "roster-absent.toml")])

        def assert_refused(argv, env, *, tty=False):
            with mock.patch.object(db, "connect", side_effect=AssertionError("connect before authority")), \
                    mock.patch.object(config_codec, "load_dir",
                                      side_effect=AssertionError("input read before authority")), \
                    mock.patch.object(cli_main, "note_venv_was_broken",
                                      side_effect=AssertionError("marker before authority")), \
                    mock.patch.object(config, "import_roster",
                                      side_effect=AssertionError("core call before authority")):
                rc, out, err = self._run(argv, env=env, tty=tty)
            line = self._assert_one_diagnostic(rc, out, err)
            self.assertEqual(line, f"anjir: {REFUSAL}")
            self.assertEqual(self.stdin.reads, 0)

        # non-TTY without a marker
        for argv in writes:
            with self.subTest(argv=argv, case="non-tty"):
                assert_refused(argv, {})
        # each PI1 harness marker value, including PI_SESSION_ID, with a terminal-like stdin
        self.assertEqual(list(protocol.HARNESS_ENV_MARKERS),
                         ["CLAUDE_CODE_MESSAGING_SOCKET", "CLAUDE_CODE_SESSION_ID", "CODEX_SANDBOX",
                          "CODEX_THREAD_ID", "PI_SESSION_ID"])
        for marker in protocol.HARNESS_ENV_MARKERS:
            for argv in writes:
                with self.subTest(argv=argv, marker=marker):
                    assert_refused(argv, {marker: "x"}, tty=True)
        self.assertEqual(self._tree(self.served), before)

        # the core helpers independently refuse a bypass attempt (no CLI guard involved)
        conn = self._connect()
        try:
            with mock.patch.object(sys, "stdin", _Stdin(tty=False)):
                for call in (lambda: config.import_dir(conn, import_dir),
                             lambda: config.remove(conn, "seat", "alpha"),
                             lambda: config.reset(conn, "seat", "alpha"),
                             lambda: config.acknowledge(conn, "seat", "alpha"),
                             lambda: config.import_roster(conn)):
                    with self.subTest(core=call):
                        with self.assertRaises(AnjirError) as caught:
                            call()
                        self.assertEqual(caught.exception.code, 2)
                        self.assertEqual(str(caught.exception), REFUSAL)
            with mock.patch.object(sys, "stdin", _Stdin(tty=True)):
                with mock.patch.dict(os.environ, {"PI_SESSION_ID": "pid"}):
                    with self.assertRaises(AnjirError) as caught:
                        config.remove(conn, "seat", "alpha")
            self.assertEqual(str(caught.exception), REFUSAL)
        finally:
            conn.close()
        self.assertEqual(self._tree(self.served), before)

        # no flag overrides authority
        for argv in (["config", "rm", "seat", "alpha", "--force"],
                     ["config", "import", import_dir, "--force"]):
            with self.subTest(argv=argv):
                rc, out, err = self._run(argv, tty=True)
                self._assert_one_diagnostic(rc, out, err)

        # reads are allowed for every caller, including a harness session exporting every user persona
        export_dir = os.path.join(self.root, "harness-export")
        harness = {"CLAUDE_CODE_SESSION_ID": "sid"}
        rc, out, err = self._run(["config", "export", export_dir], env=harness)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertEqual(out, f"exported configuration to {export_dir}\n")
        with open(os.path.join(export_dir, "manifest.toml"), encoding="utf-8") as handle:
            manifest = handle.read()
        # every user actor travels: the manifest actor set and the actors directory are the full set
        self.assertEqual(tomllib.loads(manifest)["actors"], ["u-actor", "u-actor2"])
        self.assertEqual(sorted(os.listdir(os.path.join(export_dir, "actors"))),
                         ["u-actor.md", "u-actor2.md"])
        for actor_id in ("u-actor", "u-actor2"):
            self.assertTrue(os.path.exists(os.path.join(export_dir, "actors", f"{actor_id}.md")))
        with open(os.path.join(export_dir, "actors", "u-actor.md"), encoding="utf-8") as handle:
            actor_text = handle.read()
        # the full user persona travels byte-exactly in the export (a harness may copy every persona)
        self.assertTrue(actor_text.endswith("+++\nu\n"), actor_text)
        self.assertIn('id = "u-actor"', actor_text)
        with open(os.path.join(export_dir, "actors", "u-actor2.md"), encoding="utf-8") as handle:
            second_text = handle.read()
        self.assertTrue(second_text.endswith("+++\nu2\n"), second_text)
        self.assertIn('id = "u-actor2"', second_text)
        self.assertEqual(self._config_ledger(), config_before)  # exporting mutates no configuration
        for argv in (["config", "show"], ["config", "show", "--json"],
                     ["config", "diff", "seat", "alpha"]):
            with self.subTest(read=argv):
                rc, out, err = self._run(argv, env=harness)
                self.assertEqual((rc, err), (0, ""), err)
                self.assertNotEqual(out, "")

        # a TTY without a marker succeeds for an explicit write (and consumes no stdin)
        rc, out, err = self._run(["config", "rm", "seat", "gamma"], tty=True)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertEqual(out, "removed seat gamma\n")
        self.assertEqual(self.stdin.reads, 0)

        # the marker file beside a resolved state is untouched: config dispatch precedes the marker note
        marker = os.path.join(self.served, "venv_was_broken")
        with open(marker, "w", encoding="utf-8") as handle:
            handle.write("broken")
        with mock.patch.object(cli_main, "note_venv_was_broken",
                               side_effect=AssertionError("config dispatch is after the marker")) as spy:
            for argv, tty in ((["config", "show", "--json"], False),
                              (["config", "rm", "seat", "alpha"], False)):
                with self.subTest(dispatch=argv):  # a read and a refused write both skip the marker
                    self._run(argv, tty=tty)
                    self.assertFalse(spy.called)
            rc, out, err = self._run(["config", "show", "--json"])
            self.assertEqual((rc, err), (0, ""), err)
            rc, out, err = self._run(["config", "rm", "seat", "alpha"], tty=True)
        self.assertEqual((rc, err), (0, ""), err)
        self.assertEqual(out, "removed seat alpha\n")
        self.assertTrue(os.path.exists(marker))

    # ------------------------------------------------------------------ q28
    def test_q28_api(self):
        """AC28: `config_show` is the one registered configuration READ operation (exact §3.5 nine-key
        output, ANY principal, no argument); it answers for the caller's recorded Claude/Codex/Pi project
        and None for terminal/agent/unknown, never the cwd or an env identity; the in-process and HTTP
        read-token results agree; it prints nothing, spawns nothing and consults no adapter; configuration
        errors propagate instead of becoming an empty configuration; no configuration write is registered
        and the HTTP write policy still answers 403."""
        from anjirlib.api import http as api_http  # registers the ops_* modules (Task 10 adds ops_config)
        self._seed()
        conn = self._connect()
        self.addCleanup(conn.close)
        nine = {"schema", "project_id", "seats", "actors", "team", "ignored", "hash", "sources",
                "selection"}

        # (a) registry/schema: one READ operation, ANY principal, no argument, the exact nine-key output
        op = registry.get("config_show")
        self.assertIsNotNone(op, "config_show is not registered")
        self.assertEqual(op.kind, registry.READ)
        self.assertEqual(op.principals, ("any",))
        self.assertEqual(op.input, {"type": "object", "additionalProperties": False})
        self.assertEqual(op.output.get("type"), "object")
        self.assertEqual(op.output.get("additionalProperties"), False)
        self.assertEqual(set(op.output.get("required") or ()), nine)
        # ROSTER R4: the two optional keys (present only when non-empty) never become required
        self.assertEqual(set(op.output.get("properties") or ()), nine | {"diagnostics", "retained"})
        self.assertIn("recorded", op.doc)
        self.assertEqual(registry.schema()["operations"]["config_show"]["kind"], "read")
        self.assertEqual(registry.schema()["operations"]["config_show"]["principals"], ["any"])
        # no configuration write operation is registered under any name
        self.assertEqual([name for name in registry.schema()["operations"]
                          if "config" in name and registry.get(name).kind != registry.READ], [])
        # a project argument is not part of the input contract
        for args in ({"project_id": "papi"}, {"identity": {}}, {"cwd": "/"}):
            with self.subTest(args=args):
                with self.assertRaises(ValueError):
                    registry.call("config_show", conn, {"principal": "terminal"}, args)

        # (b) the agent read is the installation view, schema-valid and identical over HTTP
        agent = {"principal": "agent_http"}
        inproc = registry.call("config_show", conn, agent)
        self.assertEqual(registry.check(op.output, inproc), [])
        self.assertEqual(sorted(inproc), sorted(nine))
        self.assertIsNone(inproc["project_id"])
        self.assertEqual(inproc["selection"], {})
        self.assertEqual(inproc, config.show_data(conn, None))
        srv = api_http.make_server("127.0.0.1", 0)
        thread = threading.Thread(target=srv.serve_forever, daemon=True)
        thread.start()

        def request(path, data=None):
            req = urllib.request.Request(
                f"http://127.0.0.1:{srv.server_address[1]}{path}",
                data=None if data is None else json.dumps(data).encode(),
                method="GET" if data is None else "POST")
            req.add_header("Authorization", f"Bearer {srv.token}")
            try:
                with urllib.request.urlopen(req, timeout=10) as response:
                    return response.status, json.loads(response.read())
            except urllib.error.HTTPError as error:
                return error.code, json.loads(error.read())

        try:
            code, over_http = request("/v1/config_show")
            self.assertEqual(code, 200)
            self.assertEqual(over_http, inproc)  # the read token sees exactly the in-process agent result
            self.assertEqual(registry.check(op.output, over_http), [])
            # an argument-carrying POST is refused by the input schema, never used as a project selector
            code, body = request("/v1/config_show", {"project_id": "papi"})
            self.assertEqual(code, 400, body)
            # the HTTP write policy is unchanged: an existing write operation still answers 403
            code, body = request("/v1/send", {})
            self.assertEqual(code, 403, body)
            self.assertIn("paired principal", body["error"])

            # (c) the recorded session project: Claude, Codex and Pi each read their own recorded project
            pointer = os.path.join(self.root, "api-project.toml")
            with open(pointer, "w", encoding="utf-8") as handle:
                handle.write('schema = 1\nid = "papi"\nseats = ["alpha", "beta", "ghost"]\n')
            conn.execute("INSERT INTO projects(project_id, file, seen_at) VALUES('papi', ?, 1.0)",
                         (pointer,))
            for harness, native in (("claude", "api-c"), ("codex", "api-x"), ("pi", "api-p")):
                conn.execute("INSERT INTO sessions(name, harness, native_id, last_model, project_id)"
                             " VALUES(?,?,?,'recorded-model','papi')",
                             (f"api-{harness}", harness, native))
            recorded = config.show_data(conn, "papi")
            self.assertEqual(recorded["project_id"], "papi")
            self.assertEqual(sorted(recorded["seats"]), ["alpha", "beta"])
            self.assertEqual(recorded["ignored"], [{"kind": "seat", "id": "ghost"}])
            for harness, native in (("claude", "api-c"), ("codex", "api-x"), ("pi", "api-p")):
                with self.subTest(harness=harness):
                    out = registry.call("config_show", conn,
                                        {"principal": "session", "harness": harness, "native_id": native})
                    self.assertEqual(registry.check(op.output, out), [])
                    self.assertEqual(out["project_id"], "papi")
                    self.assertEqual(out["selection"]["id"], "papi")
                    self.assertEqual(out, recorded)
            # terminal, the HTTP agent and an unknown session have no project
            for identity in ({"principal": "terminal"}, agent,
                             {"principal": "session", "harness": "claude", "native_id": "api-missing"},
                             {"principal": "session", "harness": "claude"}, {"principal": "bogus"}):
                with self.subTest(identity=identity):
                    out = registry.call("config_show", conn, identity)
                    self.assertEqual(registry.check(op.output, out), [])
                    self.assertIsNone(out["project_id"])
                    self.assertEqual(out["selection"], {})

            # (d) a poisoned cwd (a valid project file naming another id) and a poisoned env are never read
            poisoned = self._project_dir('schema = 1\nid = "pother"\nseats = ["alpha"]\n', name="poisoned")
            previous = os.getcwd()
            try:
                os.chdir(poisoned)
                with mock.patch.dict(os.environ, {"ANJIR_DB": os.path.join(self.root, "other", "state.db")}):
                    for harness, native in (("claude", "api-c"), ("codex", "api-x"), ("pi", "api-p")):
                        with self.subTest(harness=harness, poisoned=True):
                            out = registry.call("config_show", conn, {"principal": "session",
                                                                      "harness": harness,
                                                                      "native_id": native})
                            self.assertEqual(out["project_id"], "papi")
                            self.assertEqual(out["selection"]["id"], "papi")
                            self.assertEqual(out, recorded)
                    self.assertIsNone(registry.call("config_show", conn, {"principal": "terminal"})[
                        "project_id"])
            finally:
                os.chdir(previous)

            # (e) the read prints nothing, spawns nothing and consults no adapter
            # The adapters registry is replaced through the module namespace (not a `patch`/`patch.object`
            # ADAPTERS target): this is a spy on a read that must never reach the adapters, not a reached
            # SUT seam, so it stays outside test_sessions' F6 patch-target classification.
            out, err = io.StringIO(), io.StringIO()
            with mock.patch("builtins.print", side_effect=AssertionError("config_show printed")), \
                    mock.patch.object(subprocess, "Popen", side_effect=AssertionError("spawned a process")), \
                    mock.patch.object(subprocess, "run", side_effect=AssertionError("ran a process")), \
                    mock.patch.dict(adapters_module.__dict__, {"ADAPTERS": _NoAdapters()}), \
                    contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                quiet = registry.call("config_show", conn,
                                      {"principal": "session", "harness": "pi", "native_id": "api-p"})
                quiet_agent = registry.call("config_show", conn, agent)
            self.assertEqual((out.getvalue(), err.getvalue()), ("", ""))
            self.assertEqual(quiet, recorded)
            self.assertEqual(quiet_agent, inproc)

            # (f) a configuration error propagates as an AnjirError, never as an empty configuration
            with mock.patch.object(config, "show_data", side_effect=AnjirError("config.db: broken", 2)):
                code, body = request("/v1/config_show")
            self.assertEqual(code, 500, body)
            self.assertIn("AnjirError: config.db: broken", body["error"])
            self.assertNotIn("seats", body)
        finally:
            srv.shutdown()
            srv.server_close()
            thread.join(timeout=10)
            self.assertFalse(thread.is_alive())

        # a real store problem (missing sibling) propagates in-process instead of returning no seats
        os.remove(self.config_path)
        with self.assertRaises(AnjirError) as caught:
            registry.call("config_show", conn, agent)
        self.assertEqual(caught.exception.code, 2)
        self.assertIn("config.db", str(caught.exception))

    # ------------------------------------------------------------------ q29
    def _pi_facts(self, root, native_id, *, pid, model, endpoint):
        directory = os.path.join(root, "pi", native_id)
        os.makedirs(directory, exist_ok=True)
        with open(os.path.join(directory, "facts.json"), "w", encoding="utf-8") as handle:
            json.dump({"schema": 1, "session_id": native_id, "pid": pid, "model": model,
                       "idle": False, "endpoint": endpoint}, handle)
        return directory

    def _pi_events(self, root, native_id, *records):
        path = os.path.join(root, "pi", native_id, "events.jsonl")
        with open(path, "a", encoding="utf-8") as handle:
            for record in records:
                handle.write(json.dumps(record) + "\n")
        return path

    def test_q29_pi_regression(self):
        """AC29: the configuration-backed Pi seat keeps every PI1 property: register_pi/on_bind, the explicit
        and unflagged register precedence and the Codex→Claude→Pi identity order, whoami/status/roster seat,
        model, actor and liveness (including `alive=?` for unreadable facts), and the queued/busy/seen/
        unmatched delivery states through the real adapter and a real AF_UNIX endpoint. The Pi root stays the
        PI1 root: it is neither ANJIR_HOME nor the bootstrap home, for the default and an explicit
        ANJIR_PI_HOME."""
        native = "01a13de1-0b13-7326-8174-d64fcd10179d"
        first = self._connect()
        self.addCleanup(first.close)
        # (a) the Pi root exception (R10): with a bootstrap home and ANJIR_HOME both set, the Pi root is
        #     the PI1 default under HOME, and an explicit ANJIR_PI_HOME is used verbatim
        boot_home = os.path.join(self.root, "boot-home")
        with open(os.path.join(self.root, "bootstrap.toml"), "w", encoding="utf-8") as handle:
            handle.write('schema = 1\nhome = "%s"\n[stores]\nstate = "%s"\n' % (boot_home, self.served))
        bootstrap_path = os.path.join(os.environ["HOME"], ".config", "anjir", "bootstrap.toml")
        os.makedirs(os.path.dirname(bootstrap_path), exist_ok=True)
        with open(bootstrap_path, "w", encoding="utf-8") as handle:
            handle.write('schema = 1\nhome = "%s"\n[stores]\nstate = "%s"\n' % (boot_home, self.served))
        self.addCleanup(lambda: os.path.exists(bootstrap_path) and os.unlink(bootstrap_path))
        env = {"HOME": os.environ["HOME"], "ANJIR_HOME": os.path.join(self.root, "anjir-home")}
        self.assertEqual(paths.home(env=env), os.path.join(self.root, "anjir-home"))
        self.assertEqual(paths.pi_home(env=env), os.path.join(os.environ["HOME"], ".anjir"))
        self.assertNotEqual(paths.pi_home(env=env), paths.home(env=env))
        self.assertNotEqual(paths.pi_home(env=env), boot_home)
        explicit_root = os.path.join(self.root, "explicit-pi-root")
        self.assertEqual(paths.pi_home(env={**env, "ANJIR_PI_HOME": explicit_root}), explicit_root)

        # (b) the short relative root under `.devrun/so2/s` keeps the derived socket under the AF_UNIX limit
        root = so2_short_root()
        self.addCleanup(shutil.rmtree, os.path.join(os.getcwd(), root), ignore_errors=True)
        os.environ["ANJIR_PI_HOME"] = root
        self.addCleanup(os.environ.pop, "ANJIR_PI_HOME", None)
        self.assertEqual(adapters_module._pi_dir(native), os.path.join(root, "pi", native))
        self.assertLess(len(os.path.join(root, "pi", native, "anjir.sock")), 104)

        # a real accepting endpoint and a real live child: the PI1 liveness probe, not a fake adapter
        child = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(30)"])
        self.addCleanup(lambda: (child.terminate(), child.wait(timeout=10)))
        endpoint = os.path.join(root, "pi", native, "anjir.sock")
        os.makedirs(os.path.dirname(endpoint), exist_ok=True)
        from test_pi_adapter import _PiInjector  # PI1's acking socket reader, the p04/p15 fixture shape
        try:
            injector = _PiInjector(endpoint)
        except PermissionError:
            self.skipTest("sandbox denies bind() on a unix socket path")
        self.addCleanup(injector.close)
        self._pi_facts(root, native, pid=child.pid, model="prov/q29", endpoint=injector.path)

        # (c) the configuration-backed seat: the user layer carries it. It is seeded through the shared
        #     `support.seed_config` fixture, so the roster-to-configuration conversion is the product's.
        seed_config(first, PI_ROSTER_TEXT)
        self.assertIn("q29seat", config.effective(first, None)["seats"])
        project_dir = self._project_dir(PI_PROJECT_TEXT, name="q29proj")
        pointer = os.path.join(project_dir, ".anjir", "project.toml")
        first.execute("INSERT OR REPLACE INTO projects(project_id, file, seen_at) VALUES(?, ?, 1.0)",
                      (PI_PROJECT_ID, pointer))

        def project_pi():
            return mock.patch.object(sessions, "resolve_project", return_value=PI_PROJECT_ID)

        def on_bind_spy():
            calls = []
            real = occupancy.on_bind

            def spy(conn, replaced, new_row):
                calls.append((conn.in_transaction,
                              new_row["harness"] if new_row is not None else None))
                return real(conn, replaced, new_row)

            return calls, mock.patch.object(occupancy, "on_bind", spy)

        calls, patcher = on_bind_spy()
        with patcher, project_pi():
            handle = sessions.register_pi(first, native, project_dir, adapters=adapters_module.ADAPTERS)
        self.assertEqual(handle, "pi-01a13de1")
        self.assertEqual(len(calls), 1)
        self.assertTrue(calls[0][0], "on_bind must run inside the register transaction")
        self.assertEqual(calls[0][1], "pi")
        row = first.execute("SELECT * FROM sessions WHERE harness='pi' AND native_id=?", (native,)).fetchone()
        self.assertEqual((row["name"], row["socket"], row["model_source"], row["last_model"],
                          row["project_id"]), (handle, None, "extension", "prov/q29", PI_PROJECT_ID))

        # a config-backed seat NAME takes the occupancy in the same bind; the model picks its actor
        with project_pi():
            seated = sessions.register_pi(first, native, project_dir, name="q29seat",
                                          adapters=adapters_module.ADAPTERS)
        self.assertEqual(seated, handle)
        occ = first.execute("SELECT * FROM occupancies WHERE harness='pi' AND native_id=? AND state='active'",
                            (native,)).fetchone()
        self.assertEqual((occ["seat"], occ["project_id"], occ["actor"], occ["started_by"]),
                         ("q29seat", PI_PROJECT_ID, "q29actor", "register"))
        self.assertEqual(occ["config_hash"], config.effective(first, PI_PROJECT_ID)["hash"])

        # (d) register precedence and the identity order, on the real CLI parser/dispatch
        rc, out, err = self._run(["register", "--harness", "pi"],
                                 env={"PI_SESSION_ID": "q29-cli", "CLAUDE_CODE_SESSION_ID": "q29-c"})
        self.assertEqual(rc, 0, err)
        self.assertIsNotNone(sessions.session_by_native(first, "pi", "q29-cli"))
        self.assertIsNone(sessions.session_by_native(first, "claude", "q29-c"))
        rc, out, err = self._run(["register"],
                                 env={"PI_SESSION_ID": "q29-cli-2", "CLAUDE_CODE_SESSION_ID": "q29-c2"})
        self.assertEqual(rc, 0, err)
        self.assertIsNotNone(sessions.session_by_native(first, "claude", "q29-c2"))
        self.assertIsNone(sessions.session_by_native(first, "pi", "q29-cli-2"))
        # identity precedence Codex -> Claude -> Pi in every identity path
        with project_pi():
            anjir.upsert_session(first, "q29-codex", "codex", "q29-t1", None, project_dir, None, "t",
                                 adapters=adapters_module.ADAPTERS)
        both = {"CODEX_THREAD_ID": "q29-t1", "CLAUDE_CODE_SESSION_ID": "q29-c2", "PI_SESSION_ID": native}
        self.assertEqual(identity.from_env(first, both)["harness"], "codex")
        self.assertEqual(sessions._caller_row(first, both)["harness"], "codex")
        claude_and_pi = {"CLAUDE_CODE_SESSION_ID": "q29-c2", "PI_SESSION_ID": native}
        self.assertEqual(identity.from_env(first, claude_and_pi)["harness"], "claude")
        self.assertEqual(sessions._caller_row(first, claude_and_pi)["harness"], "claude")
        pi_only = {"PI_SESSION_ID": native}
        self.assertEqual(identity.from_env(first, pi_only)["harness"], "pi")
        self.assertEqual(sessions._caller_row(first, pi_only)["harness"], "pi")

        # (e) whoami/status/roster render the configuration-backed seat through the real adapter
        whoami_out = cli_main.whoami(first, pi_only)
        self.assertEqual(whoami_out.splitlines()[0], f"{handle} pi model=prov/q29")
        self.assertIn("seat: Q29 (Q29 Role) [q29seat@pq29]", whoami_out)
        self.assertIn("actor: Q29 Actor", whoami_out)
        with mock.patch.object(sessions, "project_id", return_value=PI_PROJECT_ID):
            status_out = cli_main.status_text(first, cwd=project_dir, adapters=adapters_module.ADAPTERS)
            roster_out = cli_main.roster_text(first, adapters=adapters_module.ADAPTERS, cwd=project_dir)
        status_line = next(line for line in status_out.splitlines() if line.strip().startswith(handle))
        # the §3.12 status layout: handle, `seat=`, `(nickname, position)`, actor, then harness/alive/model
        self.assertIn("seat=q29seat", status_line)
        self.assertIn("(Q29, Q29 Role)", status_line)
        self.assertIn("actor=Q29 Actor", status_line)
        self.assertRegex(status_line, r"\spi\s+alive\s+model=prov/q29")
        self.assertIn(f"project={PI_PROJECT_ID}", status_line)
        seat_line = next(line for line in roster_out.splitlines() if line.split() and line.split()[0] == "q29seat")
        self.assertIn("Q29 Role", seat_line)
        self.assertRegex(seat_line, r"\spi\s+alive\s+prov/q29")
        self.assertIn("actor=Q29 Actor", seat_line)
        # unreadable facts render `alive=?`, never `dead` (PI1 p13's preserved assertion)
        with open(os.path.join(root, "pi", native, "facts.json"), "wb") as handle_file:
            handle_file.write(b"\x00 not json")
        with mock.patch.object(sessions, "project_id", return_value=PI_PROJECT_ID):
            unknown_out = cli_main.status_text(first, cwd=project_dir, adapters=adapters_module.ADAPTERS)
        unknown_line = next(line for line in unknown_out.splitlines() if line.strip().startswith(handle))
        self.assertRegex(unknown_line, r"\spi\s+\?\s+model=")
        self.assertNotIn("dead", unknown_line)
        self._pi_facts(root, native, pid=child.pid, model="prov/q29", endpoint=injector.path)

        # (f) delivery states through the real adapter: queued, busy, seen, unmatched
        with project_pi():
            anjir.upsert_session(first, "q29-sender", "claude", "q29-sender-sid", None, project_dir, None,
                                 "t", adapters=adapters_module.ADAPTERS)
            first.execute("UPDATE sessions SET project_id=?", (PI_PROJECT_ID,))
            anjir.open_conversation(first, "q29c", PI_PROJECT_ID, max_hops=12)
        log_path = os.path.join(root, "pi", native, "events.jsonl")
        self.assertFalse(os.path.exists(log_path))
        with project_pi():
            mid, results = anjir.send(first, "q29c", "q29-sender", [handle], "question",
                                      adapters=adapters_module.ADAPTERS)
        self.assertEqual(results, {f"q29seat@{PI_PROJECT_ID}": "sent"})
        self.assertEqual([obj["id"] for obj in injector.wait_for(1)], [mid])
        stored = first.execute("SELECT * FROM messages WHERE msg_id=? AND recipient=?",
                               (mid, f"q29seat@{PI_PROJECT_ID}")).fetchone()
        self.assertEqual(stored["recipient_log_offset"], 0)  # the offset is the real derived log's size
        header = core_envelope.envelope_header("q29c", mid)
        self._pi_events(root, native, {"event": "accepted", "header": header, "msg_id": mid, "at": "t"})
        self.assertEqual(_pi_delivery_state(first, stored), "queued")
        self._pi_events(root, native, {"event": "injected", "header": header, "msg_id": mid, "at": "t"})
        self.assertEqual(_pi_delivery_state(first, stored), "busy")
        self._pi_events(root, native, {"event": "turn_done", "header": header, "msg_id": mid, "at": "t"})
        self.assertEqual(_pi_delivery_state(first, stored), "seen")
        # a second message shows the unmatched rollback (the idle send failure) and its retry: PI1 R2-1
        with project_pi():
            mid2, results2 = anjir.send(first, "q29c", "q29-sender", [handle], "second question",
                                       adapters=adapters_module.ADAPTERS)
        self.assertEqual(results2, {f"q29seat@{PI_PROJECT_ID}": "sent"})
        self.assertEqual([obj["id"] for obj in injector.wait_for(2)], [mid, mid2])
        stored2 = first.execute("SELECT * FROM messages WHERE msg_id=? AND recipient=?",
                                (mid2, f"q29seat@{PI_PROJECT_ID}")).fetchone()
        header2 = core_envelope.envelope_header("q29c", mid2)
        self._pi_events(root, native, {"event": "accepted", "header": header2, "msg_id": mid2, "at": "t"})
        self.assertEqual(_pi_delivery_state(first, stored2), "queued")
        self._pi_events(root, native, {"event": "unmatched", "header": header2, "msg_id": mid2, "at": "t"})
        self.assertIsNone(_pi_delivery_state(first, stored2))
        self._pi_events(root, native, {"event": "accepted", "header": header2, "msg_id": mid2, "at": "t"})
        self.assertEqual(_pi_delivery_state(first, stored2), "queued")
        # the delivered message still reads seen: an unmatched of another header never cancels it
        self.assertEqual(_pi_delivery_state(first, stored), "seen")
        with mock.patch.object(sessions, "project_id", return_value=PI_PROJECT_ID):
            log_out = cli_main.log_text(first, "q29c", adapters=adapters_module.ADAPTERS)
        self.assertIn("queued", log_out)

        # (g) a second, explicit Pi root carries the same contract: the model and facts come from it alone
        explicit = os.path.join(self.root, "pi-explicit")
        os.environ["ANJIR_PI_HOME"] = explicit
        second = self._connect()
        self.addCleanup(second.close)
        second.execute("INSERT OR REPLACE INTO projects(project_id, file, seen_at) VALUES(?, ?, 1.0)",
                       (PI_PROJECT_ID, pointer))
        other_native = "02b24ef2-1c24-8437-9285-e75fde21280e"
        self._pi_facts(explicit, other_native, pid=os.getpid(), model="prov/explicit", endpoint=endpoint)
        with project_pi():
            explicit_handle = sessions.register_pi(second, other_native, project_dir,
                                                   adapters=adapters_module.ADAPTERS)
        self.assertEqual(explicit_handle, "pi-02b24ef2")
        explicit_row = second.execute("SELECT last_model FROM sessions WHERE native_id=?",
                                      (other_native,)).fetchone()
        self.assertEqual(explicit_row["last_model"], "prov/explicit")
        self.assertTrue(os.path.isdir(os.path.join(explicit, "pi", other_native)))
        self.assertFalse(os.path.isdir(os.path.join(root, "pi", other_native)))
        self.assertEqual(adapters_module.Pi.log_path({"native_id": other_native}),
                         os.path.join(explicit, "pi", other_native, "events.jsonl"))

    # ------------------------------------------------------------------ q30
    def _scan_retired_reads(self):
        """AC30 source audit: every production function that names `roster.toml` or calls the raw roster
        loader, as `(relative file, function)` pairs, computed from the source rather than a list."""
        import ast
        targets = [os.path.join(REPO_ROOT, "anjir.py")]
        for base, dirs, files in os.walk(os.path.join(REPO_ROOT, "anjirlib")):
            dirs[:] = [directory for directory in dirs if directory != "__pycache__"]
            targets += [os.path.join(base, name) for name in files if name.endswith(".py")]
        found = set()
        for path in targets:
            with open(path, encoding="utf-8") as handle:
                source = handle.read()
            relative = os.path.relpath(path, REPO_ROOT)
            tree = ast.parse(source, path)
            for node in ast.walk(tree):
                if not isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
                    continue
                segment = ast.get_source_segment(source, node) or ""
                literals = [value.value for value in ast.walk(node)
                            if isinstance(value, ast.Constant) and isinstance(value.value, str)]
                opens_roster = False
                for call in ast.walk(node):
                    if not isinstance(call, ast.Call) or getattr(call.func, "id", None) != "open":
                        continue
                    if any("roster" in (ast.get_source_segment(source, argument) or "")
                           for argument in call.args):
                        opens_roster = True
                reads = any("roster.toml" in text for text in literals) \
                    or "roster_path()" in segment or "_read_roster_file(" in segment \
                    or "_load_configuration(" in segment or opens_roster
                if reads:
                    found.add((relative, node.name))
        return found

    def _scan_snapshot_reads(self):
        """AC30 source audit: the production call sites of `config_store.read` / `config_store.ensure`."""
        import ast
        found = set()
        for base, dirs, files in os.walk(os.path.join(REPO_ROOT, "anjirlib")):
            dirs[:] = [directory for directory in dirs if directory != "__pycache__"]
            for name in sorted(files):
                if not name.endswith(".py"):
                    continue
                path = os.path.join(base, name)
                with open(path, encoding="utf-8") as handle:
                    source = handle.read()
                tree = ast.parse(source, path)
                for node in ast.walk(tree):
                    if not isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
                        continue
                    for sub in ast.walk(node):
                        if isinstance(sub, ast.Call) and isinstance(sub.func, ast.Attribute) \
                                and sub.func.attr in ("read", "ensure") \
                                and getattr(sub.func.value, "id", None) == "config_store":
                            found.add((os.path.relpath(path, REPO_ROOT), node.name))
        return found

    def test_q30_surface_isolation(self):
        """AC30: the frozen verification command exits 0/OK; the existing public aliases and the PI1 owner
        map are unchanged; every test module isolates HOME/ANJIR_HOME/bootstrap/PI root; and a source audit
        proves the retired roster content is read only by the codec import path, with `config.effective` the
        sole production seat/actor seam."""
        # (a) the frozen verification command, exactly as the plan writes it
        proc = subprocess.run([sys.executable, "-B", VERIFY_FROZEN], capture_output=True, text=True,
                              cwd=REPO_ROOT, timeout=10)
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertIn("OK", proc.stdout)
        self.assertNotIn("FROZEN-ITEM FAILURE", proc.stdout)
        self.assertEqual(proc.stdout.strip(), "OK: 15 frozen items byte-identical to e0129c1")
        # the frozen verifier file itself is the merged-baseline byte stream (never edited by SO2a)
        import hashlib
        with open(VERIFY_FROZEN, "rb") as handle:
            self.assertEqual(hashlib.sha256(handle.read()).hexdigest(),
                             "46b7669166516200453b8e574910b3544e269f1f751e0afea362f4525be1dc3a")

        # (b) the existing public aliases and the PI1 owner map are unchanged
        self.assertIs(anjir.Pi, adapters_module.Pi)
        self.assertIs(anjir.PiUnknownLiveness, adapters_module.PiUnknownLiveness)
        self.assertIs(anjir.pi_delivery_state, adapters_module.pi_delivery_state)
        self.assertIs(anjir.register_pi, sessions.register_pi)
        self.assertIs(anjir.send, core_send.send)
        self.assertEqual(MOVED_NAME_OWNERS["Pi"], "adapters_module")
        self.assertEqual(MOVED_NAME_OWNERS["PiUnknownLiveness"], "adapters_module")
        self.assertEqual(MOVED_NAME_OWNERS["pi_delivery_state"], "adapters_module")
        self.assertEqual(MOVED_NAME_OWNERS["register_pi"], "sessions")
        self.assertEqual(MOVED_NAME_OWNERS["send"], "core_send")
        self.assertEqual(MOVED_NAME_OWNERS["by_user_allowed"], "protocol")
        self.assertEqual(list(protocol.HARNESS_ENV_MARKERS),
                         ["CLAUDE_CODE_MESSAGING_SOCKET", "CLAUDE_CODE_SESSION_ID", "CODEX_SANDBOX",
                          "CODEX_THREAD_ID", "PI_SESSION_ID"])
        # the PI1 TypeScript surface is byte-pinned to the PI-N1 Task 10 revision (including the Task 10
        # review fixes: the served schemas are shape- and TypeBox-checked before any registration, and a
        # failed registration withdraws every attempted tool through hidden re-registration), which builds on
        # the Task 5 published-facts revision (including the Task 5 review fix that publishes the schema-2
        # `{provider, id}` model object) and carries no bootstrap parser; Task 10 adds the thin registry
        # transport, deferred tools and `/anjir-refresh`; the live VPS run replaces the unavailable
        # Pi 1.4.0 `typebox/schema` import with the supplied TypeBox root and compile modules. Task 12 adds
        # the additive schema-2 `pid_ns` facts field (one null-safe `/proc/self/ns/pid` readlink helper).
        with open(os.path.join(REPO_ROOT, "pi-extension", "anjir.ts"), "rb") as handle:
            extension_bytes = handle.read()
        self.assertEqual(hashlib.sha256(extension_bytes).hexdigest(),
                         "f920454aa2e404fc60fdc62ab86f48588cf88d03914c895a0cfdc1b04d8d3dcc")
        extension = extension_bytes.decode("utf-8")
        self.assertIn('const root = (): string => process.env.ANJIR_PI_HOME || join(homedir(), ".anjir");',
                      extension)
        self.assertIn('extCtx.mode !== "tui"', extension)
        self.assertIn('process.env.PI_SESSION_ID = sessionId;', extension)
        self.assertIn('await pi.exec("anjir", ["register", "--harness", "pi"]', extension)
        for forbidden in ("bootstrap.toml", "ANJIR_HOME", "config.db", "ANJIR_DB"):
            with self.subTest(extension_forbidden=forbidden):
                self.assertNotIn(forbidden, extension)

        # (c) every test module that imports the project imports `support` at module level, so it inherits
        #     the isolation seam (the carried F9 import rule); a module importing neither is not a project
        #     test and needs no seam
        import ast
        test_dir = os.path.join(REPO_ROOT, "tests")
        exempt = {"test_atria_usage.py", "test_quota.py"}  # the two named script loaders (F9 rule)
        project_modules = 0
        for name in sorted(os.listdir(test_dir)):
            if not (name.startswith("test_") and name.endswith(".py")) or name in exempt:
                continue
            with open(os.path.join(test_dir, name), encoding="utf-8") as handle:
                source = handle.read()
            tree = ast.parse(source, name)
            imports = set()
            for node in ast.walk(tree):
                if isinstance(node, ast.Import):
                    imports |= {alias.name.split(".")[0] for alias in node.names}
                elif isinstance(node, ast.ImportFrom) and node.module:
                    imports.add(node.module.split(".")[0])
            if not imports & {"anjir", "anjirlib"}:
                continue
            project_modules += 1
            module_level = set()
            for node in tree.body:
                if isinstance(node, ast.Import):
                    module_level |= {alias.name.split(".")[0] for alias in node.names}
                elif isinstance(node, ast.ImportFrom) and node.module:
                    module_level.add(node.module.split(".")[0])
            with self.subTest(module=name):
                self.assertIn("support", module_level,
                              f"{name} imports the project but not support at module level")
        self.assertGreaterEqual(project_modules, 30)  # the audit is not vacuous
        # and the seam really covers the installation locations, with no live-home fallback
        import support as support_module
        self.assertEqual(set(support_module._ISOLATED_HOME_NAMES), {"HOME", "ANJIR_HOME", "ANJIR_PI_HOME"})
        self.assertEqual(set(support_module._ISOLATED_CLEARED_NAMES),
                         {"ANJIR_DB", "ANJIR_VENV", "CLAUDE_HOME", "CODEX_HOME"})
        self.assertIn("PI_SESSION_ID", support_module._ISOLATED_ENV_NAMES)
        self.assertIn(".devrun", os.path.realpath(support_module._SO2_RUN_ROOT))
        self.assertNotEqual(os.path.realpath(os.environ["HOME"]),
                            os.path.realpath(support_module._REAL_HOME))
        self.assertIn(".devrun/so2/", os.environ["HOME"] + "/")
        self.assertIn(".devrun/so2/", os.environ["ANJIR_HOME"] + "/")
        self.assertIn(".devrun/so2/", os.environ["ANJIR_PI_HOME"] + "/")
        # the seam's ordering is load-bearing: the isolated HOME/PI root and the cleared overrides are
        # installed before the wrapped case (and therefore before any product connect) runs
        with open(os.path.join(test_dir, "support.py"), encoding="utf-8") as handle:
            seam_source = handle.read()
        seam_tree = ast.parse(seam_source, "support.py")
        seam = next(node for node in seam_tree.body if isinstance(node, ast.FunctionDef)
                    and node.name == "_run_with_isolated_environment")
        home_lines, pi_lines, clear_lines, connect_lines = [], [], [], []
        for node in ast.walk(seam):
            segment = ast.get_source_segment(seam_source, node) or ""
            if isinstance(node, ast.Call):
                if "connect" in segment and ".connect(" in segment:
                    connect_lines.append(node.lineno)
                if "_ORIGINAL_TESTCASE_RUN" in segment:
                    clear_lines.append(node.lineno)
            if isinstance(node, ast.Assign):
                target = ast.get_source_segment(seam_source, node.targets[0]) or ""
                if 'os.environ["HOME"]' in target:
                    home_lines.append(node.lineno)
                if 'os.environ["ANJIR_PI_HOME"]' in target:
                    pi_lines.append(node.lineno)
        self.assertTrue(home_lines and pi_lines and clear_lines, (home_lines, pi_lines, clear_lines))
        self.assertEqual(connect_lines, [], "the isolation seam must not run a product connect itself")
        self.assertLess(max(home_lines), min(clear_lines), "HOME isolation precedes the wrapped case")
        self.assertLess(max(pi_lines), min(clear_lines), "the PI root isolation precedes the wrapped case")
        # `Base.setUp` also installs the served-database override before its first connect
        with open(os.path.join(test_dir, "support.py"), encoding="utf-8") as handle:
            base_source = handle.read()
        base = next(node for node in ast.parse(base_source).body if isinstance(node, ast.ClassDef)
                    and node.name == "Base")
        patch_line = next(node.lineno for node in ast.walk(base) if isinstance(node, ast.Call)
                          and "patch.dict" in (ast.get_source_segment(base_source, node) or "")
                          and "ANJIR_DB" in (ast.get_source_segment(base_source, node) or ""))
        connect_line = next(node.lineno for node in ast.walk(base) if isinstance(node, ast.Call)
                            and "anjir.connect" in (ast.get_source_segment(base_source, node) or ""))
        self.assertLess(patch_line, connect_line, "Base must isolate ANJIR_DB before it connects")

        # the bootstrap `paths` reads is the one under the isolated HOME, never a live installation file
        isolated_bootstrap = os.path.join(os.environ["HOME"], ".config", "anjir", "bootstrap.toml")
        os.makedirs(os.path.dirname(isolated_bootstrap), exist_ok=True)
        with open(isolated_bootstrap, "w", encoding="utf-8") as handle:
            handle.write('schema = 1\nhome = "%s"\n' % os.path.join(self.root, "q30-home"))
        self.addCleanup(os.unlink, isolated_bootstrap)
        self.assertEqual(paths.read_bootstrap()["path"], isolated_bootstrap)
        self.assertNotEqual(paths.read_bootstrap()["path"],
                            os.path.join(support_module._REAL_HOME, ".config", "anjir", "bootstrap.toml"))
        # ANJIR_HOME still wins over the bootstrap home, exactly as the precedence requires
        self.assertEqual(paths.home(env={"HOME": os.environ["HOME"]}), os.path.join(self.root, "q30-home"))
        self.assertEqual(paths.home(), os.environ["ANJIR_HOME"])

        # (d) the source audit: no production runtime roster-content read outside the codec import path
        found = self._scan_retired_reads()
        unexpected = sorted(found - RETIRED_ROSTER_ALLOWED)
        self.assertEqual(unexpected, [], f"unsanctioned retired-roster read: {unexpected}")
        # the audit is not vacuous: the codec's explicit import and the store's once-only import are found
        self.assertIn(("anjirlib/core/config_codec.py", "load_roster"), found)
        self.assertIn(("anjirlib/core/config_store.py", "_import"), found)
        self.assertIn(("anjirlib/core/config_store.py", "ensure"), found)
        # no effective/occupancy/views/CLI-report function appears in the retired-content set
        report_functions = {"effective", "roster_data", "whoami_data", "roster_text", "status_text",
                            "standup_text", "config_show"}
        for relative, function in found:
            with self.subTest(sanctioned=(relative, function)):
                self.assertNotIn(relative, {"anjirlib/core/occupancy.py", "anjirlib/core/views.py",
                                            "anjirlib/cli/main.py", "anjirlib/api/ops_roster.py",
                                            "anjirlib/core/context.py", "anjirlib/core/refresh.py"})
                self.assertNotIn(function, report_functions)
        # the retired file's content is never a runtime source for `effective`: a changed file changes nothing
        conn = self._connect()
        self.addCleanup(conn.close)
        self._seed()
        before = config.effective(conn, None)
        with open(os.path.join(self.served, "roster.toml"), "w", encoding="utf-8") as handle:
            handle.write('[seats.retiredonly]\nposition = "Retired"\nnickname = "R"\n')
        after = config.effective(conn, None)
        self.assertEqual((after["seats"], after["hash"]), (before["seats"], before["hash"]))
        self.assertNotIn("retiredonly", after["seats"])

        # (e) `config.effective` is the sole production seat/actor seam
        snapshot_calls = self._scan_snapshot_reads()
        self.assertEqual(sorted(snapshot_calls - SNAPSHOT_READ_ALLOWED), [],
                         "a production reader bypasses config.effective")
        self.assertIn(("anjirlib/core/config.py", "effective"), snapshot_calls)
        # every consumer module resolves seats/actors through `config.effective`, never through a snapshot
        for relative in ("anjirlib/core/occupancy.py", "anjirlib/core/roster.py", "anjirlib/core/context.py",
                         "anjirlib/core/refresh.py", "anjirlib/core/handover.py",
                         "anjirlib/core/seat_runner.py", "anjirlib/cli/main.py"):
            with self.subTest(consumer=relative):
                self.assertNotIn(relative, {entry[0] for entry in snapshot_calls})
                with open(os.path.join(REPO_ROOT, relative), encoding="utf-8") as handle:
                    source = handle.read()
                # `config.effective(` directly, or the module's own call-time `_effective(` helper that
                # reaches it through `db.occupancy_module()` (handover's frozen F11 import rule)
                self.assertTrue("config.effective(" in source or "_effective(" in source, relative)


if __name__ == "__main__":
    unittest.main()
