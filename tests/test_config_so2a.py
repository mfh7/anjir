"""SO2a Task 3: strict portable entity codec and immutable shipped defaults (R3, R4, R6, R12; AC19, AC20, AC33).

Every fixture directory lives under the shared per-method `.devrun/so2/` isolation (`tests/support.py`); no
test here reads the user's live home, served store or Pi root.
"""
import json
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import threading
import time
import tomllib
import unittest
from unittest import mock
from support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)
from anjirlib.core import config_store
from anjirlib.core.errors import AnjirError

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

# SO2a Task 4 fixtures: a served state ledger plus its sibling roster, no automatic startup yet.
ROSTER_ONE = '''[team]
name = "Team"
[seats.dev]
position = "Developer"
nickname = "Dev"
'''

ROSTER_TWO = '''[seats.dev]
position = "Developer"
nickname = "Dev"
[seats.qa]
position = "QA"
nickname = "Q"
'''

# §3.2 version-1 SQL, verbatim (individual statements, never executescript).
ENTITIES_SQL = """CREATE TABLE entities(
  kind TEXT NOT NULL CHECK(kind IN ('seat','actor','setting')),
  id TEXT NOT NULL, body TEXT NOT NULL, base TEXT, legacy_seat TEXT,
  updated_at REAL NOT NULL, updated_by TEXT NOT NULL CHECK(updated_by IN ('user','migration')),
  ordinal INTEGER NOT NULL CHECK(ordinal >= 0), PRIMARY KEY(kind,id))"""
EVENTS_SQL = """CREATE TABLE config_events(
  id INTEGER PRIMARY KEY, at REAL NOT NULL, kind TEXT NOT NULL, detail TEXT NOT NULL)"""

_ENSURE_CHILD = '''\
import os, sqlite3, sys, time
from anjirlib.core import config_store
state, barrier, ready = sys.argv[1], sys.argv[2], sys.argv[3]
conn = sqlite3.connect(state, isolation_level=None, timeout=10)
conn.execute("CREATE TABLE IF NOT EXISTS events(id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT, msg_id TEXT, detail TEXT)")
open(ready, "w").close()
deadline = time.monotonic() + 15
while not os.path.exists(barrier):
    if time.monotonic() > deadline:
        sys.exit(3)
    time.sleep(0.005)
try:
    config_store.ensure(conn)
except Exception as error:
    print("ERROR", type(error).__name__, error)
    sys.exit(2)
conn.close()
'''

_KILL_CHILD = '''\
import os, sqlite3, sys
from unittest import mock
from anjirlib.core import config_store
mode, state = sys.argv[1], sys.argv[2]
conn = sqlite3.connect(state, isolation_level=None, timeout=10)
conn.execute("CREATE TABLE IF NOT EXISTS events(id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT, msg_id TEXT, detail TEXT)")
if mode == "before":
    with mock.patch.object(config_store, "_commit", side_effect=lambda cfg: os._exit(7)):
        config_store.ensure(conn)
elif mode == "after":
    real = config_store._commit
    def commit_then_die(cfg):
        real(cfg)
        os._exit(8)
    with mock.patch.object(config_store, "_commit", side_effect=commit_then_die):
        config_store.ensure(conn)
sys.exit(0)
'''

# SO2a Task 7 q23: real bind/removal racers. Each child signals a barrier file, then acts; the parent
# inspects lock ownership (never a sleep as a correctness oracle) and always reaps the child.
_BIND_CHILD = '''\
import os, sys, time
from anjirlib.core import db as dbm, occupancy
state, ready, release, seat = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
conn = dbm.connect(state)
conn.execute("INSERT INTO sessions(name,harness,native_id,project_id) VALUES('s','claude','n','projA')")
conn.execute("BEGIN IMMEDIATE")
open(ready, "w").close()
deadline = time.monotonic() + 15
while not os.path.exists(release):
    if time.monotonic() > deadline:
        conn.execute("ROLLBACK")
        conn.close()
        sys.exit(3)
    time.sleep(0.005)
row = conn.execute("SELECT * FROM sessions WHERE name='s'").fetchone()
occupancy.occupy(conn, row, seat, None, "register")
conn.execute("COMMIT")
conn.close()
'''

_REMOVE_CHILD = '''\
import os, sqlite3, sys, time
from unittest import mock
from anjirlib.core import config, config_store
state, result, seat, timeout, started = (sys.argv[1], sys.argv[2], sys.argv[3], float(sys.argv[4]),
                                         sys.argv[5])
go = sys.argv[6] if len(sys.argv) > 6 and sys.argv[6] != "-" else None
writer_timeout = float(sys.argv[7]) if len(sys.argv) > 7 else None
at_state = sys.argv[8] if len(sys.argv) > 8 and sys.argv[8] != "-" else None
hold = sys.argv[9] if len(sys.argv) > 9 and sys.argv[9] != "-" else None
if writer_timeout is not None:
    config_store.WRITER_TIMEOUT = writer_timeout
open(started, "w").close()
if go is not None:
    deadline = time.monotonic() + 15
    while not os.path.exists(go):
        if time.monotonic() > deadline:
            sys.exit(3)
        time.sleep(0.005)


class _StateConn:
    """SO2a Fix 9 (finding 3): signal immediately before the engine's state BEGIN IMMEDIATE and pause there.

    The parent then probes config while this child provably holds no config lock and has not taken the
    state lock yet, so a busy config at that moment is a lock held across the state acquisition, never
    transient contention from the preliminary `_config_version` read (which has already closed).
    """

    def __init__(self, conn):
        self._conn = conn
        self._signalled = False

    def execute(self, sql, *args):
        if not self._signalled and at_state and "BEGIN IMMEDIATE" in str(sql).upper():
            self._signalled = True
            open(at_state, "w").close()
            deadline = time.monotonic() + 15
            while hold and not os.path.exists(hold):
                if time.monotonic() > deadline:
                    sys.exit(3)
                time.sleep(0.005)
        return self._conn.execute(sql, *args)

    def __getattr__(self, name):
        return getattr(self._conn, name)


conn = sqlite3.connect(state, isolation_level=None, timeout=timeout)
engine_conn = _StateConn(conn)
try:
    with mock.patch("anjirlib.core.protocol.by_user_allowed", return_value=True):
        config.remove(engine_conn, "seat", seat)
    out = "OK"
except BaseException as error:
    out = "%s|%s|%s" % (type(error).__name__, getattr(error, "code", ""), error)
with open(result, "w") as handle:
    handle.write(out)
if conn.in_transaction:
    conn.execute("ROLLBACK")
conn.close()
'''

_TAKE_CHILD = '''\
import os, sys
from anjirlib.core import db as dbm, occupancy
state, result, seat = sys.argv[1], sys.argv[2], sys.argv[3]
conn = dbm.connect(state)
conn.execute("INSERT INTO sessions(name,harness,native_id,project_id) VALUES('s','claude','n','projA')")
row = conn.execute("SELECT * FROM sessions WHERE name='s'").fetchone()
try:
    conn.execute("BEGIN IMMEDIATE")
    occupancy.occupy(conn, row, seat, None, "register")
    conn.execute("COMMIT")
    out = "OK"
except BaseException as error:
    if conn.in_transaction:
        conn.execute("ROLLBACK")
    out = "%s|%s|%s" % (type(error).__name__, getattr(error, "code", ""), error)
with open(result, "w") as handle:
    handle.write(out)
conn.close()
'''


def _child_script(body):
    return f"import sys\nsys.path.insert(0, {REPO_ROOT!r})\n" + body


def _store():
    from anjirlib.core import config_store
    return config_store


def _dbm():
    from anjirlib.core import db
    return db


def _codec():
    """Import the new module at call time: the RED run must discover one method and fail for the missing
    module, never zero tests from an import-isolation accident."""
    from anjirlib.core import config_codec
    return config_codec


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


BASE_ENTITIES = [
    _seat("dev", position="Developer", nickname="Dev", actors=["actor-1"]),
    _actor("actor-1", name="Actor One", persona="hello\n"),
]

LEGACY_ENTITIES = [
    _seat("Legacy.Dotted", position="Legacy", nickname="Legacy Nick", character="legacy persona\n",
          actors=["Legacy.Dotted"]),
    _record("actor", "Legacy.Dotted", {"name": "Legacy Nick", "model": None, "persona": "legacy persona\n"},
            legacy_seat="Legacy.Dotted"),
]


class TestEnsureWritableProbe(unittest.TestCase):
    """F-S5 S1: the `ensure(readonly=False)` no-lock fast path still proves writable capability, without waiting."""

    def setUp(self):
        self.root = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.root, ignore_errors=True)
        self.state = os.path.join(self.root, "state.db")
        conn = sqlite3.connect(self.state, isolation_level=None)
        conn.execute("PRAGMA journal_mode=WAL")
        conn.execute("CREATE TABLE events(id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT,"
                     " msg_id TEXT, detail TEXT)")
        with mock.patch.dict(os.environ, {"ANJIR_HOME": self.root}):
            config_store.ensure(conn)  # initializes config.db version 1 and records the bootstrap audit
            self.assertEqual(conn.execute("PRAGMA journal_mode").fetchone()[0], "wal")
            config_store.ensure(conn)  # the fast path with a writable connection
        conn.close()

    def _ensure(self, conn):
        with mock.patch.dict(os.environ, {"ANJIR_HOME": self.root}):
            return config_store.ensure(conn, readonly=False)

    def test_mode_ro_connection_is_not_writable(self):
        conn = sqlite3.connect(f"file:{self.state}?mode=ro", uri=True, isolation_level=None, timeout=10)
        self.addCleanup(conn.close)
        with self.assertRaises(AnjirError) as caught:
            self._ensure(conn)
        self.assertIn("state.db: not writable", str(caught.exception))
        self.assertEqual(caught.exception.code, 2)
        self.assertFalse(conn.in_transaction)
        self.assertEqual(conn.execute("PRAGMA busy_timeout").fetchone()[0], 10000)  # restored

    def test_mode_ro_with_a_write_lock_holder_fails_without_waiting(self):
        holder = sqlite3.connect(self.state, isolation_level=None, timeout=10)
        self.addCleanup(holder.close)
        holder.execute("BEGIN IMMEDIATE")
        self.addCleanup(lambda: holder.in_transaction and holder.execute("ROLLBACK"))
        conn = sqlite3.connect(f"file:{self.state}?mode=ro", uri=True, isolation_level=None, timeout=10)
        self.addCleanup(conn.close)
        started = time.monotonic()
        with self.assertRaises(AnjirError) as caught:
            self._ensure(conn)
        elapsed = time.monotonic() - started
        self.assertIn("state.db: not writable", str(caught.exception))
        self.assertEqual(caught.exception.code, 2)
        self.assertLess(elapsed, 2.0, f"ensure waited {elapsed:.2f}s of its 10s connect timeout")

    def test_writable_connection_with_a_write_lock_holder_does_not_wait(self):
        holder = sqlite3.connect(self.state, isolation_level=None, timeout=10)
        self.addCleanup(holder.close)
        holder.execute("BEGIN IMMEDIATE")
        self.addCleanup(lambda: holder.in_transaction and holder.execute("ROLLBACK"))
        conn = sqlite3.connect(self.state, isolation_level=None, timeout=10)
        self.addCleanup(conn.close)
        started = time.monotonic()
        outcome = self._ensure(conn)
        elapsed = time.monotonic() - started
        self.assertIsNotNone(outcome)
        self.assertLess(elapsed, 2.0, f"ensure waited {elapsed:.2f}s for the write lock")
        self.assertFalse(conn.in_transaction)
        self.assertEqual(conn.execute("PRAGMA busy_timeout").fetchone()[0], 10000)  # restored

    def test_probe_compares_the_primary_result_code(self):
        """F-S6 S3: an extended BUSY code (`SQLITE_BUSY_RECOVERY`, 261) is writable; READONLY (8) is not.
        `sqlite3.Connection.execute` cannot be patched on the C object, so a delegating wrapper raises on
        `BEGIN IMMEDIATE`."""
        class Failing:
            def __init__(self, conn, code):
                self.conn, self.code = conn, code

            @property
            def in_transaction(self):
                return self.conn.in_transaction

            def execute(self, sql, *args):
                if sql == "BEGIN IMMEDIATE":
                    error = sqlite3.OperationalError("injected")
                    error.sqlite_errorcode = self.code
                    raise error
                return self.conn.execute(sql, *args)

        for code, writable in ((261, True), (5, True), (8, False)):
            with self.subTest(sqlite_errorcode=code):
                conn = sqlite3.connect(self.state, isolation_level=None, timeout=10)
                self.addCleanup(conn.close)
                if writable:
                    config_store._probe_writable_nowait(Failing(conn, code))
                else:
                    with self.assertRaises(AnjirError) as caught:
                        config_store._probe_writable_nowait(Failing(conn, code))
                    self.assertIn("state.db: not writable", str(caught.exception))
                    self.assertEqual(caught.exception.code, 2)
                self.assertFalse(conn.in_transaction)
                self.assertEqual(conn.execute("PRAGMA busy_timeout").fetchone()[0], 10000)  # restored

    @unittest.skipIf(os.geteuid() == 0, "root bypasses file permissions: a 0444 state.db stays writable as uid 0")
    def test_cli_register_on_a_0444_state_exits_2(self):
        # a real ledger (the SO schema stage done) with its sibling config initialized by a writable connect
        home = os.path.join(self.root, "cli-home")
        os.makedirs(home)
        state = os.path.join(home, "state.db")
        with mock.patch.dict(os.environ, {"ANJIR_HOME": home}):
            from anjirlib.core import db as dbm
            dbm.connect(state).close()
        for suffix in ("", "-wal", "-shm"):
            if os.path.exists(state + suffix):
                os.chmod(state + suffix, 0o444)
        env = dict(os.environ, ANJIR_HOME=home, HOME=self.root, CLAUDE_CODE_SESSION_ID="s5-sid")
        env["PYTHONPATH"] = REPO_ROOT + os.pathsep + env.get("PYTHONPATH", "")
        done = subprocess.run([sys.executable, "-B", os.path.join(REPO_ROOT, "anjir.py"), "register"],
                              cwd=self.root, env=env, stdin=subprocess.DEVNULL, capture_output=True,
                              text=True, timeout=60)
        self.assertEqual(done.returncode, 2, done.stderr)
        self.assertTrue(done.stderr.startswith("anjir: state.db: not writable: "), done.stderr)
        self.assertNotIn("Traceback", done.stderr)


class TestConfigSO2a(unittest.TestCase):
    def setUp(self):
        self.root = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.root, ignore_errors=True)
        self._counter = 0

    def _fresh(self):
        self._counter += 1
        return os.path.join(self.root, "dir-%d" % self._counter)

    def _write(self, path, text):
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(text)

    def _write_bytes(self, path, data):
        with open(path, "wb") as handle:
            handle.write(data)

    def _read_text(self, path):
        with open(path, encoding="utf-8") as handle:
            return handle.read()

    def _read_bytes(self, path):
        with open(path, "rb") as handle:
            return handle.read()

    def _sha(self, path):
        import hashlib
        return hashlib.sha256(self._read_bytes(path)).hexdigest()

    def _mutate(self, path, transform):
        self._write(path, transform(self._read_text(path)))

    def _read_tree(self, path):
        out = {}
        for base, _dirs, files in os.walk(path):
            for name in files:
                full = os.path.join(base, name)
                with open(full, "rb") as handle:
                    out[os.path.relpath(full, path)] = handle.read()
        return out

    def _assert_rejects(self, dest, load_path=None):
        """A malformed portable directory must reject whole with exit 2 and change no bytes."""
        before = self._read_tree(dest)
        with self.assertRaises(AnjirError) as cm:
            _codec().load_dir(load_path or dest)
        self.assertEqual(cm.exception.code, 2)
        self.assertEqual(self._read_tree(dest), before)

    # ------------------------------------------------------------------ q19
    def test_q19_codec_roundtrip(self):
        codec = _codec()
        self.dest = self._fresh()
        entities = [
            _seat("dev", position="Developer", nickname="Dev", expertise=["implementation", "testing"],
                  actors=[]),
            _seat("pm.deputy", position="PM", nickname="Deputy", character="deputy",
                  duties="orchestration", profile="Profile text",
                  actors=["unicode-actor", "empty-actor"], base="pm.deputy@0.24.0"),
            _seat("Legacy.Dotted", position="Legacy", nickname="Legacy Nick", character="legacy persona\n",
                  actors=["Legacy.Dotted"]),
            _seat("nulls", position="Nulls", nickname=None, character=None, duties=None, profile=None,
                  expertise=[], actors=[]),
            _actor("unicode-actor", name="Unicode Actor", model="provider/model-1",
                   persona="Ünïcode ✓\n+++\nbody\n", base="unicode-actor@0.24.0"),
            _actor("empty-actor", name="Empty Actor", model="provider/model-2", persona=""),
            _actor("plusplus-actor", name="Plus Actor", model="provider/model-3",
                   persona="+++\nnot front matter\n"),
            _record("actor", "Legacy.Dotted",
                    {"name": "Legacy Nick", "model": None, "persona": "legacy persona\n"},
                    legacy_seat="Legacy.Dotted"),
            _record("setting", "team.name", {"value": "Example Team"}, base="team.name@0.24.0"),
        ]
        codec.write_dir(self.dest, entities)
        loaded = codec.load_dir(self.dest)
        # exact list/order/body/base/legacy metadata equality
        self.assertEqual(loaded, entities)
        self.assertEqual([e["kind"] for e in loaded],
                         ["seat", "seat", "seat", "seat", "actor", "actor", "actor", "actor", "setting"])
        # only manifest/seats/settings/actors/*.md exist
        self.assertEqual(sorted(os.listdir(self.dest)),
                         ["actors", "manifest.toml", "seats.toml", "settings.toml"])
        self.assertEqual(sorted(os.listdir(os.path.join(self.dest, "actors"))),
                         sorted(["unicode-actor.md", "empty-actor.md", "plusplus-actor.md",
                                 "Legacy.Dotted.md"]))
        # the user manifest has no version and no host path/time/event metadata anywhere
        manifest = tomllib.loads(self._read_text(os.path.join(self.dest, "manifest.toml")))
        self.assertEqual(set(manifest), {"schema", "seats", "actors", "settings"})
        self.assertEqual(manifest["schema"], 1)
        self.assertEqual(manifest["seats"], ["dev", "pm.deputy", "Legacy.Dotted", "nulls"])
        self.assertEqual(manifest["actors"],
                         ["unicode-actor", "empty-actor", "plusplus-actor", "Legacy.Dotted"])
        self.assertEqual(manifest["settings"], ["team.name"])
        for rel, raw in self._read_tree(self.dest).items():
            text = raw.decode("utf-8")
            for forbidden in (self.root, "updated_at", "updated_by", "events", "timestamp", "host"):
                self.assertNotIn(forbidden, text, rel)
        # persona bytes are exact: no added or stripped bytes, and a body beginning +++ is preserved
        for actor in entities:
            if actor["kind"] != "actor":
                continue
            raw = self._read_bytes(os.path.join(self.dest, "actors", actor["id"] + ".md"))
            self.assertTrue(raw.startswith(b"+++\n"), actor["id"])
            index = raw.index(b"\n+++\n", 3)
            self.assertEqual(raw[index + 5:], actor["body"]["persona"].encode("utf-8"), actor["id"])
        self.assertTrue(self._read_bytes(os.path.join(self.dest, "actors", "empty-actor.md")).endswith(b"+++\n"))
        # reload is stable (idempotent write of the same records)
        second = os.path.join(self.root, "export-again")
        codec.write_dir(second, loaded)
        self.assertEqual(codec.load_dir(second), entities)

        # SO2a Fix 6 (finding 2): the explicit-actor name rule (printable, at most 60) applies only to
        # explicit actors. A valid first-cut legacy nickname over 60 characters and a valid non-printable
        # legacy nickname round-trip through the portable codec with exact values.
        legacy_dest = self._fresh()
        legacy_records = [
            _seat("LongLegacy", position="Legacy", nickname="L" * 61, actors=["LongLegacy"]),
            _record("actor", "LongLegacy", {"name": "L" * 61, "model": None, "persona": ""},
                    legacy_seat="LongLegacy"),
            _seat("Line.Break", position="Legacy", nickname="line\nbreak", character="two\nlines",
                  actors=["Line.Break"]),
            _record("actor", "Line.Break",
                    {"name": "line\nbreak", "model": None, "persona": "two\nlines"},
                    legacy_seat="Line.Break"),
        ]
        codec.write_dir(legacy_dest, legacy_records)
        # the codec restores each kind in manifest order: seats, then actors
        expected_legacy = ([record for record in legacy_records if record["kind"] == "seat"]
                           + [record for record in legacy_records if record["kind"] == "actor"])
        self.assertEqual(codec.load_dir(legacy_dest), expected_legacy)
        self.assertEqual([record["body"]["nickname"] for record in legacy_records
                          if record["kind"] == "seat"], ["L" * 61, "line\nbreak"])

        # shipped defaults load relative to config_codec.__file__, never cwd
        defaults = codec.load_defaults()
        with open(os.path.join(REPO_ROOT, "pyproject.toml"), "rb") as handle:
            version = tomllib.load(handle)["project"]["version"]
        self.assertEqual(defaults["version"], version)
        seats = [e for e in defaults["entities"] if e["kind"] == "seat"]
        self.assertEqual([e["id"] for e in seats],
                         ["project-manager", "senior-advisor", "process-auditor", "external-researcher",
                          "spike-investigator", "design-writer", "ui-designer", "spec-writer",
                          "spec-reviewer", "plan-writer", "plan-reviewer", "plan-dry-runner",
                          "code-writer", "code-reviewer", "behavior-verifier", "test-suite-runner",
                          "test-quality-auditor", "security-reviewer", "system-operator",
                          "document-writer", "mechanical-worker"])
        self.assertTrue(all(e["body"]["actors"] for e in seats))
        self.assertEqual([e["id"] for e in defaults["entities"] if e["kind"] == "actor"],
                         ["opus", "sol", "glm", "glm-kenari", "terra", "code-writer-high",
                          "code-writer-cloud", "code-writer-mid", "code-writer-budget", "code-writer-low"])
        self.assertFalse([e for e in defaults["entities"] if e["kind"] == "setting"])
        cwd = os.getcwd()
        try:
            os.chdir(self.root)
            self.assertEqual(codec.load_defaults(), defaults)
        finally:
            os.chdir(cwd)

        # Task 6 extension (AC19): export the actual store's user rows, import into a second store and
        # compare the effective hash with the same defaults and selection.
        config = self._configmod()
        conn, served = self._served_state("q19-store-a", roster=None)
        conn.close()
        conn = self._connect(served)
        try:
            self._seed_apply(conn, [
                _seat("dev", position="Exported", nickname="E", actors=["ana"]),
                _actor("ana", name="Ana", model="glm-5.3", persona="body\n+++\n"),
                _record("setting", "team.name", {"value": "Exported Team"}),
            ])
            store_dir = self._fresh()
            portable = [{key: record[key] for key in ("kind", "id", "body", "base", "legacy_seat")}
                        for record in _store().read(conn)["entities"]]
            with self._authorized():
                codec.write_dir(store_dir, portable)
            first = config.effective(conn, None)
            self.assertEqual(first["seats"]["code-writer"]["position"], "Exported")
            self.assertEqual(first["team"], "Exported Team")
        finally:
            conn.close()
        conn2, served2 = self._served_state("q19-store-b", roster=None)
        conn2.close()
        conn2 = self._connect(served2)
        try:
            with self._authorized():
                config.import_dir(conn2, store_dir)
            second = config.effective(conn2, None)
            self.assertEqual((second["seats"], second["actors"], second["hash"]),
                             (first["seats"], first["actors"], first["hash"]))
            self.assertEqual(second["seats"]["code-writer"]["actors"], ["ana"])
        finally:
            conn2.close()
        # the exported bytes never contain the first host's path
        for rel, raw in self._read_tree(store_dir).items():
            self.assertNotIn(os.path.realpath(served), raw.decode("utf-8"), rel)

        # SO2a Fix 8 (finding 4): TOML basic-string escaping covers every control character TOML forbids
        # (DEL included, which JSON quoting left literal), so a valid stored value exports successfully and
        # re-imports with its exact value. Exercised through the real write_dir/load_dir and through the
        # store export/import, with exact values and an equal effective hash.
        control_records = [
            _seat("ctl", position="Ctl", nickname="Del\x7fNick", character="\x01\x1f\x0bchars",
                  duties="tab\there\rcr\nlf\bback\fform", profile="text\x7fend",
                  expertise=["a\x7fb", "\x00\x01", "plain"], actors=[]),
            _seat("Legacy.Ctl", position="Legacy", nickname="Leg\x7facy", character="leg\x1fpersona",
                  actors=["Legacy.Ctl"]),
            _record("actor", "Legacy.Ctl",
                    {"name": "Leg\x7facy", "model": None, "persona": "leg\x1fpersona"},
                    legacy_seat="Legacy.Ctl"),
            _record("setting", "team.name", {"value": "Control Team"}),
        ]
        control_dest = self._fresh()
        codec.write_dir(control_dest, control_records)
        reloaded = codec.load_dir(control_dest)
        self.assertEqual(reloaded, control_records)
        seats_text = self._read_text(os.path.join(control_dest, "seats.toml"))
        self.assertNotIn("\x7f", seats_text)  # the exported text is legal TOML, never a literal DEL
        self.assertIn("\\u007F", seats_text)
        self.assertEqual(reloaded[0]["body"]["profile"], "text\x7fend")
        self.assertEqual(reloaded[0]["body"]["expertise"], ["a\x7fb", "\x00\x01", "plain"])
        self.assertEqual(reloaded[0]["body"]["duties"], "tab\there\rcr\nlf\bback\fform")
        self.assertEqual(reloaded[1]["body"]["nickname"], "Leg\x7facy")
        self.assertEqual(reloaded[2]["body"]["name"], "Leg\x7facy")
        # through the store: seed, export the user rows, import into a second store, equal effective hash
        control = self._configmod()
        conn3, served3 = self._served_state("q19-control-a", roster=None)
        conn3.close()
        conn3 = self._connect(served3)
        try:
            self._seed_apply(conn3, control_records)
            first_hash = control.effective(conn3, None)["hash"]
            control_dir = self._fresh()
            portable = [{key: record[key] for key in ("kind", "id", "body", "base", "legacy_seat")}
                        for record in _store().read(conn3)["entities"]]
            with self._authorized():
                codec.write_dir(control_dir, portable)
        finally:
            conn3.close()
        conn4, served4 = self._served_state("q19-control-b", roster=None)
        conn4.close()
        conn4 = self._connect(served4)
        try:
            with self._authorized():
                control.import_dir(conn4, control_dir)
            second_effective = control.effective(conn4, None)
            self.assertEqual(second_effective["hash"], first_hash)
            self.assertEqual(second_effective["seats"]["ctl"]["profile"], "text\x7fend")
            self.assertEqual(second_effective["seats"]["ctl"]["nickname"], "Del\x7fNick")
            self.assertEqual(second_effective["seats"]["ctl"]["expertise"],
                             ["a\x7fb", "\x00\x01", "plain"])
            self.assertEqual(second_effective["seats"]["Legacy.Ctl"]["nickname"], "Leg\x7facy")
            self.assertEqual(second_effective["actors"]["Legacy.Ctl"]["name"], "Leg\x7facy")
        finally:
            conn4.close()

        # SO2a Fix 16 (code review round 9 finding 2): two actor ids that differ only in case collide on a
        # case-insensitive file system (this repo's APFS), where `actors/Dev.md` and `actors/dev.md` are one
        # file. The export refuses before writing anything, so no destination is left behind.
        collide_dest = self._fresh()
        collide_records = [
            _seat("dev", position="Dev", nickname="lower dev", character="lower persona\n", actors=["dev"]),
            _record("actor", "dev", {"name": "lower dev", "model": None, "persona": "lower persona\n"},
                    legacy_seat="dev"),
            _seat("Dev", position="Dev", nickname="upper dev", character="upper persona\n", actors=["Dev"]),
            _record("actor", "Dev", {"name": "upper dev", "model": None, "persona": "upper persona\n"},
                    legacy_seat="Dev"),
        ]
        with self.assertRaises(AnjirError) as cm_collide:
            codec.write_dir(collide_dest, collide_records)
        self.assertEqual(cm_collide.exception.code, 2)
        self.assertIn("collide when case is ignored", str(cm_collide.exception))
        self.assertIn("Dev, dev", str(cm_collide.exception))
        self.assertFalse(os.path.exists(collide_dest), collide_dest)

    # ------------------------------------------------------------------ q20
    def test_q20_codec_reject(self):
        codec = _codec()

        def unknown_file(d):
            self._write(os.path.join(d, "extra.txt"), "x")
            return d

        def unknown_manifest_field(d):
            self._mutate(os.path.join(d, "manifest.toml"), lambda t: t + "bogus = 1\n")
            return d

        def user_manifest_version(d):
            self._mutate(os.path.join(d, "manifest.toml"), lambda t: t + 'version = "0.24.0"\n')
            return d

        def unknown_seat_field(d):
            self._mutate(os.path.join(d, "seats.toml"),
                         lambda t: t.replace('position = "Developer"', 'position = "Developer"\nbogus = 1'))
            return d

        def unknown_actor_field(d):
            self._mutate(os.path.join(d, "actors", "actor-1.md"),
                         lambda t: t.replace('name = "Actor One"', 'name = "Actor One"\nbogus = 1'))
            return d

        def unknown_settings_field(d):
            self._mutate(os.path.join(d, "settings.toml"), lambda t: t + "bogus = 1\n")
            return d

        def duplicate_manifest_id(d):
            self._mutate(os.path.join(d, "manifest.toml"),
                         lambda t: t.replace('actors = ["actor-1"]', 'actors = ["actor-1", "actor-1"]'))
            return d

        def missing_seats_file(d):
            os.remove(os.path.join(d, "seats.toml"))
            return d

        def missing_manifest_file(d):
            os.remove(os.path.join(d, "manifest.toml"))
            return d

        def manifest_seat_mismatch(d):
            self._mutate(os.path.join(d, "manifest.toml"),
                         lambda t: t.replace('seats = ["dev"]', 'seats = ["dev", "ghost"]'))
            return d

        def manifest_actor_mismatch(d):
            self._mutate(os.path.join(d, "manifest.toml"),
                         lambda t: t.replace('actors = ["actor-1"]', 'actors = ["actor-1", "ghost"]'))
            return d

        def symlink_actor_file(d):
            real = os.path.join(self.root, "real-actor.md")
            self._write_bytes(real, self._read_bytes(os.path.join(d, "actors", "actor-1.md")))
            os.remove(os.path.join(d, "actors", "actor-1.md"))
            os.symlink(real, os.path.join(d, "actors", "actor-1.md"))
            return d

        def nested_actor_dir(d):
            os.makedirs(os.path.join(d, "actors", "nested"))
            return d

        def invalid_utf8(d):
            self._write_bytes(os.path.join(d, "actors", "actor-1.md"),
                              b'+++\nid = "actor-1"\nname = "Actor One"\nmodel = "provider/model-1"\n+++\n\xff\xfe\n')
            return d

        def filename_id_mismatch(d):
            # the file keeps its name (so the manifest set matches) but its front matter id differs
            self._mutate(os.path.join(d, "actors", "actor-1.md"),
                         lambda t: t.replace('id = "actor-1"', 'id = "actor-9"'))
            return d

        def unterminated_frontmatter(d):
            path = os.path.join(d, "actors", "actor-1.md")
            self._write(path, self._read_text(path).rsplit("+++\n", 1)[0])
            return d

        def model_auto(d):
            self._mutate(os.path.join(d, "actors", "actor-1.md"),
                         lambda t: t.replace('model = "provider/model-1"', 'model = "auto"'))
            return d

        def model_absent(d):
            self._mutate(os.path.join(d, "actors", "actor-1.md"),
                         lambda t: t.replace('model = "provider/model-1"\n', ""))
            return d

        def unknown_actor_reference(d):
            self._mutate(os.path.join(d, "seats.toml"),
                         lambda t: t.replace('actors = ["actor-1"]', 'actors = ["ghost"]'))
            return d

        def duplicate_actor_list(d):
            self._mutate(os.path.join(d, "seats.toml"),
                         lambda t: t.replace('actors = ["actor-1"]', 'actors = ["actor-1", "actor-1"]'))
            return d

        def base_prefix_mismatch(d):
            self._mutate(os.path.join(d, "seats.toml"), lambda t: t + 'base = "other@1.0.0"\n')
            return d

        def base_invalid_semver(d):
            self._mutate(os.path.join(d, "seats.toml"), lambda t: t + 'base = "dev@1.0"\n')
            return d

        cases = [
            ("unknown file", unknown_file),
            ("unknown manifest field", unknown_manifest_field),
            ("user manifest version", user_manifest_version),
            ("unknown seat field", unknown_seat_field),
            ("unknown actor field", unknown_actor_field),
            ("unknown settings field", unknown_settings_field),
            ("duplicate manifest id", duplicate_manifest_id),
            ("missing seats.toml", missing_seats_file),
            ("missing manifest.toml", missing_manifest_file),
            ("manifest seat set mismatch", manifest_seat_mismatch),
            ("manifest actor set mismatch", manifest_actor_mismatch),
            ("symlink actor file", symlink_actor_file),
            ("nested actor directory", nested_actor_dir),
            ("invalid UTF8", invalid_utf8),
            ("filename/id mismatch", filename_id_mismatch),
            ("unterminated front matter", unterminated_frontmatter),
            ("model auto", model_auto),
            ("explicit model absent", model_absent),
            ("unknown actor reference", unknown_actor_reference),
            ("duplicate actor list", duplicate_actor_list),
            ("base prefix mismatch", base_prefix_mismatch),
            ("base invalid SemVer", base_invalid_semver),
        ]
        for label, setup in cases:
            with self.subTest(case=label):
                dest = self._fresh()
                codec.write_dir(dest, BASE_ENTITIES)
                load_path = setup(dest)
                self._assert_rejects(dest, load_path)

        # SO2a Fix 13 (code review round 7 finding 2): SemVer 2.0.0 items 9-10. A prerelease or build
        # suffix is one or more non-empty dot-separated identifiers of [0-9A-Za-z-]; a numeric prerelease
        # identifier carries no leading zero (build identifiers may). Each malformed base refuses through
        # the same malformed-base path as `base invalid SemVer` above, one subcase per value.
        # SO2a Fix 14 (code review round 8 finding 2): SemVer 2.0.0 items 2 and 9-10 admit ASCII
        # `[0-9A-Za-z-]` only, so every digit in the pattern is `[0-9]`; non-ASCII decimal digits such as
        # U+0661/U+0662 are refused at both validation sites. Values are written as `\u` escapes.
        # SO2a Fix 14b (pm gate on Fix 14): a non-ASCII digit in each core position, MAJOR/MINOR/PATCH,
        # so a single group reverting to `\d` cannot survive.
        for bad_version in ("1.2.3-01", "1.2.3-..", "1.2.3+a..b", "1.2.3-.a", "1.2.3-a.",
                            "1.2.3-", "1.2.3+",
                            "1.2.3-\u0661a", "1.2.3-1\u0662", "1\u0662.2.3", "1.2.3+\u0661",
                            "1.1\u0662.3", "1.2.1\u0662"):
            with self.subTest(case="base invalid SemVer identifier", version=bad_version):
                dest = self._fresh()
                codec.write_dir(dest, BASE_ENTITIES)
                self._mutate(os.path.join(dest, "seats.toml"),
                             lambda t, base="dev@" + bad_version: t + 'base = "%s"\n' % base)
                self._assert_rejects(dest)

        # valid neighbours at the same site: accepted unchanged (no error, no rewriting)
        for good_version in ("1.2.3-0", "1.2.3-0a", "1.2.3-a.1", "1.2.3-x-y.0.z", "1.2.3+01",
                             "1.2.3+a.b-c", "1.2.3-rc.1+build.007", "1.2.3"):
            with self.subTest(case="base valid SemVer identifier", version=good_version):
                base = "dev@" + good_version
                self.assertEqual(codec._check_base("dev", base), base)

        # the same validator guards the defaults manifest version (spec §3.3), message unchanged
        for bad_version in ("1.2.3-01", "1.2.3+a..b", "1.2.3-\u0661a", "1\u0662.2.3", "1.2.1\u0662"):
            with self.subTest(case="defaults manifest invalid SemVer", version=bad_version):
                manifest_dir = self._fresh()
                os.makedirs(manifest_dir)
                manifest_path = os.path.join(manifest_dir, "manifest.toml")
                self._write(manifest_path,
                            'schema = 1\nversion = "%s"\nseats = []\nactors = []\nsettings = []\n'
                            % bad_version)
                with self.assertRaises(AnjirError) as cm_manifest:
                    codec._load_manifest(manifest_path, require_version=True, layer="defaults")
                self.assertEqual(cm_manifest.exception.code, 2)
                self.assertIn("version must be a valid SemVer string", str(cm_manifest.exception))
        with self.subTest(case="defaults manifest valid SemVer", version="1.2.3-rc.1+007"):
            manifest_dir = self._fresh()
            os.makedirs(manifest_dir)
            manifest_path = os.path.join(manifest_dir, "manifest.toml")
            self._write(manifest_path,
                        'schema = 1\nversion = "1.2.3-rc.1+007"\nseats = []\nactors = []\nsettings = []\n')
            manifest = codec._load_manifest(manifest_path, require_version=True, layer="defaults")
            self.assertEqual(manifest["version"], "1.2.3-rc.1+007")

        # a duplicate record id in the record list rejects (store-boundary duplicate ordinal is Task 4's)
        with self.subTest(case="duplicate record id"):
            with self.assertRaises(AnjirError) as cm_dup:
                codec.validate(BASE_ENTITIES + [dict(BASE_ENTITIES[0])], layer="portable")
            self.assertEqual(cm_dup.exception.code, 2)

        # a symlinked directory is refused whole
        with self.subTest(case="symlink directory"):
            dest = self._fresh()
            codec.write_dir(dest, BASE_ENTITIES)
            link = dest + "-link"
            os.symlink(dest, link)
            self._assert_rejects(dest, link)

        # SO2a Fix 6 (finding 5): each required root member (manifest.toml checked before it is read,
        # seats.toml, settings.toml) must be a regular file and not a symlink; one independent case each.
        # The member itself is never opened: the plain-file check precedes any read of that member.
        for required in ("manifest.toml", "seats.toml", "settings.toml"):
            with self.subTest(case="symlink %s" % required):
                dest = self._fresh()
                codec.write_dir(dest, BASE_ENTITIES)
                outside = os.path.join(self.root, "outside-%s" % required)
                os.rename(os.path.join(dest, required), outside)
                os.symlink(outside, os.path.join(dest, required))
                # the real content still parses through the symlink, so only the symlink rule can refuse it
                self.assertEqual(self._read_bytes(outside),
                                 self._read_bytes(os.path.join(dest, required)))
                real_open = open
                opened = []

                def tracked_open(file, *args, **kwargs):
                    opened.append(os.path.realpath(os.fspath(file)))
                    return real_open(file, *args, **kwargs)

                before = self._read_tree(dest)
                with mock.patch("builtins.open", side_effect=tracked_open):
                    with self.assertRaises(AnjirError) as cm_link:
                        codec.load_dir(dest)
                self.assertEqual(cm_link.exception.code, 2)
                self.assertNotIn(os.path.realpath(os.path.join(dest, required)), opened,
                                 "the required member was read before its plain-file check")
                self.assertEqual(self._read_tree(dest), before)

        # SO2a Fix 6 (finding 7): a partial write failure in each emitted file category leaves the
        # destination empty (or only the named retained files), names the failure, and a retry succeeds.
        for category, suffix in (("manifest", "manifest.toml"), ("seats", "seats.toml"),
                                 ("actor", os.path.join("actors", "actor-1.md")),
                                 ("settings", "settings.toml")):
            with self.subTest(case="partial %s write" % category):
                dest = os.path.join(self.root, "partial-%s" % category)
                real_write = codec._write_bytes

                def partial_write(path, data, *, _suffix=suffix, _real=real_write):
                    if str(path).endswith(_suffix):
                        _real(path, data[: max(1, len(data) // 2)])  # a truncated partial file
                        raise OSError("injected disk full")
                    return _real(path, data)

                with mock.patch.object(codec, "_write_bytes", side_effect=partial_write):
                    with self.assertRaises(AnjirError) as cm_partial:
                        codec.write_dir(dest, BASE_ENTITIES)
                self.assertEqual(cm_partial.exception.code, 2)
                self.assertIn("injected disk full", str(cm_partial.exception))
                self.assertNotIn("retained", str(cm_partial.exception))
                # nothing is left behind: no partial file, and the destination is empty (or was created by
                # this invocation and removed entirely)
                self.assertEqual(sorted(os.listdir(dest)) if os.path.isdir(dest) else [],
                                 [], sorted(os.listdir(dest)) if os.path.isdir(dest) else "absent")
                # a retry to the same destination succeeds and yields the exact records
                codec.write_dir(dest, BASE_ENTITIES)
                self.assertEqual(codec.load_dir(dest), BASE_ENTITIES)

        # legacy owner relationships: nickname/persona equality and single owner
        with self.subTest(case="legacy owner nickname mismatch"):
            dest = self._fresh()
            codec.write_dir(dest, LEGACY_ENTITIES)
            self._mutate(os.path.join(dest, "seats.toml"),
                         lambda t: t.replace('nickname = "Legacy Nick"', 'nickname = "Other Name"'))
            self._assert_rejects(dest)
        with self.subTest(case="legacy actor referenced by another seat"):
            dest = self._fresh()
            codec.write_dir(dest, LEGACY_ENTITIES + [
                _seat("other", position="Other", nickname="Other", actors=["Legacy.Dotted"])])
            self._assert_rejects(dest)

        # export destinations: existing/nonempty/symlink refuse and overwrite nothing
        nonempty = os.path.join(self.root, "nonempty")
        os.makedirs(nonempty)
        self._write(os.path.join(nonempty, "keep.txt"), "keep")
        with self.assertRaises(AnjirError) as cm_nonempty:
            codec.write_dir(nonempty, BASE_ENTITIES)
        self.assertEqual(cm_nonempty.exception.code, 2)
        self.assertEqual(self._read_text(os.path.join(nonempty, "keep.txt")), "keep")
        self.assertEqual(sorted(os.listdir(nonempty)), ["keep.txt"])

        target = os.path.join(self.root, "symlink-target")
        os.makedirs(target)
        link = os.path.join(self.root, "symlink-dest")
        os.symlink(target, link)
        with self.assertRaises(AnjirError):
            codec.write_dir(link, BASE_ENTITIES)
        self.assertEqual(os.listdir(target), [])

        existing_file = os.path.join(self.root, "afile")
        self._write(existing_file, "x")
        with self.assertRaises(AnjirError):
            codec.write_dir(existing_file, BASE_ENTITIES)
        self.assertEqual(self._read_text(existing_file), "x")

        # an injected cleanup failure names the retained file, and cleanup never removes an unrelated file
        dest = os.path.join(self.root, "cleanup")
        original_write = codec._write_bytes
        state = {"calls": 0}

        def boom(path, data):
            state["calls"] += 1
            if state["calls"] == 1:
                result = original_write(path, data)
                self._write(os.path.join(dest, "unrelated.txt"), "keep")
                return result
            raise RuntimeError("injected write failure")

        with mock.patch.object(codec, "_write_bytes", side_effect=boom):
            with self.assertRaises(AnjirError) as cm_cleanup:
                codec.write_dir(dest, BASE_ENTITIES)
        self.assertEqual(cm_cleanup.exception.code, 2)
        self.assertTrue(os.path.exists(os.path.join(dest, "unrelated.txt")),
                        "cleanup removed a file it did not create")
        self.assertFalse(os.path.exists(os.path.join(dest, "manifest.toml")))

        dest = os.path.join(self.root, "cleanup-retained")
        state["calls"] = 0

        with mock.patch.object(codec, "_write_bytes", side_effect=boom), \
                mock.patch.object(codec, "_remove_file", side_effect=OSError("injected cleanup failure")):
            with self.assertRaises(AnjirError) as cm_retained:
                codec.write_dir(dest, BASE_ENTITIES)
        self.assertEqual(cm_retained.exception.code, 2)
        self.assertIn("manifest.toml", str(cm_retained.exception))
        self.assertIn("retained", str(cm_retained.exception))

        # Task 6 extension (AC20): a rejected import leaves the store's rows and events unchanged.
        config = self._configmod()
        conn, served = self._served_state("q20-store", roster=None)
        conn.close()
        conn = self._connect(served)
        try:
            self._seed_apply(conn, [_actor("ana", name="Ana")])
            config_path = os.path.join(served, "config.db")
            before = self._config_ledger(config_path)
            bad = self._fresh()
            codec.write_dir(bad, BASE_ENTITIES)
            self._mutate(os.path.join(bad, "manifest.toml"),
                         lambda t: t.replace('seats = ["dev"]', 'seats = ["dev", "ghost"]'))
            with self.assertRaises(AnjirError) as cm_import:
                with self._authorized():
                    config.import_dir(conn, bad)
            self.assertEqual(cm_import.exception.code, 2)
            self.assertEqual(self._config_ledger(config_path), before)
        finally:
            conn.close()

    # ------------------------------------------------------------------ Task 4 helpers
    def _served_state(self, name, roster=ROSTER_ONE):
        served = os.path.join(self.root, name)
        os.makedirs(served)
        if roster is not None:
            self._write(os.path.join(served, "roster.toml"), roster)
        state = os.path.join(served, "state.db")
        conn = sqlite3.connect(state, isolation_level=None)
        conn.execute("CREATE TABLE events(id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT,"
                     " msg_id TEXT, detail TEXT)")
        return conn, served

    def _popen(self, source, *args):
        env = dict(os.environ)
        env["PYTHONPATH"] = REPO_ROOT + os.pathsep + env.get("PYTHONPATH", "")
        return subprocess.Popen([sys.executable, "-B", "-c", _child_script(source), *args],
                                cwd=REPO_ROOT, env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                text=True)

    def _config_rows(self, config_path):
        config = sqlite3.connect(config_path, isolation_level=None)
        try:
            version = config.execute("PRAGMA user_version").fetchone()[0]
            tables = {row[0] for row in config.execute("SELECT name FROM sqlite_master WHERE type='table'")}
            rows = []
            if "entities" in tables:
                rows = config.execute("SELECT kind, id, base, legacy_seat, ordinal, updated_by FROM entities"
                                      " ORDER BY kind, ordinal").fetchall()
            kinds = []
            if "config_events" in tables:
                kinds = config.execute("SELECT kind FROM config_events ORDER BY id").fetchall()
            return version, rows, kinds
        finally:
            config.close()

    def _assert_unmigrated(self, config_path):
        version, rows, kinds = self._config_rows(config_path)
        self.assertEqual(version, 0)
        self.assertEqual(rows, [])
        self.assertEqual([k[0] for k in kinds if k[0] in ("schema_migrated", "roster_imported")], [])
        # a rolled-back transaction leaves no executescript-committed schema behind either
        config = sqlite3.connect(config_path, isolation_level=None)
        try:
            tables = {row[0] for row in config.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        finally:
            config.close()
        self.assertNotIn("entities", tables)

    def _assert_migrated(self, config_path, *, once=True):
        version, rows, kinds = self._config_rows(config_path)
        names = [k[0] for k in kinds]
        self.assertEqual(version, 1)
        self.assertEqual(names.count("schema_migrated"), 1)
        self.assertEqual(names.count("roster_imported"), 1 if once else names.count("roster_imported"))
        return rows

    # ------------------------------------------------------------------ q07
    def test_q07_schema_once(self):
        """AC7: two real subprocesses first-open one sibling; exact schema/version/events/ordinals, one import."""
        store = _store()
        conn, served = self._served_state("served-q07")
        state = os.path.join(served, "state.db")
        conn.close()
        barrier = os.path.join(self.root, "barrier-q07")
        ready = [os.path.join(self.root, "ready-q07-a"), os.path.join(self.root, "ready-q07-b")]
        procs = [self._popen(_ENSURE_CHILD, state, barrier, ready[0]),
                 self._popen(_ENSURE_CHILD, state, barrier, ready[1])]
        deadline = time.monotonic() + 15
        while not all(os.path.exists(path) for path in ready):
            self.assertLess(time.monotonic(), deadline, "children did not reach the barrier")
            time.sleep(0.005)
        with open(barrier, "w"):
            pass
        for proc in procs:
            out, err = proc.communicate(timeout=15)
            self.assertEqual(proc.returncode, 0, (out, err))
        config_path = os.path.join(served, "config.db")
        config = sqlite3.connect(config_path, isolation_level=None)
        try:
            self.assertEqual(config.execute("PRAGMA user_version").fetchone()[0], 1)
            schema = dict(config.execute("SELECT name, sql FROM sqlite_master WHERE type='table'").fetchall())
            self.assertEqual(schema.get("entities"), ENTITIES_SQL)
            self.assertEqual(schema.get("config_events"), EVENTS_SQL)
            kinds = [row[0] for row in config.execute("SELECT kind FROM config_events ORDER BY id")]
            self.assertEqual(kinds.count("schema_migrated"), 1)
            self.assertEqual(kinds.count("roster_imported"), 1)
            for _id, _at, kind, detail in config.execute(
                    "SELECT id, at, kind, detail FROM config_events ORDER BY id"):
                self.assertEqual(detail, _codec().canonical_json(json.loads(detail)), kind)
            rows = config.execute("SELECT kind, id, base, legacy_seat, ordinal, updated_by FROM entities"
                                  " ORDER BY kind, ordinal").fetchall()
            self.assertEqual(sorted((r[0], r[1]) for r in rows),
                             sorted([("actor", "dev"), ("seat", "dev"), ("setting", "team.name")]))
            self.assertTrue(all(r[4] == 0 for r in rows), rows)
            self.assertTrue(all(r[5] == "migration" for r in rows), rows)
            seat = [r for r in rows if r[0] == "seat"][0]
            self.assertEqual(seat[2], "dev@" + tomllib.loads(
                self._read_text(os.path.join(REPO_ROOT, "anjirlib", "defaults", "manifest.toml")))["version"])
            actor = [r for r in rows if r[0] == "actor"][0]
            self.assertIsNone(actor[2])
            self.assertEqual(actor[3], "dev")
            # stored bodies are the canonical JSON encoding (§3.2), not an arbitrary dump
            for kind, entity_id, body in config.execute("SELECT kind, id, body FROM entities"):
                self.assertEqual(body, _codec().canonical_json(json.loads(body)), (kind, entity_id))
            # the imported seat IDs travel in the event metadata for Task 5's migration S, no entity body
            imported = config.execute("SELECT detail FROM config_events WHERE kind='roster_imported'").fetchone()[0]
            self.assertEqual(json.loads(imported)["seats"], ["dev"])
            self.assertNotIn("position", imported)
            self.assertNotIn("persona", imported)
        finally:
            config.close()
        # a second served state file in the same directory shares this config and imports nothing
        state2 = os.path.join(served, "state2.db")
        conn2 = sqlite3.connect(state2, isolation_level=None)
        conn2.execute("CREATE TABLE events(id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT,"
                      " msg_id TEXT, detail TEXT)")
        outcome = store.ensure(conn2)
        conn2.close()
        self.assertEqual(outcome["kind"], "roster_imported")
        version, rows, kinds = self._config_rows(config_path)
        names = [k[0] for k in kinds]
        self.assertEqual(names.count("schema_migrated"), 1)
        self.assertEqual(names.count("roster_imported"), 1)
        self.assertEqual(len(rows), 3)
        # an absent import finalizes version 1 once and is never retried on a later open (M4-11)
        conn3, served3 = self._served_state("served-q07-absent", roster=None)
        outcome = store.ensure(conn3)
        self.assertEqual(outcome["kind"], "roster_import_absent")
        with open(os.path.join(served3, "roster.toml"), "w") as handle:
            handle.write(ROSTER_ONE)
        outcome = store.ensure(conn3)
        self.assertEqual(outcome["kind"], "roster_import_absent")
        version, rows, kinds = self._config_rows(os.path.join(served3, "config.db"))
        self.assertEqual(version, 1)
        self.assertEqual(rows, [])
        conn3.close()
        # (Fix 2) load_defaults caches the parsed shipped tree per process: the second call reopens no
        # shipped file, and a caller mutating its result cannot change the next call's value.
        codec = _codec()
        first = codec.load_defaults()
        second = codec.load_defaults()
        self.assertEqual(first, second)
        self.assertIsNot(first, second)
        first["version"] = "mutated"
        first["entities"].append({"kind": "seat", "id": "ghost", "body": {}, "base": None,
                                  "legacy_seat": None})
        third = codec.load_defaults()
        self.assertEqual(third, second)
        real_open = builtins_open()
        opened = []

        def watched(file, mode="r", *args, **kwargs):
            if isinstance(file, str) and "anjirlib" in file and "defaults" in file:
                opened.append(file)
            return real_open(file, mode, *args, **kwargs)

        with mock.patch("builtins.open", side_effect=watched):
            fourth = codec.load_defaults()
        self.assertEqual(opened, [])
        self.assertEqual(fourth, second)
        # (Fix 2) the version-1 validation read runs outside the state write lock: with validation
        # deliberately blocked, a second state connection still takes BEGIN IMMEDIATE at once, and the
        # first ensure then completes with the committed outcome.
        conn4, served4 = self._served_state("served-q07-lockfree")
        state4 = os.path.join(served4, "state.db")
        conn4.close()
        initializer = sqlite3.connect(state4, isolation_level=None, timeout=10)
        try:
            self.assertEqual(store.ensure(initializer)["kind"], "roster_imported")
        finally:
            initializer.close()
        entered = threading.Event()
        release = threading.Event()
        real_validate = _codec().validate
        held = {}

        def slow_validate(*args, **kwargs):
            entered.set()
            if not release.wait(15):
                raise AssertionError("validation was never released")
            return real_validate(*args, **kwargs)

        def run_ensure():
            worker = sqlite3.connect(state4, isolation_level=None, timeout=10)
            try:
                held["outcome"] = store.ensure(worker)
            except BaseException as error:  # surfaced to the test thread
                held["error"] = error
            finally:
                worker.close()

        with mock.patch.object(_codec(), "validate", side_effect=slow_validate):
            thread = threading.Thread(target=run_ensure)
            thread.start()
            try:
                self.assertTrue(entered.wait(15), "the version-1 validation never started")
                probe = sqlite3.connect(state4, isolation_level=None, timeout=0)
                try:
                    probe.execute("BEGIN IMMEDIATE")
                    probe.execute("ROLLBACK")
                finally:
                    probe.close()
            finally:
                release.set()
                thread.join(timeout=15)
                self.assertFalse(thread.is_alive(), "ensure did not finish after validation was released")
        self.assertNotIn("error", held, held.get("error"))
        self.assertEqual(held["outcome"]["kind"], "roster_imported")
        # SO2a Fix 15 (code review round 9 finding 1): an explicit upsert edit of a new, unrelated actor
        # keeps the provenance of the rows the automatic import wrote (spec §3.4: updated_by=migration for
        # automatic, user for explicit operations). Only the supplied new row is `user`.
        conn5, served5 = self._served_state("served-q07-provenance")
        conn5.close()
        conn5 = self._connect(served5)
        try:
            config_path5 = os.path.join(served5, "config.db")
            self.assertEqual(store.ensure(conn5)["kind"], "roster_imported")
            migrated = sqlite3.connect(config_path5, isolation_level=None)
            try:
                before_rows = migrated.execute(
                    "SELECT kind, id, updated_at, updated_by FROM entities ORDER BY kind, ordinal").fetchall()
            finally:
                migrated.close()
            self.assertEqual(len(before_rows), 3)
            self.assertTrue(all(row[3] == "migration" for row in before_rows), before_rows)
            self._seed_apply(conn5, [_actor("new-actor", name="New Actor")])
            after = sqlite3.connect(config_path5, isolation_level=None)
            try:
                after_rows = after.execute(
                    "SELECT kind, id, updated_at, updated_by FROM entities ORDER BY kind, ordinal").fetchall()
            finally:
                after.close()
            kept = {(row[0], row[1]): (row[2], row[3]) for row in after_rows if row[1] != "new-actor"}
            self.assertEqual(kept, {(row[0], row[1]): (row[2], row[3]) for row in before_rows})
            new_row = [row for row in after_rows if row[1] == "new-actor"]
            self.assertEqual([(row[0], row[3]) for row in new_row], [("actor", "user")])
        finally:
            conn5.close()
        # SO2a Fix 15b (code review round 9 finding 1, mutant P15-2): an explicit `rm` of the first row of a
        # kind closes the ordinal gap for the untouched later rows (writing only their ordinal, never their
        # provenance), so a later explicit import of a new row of that kind cannot collide with a stored
        # ordinal -- a duplicate ordinal is corruption (§3.3) that `read`/`_read_entities` must report.
        conn6, served6 = self._served_state("served-q07-provenance-rm")
        conn6.close()
        conn6 = self._connect(served6)
        try:
            config_path6 = os.path.join(served6, "config.db")
            self.assertEqual(store.ensure(conn6)["kind"], "roster_imported")
            self._seed_apply(conn6, [_seat("aa", position="A", nickname="A"),
                                     _seat("bb", position="B", nickname="B"),
                                     _seat("cc", position="C", nickname="C")])
            seats = sqlite3.connect(config_path6, isolation_level=None)
            try:
                before_rm = seats.execute(
                    "SELECT id, ordinal, updated_at, updated_by FROM entities WHERE kind='seat'"
                    " ORDER BY ordinal").fetchall()
            finally:
                seats.close()
            self.assertEqual([row[0] for row in before_rm], ["dev", "aa", "bb", "cc"])
            with self._authorized():
                self.assertEqual(self._configmod().remove(conn6, "seat", "aa")["removed"], ["seat:aa"])
            seats = sqlite3.connect(config_path6, isolation_level=None)
            try:
                after_rm = seats.execute(
                    "SELECT id, ordinal, updated_at, updated_by FROM entities WHERE kind='seat'"
                    " ORDER BY ordinal").fetchall()
            finally:
                seats.close()
            self.assertEqual([(row[0], row[1]) for row in after_rm],
                             [("dev", 0), ("bb", 1), ("cc", 2)])
            kept_seats = {row[0]: (row[2], row[3]) for row in before_rm if row[0] != "aa"}
            self.assertEqual({row[0]: (row[2], row[3]) for row in after_rm}, kept_seats)
            self._seed_apply(conn6, [_seat("dd", position="D", nickname="D")])
            self.assertEqual([(record["kind"], record["id"]) for record in store.read(conn6)["entities"]
                              if record["kind"] == "seat"],
                             [("seat", "dev"), ("seat", "bb"), ("seat", "cc"), ("seat", "dd")])
            seats = sqlite3.connect(config_path6, isolation_level=None)
            try:
                after_import = seats.execute(
                    "SELECT id, ordinal, updated_by FROM entities WHERE kind='seat'"
                    " ORDER BY ordinal").fetchall()
            finally:
                seats.close()
            self.assertEqual([(row[0], row[1]) for row in after_import],
                             [("dev", 0), ("bb", 1), ("cc", 2), ("dd", 3)])
            self.assertEqual([row[0] for row in after_import][-1], "dd")
            self.assertEqual(after_import[-1][2], "user")
        finally:
            conn6.close()

    # ------------------------------------------------------------------ q08
    def test_q08_migration_rollback(self):
        """AC8: schema/entity/version/commit failures and pre/post-commit kills leave no partial import."""
        store = _store()
        # schema failure rolls back to version 0 and a retry succeeds
        conn, served = self._served_state("s-schema")
        config_path = os.path.join(served, "config.db")
        with mock.patch.object(store, "_apply_schema", side_effect=RuntimeError("schema boom")):
            with self.assertRaises(RuntimeError):
                store.ensure(conn)
        self.assertFalse(conn.in_transaction)
        self._assert_unmigrated(config_path)
        store.ensure(conn)
        self._assert_migrated(config_path)
        conn.close()
        # entity failure after a partial insert rolls the whole import back
        conn, served = self._served_state("s-entity")
        config_path = os.path.join(served, "config.db")
        real_insert = store._insert_entity
        calls = {"n": 0}

        def failing_insert(config, record, base, ordinal, now):
            calls["n"] += 1
            if calls["n"] == 2:
                raise RuntimeError("entity boom")
            return real_insert(config, record, base, ordinal, now)

        with mock.patch.object(store, "_insert_entity", side_effect=failing_insert):
            with self.assertRaises(RuntimeError):
                store.ensure(conn)
        self.assertFalse(conn.in_transaction)
        self._assert_unmigrated(config_path)
        store.ensure(conn)
        self._assert_migrated(config_path)
        conn.close()
        # version failure rolls back
        conn, served = self._served_state("s-version")
        config_path = os.path.join(served, "config.db")
        with mock.patch.object(store, "_set_version", side_effect=RuntimeError("version boom")):
            with self.assertRaises(RuntimeError):
                store.ensure(conn)
        self.assertFalse(conn.in_transaction)
        self._assert_unmigrated(config_path)
        store.ensure(conn)
        self._assert_migrated(config_path)
        conn.close()
        # commit failure is a named config.db AnjirError(2) and leaves version 0
        conn, served = self._served_state("s-commit")
        config_path = os.path.join(served, "config.db")
        with mock.patch.object(store, "_commit", side_effect=sqlite3.OperationalError("commit boom")):
            with self.assertRaises(AnjirError) as cm:
                store.ensure(conn)
        self.assertEqual(cm.exception.code, 2)
        self.assertIn("config.db", str(cm.exception))
        self.assertFalse(conn.in_transaction)
        self._assert_unmigrated(config_path)
        store.ensure(conn)
        self._assert_migrated(config_path)
        conn.close()
        # a checkpoint failure after a committed write does not undo the commit (M5-11)
        conn, served = self._served_state("s-checkpoint")
        config_path = os.path.join(served, "config.db")
        with mock.patch.object(store, "_checkpoint", side_effect=sqlite3.OperationalError("checkpoint boom")):
            outcome = store.ensure(conn)
        self.assertEqual(outcome["kind"], "roster_imported")
        self._assert_migrated(config_path)
        conn.close()
        # a kill before commit leaves version 0; a retry imports once
        conn, served = self._served_state("s-kill-before")
        state = os.path.join(served, "state.db")
        conn.close()
        proc = self._popen(_KILL_CHILD, "before", state)
        out, err = proc.communicate(timeout=15)
        self.assertEqual(proc.returncode, 7, (out, err))
        config_path = os.path.join(served, "config.db")
        self._assert_unmigrated(config_path)
        conn = sqlite3.connect(state, isolation_level=None)
        store.ensure(conn)
        conn.close()
        self._assert_migrated(config_path)
        # a kill after commit keeps the committed import and a retry does not reimport
        conn, served = self._served_state("s-kill-after")
        state = os.path.join(served, "state.db")
        conn.close()
        proc = self._popen(_KILL_CHILD, "after", state)
        out, err = proc.communicate(timeout=15)
        self.assertEqual(proc.returncode, 8, (out, err))
        config_path = os.path.join(served, "config.db")
        self._assert_migrated(config_path)
        conn = sqlite3.connect(state, isolation_level=None)
        store.ensure(conn)
        conn.close()
        version, rows, kinds = self._config_rows(config_path)
        self.assertEqual([k[0] for k in kinds].count("roster_imported"), 1)
        self.assertEqual(len(rows), 3)
        # a future version is rejected unchanged, never downgraded
        conn, served = self._served_state("s-future")
        config_path = os.path.join(served, "config.db")
        future = sqlite3.connect(config_path, isolation_level=None)
        future.execute("PRAGMA user_version=99")
        future.execute("CREATE TABLE marker(x)")
        future.close()
        before = self._read_bytes(config_path)
        with self.assertRaises(AnjirError) as cm_future:
            store.ensure(conn)
        self.assertEqual(cm_future.exception.code, 2)
        self.assertIn("version", str(cm_future.exception))
        self.assertEqual(self._read_bytes(config_path), before)
        conn.close()

    # ------------------------------------------------------------------ q09
    def test_q09_readonly(self):
        """AC9: readonly readiness/no-write, transaction refusal, WAL fallback vs busy, in-memory no sidecar."""
        store = _store()
        conn, served = self._served_state("served-q09")
        state = os.path.join(served, "state.db")
        config_path = os.path.join(served, "config.db")
        # a raw readonly main cannot lazily initialize, even though the directory is writable
        ro = sqlite3.connect(f"file:{state}?mode=ro", uri=True, isolation_level=None)
        with self.assertRaises(AnjirError) as cm_missing:
            store.ensure(ro, readonly=True)
        self.assertEqual(cm_missing.exception.code, 2)
        self.assertIn("config.db missing or not migrated", str(cm_missing.exception))
        self.assertFalse(os.path.exists(config_path))
        with self.assertRaises(AnjirError):
            store.ensure(ro, readonly=False)
        self.assertFalse(os.path.exists(config_path))
        ro.close()
        # an existing transaction is refused before any config file is created
        conn.execute("BEGIN IMMEDIATE")
        with self.assertRaises(AnjirError) as cm_tx:
            store.ensure(conn)
        self.assertIn("transaction", str(cm_tx.exception))
        self.assertFalse(os.path.exists(config_path))
        conn.execute("ROLLBACK")
        # writable initialize, then readonly readiness and a no-write read
        store.ensure(conn)
        outcome = store.ensure(conn, readonly=True)
        self.assertEqual(outcome["kind"], "roster_imported")
        before = self._read_bytes(config_path)
        snapshot = store.read(conn)
        self.assertEqual(snapshot["import_outcome"]["kind"], "roster_imported")
        self.assertEqual([(e["kind"], e["id"]) for e in snapshot["entities"]],
                         [("seat", "dev"), ("actor", "dev"), ("setting", "team.name")])
        self.assertEqual(self._read_bytes(config_path), before)
        # a readonly main whose directory is writable still cannot authorize initialization
        conn.close()
        # in-memory opens create no config store and no disk sidecar
        mem = sqlite3.connect(":memory:", isolation_level=None)
        mem.execute("CREATE TABLE events(id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT,"
                    " msg_id TEXT, detail TEXT)")
        self.assertIsNone(store.ensure(mem))
        mem.close()
        # narrow WAL fallback: a read-only directory makes mode=ro fail, immutable reads the committed store
        os.chmod(served, 0o555)
        try:
            conn = sqlite3.connect(state, isolation_level=None)
            fallback = store.read(conn)
            conn.close()
            self.assertEqual(fallback["import_outcome"]["kind"], "roster_imported")
        finally:
            os.chmod(served, 0o755)
        # ordinary busy is a named config.db error, never silently read through immutable
        self.assertEqual(store.READER_TIMEOUT, 10)
        conn, served2 = self._served_state("served-q09-busy", roster=None)
        config_path2 = os.path.join(served2, "config.db")
        raw = sqlite3.connect(config_path2, isolation_level=None)
        raw.execute(ENTITIES_SQL)
        raw.execute(EVENTS_SQL)
        raw.execute("PRAGMA user_version=1")
        raw.close()
        writer = sqlite3.connect(config_path2, isolation_level=None)
        writer.execute("BEGIN EXCLUSIVE")
        try:
            with mock.patch.object(store, "READER_TIMEOUT", 1):
                with self.assertRaises(AnjirError) as cm_busy:
                    store.read(conn)
            self.assertEqual(cm_busy.exception.code, 2)
            self.assertIn("config.db", str(cm_busy.exception))
        finally:
            writer.execute("ROLLBACK")
            writer.close()
            conn.close()

        # SO2a Task 5 (AC9 runtime extension): a real `db.connect(readonly=True)` on a served state whose
        # config is missing/old exits 2 with the fix and creates nothing, even though the directory is
        # writable; the gate command fails open (exit 0, not-gating); an in-memory connection has an empty
        # effective and no disk sidecar.
        dbm = _dbm()
        served3 = os.path.join(self.root, "served-q09-connect")
        os.makedirs(served3)
        state3 = os.path.join(served3, "state.db")
        raw = sqlite3.connect(state3, isolation_level=None)
        raw.executescript(dbm.SCHEMA)
        raw.execute("PRAGMA user_version=2")
        raw.commit()
        raw.close()
        config_path3 = os.path.join(served3, "config.db")
        before = self._read_tree(served3)
        with self.assertRaises(AnjirError) as cm_ro:
            dbm.connect(state3, readonly=True)
        self.assertEqual(cm_ro.exception.code, 2)
        self.assertIn("config.db missing or not migrated", str(cm_ro.exception))
        self.assertEqual(self._read_tree(served3), before)
        # the gate fails open on that refusal (exit 0, not-gating). This subcase is the MOCKED boundary
        # (early first pass finding 7d): `db.connect` is replaced by the fix-line error, which proves the
        # gate's exception handling, not the real connect path. The unmocked subcase below exercises the
        # real `db.connect` refusal; `protocol.gate` (anjirlib/core/protocol.py) is reached only after a
        # successful connect, so a refusal at the real connect boundary never calls it.
        import contextlib as _ctx
        import io as _io
        import anjir as _anjir
        import anjirlib.core.protocol as _protocol
        err = _io.StringIO()
        with mock.patch.dict(os.environ, {"ANJIR_DB": state3, "CLAUDE_CODE_SESSION_ID": "sid"}), \
                mock.patch.object(dbm, "connect",
                                  side_effect=AnjirError("config.db missing or not migrated; "
                                                         "run any anjir command outside the sandbox once", 2)), \
                mock.patch.object(_protocol, "gate", wraps=_protocol.gate) as mocked_gate, \
                _ctx.redirect_stderr(err):
            self.assertEqual(_anjir.main(["gate"]), 0)
        self.assertFalse(mocked_gate.called)  # mocked boundary: no connect, no gate
        self.assertIn("anjir gate: could not check", err.getvalue())
        self.assertIn("not gating", err.getvalue())
        # SO2a Task 8 (finding 7d): the same gate call on a disposable served store whose REAL db.connect
        # refuses -- an unmigrated, read-only state -- with no patch of connect. Same exit 0, same fail-open
        # line, and protocol.gate is never reached because the refusal happens at the connect boundary.
        unmocked = os.path.join(self.root, "served-q09-gate-unmocked")
        os.makedirs(unmocked)
        unmocked_state = os.path.join(unmocked, "state.db")
        raw = sqlite3.connect(unmocked_state, isolation_level=None)
        raw.executescript(dbm.SCHEMA)  # schema present, config sibling absent and unmigrated
        raw.execute("PRAGMA user_version=2")
        raw.commit()
        raw.close()
        os.chmod(unmocked_state, 0o444)  # a real refusal: no write can authorize the config store
        self.addCleanup(os.chmod, unmocked_state, 0o644)
        before = self._read_tree(unmocked)
        err = _io.StringIO()
        out = _io.StringIO()
        with mock.patch.dict(os.environ, {"ANJIR_DB": unmocked_state, "CLAUDE_CODE_SESSION_ID": "sid"}), \
                mock.patch.object(_protocol, "gate", wraps=_protocol.gate) as real_gate, \
                _ctx.redirect_stderr(err), _ctx.redirect_stdout(out):
            self.assertEqual(_anjir.main(["gate"]), 0)
        self.assertFalse(real_gate.called, "a refused connect must not reach protocol.gate")
        self.assertEqual(out.getvalue(), "")
        lines = err.getvalue().splitlines()
        self.assertEqual(len(lines), 1, lines)
        self.assertTrue(lines[0].startswith("anjir gate: could not check ("), lines)
        self.assertIn("state.db", lines[0])
        self.assertIn("not writable", lines[0])
        self.assertTrue(lines[0].endswith("; not gating"), lines)
        self.assertFalse(os.path.exists(os.path.join(unmocked, "config.db")))
        self.assertFalse(os.path.exists(os.path.join(unmocked, "venv_was_broken")))
        self.assertEqual(self._read_tree(unmocked), before)

        # SO2a Fix 9 (finding 2): a read-only open of a file that is not a database raises a
        # `sqlite3.DatabaseError` from the readiness probe (not the `OperationalError` the read-only-WAL
        # fallback handles). The connection this branch opened is closed before the same exception is
        # re-raised unchanged: no connection is left to the collector, and the type and message are the
        # caller-visible ones, never a close failure.
        corrupt = os.path.join(self.root, "served-q09-corrupt")
        os.makedirs(corrupt)
        corrupt_state = os.path.join(corrupt, "state.db")
        self._write(corrupt_state, "not a database")
        opened = []
        real_connect = sqlite3.connect

        def recording_connect(*args, **kwargs):
            probe = real_connect(*args, **kwargs)
            opened.append(probe)
            return probe

        with mock.patch.object(sqlite3, "connect", recording_connect):
            with self.assertRaises(sqlite3.DatabaseError) as cm_corrupt:
                _dbm().connect(corrupt_state, readonly=True)
        self.assertIn("file is not a database", str(cm_corrupt.exception))
        self.assertTrue(opened, "the read-only open must have been attempted")
        for probe in opened:
            with self.assertRaises(sqlite3.ProgrammingError):
                probe.execute("SELECT 1")  # closed on the error path, not left open
        self.assertEqual(sorted(os.listdir(corrupt)), ["state.db"])  # nothing created beside it

        # SO2a Fix 8 (finding 2): every SQLite URI built from a filesystem path percent-encodes the
        # absolute pathname before its parameters are appended, so a valid installation/state directory
        # whose name contains `#`, `?` or a percent-escape-looking `%41` is a filename, not URI syntax. The
        # served sibling is found and read, and no unintended file appears in the parent directory (listed
        # before and after). The immutable retry of the read-only-WAL fallback is covered too.
        for name in ("hash#home", "query?home", "pct%41home"):
            with self.subTest(uri_metacharacters=name):
                special = os.path.join(self.root, name)
                os.makedirs(special)
                self._write(os.path.join(special, "roster.toml"), ROSTER_ONE)
                special_state = os.path.join(special, "state.db")
                parent_before = sorted(os.listdir(self.root))
                conn = dbm.connect(special_state)  # writable startup initializes the sibling store
                try:
                    writable_hash = self._effective(conn)["hash"]
                    self.assertEqual(_store().read(conn)["import_outcome"]["kind"], "roster_imported")
                finally:
                    conn.close()
                # a real read-only connect reads the served state and its served sibling
                ro = dbm.connect(special_state, readonly=True)
                try:
                    self.assertEqual(self._effective(ro)["hash"], writable_hash)
                    self.assertEqual(_store().read(ro)["import_outcome"]["kind"], "roster_imported")
                finally:
                    ro.close()
                # the immutable retry path of the config reader: a read-only directory makes mode=ro fail
                os.chmod(special, 0o555)
                try:
                    raw_conn = sqlite3.connect(special_state, isolation_level=None)
                    try:
                        self.assertEqual(_store().read(raw_conn)["import_outcome"]["kind"],
                                         "roster_imported")
                    finally:
                        raw_conn.close()
                finally:
                    os.chmod(special, 0o755)
                # no truncated-name or percent-decoded file was created anywhere
                self.assertEqual(sorted(os.listdir(self.root)), parent_before)
                present = sorted(os.listdir(special))
                for expected in ("config.db", "roster.toml", "state.db"):
                    self.assertIn(expected, present)
                self.assertEqual([entry for entry in present if entry not in
                                  ("config.db", "config.db-shm", "config.db-wal", "roster.toml",
                                   "state.db", "state.db-shm", "state.db-wal")], [])

        # an in-memory connection: empty effective, no config file created
        mem = dbm.connect(":memory:")
        try:
            self.assertEqual(self._effective(mem)["seats"], {})
            self.assertEqual(self._effective(mem)["actors"], {})
        finally:
            mem.close()

    # ------------------------------------------------------------------ q10
    def test_q10_invalid_store(self):
        """AC10: corrupt JSON/types/fields/IDs/order/refs/defaults fail named; read changes no bytes."""
        store = _store()

        def build(name, roster=ROSTER_TWO):
            conn, served = self._served_state(name, roster=roster)
            store.ensure(conn)
            conn.close()
            return os.path.join(served, "config.db")

        def corrupt(path, sql, params=()):
            config = sqlite3.connect(path, isolation_level=None)
            config.execute(sql, params)
            config.close()

        def set_body(path, kind, body):
            corrupt(path, "UPDATE entities SET body=? WHERE kind=?", (body, kind))

        # invalid JSON: a team setting whose absence would otherwise validate, so skipping it is caught
        path = build("invalid-json", roster=ROSTER_ONE)
        set_body(path, "setting", "not json")
        after = self._read_bytes(path)
        sconn = sqlite3.connect(os.path.join(os.path.dirname(path), "state.db"), isolation_level=None)
        with self.assertRaises(AnjirError) as cm_json:
            store.read(sconn)
        self.assertEqual(cm_json.exception.code, 2)
        self.assertIn("JSON", str(cm_json.exception))
        sconn.close()
        self.assertEqual(self._read_bytes(path), after)

        cases = [
            ("wrong body type", lambda p: set_body(p, "seat", "[]")),
            ("unknown field", lambda p: set_body(p, "seat", json.dumps(
                {"position": "Developer", "nickname": "Dev", "bogus": 1}))),
            ("invalid ID", lambda p: corrupt(
                p, "UPDATE entities SET id='bad id' WHERE kind='seat' AND id='dev'")),
            ("duplicate ordinal", lambda p: corrupt(
                p, "UPDATE entities SET ordinal=(SELECT ordinal FROM entities WHERE kind='seat' AND id='dev')"
                   " WHERE kind='seat' AND id='qa'")),
            ("dangling reference", lambda p: set_body(p, "seat", json.dumps(
                {"position": "Developer", "nickname": "Dev", "character": None, "duties": None,
                 "profile": None, "expertise": [], "actors": ["ghost"]}))),
            ("invalid legacy relationship", lambda p: corrupt(
                p, "UPDATE entities SET body=? WHERE kind='actor' AND id='dev'",
                (json.dumps({"name": "Other", "model": None, "persona": ""}),))),
            ("future schema", lambda p: corrupt(p, "PRAGMA user_version=99")),
        ]
        for label, mutate in cases:
            with self.subTest(case=label):
                path = build("invalid-%s" % label.replace(" ", "-"))
                mutate(path)
                after = self._read_bytes(path)
                conn = sqlite3.connect(path, isolation_level=None)
                state = sqlite3.connect(":memory:", isolation_level=None)
                state.execute("CREATE TABLE events(id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT,"
                              " msg_id TEXT, detail TEXT)")
                # read must go through the served sibling of a real file state, so point ANJIR_DB at it
                served_state = os.path.join(os.path.dirname(path), "state.db")
                state.close()
                sconn = sqlite3.connect(served_state, isolation_level=None)
                with self.assertRaises(AnjirError) as cm:
                    store.read(sconn)
                self.assertEqual(cm.exception.code, 2)
                sconn.close()
                conn.close()
                self.assertEqual(self._read_bytes(path), after)
        # an invalid shipped default is not silently replaced by an empty configuration
        path = build("invalid-default")
        conn = sqlite3.connect(os.path.join(os.path.dirname(path), "state.db"), isolation_level=None)
        broken = {"version": "0.24.0", "entities": [
            {"kind": "seat", "id": "dev", "body": {}, "base": None, "legacy_seat": None}]}
        with mock.patch.object(_codec(), "load_defaults", return_value=broken):
            with self.assertRaises(AnjirError) as cm_default:
                store.read(conn)
        self.assertEqual(cm_default.exception.code, 2)
        conn.close()
        # SO2a Fix 6 (finding 4): persisted-body validation is separate from portable-input
        # normalization. A stored body missing a persisted key is refused with AnjirError(2) naming
        # config.db, the entity and the field; `read` never returns values that differ from the validated
        # representation, and effective/the CLI/the API report the error without a traceback and without
        # any write.
        import anjir as _anjir
        from anjirlib.api import http as _api_http  # registers the ops_* modules (config_show)
        from anjirlib.api import registry as _registry
        from anjirlib.core import config as _config

        missing_cases = [
            ("missing seat actors", "seat", "dev",
             {"position": "Developer", "nickname": "Dev", "character": None, "duties": None,
              "profile": None, "expertise": []}, "actors"),
            ("missing seat nickname", "seat", "dev", {"position": "Developer"}, "nickname"),
            ("missing actor name", "actor", "dev", {"model": None, "persona": ""}, "name"),
            ("missing actor model", "actor", "dev", {"name": "Dev", "persona": ""}, "model"),
            ("missing actor persona", "actor", "dev", {"name": "Dev", "model": None}, "persona"),
            ("missing setting value", "setting", "team.name", {}, "value"),
        ]
        for label, kind, entity_id, body, field in missing_cases:
            with self.subTest(missing=label):
                name = "missing-%s" % label.replace(" ", "-")
                conn0, served0 = self._served_state(name, roster=ROSTER_ONE)
                conn0.close()
                conn0 = self._connect(served0)  # a real startup: state version 2 and a version-1 store
                conn0.close()
                path = os.path.join(served0, "config.db")
                corrupt(path, "UPDATE entities SET body=? WHERE kind=? AND id=?",
                        (json.dumps(body), kind, entity_id))
                after = self._read_bytes(path)
                served_state = os.path.join(served0, "state.db")
                sconn = sqlite3.connect(served_state, isolation_level=None)
                with self.assertRaises(AnjirError) as cm_missing:
                    store.read(sconn)
                self.assertEqual(cm_missing.exception.code, 2)
                message = str(cm_missing.exception)
                self.assertIn("config.db", message)
                self.assertIn(f"{kind} {entity_id}", message)
                self.assertIn(field, message)
                # effective reports the same error; it never indexes a missing persisted key
                with self.assertRaises(AnjirError) as cm_eff:
                    _config.effective(sconn, None)
                self.assertEqual(str(cm_eff.exception), message)
                # the API operation propagates the error, never an empty configuration
                with self.assertRaises(AnjirError) as cm_api:
                    _registry.call("config_show", sconn, {"principal": "terminal"})
                self.assertEqual(str(cm_api.exception), message)
                sconn.close()
                # the CLI prints one named diagnostic with empty stdout, no traceback, and writes nothing
                err, out = __import__("io").StringIO(), __import__("io").StringIO()
                import contextlib as _ctx
                with mock.patch.dict(os.environ, {"ANJIR_DB": served_state}), \
                        _ctx.redirect_stderr(err), _ctx.redirect_stdout(out):
                    rc = _anjir.main(["config", "show"])
                self.assertEqual((rc, out.getvalue()), (2, ""), err.getvalue())
                self.assertNotIn("Traceback", err.getvalue())
                self.assertIn(field, err.getvalue())
                self.assertEqual(self._read_bytes(path), after)

        # SO2a Fix 8 (finding 5): a syntactically valid event detail of the wrong shape is corruption too.
        # A non-object detail and a wrong-typed field consumed from a recognized kind are refused by the
        # store reader with AnjirError(2) naming config.db, the event id and the field; read, effective,
        # doctor, the CLI and the API report it without a traceback and without any write.
        event_cases = [
            ("scalar detail", "roster_import_skipped", "1", "detail"),
            ("list detail", "roster_import_skipped", "[1]", "detail"),
            ("string detail", "roster_imported", '"text"', "detail"),
            ("wrong seats type", "roster_imported", json.dumps({"seats": "dev"}), "seats"),
            ("wrong seats item", "roster_imported", json.dumps({"seats": [1]}), "seats"),
            ("wrong error type", "roster_import_skipped", json.dumps({"error": 3}), "error"),
        ]
        for label, kind, detail_text, field in event_cases:
            with self.subTest(event=label):
                conn0, served0 = self._served_state("event-%s" % label.replace(" ", "-"), roster=ROSTER_ONE)
                conn0.close()
                conn0 = self._connect(served0)
                conn0.close()
                path = os.path.join(served0, "config.db")
                raw = sqlite3.connect(path, isolation_level=None)
                cursor = raw.execute("INSERT INTO config_events(at,kind,detail) VALUES(0,?,?)",
                                     (kind, detail_text))
                event_id = cursor.lastrowid
                raw.commit()
                raw.close()
                after = self._read_bytes(path)
                served_state = os.path.join(served0, "state.db")
                sconn = sqlite3.connect(served_state, isolation_level=None)
                with self.assertRaises(AnjirError) as cm_event:
                    store.read(sconn)
                self.assertEqual(cm_event.exception.code, 2)
                message = str(cm_event.exception)
                self.assertIn("config.db", message)
                self.assertIn(str(event_id), message)
                self.assertIn(field, message)
                # effective and the API operation report the same error, never a crash or an empty config
                with self.assertRaises(AnjirError) as cm_eff:
                    _config.effective(sconn, None)
                self.assertEqual(str(cm_eff.exception), message)
                with self.assertRaises(AnjirError) as cm_api:
                    _registry.call("config_show", sconn, {"principal": "terminal"})
                self.assertEqual(str(cm_api.exception), message)
                # doctor reports the same named error, not an AttributeError on a non-object detail
                with self.assertRaises(AnjirError) as cm_doctor:
                    _config.doctor_findings(sconn)
                self.assertEqual(str(cm_doctor.exception), message)
                sconn.close()
                err, out = __import__("io").StringIO(), __import__("io").StringIO()
                with mock.patch.dict(os.environ, {"ANJIR_DB": served_state}), \
                        _ctx.redirect_stderr(err), _ctx.redirect_stdout(out):
                    self.assertEqual(_anjir.main(["config", "show"]), 2)
                self.assertEqual(out.getvalue(), "")
                self.assertNotIn("Traceback", err.getvalue())
                self.assertEqual(err.getvalue().count("\n"), 1, err.getvalue())
                self.assertIn(field, err.getvalue())
                err, out = __import__("io").StringIO(), __import__("io").StringIO()
                with mock.patch.dict(os.environ, {"ANJIR_DB": served_state}), \
                        _ctx.redirect_stderr(err), _ctx.redirect_stdout(out):
                    self.assertEqual(_anjir.main(["doctor"]), 2)
                self.assertNotIn("Traceback", err.getvalue())
                self.assertEqual(err.getvalue().count("\n"), 1, err.getvalue())
                self.assertIn(field, err.getvalue())
                self.assertEqual(self._read_bytes(path), after)

        # SO2a Fix 9 (finding 1): persisted entity metadata is type-checked before it is used. SQLite does
        # not enforce a declared type (`CHECK(ordinal >= 0)` is true for `'oops'` and for `0.5`), so a text
        # ordinal next to an integer one used to escape `read`/`effective`/doctor as a `TypeError`, and a
        # fractional ordinal was silently accepted. A non-integer or negative ordinal and every other
        # persisted column the snapshot consumes with an assumed type are refused as corruption: one named
        # exit-2 error naming config.db, the entity and the field, no traceback, and no byte of the store
        # changed (no normalization into a new order).
        def corrupt_ignoring_checks(path, sql, params=()):
            """A corruption the schema's CHECK constraints would otherwise refuse (negative ordinal, blob
            updated_by): the table really can hold it, because affinity and CHECKs are not type rules."""
            raw = sqlite3.connect(path, isolation_level=None)
            try:
                raw.execute("PRAGMA ignore_check_constraints=ON")
                raw.execute(sql, params)
            finally:
                raw.close()

        metadata_cases = [
            ("text ordinal", "UPDATE entities SET ordinal='oops' WHERE kind='seat' AND id='dev'",
             (), False, "ordinal", "entity seat dev"),
            ("fractional ordinal", "UPDATE entities SET ordinal=0.5 WHERE kind='seat' AND id='dev'",
             (), False, "ordinal", "entity seat dev"),
            ("negative ordinal", "UPDATE entities SET ordinal=-1 WHERE kind='seat' AND id='dev'",
             (), True, "ordinal", "entity seat dev"),
            ("blob base", "UPDATE entities SET base=x'00' WHERE kind='seat' AND id='dev'",
             (), False, "base", "entity seat dev"),
            ("blob legacy seat", "UPDATE entities SET legacy_seat=x'00' WHERE kind='seat' AND id='dev'",
             (), False, "legacy_seat", "entity seat dev"),
            ("text updated at", "UPDATE entities SET updated_at='oops' WHERE kind='seat' AND id='dev'",
             (), False, "updated_at", "entity seat dev"),
            ("blob updated by", "UPDATE entities SET updated_by=x'00' WHERE kind='seat' AND id='dev'",
             (), True, "updated_by", "entity seat dev"),
            ("blob kind", "UPDATE entities SET kind=x'00' WHERE kind='seat' AND id='dev'",
             (), True, "kind", None),
            ("blob id", "UPDATE entities SET id=x'00' WHERE kind='seat' AND id='dev'",
             (), False, "id", None),
        ]
        for label, sql, params, ignore_checks, field, entity_text in metadata_cases:
            with self.subTest(metadata=label):
                conn0, served0 = self._served_state("metadata-%s" % label.replace(" ", "-"), roster=ROSTER_ONE)
                conn0.close()
                conn0 = self._connect(served0)  # a real startup: state version 2 and a version-1 store
                conn0.close()
                path = os.path.join(served0, "config.db")
                (corrupt_ignoring_checks if ignore_checks else corrupt)(path, sql, params)
                after = self._read_bytes(path)
                served_state = os.path.join(served0, "state.db")
                sconn = sqlite3.connect(served_state, isolation_level=None)
                with self.assertRaises(AnjirError) as cm_meta:
                    store.read(sconn)
                self.assertEqual(cm_meta.exception.code, 2)
                message = str(cm_meta.exception)
                self.assertNotIsInstance(cm_meta.exception, TypeError)
                self.assertIn("config.db", message)
                if entity_text is not None:
                    self.assertIn(entity_text, message)
                self.assertIn(field, message)
                # effective reports the same error; it never sorts or indexes the corrupt value
                with self.assertRaises(AnjirError) as cm_eff:
                    _config.effective(sconn, None)
                self.assertEqual(str(cm_eff.exception), message)
                # doctor and the API operation propagate the named error, never a crash
                with self.assertRaises(AnjirError) as cm_doctor:
                    _config.doctor_findings(sconn)
                self.assertEqual(str(cm_doctor.exception), message)
                with self.assertRaises(AnjirError) as cm_api:
                    _registry.call("config_show", sconn, {"principal": "terminal"})
                self.assertEqual(str(cm_api.exception), message)
                sconn.close()
                # both CLI entry points print one named diagnostic, no traceback, empty stdout
                err, out = __import__("io").StringIO(), __import__("io").StringIO()
                import contextlib as _ctx_meta
                for argv in (["config", "show"], ["doctor"]):
                    with self.subTest(metadata=label, argv=argv):
                        err, out = __import__("io").StringIO(), __import__("io").StringIO()
                        with mock.patch.dict(os.environ, {"ANJIR_DB": served_state}), \
                                _ctx_meta.redirect_stderr(err), _ctx_meta.redirect_stdout(out):
                            self.assertEqual(_anjir.main(list(argv)), 2)
                        self.assertEqual(out.getvalue(), "")
                        self.assertNotIn("Traceback", err.getvalue())
                        self.assertEqual(err.getvalue().count("\n"), 1, err.getvalue())
                        self.assertIn(field, err.getvalue())
                        self.assertIn("config.db", err.getvalue())
                self.assertEqual(self._read_bytes(path), after)

        # SO2a Fix 10 (cr-4 finding 1): a configuration store that cannot be opened is a configuration
        # failure inside the named exit-2 boundary, never a raw sqlite3.OperationalError that the generic
        # CLI reports as exit 1. A valid installation is initialized and closed, then its config.db file is
        # replaced by a directory (a real malformed installation, no permission trick): startup raises
        # AnjirError(2) naming config.db, the generic CLI exits 2 with one such diagnostic and empty stdout,
        # and the served state.db keeps every byte.
        conn0, served0 = self._served_state("open-failure", roster=ROSTER_ONE)
        conn0.close()
        conn0 = self._connect(served0)  # a real startup: state version 2 and a version-1 store
        conn0.close()
        config_path = os.path.join(served0, "config.db")
        served_state = os.path.join(served0, "state.db")
        for suffix in ("", "-wal", "-shm"):
            if os.path.exists(config_path + suffix):
                os.remove(config_path + suffix)
        os.makedirs(config_path)
        after = self._read_bytes(served_state)
        # (a) direct startup through the public open path
        with self.assertRaises(AnjirError) as cm_open:
            self._connect(served0)
        self.assertEqual(cm_open.exception.code, 2)
        self.assertIn("config.db", str(cm_open.exception))
        self.assertEqual(self._read_bytes(served_state), after)
        # (b) the generic CLI: one named diagnostic, empty stdout, no traceback
        err, out = __import__("io").StringIO(), __import__("io").StringIO()
        with mock.patch.dict(os.environ, {"ANJIR_DB": served_state,
                                          "CLAUDE_CODE_SESSION_ID": "fix10-sid"}), \
                _ctx.redirect_stderr(err), _ctx.redirect_stdout(out):
            rc = _anjir.main(["register"])
        self.assertEqual((rc, out.getvalue()), (2, ""), err.getvalue())
        self.assertNotIn("Traceback", err.getvalue())
        self.assertEqual(err.getvalue().count("\n"), 1, err.getvalue())
        self.assertIn("config.db", err.getvalue())
        self.assertEqual(self._read_bytes(served_state), after)

        # a well-formed store still reads through the validated representation, unchanged
        path = build("missing-none", roster=ROSTER_ONE)
        sconn = sqlite3.connect(os.path.join(os.path.dirname(path), "state.db"), isolation_level=None)
        try:
            snapshot = store.read(sconn)
            self.assertEqual([(e["kind"], e["id"]) for e in snapshot["entities"]],
                             [("seat", "dev"), ("actor", "dev"), ("setting", "team.name")])
            self.assertEqual(snapshot["entities"][0]["body"]["actors"], ["dev"])
            self.assertEqual(snapshot["entities"][0]["body"]["expertise"], [])
        finally:
            sconn.close()

        # SO2a Fix 5: this test module's own ledger helper reads the served store read-only, so reading it
        # writes nothing and can never create an absent store (the pre-fix helper did both)
        absent = os.path.join(self.root, "ledger-absent.db")
        with self.assertRaises(sqlite3.OperationalError):
            self._config_ledger(absent)
        self.assertFalse(os.path.exists(absent))
        path = build("ledger-readonly")
        before = self._read_bytes(path)
        self._config_ledger(path)
        self.assertEqual(self._read_bytes(path), before)

    # ------------------------------------------------------------------ Task 5 helpers
    def _connect(self, served):
        """A real `db.connect` on the served state file (writable startup)."""
        dbm = _dbm()
        return dbm.connect(os.path.join(served, "state.db"))

    def _effective(self, conn, project=None):
        from anjirlib.core import config
        return config.effective(conn, project)

    def _live_fixture(self):
        return os.path.join(REPO_ROOT, "tests", "fixtures", "live-roster.toml")

    # ------------------------------------------------------------------ q11
    def test_q11_defaults(self):
        """AC11 (ROSTER R1/R5): fresh store has the 21 canonical defaults in order with a concrete shipped actor
        each, ten shipped actors, no team, no user rows; a session takes a seat by its old spelling and gets the
        default actor; a headless seat with no actor still refuses (no fake model synthesized)."""
        codec = _codec()
        dbm = _dbm()
        conn, served = self._served_state("served-q11", roster=None)
        conn.close()
        conn = self._connect(served)
        try:
            eff = self._effective(conn)
            self.assertEqual(list(eff["seats"]),
                             ["project-manager", "senior-advisor", "process-auditor", "external-researcher",
                              "spike-investigator", "design-writer", "ui-designer", "spec-writer",
                              "spec-reviewer", "plan-writer", "plan-reviewer", "plan-dry-runner",
                              "code-writer", "code-reviewer", "behavior-verifier", "test-suite-runner",
                              "test-quality-auditor", "security-reviewer", "system-operator",
                              "document-writer", "mechanical-worker"])
            self.assertTrue(all(seat["actors"] and eff["actors"][seat["actors"][0]]["model"]
                                for seat in eff["seats"].values()))
            self.assertEqual(list(eff["actors"]),
                             ["opus", "sol", "glm", "glm-kenari", "terra", "code-writer-high",
                              "code-writer-cloud", "code-writer-mid", "code-writer-budget", "code-writer-low"])
            self.assertIsNone(eff["team"])
            # no copied user entities: the store's user layer is empty (defaults live in the release tree)
            self.assertEqual(self._config_rows(os.path.join(served, "config.db"))[1], [])
            # the defaults load from an unrelated cwd, never cwd-relative
            cwd = os.getcwd()
            try:
                os.chdir(self.root)
                self.assertEqual(codec.load_defaults()["version"],
                                 tomllib.loads(self._read_text(
                                     os.path.join(REPO_ROOT, "pyproject.toml")))["project"]["version"])
            finally:
                os.chdir(cwd)
            # a session takes a default seat by its old spelling (the stored spelling is kept; the default
            # actor is the shipped one, never a null-model legacy actor)
            conn.execute("INSERT INTO sessions(name,harness,native_id,project_id) VALUES('claude-x','claude','x','p')")
            from anjirlib.core import occupancy
            with dbm.tx(conn):
                occupancy.occupy(conn, conn.execute("SELECT * FROM sessions WHERE name='claude-x'").fetchone(),
                                 "dev", None, "register")
            self.assertEqual(conn.execute("SELECT actor FROM occupancies WHERE seat='code-writer'").fetchone()[0],
                             "code-writer-high")
            # the no-actor rule still fires for a model-bound headless seat, with the config suggestion
            from anjirlib.core import seat_runs
            rule = seat_runs.no_actor_explanation("dev", "some/model", "a-0123456789ab", "dev")
            self.assertIn("has no actor", rule)
            self.assertIn("anjir config export DIR", rule)
            self.assertNotIn("roster.toml", rule)
        finally:
            conn.close()

    # ------------------------------------------------------------------ q13
    def test_q13_live_roster(self):
        """AC13: the supplied live roster imported once into a fresh served sibling: twelve user seats, twelve
        legacy actors (headless included), exact fields/order/team, null models, bases on default collisions,
        and an unchanged source SHA."""
        dbm = _dbm()
        source = self._live_fixture()
        served = os.path.join(self.root, "served-q13")
        os.makedirs(served)
        shutil.copyfile(source, os.path.join(served, "roster.toml"))
        source_sha = self._sha(source)
        conn = self._connect(served)
        try:
            snapshot = _store().read(conn)
            self.assertEqual(snapshot["import_outcome"]["kind"], "roster_imported")
            self.assertEqual(snapshot["import_outcome"]["detail"]["sha256"], source_sha)
            user_seats = [e for e in snapshot["entities"] if e["kind"] == "seat"]
            user_actors = [e for e in snapshot["entities"] if e["kind"] == "actor"]
            self.assertEqual(len(user_seats), 12)
            self.assertEqual(len(user_actors), 12)
            # exact IDs, order, nicknames and null models; every seat got its legacy actor (headless too)
            expected_ids = ["arya", "luna-maya", "fabian", "co-pm", "pm", "spec-author", "plan-author",
                            "plan-review", "code-review", "developer-routine", "developer-standard", "helper"]
            self.assertEqual([e["id"] for e in user_seats], expected_ids)
            self.assertTrue(all(a["body"]["model"] is None for a in user_actors))
            self.assertTrue(all(a["legacy_seat"] == a["id"] for a in user_actors))
            # every seat, headless included, got exactly one legacy actor; none is dropped
            self.assertEqual({a["id"] for a in user_actors}, set(expected_ids))
            self.assertEqual([a["body"]["name"] for a in user_actors],
                             ["Arya", "Luna Maya", "Fabian", "Co-PM", "Om Pusing", "Spec Author",
                              "Plan Author", "Plan Review", "Code Review", "Developer (routine)",
                              "Developer (standard)", "Helper"])
            by_actor = {a["id"]: a for a in user_actors}
            for seat in user_seats:
                actor = by_actor[seat["id"]]
                self.assertEqual(actor["body"]["name"], seat["body"]["nickname"])
                self.assertEqual(actor["body"]["persona"], seat["body"]["character"] or "")
            # bases on the default collisions, null elsewhere
            defaults = _codec().load_defaults()
            version = defaults["version"]
            default_seats = {e["id"] for e in defaults["entities"] if e["kind"] == "seat"}
            from anjirlib.core import seat_names
            for seat in user_seats:
                # an old spelling of a renamed shipped seat keeps its own id in the `id@version` base
                if seat_names.canonical(seat["id"]) in default_seats:
                    self.assertEqual(seat["base"], f"{seat['id']}@{version}")
                else:
                    self.assertIsNone(seat["base"])
            # effective (ROSTER R4): the untouched imported legacy seats contribute nothing to the runtime
            # seats: the shipped contract and shipped actors apply, the team name is preserved, and the
            # legacy null-model actors stay stored and inspectable but are not active
            eff = self._effective(conn)
            self.assertEqual(eff["team"], "Owner Inc.")
            self.assertNotIn("luna-maya", eff["actors"])
            self.assertEqual(eff["seats"]["behavior-verifier"]["nickname"], "Verifier")
            self.assertEqual(eff["seats"]["code-writer"]["actors"],
                             ["code-writer-high", "code-writer-cloud", "code-writer-mid",
                              "code-writer-budget", "code-writer-low"])
            self.assertEqual({e["id"] for e in snapshot["entities"] if e["kind"] == "actor"},
                             set(expected_ids))
        finally:
            conn.close()
        self.assertEqual(self._sha(source), source_sha)

    # ------------------------------------------------------------------ q14
    def test_q14_mixed_roster(self):
        """AC14: explicit ordered actors, same-model actors, an empty list, a mixed-case/dotted legacy id and
        two equal nicknames/personas import exactly; a legacy collision rejects the whole source with no
        partial rows. Ignored top-level keys match the first cut."""
        dbm = _dbm()
        text = ('unrelated = 42\n\n[actors.ana]\nname="Ana"\nmodel="glm-5.3"\n\n'
                '[actors.ben]\nname="Ben"\nmodel="glm-5.3"\n\n'
                '[seats.dev]\nnickname="Dev"\nposition="Developer"\nactors=["ben","ana"]\n\n'
                '[seats.same]\nnickname="Twin"\nposition="Twin"\n\n'
                '[seats.same2]\nnickname="Twin"\nposition="Twin"\n\n'
                '[seats.blank]\nnickname="Blank"\nposition="Ghost"\nactors=[]\n\n'
                '[seats."Legacy.Dotted"]\nnickname="Dot"\nposition="Legacy"\ncharacter="persona"\n')
        conn, served = self._served_state("served-q14", roster=None)
        conn.close()
        self._write(os.path.join(served, "roster.toml"), text)
        conn = self._connect(served)
        try:
            snapshot = _store().read(conn)
            self.assertEqual(snapshot["import_outcome"]["kind"], "roster_imported")
            seats = {e["id"]: e for e in snapshot["entities"] if e["kind"] == "seat"}
            actors = {e["id"]: e for e in snapshot["entities"] if e["kind"] == "actor"}
            self.assertEqual(seats["dev"]["body"]["actors"], ["ben", "ana"])
            self.assertEqual(actors["ana"]["body"]["model"], "glm-5.3")
            self.assertEqual(actors["ben"]["body"]["model"], "glm-5.3")
            self.assertEqual(seats["blank"]["body"]["actors"], [])
            # two equal nicknames still produce two distinct legacy actors (no dedup)
            self.assertEqual(actors["same"]["body"]["name"], "Twin")
            self.assertEqual(actors["same2"]["body"]["name"], "Twin")
            self.assertIsNone(actors["same"]["body"]["model"])
            # no dedup: both equal-nickname seats produced their own actor rows
            self.assertEqual(len([a for a in actors.values() if a["body"]["name"] == "Twin"]), 2)
            # the mixed-case/dotted legacy id is preserved exactly
            self.assertIn("Legacy.Dotted", seats)
            self.assertEqual(actors["Legacy.Dotted"]["legacy_seat"], "Legacy.Dotted")
            # the parser ignores the unknown top-level key
            self.assertEqual(self._effective(conn)["team"], None)
        finally:
            conn.close()
        # a legacy collision (an actors table entry named like a legacy seat) rejects the whole source
        bad = ('[actors.pm]\nname="PM Actor"\nmodel="m"\n\n'
               '[seats.pm]\nnickname="N"\nposition="P"\n')
        conn, served2 = self._served_state("served-q14-bad", roster=None)
        conn.close()
        self._write(os.path.join(served2, "roster.toml"), bad)
        conn = self._connect(served2)
        try:
            snapshot = _store().read(conn)
            self.assertEqual(snapshot["import_outcome"]["kind"], "roster_import_skipped")
            self.assertEqual([e for e in snapshot["entities"] if e["kind"] in ("seat", "actor")], [])
        finally:
            conn.close()

        # SO2a Fix 6 (finding 2): the explicit-actor name restrictions apply only to explicit actors. A
        # first-cut legacy nickname over 60 characters and a valid non-printable legacy nickname (a newline)
        # import automatically, keep their exact values, and the pending migration's S is the source seats.
        long_name = "N" * 61
        broken_name = "line\nbreak"
        text2 = ('[team]\nname = "Legacy Team"\n\n'
                 f'[seats.LongLegacy]\nnickname="{long_name}"\nposition="Legacy Long"\n\n'
                 '[seats."Line.Break"]\nnickname="line\\nbreak"\nposition="Legacy Break"\n'
                 'character="two\\nlines"\n')
        base = os.path.join(self.root, "served-q14-legacy")
        os.makedirs(base)
        state = os.path.join(base, "state.db")
        raw = sqlite3.connect(state, isolation_level=None)
        raw.executescript(dbm.SCHEMA)
        raw.execute("PRAGMA user_version=1")  # a pending SO ledger: the next open completes the migration
        raw.execute("INSERT INTO sessions(name,harness,native_id) VALUES('keep','claude','keep-native')")
        raw.commit()
        raw.close()
        self._write(os.path.join(base, "roster.toml"), text2)
        conn = self._connect(base)
        try:
            snapshot = _store().read(conn)
            self.assertEqual(snapshot["import_outcome"]["kind"], "roster_imported")
            seats = {e["id"]: e for e in snapshot["entities"] if e["kind"] == "seat"}
            actors = {e["id"]: e for e in snapshot["entities"] if e["kind"] == "actor"}
            self.assertEqual(sorted(seats), ["Line.Break", "LongLegacy"])
            self.assertEqual(seats["LongLegacy"]["body"]["nickname"], long_name)
            self.assertEqual(seats["Line.Break"]["body"]["nickname"], broken_name)
            self.assertEqual(seats["Line.Break"]["body"]["character"], "two\nlines")
            self.assertEqual(actors["LongLegacy"]["body"]["name"], long_name)
            self.assertEqual(actors["Line.Break"]["body"]["name"], broken_name)
            self.assertEqual(actors["Line.Break"]["body"]["persona"], "two\nlines")
            self.assertTrue(all(a["legacy_seat"] == a["id"] and a["body"]["model"] is None
                                for a in actors.values()))
            # the pending migration recorded S = the source seats, with the import outcome
            detail = json.loads(conn.execute(
                "SELECT detail FROM events WHERE kind='seat_migration'").fetchone()[0])
            self.assertEqual(sorted(detail["config_import_seats"]), ["Line.Break", "LongLegacy"])
            self.assertEqual(detail["import_outcome"], "roster_imported")
            self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
            effective = self._effective(conn)
            self.assertEqual(effective["team"], "Legacy Team")
            self.assertEqual(effective["seats"]["LongLegacy"]["nickname"], long_name)
            self.assertEqual(effective["actors"]["Line.Break"]["name"], broken_name)
        finally:
            conn.close()

    # ------------------------------------------------------------------ q15
    def test_q15_skip_retirement(self):
        """AC15: a malformed source yields version1/no user rows/defaults, one skipped event and one stderr
        line (hook open included); absent has an absent event and no warning; the retired file is never read
        at runtime (effective/doctor/standup/recorder) and never written or deleted."""
        import contextlib
        import io as _io
        dbm = _dbm()
        served = os.path.join(self.root, "served-q15")
        os.makedirs(served)
        # the skipped warning is once per process; reset so this test observes its own line
        _store()._skipped_reported = False
        self.addCleanup(setattr, _store(), "_skipped_reported", False)
        self._write(os.path.join(served, "roster.toml"), "this is not toml [[[")
        err = _io.StringIO()
        with contextlib.redirect_stderr(err):
            conn = self._connect(served)
        try:
            self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
            snapshot = _store().read(conn)
            self.assertEqual(snapshot["import_outcome"]["kind"], "roster_import_skipped")
            self.assertEqual([e for e in snapshot["entities"]], [])
            self.assertIn("roster.toml not imported", err.getvalue())
            self.assertEqual(err.getvalue().count("roster.toml not imported"), 1)
            # defaults remain available
            self.assertIn("code-writer", self._effective(conn)["seats"])
            # a hook open of a *fresh* skipped install prints the same one line (AC15: including hooks)
            served_hook = os.path.join(self.root, "served-q15-hook")
            os.makedirs(served_hook)
            self._write(os.path.join(served_hook, "roster.toml"), "this is not toml [[[")
            hook_state = os.path.join(served_hook, "state.db")
            raw = sqlite3.connect(hook_state, isolation_level=None)
            raw.executescript(_dbm().SCHEMA.replace(_dbm().OCCUPANCIES_SCHEMA, ""))
            raw.commit()
            raw.close()
            _store().reset_skipped_report()
            hook_err = _io.StringIO()
            from anjirlib.core import handoffs as handoffs_module
            payload = json.dumps({"session_id": "s1", "cwd": served_hook, "source": "startup"})
            with mock.patch.dict(os.environ, {"ANJIR_DB": hook_state}), \
                    contextlib.redirect_stderr(hook_err):
                self.assertEqual(handoffs_module.session_start_main(
                    "claude", stdin=_io.StringIO(payload), env={}), 0)
            self.assertIn("roster.toml not imported", hook_err.getvalue())
            self.assertEqual(hook_err.getvalue().count("roster.toml not imported"), 1)
            # a second skipped install in the same process prints no duplicate line (M7-11)
            served_dup = os.path.join(self.root, "served-q15-dup")
            os.makedirs(served_dup)
            self._write(os.path.join(served_dup, "roster.toml"), "this is not toml [[[")
            dup_err = _io.StringIO()
            with contextlib.redirect_stderr(dup_err):
                dup_conn = self._connect(served_dup)
            try:
                self.assertEqual(_store().read(dup_conn)["import_outcome"]["kind"], "roster_import_skipped")
            finally:
                dup_conn.close()
            self.assertEqual(dup_err.getvalue().count("roster.toml not imported"), 0)
            # doctor (both finding families), standup (cli/main.py standup_text -> views.standup_data) and
            # the seat recorder's configuration read never open the retired file's content after version 1;
            # a stat is allowed, so only content opens are recorded (SO2a Task 8 extends the open spy).
            roster_path = os.path.join(served, "roster.toml")
            reads = []
            from anjirlib.core import config as config_module
            from anjirlib.core import occupancy as occ_module
            from anjirlib.core import seat_recorder as recorder_module
            from anjirlib.core import seat_runner as runner_module
            import anjirlib.cli.main as cli_main_module
            from anjirlib.core import sessions as sessions_module
            with mock.patch.object(sessions_module, "project_id", return_value="q15p"), \
                    mock.patch("builtins.open", side_effect=_watch_open([roster_path], reads)):
                config_module.effective(conn, None)
                config_module.doctor_findings(conn)
                occ_module.doctor_findings(conn)
                cli_main_module.standup_text(conn, cwd=served, adapters={}, now=time.time())
                # the recorder's configuration read (the §3.5 block in run_seat): a real project, so the
                # read happens instead of the no-project early return
                runner_module._resolve_run_actor(conn, "q15p", "dev", None)  # PX8 moved it to the runner
                recorder_module._served_roster_path(conn)  # the compatibility helper: a path, never a read
            self.assertEqual(reads, [])
        finally:
            conn.close()
        # editing/deleting the retired file changes nothing after version 1
        before = self._read_bytes(os.path.join(served, "config.db"))
        with open(os.path.join(served, "roster.toml"), "w") as handle:
            handle.write(ROSTER_ONE)
        conn = self._connect(served)
        try:
            eff = self._effective(conn)
            self.assertEqual(eff["hash"], self._effective(conn)["hash"])
            self.assertIn("code-writer", eff["seats"])
        finally:
            conn.close()
        os.unlink(os.path.join(served, "roster.toml"))
        conn = self._connect(served)
        try:
            self.assertIn("code-writer", self._effective(conn)["seats"])
        finally:
            conn.close()
        # an absent source records an absent event and prints no warning
        conn, served2 = self._served_state("served-q15-absent", roster=None)
        conn.close()
        err = _io.StringIO()
        with contextlib.redirect_stderr(err):
            conn = self._connect(served2)
        try:
            self.assertEqual(_store().read(conn)["import_outcome"]["kind"], "roster_import_absent")
            self.assertNotIn("not imported", err.getvalue())
        finally:
            conn.close()

        # SO2a Fix 4 (early first pass finding 7b, AC15 "malformed/unreadable source"): a source that
        # exists but cannot be read takes the `_import` OSError branch -- `roster_import_skipped` with a
        # null sha256 and a non-empty error, version 1 and zero user entities, one stderr line -- and the
        # source bytes and mode are unchanged once the mode is restored.
        served_unreadable = os.path.join(self.root, "served-q15-unreadable")
        os.makedirs(served_unreadable)
        unreadable = os.path.join(served_unreadable, "roster.toml")
        self._write(unreadable, ROSTER_ONE)
        source_bytes = self._read_bytes(unreadable)
        self.addCleanup(lambda: os.path.exists(unreadable) and os.chmod(unreadable, 0o600))
        _store().reset_skipped_report()
        if os.geteuid() == 0:
            # recorded reason, not skipTest: as root the mode cannot block the read, so this subcase cannot
            # hold; the rest of the method still runs
            print("q15: unreadable-source subcase skipped: euid 0 can read a mode-000 file", file=sys.stderr)
        else:
            os.chmod(unreadable, 0o000)
            skip_err = _io.StringIO()
            with contextlib.redirect_stderr(skip_err):
                conn = self._connect(served_unreadable)
            try:
                outcome = _store().read(conn)["import_outcome"]
                self.assertEqual(outcome["kind"], "roster_import_skipped")
                self.assertIsNone(outcome["detail"]["sha256"])
                self.assertTrue(outcome["detail"]["error"])
                self.assertEqual(os.path.realpath(outcome["detail"]["path"]), os.path.realpath(unreadable))
                self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
                config_rows = sqlite3.connect(os.path.join(served_unreadable, "config.db"),
                                              isolation_level=None)
                try:
                    # the config store finalizes at its own version 1 with no user entity
                    self.assertEqual(config_rows.execute("PRAGMA user_version").fetchone()[0], 1)
                    self.assertEqual(config_rows.execute("SELECT COUNT(*) FROM entities").fetchone()[0], 0)
                finally:
                    config_rows.close()
                self.assertEqual([e for e in _store().read(conn)["entities"]], [])
                self.assertIn("roster.toml not imported", skip_err.getvalue())
                self.assertEqual(skip_err.getvalue().count("roster.toml not imported"), 1)
                # defaults remain available on the skipped install
                self.assertIn("code-writer", self._effective(conn)["seats"])
            finally:
                conn.close()
            os.chmod(unreadable, 0o600)
            self.assertEqual(self._read_bytes(unreadable), source_bytes)
            self.assertEqual(os.stat(unreadable).st_mode & 0o777, 0o600)

    # ------------------------------------------------------------------ q17
    def test_q17_effective_selection_hash(self):
        """AC17: an independently computed canonical hash; project pointer latest/stale/gone/invalid; unknown
        IDs ignored; explicit actor filtering/order and the legacy exception; empty list no fallback; metadata,
        team, version and path changes are not hashed while value/list changes are; no suffix."""
        import hashlib as _hashlib
        dbm = _dbm()
        conn, served = self._served_state("served-q17", roster=None)
        conn.close()
        self._write(os.path.join(served, "roster.toml"),
                    '[actors.alpha]\nname="Alpha"\nmodel="vendor/model-1"\npersona="Careful"\n\n'
                    '[actors.bravo]\nname="Bravo"\nmodel="MODEL_2"\n\n'
                    '[actors.gamma]\nname="Gamma"\nmodel="MODEL_3"\n\n'
                    '[seats.lead]\nposition="Manager"\nnickname="Lead"\nactors=["bravo","alpha"]\n\n'
                    '[seats."Legacy.PM"]\nnickname="Legacy"\nposition="Old"\ncharacter="persona"\n\n'
                    '[seats.empty]\nposition="Vacant"\nnickname="Empty"\nactors=[]\n')
        conn = self._connect(served)
        config_path = os.path.join(served, "config.db")

        def config_exec(sql, params=()):
            cfg = sqlite3.connect(config_path, isolation_level=None)
            try:
                cfg.execute(sql, params)
            finally:
                cfg.close()

        try:
            def canonical(eff):
                return json.dumps({"seats": eff["seats"], "actors": eff["actors"]},
                                  sort_keys=True, separators=(",", ":"), ensure_ascii=False)

            eff = self._effective(conn)
            self.assertEqual(len(eff["hash"]), 16)
            self.assertEqual(eff["hash"], _hashlib.sha256(canonical(eff).encode()).hexdigest()[:16])
            # team/metadata changes are not hashed
            base_hash = eff["hash"]
            config_exec("UPDATE entities SET updated_at=updated_at+1")
            self.assertEqual(self._effective(conn)["hash"], base_hash)
            # a value change is hashed
            config_exec("UPDATE entities SET body=? WHERE kind='actor' AND id='alpha'",
                        (_codec().canonical_json({"name": "Alpha", "model": "vendor/model-1",
                                                  "persona": "Bold"}),))
            self.assertNotEqual(self._effective(conn)["hash"], base_hash)
            # selection: a latest pointer applies; a gone pointer contributes nothing; unknown IDs ignored
            pointer = os.path.join(self.root, "q17-proj.toml")
            self._write(pointer, 'schema=1\nid="proj"\nseats=["lead","ghost"]\nactors=["alpha"]\n')
            conn.execute("INSERT OR REPLACE INTO projects VALUES('proj', ?, 1, NULL)", (pointer,))
            eff = self._effective(conn, "proj")
            self.assertEqual(eff["seats"]["lead"]["actors"], ["alpha"])
            self.assertEqual(eff["ignored"], [{"kind": "seat", "id": "ghost"}])
            self.assertEqual(eff["selection"]["id"], "proj")
            # an explicit unused actor is still included (not filtered to used seats)
            self._write(pointer, 'schema=1\nid="proj"\nseats=["empty"]\nactors=["gamma"]\n')
            self.assertEqual(set(self._effective(conn, "proj")["actors"]), {"gamma"})
            self._write(pointer, 'schema=1\nid="proj"\nseats=["lead"]\nactors=["alpha","bravo"]\n')
            self.assertEqual(set(self._effective(conn, "proj")["actors"]), {"alpha", "bravo"})
            # an ordered actor list is preserved exactly, not sorted
            self._write(pointer, 'schema=1\nid="proj"\nseats=["lead"]\nactors=["bravo","alpha"]\n')
            self.assertEqual(self._effective(conn, "proj")["seats"]["lead"]["actors"], ["bravo", "alpha"])
            # the legacy exception: a legacy actor is included only for its selected owner seat
            self._write(pointer, 'schema=1\nid="proj"\nseats=["Legacy.PM"]\n')
            self.assertEqual(self._effective(conn, "proj")["seats"]["Legacy.PM"]["actors"], ["Legacy.PM"])
            self.assertIn("Legacy.PM", self._effective(conn, "proj")["actors"])
            os.unlink(pointer)
            self.assertIn("lead", self._effective(conn, "proj")["seats"])
            # an explicit empty actor list is never replaced by a fallback
            self._write(pointer, 'schema=1\nid="proj"\nseats=["empty"]\nactors=[]\n')
            self.assertEqual(self._effective(conn, "proj")["seats"]["empty"]["actors"], [])
            # four display-nickname fallbacks and the legacy persona (installation view, no selection)
            from anjirlib.core import config as config_module
            install = self._effective(conn)
            seats, actors = install["seats"], install["actors"]
            self.assertEqual(config_module.display_nickname(seats["lead"], actors, "lead", "alpha"), "Lead")
            self.assertEqual(config_module.display_nickname(seats["Legacy.PM"], actors, "Legacy.PM"), "Legacy")
            self.assertEqual(config_module.display_nickname(seats["empty"], actors, "empty"), "Empty")
            self.assertEqual(actors["Legacy.PM"]["persona"], "persona")
        finally:
            conn.close()

    # ------------------------------------------------------------------ q18
    def test_q18_pending_state_migration(self):
        """AC18: state0/pending1 with valid/invalid/absent roster; the safety copy precedes any old state
        change; only the validated imported S migrates (a newly shipped default-name handle is untouched);
        skip/absent S empty completes 2; an existing 2 is unchanged; a readonly pending1 is refused without a
        retired-file probe."""
        dbm = _dbm()
        from anjirlib.core import occupancy as occ_module
        # (a) a version-0 ledger with a valid roster: the safety copy is written before migration, and the
        #     imported S (the legacy source seats) is what renames; a session named for a *default* seat that
        #     is NOT in the imported source is not renamed.
        base = os.path.join(self.root, "q18-zero")
        os.makedirs(base)
        path = os.path.join(base, "state.db")
        raw = sqlite3.connect(path, isolation_level=None)
        raw.executescript(dbm.SCHEMA.replace(dbm.OCCUPANCIES_SCHEMA, ""))
        raw.execute("INSERT INTO sessions(name,harness,native_id) VALUES('dev','claude','dev-native')")
        raw.execute("INSERT INTO sessions(name,harness,native_id) VALUES('original','claude','orig-native')")
        raw.commit()
        raw.close()
        self._write(os.path.join(base, "roster.toml"),
                    '[seats.original]\nnickname="Original"\nposition="Orig"\n')
        # instrument the safety-copy seam: config.db must not exist when the copy is taken (M6-1)
        self._config_existed_during_snapshot = None
        real_snapshot = dbm._snapshot_before_so
        test = self

        def watched_snapshot(snapshot_path, snapshot_conn):
            test._config_existed_during_snapshot = os.path.exists(
                os.path.join(os.path.dirname(snapshot_path), "config.db"))
            return real_snapshot(snapshot_path, snapshot_conn)

        patcher = mock.patch.object(dbm, "_snapshot_before_so", side_effect=watched_snapshot)
        patcher.start()
        self.addCleanup(patcher.stop)
        conn = dbm.connect(path)
        try:
            self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
            self.assertEqual(len(list(__import__("glob").glob(path + ".pre-so-*"))), 1)
            self.assertFalse(self._config_existed_during_snapshot)  # safety copy precedes config init
            handles = {r[0] for r in conn.execute("SELECT name FROM sessions")}
            # only `original` (the imported S) is renamed to a handle; the default-name `dev` is untouched
            self.assertIn("dev", handles)
            self.assertTrue(any(h.startswith("claude-orig") for h in handles), handles)
            self.assertFalse(any(h.startswith("claude-dev") for h in handles), handles)
            detail = json.loads(conn.execute("SELECT detail FROM events WHERE kind='seat_migration'").fetchone()[0])
            self.assertEqual(detail["config_import_seats"], ["original"])
            self.assertEqual(detail["import_outcome"], "roster_imported")
        finally:
            conn.close()
        # (b) a pending version-1 ledger with an invalid roster completes 2 with S empty and no re-keying
        base2 = os.path.join(self.root, "q18-pending")
        os.makedirs(base2)
        path2 = os.path.join(base2, "state.db")
        raw = sqlite3.connect(path2, isolation_level=None)
        raw.executescript(dbm.SCHEMA)
        raw.execute("PRAGMA user_version=1")
        raw.execute("INSERT INTO sessions(name,harness,native_id) VALUES('pm','claude','pm-native')")
        raw.commit()
        raw.close()
        self._write(os.path.join(base2, "roster.toml"), "this is not toml [[[")
        err = __import__("io").StringIO()
        import contextlib
        with contextlib.redirect_stderr(err):
            conn = dbm.connect(path2)
        try:
            self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
            self.assertEqual(conn.execute("SELECT COUNT(*) FROM occupancies").fetchone()[0], 0)
            # the default-name handle pm is NOT renamed (S empty)
            self.assertIsNotNone(conn.execute("SELECT 1 FROM sessions WHERE name='pm'").fetchone())
            detail = json.loads(conn.execute("SELECT detail FROM events WHERE kind='seat_migration'").fetchone()[0])
            self.assertEqual(detail["config_import_seats"], [])
            self.assertEqual(detail["import_outcome"], "roster_import_skipped")
        finally:
            conn.close()
        # (c) a readonly pending1 is refused without a retired-file probe and writes nothing
        base3 = os.path.join(self.root, "q18-ro")
        os.makedirs(base3)
        path3 = os.path.join(base3, "state.db")
        raw = sqlite3.connect(path3, isolation_level=None)
        raw.executescript(dbm.SCHEMA)
        raw.execute("PRAGMA user_version=1")
        raw.commit()
        raw.close()
        self._write(os.path.join(base3, "roster.toml"), ROSTER_ONE)
        before = self._read_bytes(path3)
        # a readonly refusal must not even probe the retired file (M6-5)
        real_exists = os.path.exists
        probes = []

        def watched_exists(target):
            probes.append(os.fspath(target) if isinstance(target, (str, bytes, os.PathLike)) else target)
            return real_exists(target)

        with mock.patch("builtins.open", side_effect=AssertionError("readonly probe read the roster")), \
                mock.patch("os.path.exists", side_effect=watched_exists):
            with self.assertRaises(AnjirError) as cm_ro:
                dbm.connect(path3, readonly=True)
        self.assertEqual(cm_ro.exception.code, 2)
        self.assertIn("predates the seat migration", str(cm_ro.exception))
        self.assertFalse(any("roster.toml" in str(p) for p in probes), probes)
        self.assertEqual(self._read_bytes(path3), before)
        # (d) an existing version-2 ledger is unchanged and keeps its provenance
        conn = dbm.connect(path2)
        try:
            self.assertEqual(conn.execute("SELECT COUNT(*) FROM events WHERE kind='seat_migration'").fetchone()[0], 1)
        finally:
            conn.close()
        # a direct migrate_seats on a version-2 ledger is a no-op (M6-6)
        conn = sqlite3.connect(path2, isolation_level=None)
        try:
            self.assertIsNone(occ_module.migrate_seats(conn))
            self.assertEqual(conn.execute("SELECT COUNT(*) FROM events WHERE kind='seat_migration'").fetchone()[0], 1)
        finally:
            conn.close()
        # (e) a pending version-1 ledger with an absent roster also completes 2 with S empty
        base4 = os.path.join(self.root, "q18-absent")
        os.makedirs(base4)
        path4 = os.path.join(base4, "state.db")
        raw = sqlite3.connect(path4, isolation_level=None)
        raw.executescript(dbm.SCHEMA)
        raw.execute("PRAGMA user_version=1")
        raw.commit()
        raw.close()
        conn = dbm.connect(path4)
        try:
            self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
            detail = json.loads(conn.execute("SELECT detail FROM events WHERE kind='seat_migration'").fetchone()[0])
            self.assertEqual(detail["config_import_seats"], [])
            self.assertEqual(detail["import_outcome"], "roster_import_absent")
        finally:
            conn.close()
        # (f) Task 6 extension: a later explicit roster import records its config event but never reruns
        #     the operational seat migration (M6-7).
        from anjirlib.core import protocol as protocol_module
        self._write(os.path.join(base2, "roster.toml"),
                    '[seats.original]\nnickname="Original"\nposition="Orig"\n')
        conn = dbm.connect(path2)
        try:
            with mock.patch.object(protocol_module, "by_user_allowed", return_value=True):
                from anjirlib.core import config as config_module
                config_module.import_roster(conn)
            self.assertEqual(conn.execute("PRAGMA user_version").fetchone()[0], 2)
            self.assertEqual(conn.execute("SELECT COUNT(*) FROM events WHERE kind='seat_migration'").fetchone()[0], 1)
            self.assertEqual(_store().read(conn)["import_outcome"]["kind"], "roster_imported")
        finally:
            conn.close()
        # (g) SO2a Fix 8 (finding 3): the pending migration takes S only from the automatic import. A second
        #     pending version-1 ledger sharing config.db keeps the automatic S after a real explicit forced
        #     import (whose event carries no `seats`), so its seat-named session is still converted, with
        #     names, occupancies, version and recorded migration provenance asserted.
        shared = os.path.join(self.root, "q18-shared")
        os.makedirs(shared)
        self._write(os.path.join(shared, "roster.toml"),
                    '[seats.custom]\nnickname="Custom"\nposition="Dev"\n')
        first = dbm.connect(os.path.join(shared, "state.db"))
        try:
            with mock.patch.object(protocol_module, "by_user_allowed", return_value=True):
                from anjirlib.core import config as config_module
                config_module.import_roster(first, force=True)
            automatic = _store().read(first)["automatic_import_outcome"]
            self.assertEqual(automatic["detail"]["seats"], ["custom"])
            latest = _store().read(first)["import_outcome"]
            self.assertEqual(latest["kind"], "roster_imported")
            self.assertNotIn("seats", latest["detail"])  # the explicit event never carries S
        finally:
            first.close()

        def pending_sibling(name, session_name):
            state = os.path.join(shared, name)
            raw = sqlite3.connect(state, isolation_level=None)
            raw.executescript(dbm.SCHEMA)
            raw.execute("PRAGMA user_version=1")
            raw.execute("INSERT INTO sessions(name,harness,native_id,project_id)"
                        " VALUES(?,'claude','12345678-native','proj')", (session_name,))
            raw.commit()
            raw.close()
            return state

        second = dbm.connect(pending_sibling("second.db", "custom"))
        try:
            self.assertEqual(second.execute("PRAGMA user_version").fetchone()[0], 2)
            names = [row[0] for row in second.execute("SELECT name FROM sessions ORDER BY name")]
            self.assertEqual(names, ["claude-12345678"], names)
            self.assertEqual([tuple(row) for row in second.execute("SELECT seat FROM occupancies")],
                             [("custom",)])
            detail = json.loads(second.execute(
                "SELECT detail FROM events WHERE kind='seat_migration'").fetchone()[0])
            self.assertEqual(detail["config_import_seats"], ["custom"])
            self.assertEqual(detail["import_outcome"], "roster_imported")
            self.assertEqual(detail["seats"], 1)
            self.assertEqual(detail["occupancies"], 1)
        finally:
            second.close()

        # (h) the automatic import skipped, then an explicit repair: S stays empty, so the repaired seat
        #     name is never treated as an old seat-named handle, and the recorded provenance is the
        #     automatic skipped outcome (not the later explicit roster_imported).
        skipped = os.path.join(self.root, "q18-skipped-repair")
        os.makedirs(skipped)
        self._write(os.path.join(skipped, "roster.toml"), "this is not toml [[[")
        _store().reset_skipped_report()
        err = __import__("io").StringIO()
        with contextlib.redirect_stderr(err):
            repair_conn = dbm.connect(os.path.join(skipped, "state.db"))
        try:
            self.assertEqual(_store().read(repair_conn)["import_outcome"]["kind"], "roster_import_skipped")
            self._write(os.path.join(skipped, "roster.toml"),
                        '[seats.custom]\nnickname="Custom"\nposition="Dev"\n')
            with mock.patch.object(protocol_module, "by_user_allowed", return_value=True):
                from anjirlib.core import config as config_module
                config_module.import_roster(repair_conn)
            self.assertEqual(_store().read(repair_conn)["import_outcome"]["kind"], "roster_imported")
            self.assertEqual(_store().read(repair_conn)["automatic_import_outcome"]["kind"],
                             "roster_import_skipped")
        finally:
            repair_conn.close()
        shared = skipped
        third = dbm.connect(pending_sibling("third.db", "custom"))
        try:
            self.assertEqual(third.execute("PRAGMA user_version").fetchone()[0], 2)
            self.assertEqual([row[0] for row in third.execute("SELECT name FROM sessions")], ["custom"])
            self.assertEqual(third.execute("SELECT COUNT(*) FROM occupancies").fetchone()[0], 0)
            detail = json.loads(third.execute(
                "SELECT detail FROM events WHERE kind='seat_migration'").fetchone()[0])
            self.assertEqual(detail["config_import_seats"], [])
            self.assertEqual(detail["import_outcome"], "roster_import_skipped")
            self.assertEqual(detail["seats"], 0)
        finally:
            third.close()

    # ------------------------------------------------------------------ Task 6 helpers
    def _configmod(self):
        from anjirlib.core import config
        return config

    def _authorized(self):
        """Authorized internal-call authority: the core write helpers own the terminal check; a test of
        the guarded engine patches authority at its owner (`protocol`), never the product marker."""
        from anjirlib.core import protocol as protocol_module
        return mock.patch.object(protocol_module, "by_user_allowed", return_value=True)

    def _seed_apply(self, conn, entities, *, replace=False, event="config_import", detail=None):
        with self._authorized():
            return _store().apply(conn, entities, replace=replace, event=event, detail=detail or {})

    def _config_ledger(self, config_path):
        # SO2a Fix 5: the ledger is a pure read of the served store; the read-only URI connection makes
        # any write in it an error instead of a silent mutation (a bare `sqlite3.connect` would create
        # the file and could rewrite the header).
        config = sqlite3.connect(f"file:{config_path}?mode=ro", uri=True, isolation_level=None)
        try:
            rows = config.execute("SELECT kind,id,body,base,legacy_seat,ordinal,updated_by FROM entities"
                                  " ORDER BY kind,ordinal").fetchall()
            events = config.execute("SELECT id,kind,detail FROM config_events ORDER BY id").fetchall()
            return rows, events
        finally:
            config.close()

    def _state_snapshot(self, conn):
        out = {}
        for table in ("sessions", "occupancies", "handovers", "handoffs", "messages", "seat_runs", "events"):
            try:
                out[table] = [tuple(row) for row in conn.execute(f"SELECT * FROM {table} ORDER BY rowid")]
            except sqlite3.Error:
                out[table] = None
        return out

    # ------------------------------------------------------------------ Task 7 helpers
    def _await(self, path, label, timeout=15):
        """Wait (bounded) for a child's barrier file; a timeout is a test failure, never a pass."""
        deadline = time.monotonic() + timeout
        while not os.path.exists(path):
            if time.monotonic() > deadline:
                self.fail(f"{label}: timed out waiting for {path}")
            time.sleep(0.005)

    def _reap(self, procs):
        """Wait for children within the 15s bound (terminate, then kill) and assert clean exit."""
        for proc in procs:
            try:
                out, err = proc.communicate(timeout=15)
            except subprocess.TimeoutExpired:
                proc.terminate()
                try:
                    out, err = proc.communicate(timeout=15)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    out, err = proc.communicate(timeout=15)
            self.assertEqual(proc.returncode, 0, (out, err))

    def _kill(self, procs):
        """Cleanup for any still-running child: terminate, then kill, within the 15s bound."""
        for proc in procs:
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.communicate(timeout=15)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.communicate(timeout=15)

    # ------------------------------------------------------------------ q12
    def test_q12_upgrade_override(self):
        """AC12: a simulated default release (version bump, changed body, dropped default) leaves a full
        user body/base intact, an unoverridden default changes, diff/reset use the current default, a
        dropped default requires rm, and the shipped default bytes are never written."""
        config = self._configmod()
        conn, served = self._served_state("served-q12", roster=None)
        conn.close()
        conn = self._connect(served)
        config_path = os.path.join(served, "config.db")
        seats_path = os.path.join(REPO_ROOT, "anjirlib", "defaults", "seats.toml")
        manifest_path = os.path.join(REPO_ROOT, "anjirlib", "defaults", "manifest.toml")
        seats_before, manifest_before = self._read_bytes(seats_path), self._read_bytes(manifest_path)
        try:
            version = _codec().load_defaults()["version"]
            # full user replacements of two shipped defaults, bases inferred from the current defaults
            self._seed_apply(conn, [
                _seat("code-writer", position="User Dev", nickname="UD", actors=["a1"]),
                _seat("behavior-verifier", position="User QA", nickname="UQ", actors=[]),
                _actor("a1", name="A One"),
            ])
            stored = {(r["kind"], r["id"]): r for r in _store().read(conn)["entities"]}
            self.assertEqual(stored[("seat", "code-writer")]["base"], f"code-writer@{version}")
            self.assertEqual(stored[("seat", "behavior-verifier")]["base"], f"behavior-verifier@{version}")
            # simulate a release: version bump, changed default body, dropped default `qa`
            changed = {"version": "0.99.0", "entities": [
                _record("seat", "code-writer", {"position": "New Developer", "nickname": "New Dev",
                                         "character": "new-character", "duties": "new-duties",
                                         "profile": None, "expertise": [], "actors": []}),
                _record("seat", "project-manager", {"position": "New PM", "nickname": "New PM", "character": None,
                                        "duties": None, "profile": None, "expertise": [], "actors": []}),
            ]}
            with mock.patch.object(_codec(), "load_defaults", return_value=changed):
                # the user full body and its stored base survive the default change untouched
                stored = {(r["kind"], r["id"]): r for r in _store().read(conn)["entities"]}
                self.assertEqual(stored[("seat", "code-writer")]["base"], f"code-writer@{version}")
                self.assertEqual(stored[("seat", "code-writer")]["body"]["position"], "User Dev")
                diff = config.diff_data(conn, "seat", "code-writer")
                self.assertEqual(diff["base"], f"code-writer@{version}")
                self.assertEqual(diff["default"]["position"], "New Developer")
                self.assertEqual(diff["user"]["position"], "User Dev")
                # a full replacement, never a field patch over the default: an absent optional field stays
                # absent (None), not the default's value
                self.assertIsNone(diff["user"]["character"])
                self.assertEqual(diff["default"]["character"], "new-character")
                self.assertIsNone(config.effective(conn, None)["seats"]["code-writer"]["character"])
                # an absent portable base never overwrites the explicit old stored base (M8-2): re-import
                # the same body while the current default version differs from the stored base
                with self._authorized():
                    _store().apply(conn, [_seat("code-writer", position="User Dev", nickname="UD", actors=["a1"])],
                                   event="config_import", detail={})
                stored = {(r["kind"], r["id"]): r for r in _store().read(conn)["entities"]}
                self.assertEqual(stored[("seat", "code-writer")]["base"], f"code-writer@{version}")
                self.assertNotEqual(stored[("seat", "code-writer")]["base"], "code-writer@0.99.0")
                # an unoverridden default changes
                self.assertEqual(config.effective(conn, None)["seats"]["project-manager"]["position"], "New PM")
                # SO2a Task 8 (AC12 "doctor reports changed/dropped base"): the configuration doctor names
                # the changed base and the dropped default with their exact repair commands, before the
                # reset below reveals the current default and before rm drops the orphan user row.
                findings = config.doctor_findings(conn)
                self.assertEqual({f["kind"]: f["detail"] for f in findings
                                  if f["kind"] in ("base-changed", "default-dropped")},
                                 {"base-changed":
                                  f"seat code-writer was overridden at default version {version}; the shipped "
                                  "default is now 0.99.0; run `anjir config diff seat code-writer`, then "
                                  "`anjir config acknowledge seat code-writer` to keep the override",
                                  "default-dropped":
                                  f"seat behavior-verifier overrides base behavior-verifier@{version}, but the shipped default no "
                                  "longer exists; run `anjir config rm seat behavior-verifier`"})
                # reset reveals the *current* default
                with self._authorized():
                    result = config.reset(conn, "seat", "code-writer")
                self.assertEqual(result["removed"], ["seat:code-writer"])
                self.assertEqual(config.effective(conn, None)["seats"]["code-writer"]["position"], "New Developer")
                # a dropped default: the user row is no longer an override of a current default
                with self.assertRaises(AnjirError) as cm_diff:
                    config.diff_data(conn, "seat", "behavior-verifier")
                self.assertIn("is not an override of a current default", str(cm_diff.exception))
                with self.assertRaises(AnjirError):
                    with self._authorized():
                        config.reset(conn, "seat", "behavior-verifier")
                with self._authorized():
                    result = config.remove(conn, "seat", "behavior-verifier")
                self.assertEqual(result["removed"], ["seat:behavior-verifier"])
                # after reset and rm no override finding survives: the revealed default and the removed
                # user row are not findings, and the doctor is stable across the repair
                remaining = config.doctor_findings(conn)
                self.assertNotIn("default-dropped", {f["kind"] for f in remaining})
                self.assertNotIn("base-changed", {f["kind"] for f in remaining})
                self.assertEqual(remaining, config.doctor_findings(conn))
        finally:
            conn.close()
        self.assertEqual(self._read_bytes(seats_path), seats_before)
        self.assertEqual(self._read_bytes(manifest_path), manifest_before)

    # ------------------------------------------------------------------ q16
    def test_q16_import_roster_force(self):
        """AC16: a skipped/absent install retries without force, a successful retry then refuses without
        force; a forced repeat is stable, equal IDs overwritten, unrelated rows preserved; the default
        PATH is the requesting connection's sibling roster.toml (a second state file shares the config);
        the source bytes are unchanged; a missing/invalid source exits 2 with no row/event change."""
        import contextlib
        import io as _io
        config = self._configmod()
        conn, served = self._served_state("served-q16", roster=None)
        conn.close()
        roster_path = os.path.join(served, "roster.toml")
        self._write(roster_path, "this is not toml [[[")
        _store().reset_skipped_report()
        with contextlib.redirect_stderr(_io.StringIO()):
            conn = self._connect(served)
        config_path = os.path.join(served, "config.db")
        try:
            self.assertEqual(_store().read(conn)["import_outcome"]["kind"], "roster_import_skipped")
            # a skipped install permits retry without force
            self._write(roster_path, ROSTER_ONE)
            source = self._read_bytes(roster_path)
            with self._authorized():
                result = config.import_roster(conn)
            self.assertEqual(result["counts"]["seat"], 1)
            self.assertEqual(_store().read(conn)["import_outcome"]["kind"], "roster_imported")
            # a successful roster_imported event refuses a repeat without force
            with self.assertRaises(AnjirError) as cm_force:
                with self._authorized():
                    config.import_roster(conn)
            self.assertIn("roster already imported; use --force", str(cm_force.exception))
            # a forced repeat is stable, equal IDs overwritten, unrelated rows preserved
            self._seed_apply(conn, [_actor("unrelated", name="U")])
            before = {(r["kind"], r["id"]): r["ordinal"] for r in _store().read(conn)["entities"]}
            provenance_before = {(r["kind"], r["id"]): r["updated_by"]
                                 for r in _store().read(conn)["entities"]}
            with self._authorized():
                config.import_roster(conn, force=True)
            after = {(r["kind"], r["id"]): r["ordinal"] for r in _store().read(conn)["entities"]}
            self.assertIn(("actor", "unrelated"), after)
            self.assertEqual(after[("seat", "dev")], before[("seat", "dev")])
            # SO2a Fix 15 (code review round 9 finding 1): rows the forced import supplies are explicit and
            # read updated_by='user' (M8-15); the seeded unrelated row it does not supply keeps the
            # updated_by it had before, which for its own explicit seed is 'user' as well.
            rows = sqlite3.connect(config_path, isolation_level=None)
            try:
                updated = {(row[0], row[1]): row[2] for row in
                           rows.execute("SELECT kind, id, updated_by FROM entities")}
            finally:
                rows.close()  # SO2a Fix 9 (finding 2): the fixture's own connection is closed too
            self.assertEqual(updated[("seat", "dev")], "user")
            self.assertEqual(updated[("actor", "dev")], "user")
            self.assertEqual(updated[("actor", "unrelated")], provenance_before[("actor", "unrelated")])
            self.assertNotIn("migration", updated.values())
            self.assertEqual(self._read_bytes(roster_path), source)
            # the default PATH is the requesting connection's sibling roster.toml, also for a second state
            state2 = os.path.join(served, "state2.db")
            raw = sqlite3.connect(state2, isolation_level=None)
            raw.execute("CREATE TABLE events(id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT,"
                        " msg_id TEXT, detail TEXT)")
            raw.close()
            conn2 = sqlite3.connect(state2, isolation_level=None)
            with self._authorized():
                config.import_roster(conn2, force=True)
            conn2.close()
            rows, events = self._config_ledger(config_path)
            last = [json.loads(detail) for _id, kind, detail in events if kind == "roster_imported"][-1]
            self.assertEqual(os.path.realpath(last["path"]), os.path.realpath(roster_path))
        finally:
            conn.close()
        # a missing default source exits 2 with no event; an invalid explicit source likewise
        conn, served2 = self._served_state("served-q16-missing", roster=None)
        conn.close()
        conn = self._connect(served2)
        config_path2 = os.path.join(served2, "config.db")
        try:
            before = self._config_ledger(config_path2)
            with self.assertRaises(AnjirError) as cm_missing:
                with self._authorized():
                    config.import_roster(conn)
            self.assertEqual(cm_missing.exception.code, 2)
            bad = os.path.join(self.root, "q16-bad.toml")
            self._write(bad, "this is not toml [[[")
            with self.assertRaises(AnjirError) as cm_invalid:
                with self._authorized():
                    config.import_roster(conn, bad)
            self.assertEqual(cm_invalid.exception.code, 2)
            self.assertEqual(self._config_ledger(config_path2), before)
            # a valid explicit PATH is imported (not the ambient/missing sibling)
            good = os.path.join(self.root, "q16-good.toml")
            self._write(good, ROSTER_TWO)
            with self._authorized():
                result = config.import_roster(conn, good)
            self.assertEqual(result["counts"]["seat"], 2)
            stored = {(r["kind"], r["id"]) for r in _store().read(conn)["entities"]}
            self.assertIn(("seat", "dev"), stored)
            self.assertIn(("seat", "qa"), stored)
        finally:
            conn.close()

        # SO2a Fix 6 (finding 3): team validation runs over the supplied parsed table, so each import path
        # reads the source content exactly once; team and the recorded SHA agree when the file changes
        # between the first read and the parse; a genuine initial read failure finalizes the specified
        # null-SHA/skipped outcome and never lets its OSError escape.
        from anjirlib.core import roster as core_roster
        original = b'[team]\nname = "First"\n[seats.old]\nposition = "Developer"\nnickname = "Nick"\n'

        def _opens(path):
            real_open = open
            seen = []

            def tracked(file, *args, **kwargs):
                mode = args[0] if args else kwargs.get("mode", "r")
                if "r" in str(mode) and os.path.realpath(os.fspath(file)) == os.path.realpath(path):
                    seen.append(os.fspath(file))
                return real_open(file, *args, **kwargs)

            return seen, mock.patch("builtins.open", side_effect=tracked)

        # (i) the automatic import path: one content read, team from those bytes, SHA of those bytes
        conn, served = self._served_state("served-q16-once", roster=None)
        conn.close()
        source = os.path.join(served, "roster.toml")
        self._write_bytes(source, original)
        seen, patcher = _opens(source)
        real_parse = core_roster._configuration_from_data

        def change_then_parse(path, data, **kwargs):
            self._write_bytes(source, original.replace(b"First", b"Later"))
            return real_parse(path, data, **kwargs)

        with patcher, mock.patch.object(core_roster, "_configuration_from_data",
                                        side_effect=change_then_parse):
            conn = self._connect(served)
        try:
            self.assertEqual(len(seen), 1, seen)
            snapshot = _store().read(conn)
            self.assertEqual(snapshot["import_outcome"]["kind"], "roster_imported")
            self.assertEqual(snapshot["import_outcome"]["detail"]["sha256"],
                             __import__("hashlib").sha256(original).hexdigest())
            teams = [e["body"]["value"] for e in snapshot["entities"] if e["kind"] == "setting"]
            self.assertEqual(teams, ["First"])  # team and SHA describe the same bytes
        finally:
            conn.close()

        # (ii) the explicit import-roster path: one content read as well
        conn, served = self._served_state("served-q16-once-explicit", roster=None)
        conn.close()
        conn = self._connect(served)
        explicit = os.path.join(self.root, "q16-once.toml")
        self._write_bytes(explicit, original)
        seen, patcher = _opens(explicit)
        try:
            with patcher, self._authorized():
                result = config.import_roster(conn, explicit)
            self.assertEqual(len(seen), 1, seen)
            self.assertEqual(result["counts"]["setting"], 1)
            self.assertEqual(self._effective(conn)["team"], "First")
            self.assertEqual(_store().read(conn)["import_outcome"]["detail"]["sha256"],
                             __import__("hashlib").sha256(original).hexdigest())
        finally:
            conn.close()

        # (iii) a genuine initial read failure (an OSError, not FileNotFoundError) is the specified
        # null-SHA/skipped outcome; no OSError escapes `_import`
        conn, served = self._served_state("served-q16-unreadable", roster=None)
        conn.close()
        locked = os.path.join(served, "roster.toml")
        self._write_bytes(locked, original)
        _store().reset_skipped_report()
        real_open = open
        err = _io.StringIO()

        def unreadable(file, *args, **kwargs):
            if os.path.realpath(os.fspath(file)) == os.path.realpath(locked):
                raise PermissionError(13, "Permission denied", locked)
            return real_open(file, *args, **kwargs)

        with mock.patch("builtins.open", side_effect=unreadable), \
                contextlib.redirect_stderr(err):
            conn = self._connect(served)
        try:
            outcome = _store().read(conn)["import_outcome"]
            self.assertEqual(outcome["kind"], "roster_import_skipped")
            self.assertIsNone(outcome["detail"]["sha256"])
            self.assertIn("Permission denied", outcome["detail"]["error"])
            self.assertEqual([e for e in _store().read(conn)["entities"]
                              if e["kind"] in ("seat", "actor", "setting")], [])
        finally:
            conn.close()
        self.assertIn("roster.toml not imported", err.getvalue())
        # the source file itself was never written or removed by the failed import
        self.assertEqual(self._read_bytes(locked), original)
        # `team_name` stays a file-reading compatibility wrapper over the same rule
        self._write_bytes(locked, original.replace(b"First", b"Wrapper"))
        self.assertEqual(core_roster.team_name(locked), "Wrapper")

    # ------------------------------------------------------------------ q21
    def test_q21_replace_transaction(self):
        """AC21: upsert retains unrelated rows, replace removes absent rows, the whole post-change graph
        is validated; a last bad entity or an injected commit failure rolls the whole batch back; an
        equal-value import records one event and its count contract; base/order metadata is deterministic."""
        conn, served = self._served_state("served-q21", roster=None)
        conn.close()
        conn = self._connect(served)
        config = self._configmod()
        config_path = os.path.join(served, "config.db")
        try:
            # the core helper owns the authority check itself, before parsing/readiness (M8-1): a refused
            # call changes no rows and no events
            before = self._config_ledger(config_path)
            with self.assertRaises(AnjirError) as cm_auth:
                config.remove(conn, "actor", "ghost")
            self.assertIn("config writes need the user's terminal (AD8)", str(cm_auth.exception))
            self.assertEqual(self._config_ledger(config_path), before)
            # upsert retains unrelated rows
            self._seed_apply(conn, [_actor("ana", name="Ana"), _seat("solo", position="S", nickname="S")])
            # a full replacement, never a field patch: a partial upsert body is normalized with explicit
            # nulls, so the stored user body carries no field borrowed from the default
            self._seed_apply(conn, [{"kind": "seat", "id": "pm", "body": {"position": "Patched"},
                                     "base": None, "legacy_seat": None}])
            stored = {(r["kind"], r["id"]): r for r in _store().read(conn)["entities"]}
            self.assertEqual(stored[("seat", "pm")]["body"]["position"], "Patched")
            self.assertIsNone(stored[("seat", "pm")]["body"]["nickname"])
            self.assertEqual(stored[("seat", "pm")]["body"]["actors"], [])
            # a second partial upsert of an existing user row is also a full replacement, not a patch
            self._seed_apply(conn, [{"kind": "seat", "id": "pm", "body": {"position": "Patched 2",
                                                                         "nickname": "N2"},
                                     "base": None, "legacy_seat": None}])
            stored = {(r["kind"], r["id"]): r for r in _store().read(conn)["entities"]}
            self.assertEqual(stored[("seat", "pm")]["body"]["position"], "Patched 2")
            self.assertEqual(stored[("seat", "pm")]["body"]["nickname"], "N2")
            self.assertIsNone(stored[("seat", "pm")]["body"]["profile"])  # not the default's profile
            self.assertEqual(stored[("seat", "pm")]["body"]["actors"], [])
            result = self._seed_apply(conn, [_actor("bob", name="Bob")])
            self.assertEqual(result["counts"], {"seat": 0, "actor": 1, "setting": 0, "removed": 0})
            ids = {(r["kind"], r["id"]) for r in _store().read(conn)["entities"]}
            self.assertLessEqual({("actor", "ana"), ("seat", "solo"), ("actor", "bob")}, ids)
            # an equal-value import records exactly one event and its count contract, and the event holds
            # the affected IDs, the counts and no persona body
            rows_before, events_before = self._config_ledger(config_path)
            result = self._seed_apply(conn, [_actor("bob", name="Bob")])
            self.assertEqual(result["counts"], {"seat": 0, "actor": 1, "setting": 0, "removed": 0})
            rows_after, events_after = self._config_ledger(config_path)
            self.assertEqual(rows_after, rows_before)
            self.assertEqual(len(events_after), len(events_before) + 1)
            detail = json.loads(events_after[-1][2])
            self.assertEqual(detail["affected"], ["actor:bob"])
            self.assertEqual(detail["counts"], {"seat": 0, "actor": 1, "setting": 0, "removed": 0})
            self.assertNotIn("persona", json.dumps(detail))
            self.assertEqual(events_after[-1][1], "config_import")
            # replace removes rows absent from the supplied candidate
            result = self._seed_apply(conn, [_actor("carol", name="Carol")], replace=True)
            self.assertEqual(sorted(result["removed"]),
                             ["actor:ana", "actor:bob", "seat:pm", "seat:solo"])
            self.assertEqual({(r["kind"], r["id"]) for r in _store().read(conn)["entities"]},
                             {("actor", "carol")})
            # a last bad entity rolls the whole batch back
            before = self._config_ledger(config_path)
            with self.assertRaises(AnjirError):
                self._seed_apply(conn, [_actor("dave", name="Dave"),
                                        _seat("ghost", position="G", nickname="G", actors=["nope"])])
            self.assertEqual(self._config_ledger(config_path), before)
            # an injected commit failure rolls the whole batch back
            with mock.patch.object(_store(), "_commit", side_effect=sqlite3.OperationalError("commit boom")):
                with self.assertRaises(AnjirError) as cm_commit:
                    self._seed_apply(conn, [_actor("erin", name="Erin")])
            self.assertIn("config.db", str(cm_commit.exception))
            self.assertFalse(conn.in_transaction)  # both transactions released on failure
            self.assertEqual(self._config_ledger(config_path), before)
            # replace assigns each kind's ordinals in the supplied manifest order (deterministic), and an
            # upsert appends a new row in import order while retaining a prior row's ordinal
            self._seed_apply(conn, [_seat("s2", position="2", nickname="2"),
                                    _seat("s1", position="1", nickname="1"),
                                    _actor("a2", name="2"), _actor("a1", name="1")], replace=True)
            rows = [(r["kind"], r["id"], r["ordinal"]) for r in _store().read(conn)["entities"]]
            self.assertEqual([r for r in rows if r[0] == "seat"], [("seat", "s2", 0), ("seat", "s1", 1)])
            self.assertEqual([r for r in rows if r[0] == "actor"], [("actor", "a2", 0), ("actor", "a1", 1)])
            self._seed_apply(conn, [_actor("a3", name="3")])
            rows = [(r["kind"], r["id"], r["ordinal"]) for r in _store().read(conn)["entities"]]
            self.assertEqual([r for r in rows if r[0] == "actor"],
                             [("actor", "a2", 0), ("actor", "a1", 1), ("actor", "a3", 2)])
            self._seed_apply(conn, [_actor("a2", name="2b")])
            rows = [(r["kind"], r["id"], r["ordinal"]) for r in _store().read(conn)["entities"]]
            self.assertEqual([r for r in rows if r[0] == "actor"],
                             [("actor", "a2", 0), ("actor", "a1", 1), ("actor", "a3", 2)])
            # SO2a Fix 4 (early first pass finding 9): the test-only seeder `support.seed_config` pins
            # keep-last-valid -- a valid seed installs its user layer, and a later invalid seed writes the
            # retired fixture file but leaves that layer exactly as the first seeding left it.
            seed_config(conn, '[seats.keep]\nposition = "Keeper"\nnickname = "Keep"\n')
            first_seed = _store().read(conn)["entities"]
            self.assertEqual([(r["kind"], r["id"]) for r in first_seed],
                             [("seat", "keep"), ("actor", "keep")])
            seed_config(conn, "[seats.keep\nbroken = ")
            self.assertEqual(_store().read(conn)["entities"], first_seed)
        finally:
            conn.close()

    # ------------------------------------------------------------------ q22
    def test_q22_remove_reset_guards(self):
        """AC22: a referenced actor refuses naming sorted seats; a disappearing seat with an active
        occupancy, open handover or open seat handoff in different projects refuses sorted addresses;
        default-only rm/reset and pure-user reset fail; deleting an override to reveal a valid default
        succeeds with the operational ledger unchanged."""
        config = self._configmod()
        conn, served = self._served_state("served-q22", roster=None)
        conn.close()
        conn = self._connect(served)
        try:
            # a referenced actor refuses, naming sorted referrer seats
            self._seed_apply(conn, [
                _actor("ana", name="Ana"),
                _seat("zz", position="Z", nickname="Z", actors=["ana"]),
                _seat("aa", position="A", nickname="A", actors=["ana"]),
            ])
            with self.assertRaises(AnjirError) as cm_actor:
                with self._authorized():
                    config.remove(conn, "actor", "ana")
            message = str(cm_actor.exception)
            self.assertIn("aa", message)
            self.assertLess(message.index("aa"), message.index("zz"))
            self.assertIn("ana", {r["id"] for r in _store().read(conn)["entities"] if r["kind"] == "actor"})
            # a disappearing seat with blockers in different projects refuses sorted addresses
            self._seed_apply(conn, [_seat("solo", position="S", nickname="S")])
            conn.execute("INSERT INTO occupancies(id,seat,project_id,actor,harness,native_id,model,state,"
                         "started_at,started_by,config_hash) VALUES('o1','solo','projA',NULL,'claude','n1',NULL,"
                         "'active',1,'test','hash-before')")
            conn.execute("INSERT INTO handovers(id,seat,from_name,from_harness,from_native,file,"
                         "permission_mode,state,created_at,updated_at) VALUES('h1','solo@projB','x','claude',"
                         "'n2','/f','auto','open',1,1)")
            conn.execute("INSERT INTO handoffs(id,key,project_id,cwd,author_harness,author_native,"
                         "author_name,title,body,state,created_at,updated_at) VALUES('w1','seat:solo@projC',"
                         "'projC','/w','claude','n3','x','t','b','open',1,1)")
            with self.assertRaises(AnjirError) as cm_seat:
                with self._authorized():
                    config.remove(conn, "seat", "solo")
            message = str(cm_seat.exception)
            for address in ("solo@projA", "solo@projB", "solo@projC"):
                self.assertIn(address, message)
            self.assertLess(message.index("solo@projA"), message.index("solo@projC"))
            # revealing a default is allowed even with a live occupancy on that address
            self._seed_apply(conn, [_seat("dev", position="User", nickname="U")])
            conn.execute("INSERT INTO occupancies(id,seat,project_id,actor,harness,native_id,model,state,"
                         "started_at,started_by,config_hash) VALUES('o2','dev','projA',NULL,'claude','n4',NULL,"
                         "'active',1,'test','hash-live')")
            ledger = self._state_snapshot(conn)
            with self._authorized():
                result = config.reset(conn, "seat", "dev")
            self.assertEqual(result["removed"], ["seat:dev"])
            self.assertIn("code-writer", config.effective(conn, None)["seats"])
            # no operational ledger/provenance rewrite
            self.assertEqual(self._state_snapshot(conn), ledger)
            # default-only rm/reset fail, and a pure-user reset fails
            with self.assertRaises(AnjirError):
                with self._authorized():
                    config.remove(conn, "seat", "pm")
            with self.assertRaises(AnjirError):
                with self._authorized():
                    config.reset(conn, "seat", "pm")
            self._seed_apply(conn, [_seat("pure", position="P", nickname="P")])
            with self.assertRaises(AnjirError) as cm_pure:
                with self._authorized():
                    config.reset(conn, "seat", "pure")
            self.assertIn("is not an override of a current default", str(cm_pure.exception))
            # rm of a missing user row refuses (M8-8)
            with self.assertRaises(AnjirError):
                with self._authorized():
                    config.remove(conn, "actor", "ghost")
            # legacy ownership is validated on the candidate: a legacy actor's owner seat must list it alone
            self._seed_apply(conn, [_seat("own", position="O", nickname="O", actors=["own"]),
                                    _record("actor", "own", {"name": "O", "model": None, "persona": ""},
                                            legacy_seat="own")])
            with self.assertRaises(AnjirError) as cm_legacy:
                self._seed_apply(conn, [_seat("own", position="O", nickname="O", actors=["ana"])])
            self.assertIn("legacy actor own", str(cm_legacy.exception))
            self.assertEqual(config.effective(conn, None)["seats"]["own"]["actors"], ["own"])
            # removing a referenced legacy actor refuses with the referrer guard (M9-2)
            with self.assertRaises(AnjirError) as cm_legacy_rm:
                with self._authorized():
                    config.remove(conn, "actor", "own")
            self.assertIn("referenced by seat(s)", str(cm_legacy_rm.exception))
            self.assertIn("own", str(cm_legacy_rm.exception))
        finally:
            conn.close()

    # ------------------------------------------------------------------ q23
    def test_q23_concurrent_removal(self):
        """AC23: real bind/removal racers prove state→config lock ordering. An accepted bind blocks a
        concurrent removal (which rechecks the live blocker after the lock), a completed removal makes a
        later take refuse, import --replace and rm share the same guards, and lock exhaustion is a named
        exit-2 error naming the actual config/state file with no partial row or event."""
        config = self._configmod()
        store = _store()

        # --- accepted bind prevents removal (state -> config order) ---
        conn, served = self._served_state("served-q23-bind", roster=None)
        state = os.path.join(served, "state.db")
        config_path = os.path.join(served, "config.db")
        conn.close()
        conn = self._connect(served)
        self._seed_apply(conn, [_seat("solo", position="S", nickname="S")])
        conn.close()  # no in-process connection holds a lock during the race
        ready = os.path.join(self.root, "q23-ready")
        release = os.path.join(self.root, "q23-release")
        result = os.path.join(self.root, "q23-remove-result")
        started = os.path.join(self.root, "q23-remove-started")
        at_state = os.path.join(self.root, "q23-remove-at-state")
        resume = os.path.join(self.root, "q23-remove-resume")
        binder = self._popen(_BIND_CHILD, state, ready, release, "solo")
        remover = None
        try:
            self._await(ready, "binder")
            # the binder owns the state write lock: a competing immediate lock fails at once
            probe = sqlite3.connect(state, isolation_level=None, timeout=0)
            try:
                with self.assertRaises(sqlite3.OperationalError):
                    probe.execute("BEGIN IMMEDIATE")
            finally:
                probe.close()
            # SO2a Fix 9 (finding 3): the barrier is the remover *reaching its state-lock acquisition*
            # (after `_edit`'s preliminary `_config_version` read has opened and closed its own connection),
            # not the remover's process start. The child pauses there while the parent probes config, so a
            # busy config at this point means a lock held across the state acquisition, never transient
            # contention from the version read.
            remover = self._popen(_REMOVE_CHILD, state, result, "solo", "10", started, "-", "10",
                                  at_state, resume)
            self._await(at_state, "remover at its state-lock acquisition")
            # deterministic barrier: the remover cannot complete while the binder holds the state write
            # lock (state -> config means it must wait for that lock first)
            self.assertFalse(os.path.exists(result), "removal completed while the binder held the state lock")
            # ... and at the instant it is about to take the state lock it must not hold the config write
            # lock (that would be config -> state). A held lock fails both probes; a freak transient
            # contention between the two clears and is retried once instead of failing the run.
            deadline = time.monotonic() + 1.0
            while time.monotonic() < deadline:
                busy = None
                for attempt in range(2):
                    cprobe = sqlite3.connect(config_path, isolation_level=None, timeout=0)
                    try:
                        cprobe.execute("BEGIN IMMEDIATE")
                        cprobe.execute("ROLLBACK")
                        busy = None
                    except sqlite3.OperationalError as error:
                        busy = error
                    finally:
                        cprobe.close()
                    if busy is None:
                        break
                    time.sleep(0.05)
                if busy is not None:
                    self.fail("removal held the config lock while acquiring the state lock "
                              f"(config->state): {busy}")
                self.assertFalse(os.path.exists(result),
                                 "removal completed while the binder held the state lock")
                self.assertFalse(os.path.exists(resume), "the remover resumed before the parent released it")
                time.sleep(0.01)
            # release the remover from its pre-state-lock pause, then let the binder go: the remover now
            # waits for the state lock and is refused by the live-blocker guard under both locks
            with open(resume, "w"):
                pass
            with open(release, "w"):
                pass
            self._reap([binder])
            self._reap([remover])
        finally:
            self._kill([binder, remover])
        outcome = self._read_text(result)
        self.assertTrue(outcome.startswith("AnjirError|2|"), outcome)
        self.assertIn("solo@projA", outcome)
        # the accepted bind is intact and the seat still exists (no partial removal)
        check = self._connect(served)
        try:
            self.assertEqual(check.execute("SELECT state FROM occupancies WHERE seat='solo'").fetchone()[0],
                             "active")
            self.assertIn(("seat", "solo"), {(r["kind"], r["id"]) for r in store.read(check)["entities"]})
        finally:
            check.close()

        # --- a completed removal makes a subsequent take refuse ---
        conn2, served2 = self._served_state("served-q23-take", roster=None)
        conn2.close()
        conn2 = self._connect(served2)
        self._seed_apply(conn2, [_seat("gone", position="G", nickname="G")])
        with self._authorized():
            config.remove(conn2, "seat", "gone")
        conn2.close()
        result2 = os.path.join(self.root, "q23-take-result")
        taker = self._popen(_TAKE_CHILD, os.path.join(served2, "state.db"), result2, "gone")
        try:
            self._reap([taker])
        finally:
            self._kill([taker])
        outcome2 = self._read_text(result2)
        self.assertTrue(outcome2.startswith("AnjirError|2|"), outcome2)
        self.assertIn("gone", outcome2)

        # --- import --replace shares the same removal guards (no partial row/event) ---
        conn3, served3 = self._served_state("served-q23-replace", roster=None)
        conn3.close()
        conn3 = self._connect(served3)
        self._seed_apply(conn3, [_seat("solo", position="S", nickname="S")])
        conn3.execute("INSERT INTO occupancies(id,seat,project_id,actor,harness,native_id,model,state,"
                      "started_at,started_by,config_hash) VALUES('o1','solo','projA',NULL,'claude','n1',NULL,"
                      "'active',1,'test','h')")
        portable = os.path.join(self.root, "q23-portable")
        _codec().write_dir(portable, [_seat("other", position="O", nickname="O")])
        config_path3 = os.path.join(served3, "config.db")
        before3 = self._config_ledger(config_path3)
        with self.assertRaises(AnjirError) as cm_replace:
            with self._authorized():
                config.import_dir(conn3, portable, replace=True)
        self.assertIn("solo@projA", str(cm_replace.exception))
        after3 = self._config_ledger(config_path3)
        self.assertEqual(after3, before3)  # no partial row and no event
        self.assertIn(("seat", "solo"), {(r["kind"], r["id"]) for r in store.read(conn3)["entities"]})
        # the actor-referrer guard validates the *resulting* candidate seats, not a stale snapshot: a
        # replace that drops a seat's reference and removes the actor in the same batch is allowed...
        conn3.execute("DELETE FROM occupancies")
        self._seed_apply(conn3, [_seat("ref", position="R", nickname="R", actors=["ana"]),
                                 _actor("ana", name="Ana")])
        with self._authorized():
            result_reveal = store.apply(conn3, [_seat("ref", position="R", nickname="R", actors=[])],
                                               replace=True, event="config_import", detail={})
        self.assertIn("actor:ana", result_reveal["removed"])
        self.assertEqual({(r["kind"], r["id"]) for r in store.read(conn3)["entities"]}, {("seat", "ref")})
        # ... while a replace that keeps the reference and removes the actor still refuses
        self._seed_apply(conn3, [_seat("ref", position="R", nickname="R", actors=["ana"]),
                                 _actor("ana", name="Ana")])
        with self.assertRaises(AnjirError) as cm_stale:
            with self._authorized():
                store.apply(conn3, [_seat("ref", position="R", nickname="R", actors=["ana"])],
                                   replace=True, event="config_import", detail={})
        self.assertIn("referenced by seat(s) ref", str(cm_stale.exception))
        conn3.close()

        # --- lock exhaustion is a named exit-2 error naming the contended file, with no partial write ---
        conn4, served4 = self._served_state("served-q23-busy", roster=None)
        conn4.close()
        conn4 = self._connect(served4)
        self._seed_apply(conn4, [_seat("solo", position="S", nickname="S")])
        conn4.close()
        state4 = os.path.join(served4, "state.db")
        config_path4 = os.path.join(served4, "config.db")
        before4 = self._config_ledger(config_path4)
        self.assertEqual(store.WRITER_TIMEOUT, 10)  # §3.5 bounded wait default
        # the state write lock is held: exhaustion names state.db
        holder = sqlite3.connect(state4, isolation_level=None, timeout=10)
        holder.execute("BEGIN IMMEDIATE")
        busy = sqlite3.connect(state4, isolation_level=None, timeout=1)
        try:
            with self.assertRaises(AnjirError) as cm_state:
                with self._authorized():
                    config.remove(busy, "seat", "solo")
            self.assertEqual(cm_state.exception.code, 2)
            self.assertIn("state.db", str(cm_state.exception))
            self.assertFalse(busy.in_transaction)
        finally:
            busy.close()
            holder.execute("ROLLBACK")
            holder.close()
        # the config write lock is held: the remover takes state first, then exhausts on config.db
        cwriter = sqlite3.connect(config_path4, isolation_level=None, timeout=10)
        cwriter.execute("BEGIN IMMEDIATE")
        result4 = os.path.join(self.root, "q23-busy-result")
        started4 = os.path.join(self.root, "q23-busy-started")
        remover4 = self._popen(_REMOVE_CHILD, state4, result4, "solo", "1", started4, "-", "1")
        try:
            self._await(started4, "config-busy remover")
            held = False
            deadline = time.monotonic() + 5
            while time.monotonic() < deadline:
                sprobe = sqlite3.connect(state4, isolation_level=None, timeout=0)
                try:
                    sprobe.execute("BEGIN IMMEDIATE")
                    sprobe.execute("ROLLBACK")
                except sqlite3.OperationalError:
                    held = True
                finally:
                    sprobe.close()
                if held:
                    break
                time.sleep(0.01)
            self.assertTrue(held, "removal did not take the state lock before the config lock")
            self._reap([remover4])
        finally:
            self._kill([remover4])
            cwriter.execute("ROLLBACK")
            cwriter.close()
        outcome4 = self._read_text(result4)
        self.assertTrue(outcome4.startswith("AnjirError|2|"), outcome4)
        self.assertIn("config.db", outcome4)
        self.assertEqual(self._config_ledger(config_path4), before4)

        # --- SO2a Fix 6 (finding 6): one read is one SQLite snapshot across version, entities and events ---
        # A writer commits a seat and its event in a deterministic interleaving right after the reader's
        # entity query. The result must be wholly before or wholly after that commit, never mixed; the read
        # transaction is ended before any later lock, so an immediate writer still succeeds afterwards.
        conn5, served5 = self._served_state("served-q23-snapshot", roster=None)
        conn5.close()
        conn5 = self._connect(served5)
        self._seed_apply(conn5, [_seat("solo", position="S", nickname="S")])
        conn5.close()
        state5 = os.path.join(served5, "state.db")
        config_path5 = os.path.join(served5, "config.db")
        journal = sqlite3.connect(config_path5, isolation_level=None)
        self.assertEqual(journal.execute("PRAGMA journal_mode").fetchone()[0].lower(), "wal")
        journal.close()
        new_body = _codec().canonical_json({"position": "New", "nickname": "N", "character": None,
                                           "duties": None, "profile": None, "expertise": [],
                                           "actors": []})
        new_detail = _codec().canonical_json({"affected": ["seat:new"]})
        reader = sqlite3.connect(state5, isolation_level=None)
        real_entities = store._read_entities
        interleaved = []

        def commit_after_entities(reader_conn):
            rows = real_entities(reader_conn)
            if not interleaved:  # exactly one interleaving, right between the entity and event queries
                interleaved.append(True)
                writer = sqlite3.connect(config_path5, isolation_level=None, timeout=10)
                try:
                    writer.execute("BEGIN IMMEDIATE")
                    writer.execute("INSERT INTO entities VALUES('seat','new',?,NULL,NULL,0,'user',1)",
                                   (new_body,))
                    writer.execute("INSERT INTO config_events(at,kind,detail) VALUES(0,'config_import',?)",
                                   (new_detail,))
                    writer.execute("COMMIT")
                finally:
                    writer.close()
            return rows

        try:
            with mock.patch.object(store, "_read_entities", side_effect=commit_after_entities):
                snapshot = store.read(reader)
            self.assertEqual(interleaved, [True], "the interleaving did not run")
            ids = [record["id"] for record in snapshot["entities"]]
            saw_new_event = any("seat:new" in (event["detail"].get("affected") or [])
                                for event in snapshot["events"])
            self.assertIn((ids, saw_new_event), [(["solo"], False), (["solo", "new"], True)],
                          "the read mixed two committed generations")
            self.assertEqual((ids, saw_new_event), (["solo"], False))  # this interleaving: wholly before
            # the read transaction was ended before the next lock: an immediate writer succeeds at once
            probe = sqlite3.connect(config_path5, isolation_level=None, timeout=0)
            try:
                probe.execute("BEGIN IMMEDIATE")
                probe.execute("ROLLBACK")
            finally:
                probe.close()
            # a later read sees the whole committed generation (the writer really did commit)
            after = store.read(reader)
            self.assertEqual([record["id"] for record in after["entities"]], ["solo", "new"])
            self.assertTrue(any("seat:new" in (event["detail"].get("affected") or [])
                                for event in after["events"]))
        finally:
            reader.close()


    # ------------------------------------------------------------------ q24
    def _doctor_env(self):
        """A doctor environment whose external probes are local and quiet: ok hooks, a local venv, no host."""
        import contextlib as _contextlib
        stack = _contextlib.ExitStack()
        self.addCleanup(stack.close)
        codex_home = os.path.join(self.root, "doctor-codex")
        claude_home = os.path.join(self.root, "doctor-claude")
        os.makedirs(codex_home, exist_ok=True)
        os.makedirs(claude_home, exist_ok=True)
        self._write(os.path.join(codex_home, "hooks.json"),
                    json.dumps({"hooks": {"Stop": [{"hooks": [{"type": "command",
                                                               "command": "/x/anjir codex-stop"}]}],
                                          "SessionStart": [{"hooks": [{"type": "command",
                                                                       "command": "anjir session-start codex"}]}]}}))
        self._write(os.path.join(claude_home, "settings.json"),
                    json.dumps({"hooks": {"SessionStart": [{"hooks": [{"type": "command",
                                                                       "command": "anjir register || true"}]}]}}))
        venv = os.path.join(self.root, "doctor-venv")
        os.makedirs(os.path.join(venv, "bin"), exist_ok=True)
        if not os.path.exists(os.path.join(venv, "bin", "python")):
            os.symlink(sys.executable, os.path.join(venv, "bin", "python"))
        stack.enter_context(mock.patch.dict(os.environ, {"CODEX_HOME": codex_home, "CLAUDE_HOME": claude_home,
                                                         "ANJIR_VENV": venv}))
        return stack

    def test_q24_doctor(self):
        """AC24/AC12/AC15: every configuration finding appears through the actual doctor output beside the
        occupancy findings, sorted and unduplicated, as warning-only lines with exit 0 and no mutation; the
        retired roster is stat-only, project-selection/pointer findings are configuration's, and a bootstrap
        problem is a finding for an explicit served connection but a named exit-2 refusal before any
        connection is opened."""
        import contextlib
        import io as _io
        import anjir as facade
        from anjirlib.core import seat_runner as runner_module
        from anjirlib.core import sessions as sessions_module
        config = self._configmod()
        codec = _codec()
        served = os.path.join(self.root, "served-q24")
        os.makedirs(served)
        state = os.path.join(served, "state.db")
        raw = sqlite3.connect(state, isolation_level=None)
        raw.executescript(_dbm().SCHEMA)
        raw.execute("PRAGMA user_version=2")
        raw.commit()
        raw.close()
        # the served sibling roster is a *skipped* import: version 1, zero user rows, one skipped event
        retired = os.path.join(served, "roster.toml")
        self._write(retired, "this is not toml [[[")
        _store().reset_skipped_report()
        self.addCleanup(_store().reset_skipped_report)
        err = _io.StringIO()
        with contextlib.redirect_stderr(err):
            conn = self._connect(served)
        config_path = os.path.join(served, "config.db")
        try:
            self.assertIn("roster.toml not imported", err.getvalue())
            self.assertEqual(_store().read(conn)["import_outcome"]["kind"], "roster_import_skipped")
            # a full user override stored at a *different* base version, plus a user row whose shipped
            # default is gone: the changed-base and dropped-default findings
            version = codec.load_defaults()["version"]
            self._seed_apply(conn, [
                _seat("dev", position="User Dev", nickname="UD", actors=["a1"], base="dev@0.0.1"),
                _seat("ghostseat", position="Ghost", nickname="G", actors=[], base="ghostseat@0.0.1"),
                _actor("a1", name="A One"),
            ])
            # a recorded selection with unknown IDs, a gone pointer file and an invalid pointer file
            pointer = os.path.join(self.root, "q24-selection.toml")
            self._write(pointer, 'schema=1\nid="p24"\nseats=["dev","gone-seat"]\nactors=["a1","gone-actor"]\n')
            conn.execute("INSERT OR REPLACE INTO projects(project_id, file, seen_at, origin)"
                         " VALUES('p24', ?, 1.0, NULL)", (pointer,))
            conn.execute("INSERT OR REPLACE INTO projects(project_id, file, seen_at, origin)"
                         " VALUES('p24gone', ?, 1.0, NULL)", (os.path.join(self.root, "absent.toml"),))
            bad_pointer = os.path.join(self.root, "q24-bad.toml")
            self._write(bad_pointer, "not toml [[[")
            conn.execute("INSERT OR REPLACE INTO projects(project_id, file, seen_at, origin)"
                         " VALUES('p24bad', ?, 1.0, NULL)", (bad_pointer,))
            # an occupancy the occupancy doctor still owns, so both finding families appear side by side
            conn.execute("INSERT INTO occupancies(id, seat, project_id, actor, harness, native_id, model,"
                         " state, started_at, started_by) VALUES('o1','no-such-seat','p24',NULL,'claude',"
                         " 'q24-native',NULL,'active',1.0,'register')")
            # a live transcript pointer and an open run log whose files are gone: occupancy's context
            # findings stay with occupancy and must still appear beside the configuration ones
            conn.execute("INSERT INTO lineages(key, harness, native_id, transcript, updated_at)"
                         " VALUES('q24-lineage','claude','q24-native',?,1.0)",
                         (os.path.join(self.root, "q24-gone.jsonl"),))
            conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,"
                         " started_at,ended_at,seat_address) VALUES('q24-run','so2a','develop','dev',"
                         " 'gpt-6-luna','p24','claude',? ,? ,1.0,NULL,'dev@p24')",
                         (self.root, os.path.join(self.root, "q24-gone.log")))
            # a seat-handoff pointer: occupancy keeps the read model and adds no missing finding for it
            conn.execute("INSERT INTO handoffs(id, key, project_id, cwd, author_harness, author_native,"
                         " author_name, title, body, state, created_at, updated_at)"
                         " VALUES('h1','seat:p24/dev','p24',?, 'claude','q24-native','n','t','b','open',"
                         " 1.0, 1.0)", (self.root,))

            findings = config.doctor_findings(conn)
            for finding in findings:
                self.assertEqual(set(finding), {"kind", "project_id", "seat_address", "detail"})
            keys = [(f["kind"] or "", f["project_id"] or "", f["seat_address"] or "", f["detail"] or "")
                    for f in findings]
            self.assertEqual(keys, sorted(keys))
            self.assertEqual(config.doctor_findings(conn), findings)  # deterministic, read-only
            kinds = [f["kind"] for f in findings]
            for expected in ("import-skipped", "retired-roster", "base-changed", "default-dropped",
                             "unknown-selection", "stale-pointer"):
                with self.subTest(kind=expected):
                    self.assertIn(expected, kinds)
            # this isolated HOME has no bootstrap file, so no bootstrap finding is invented
            self.assertNotIn("bootstrap", kinds)
            # configuration owns the project-selection/pointer findings; occupancy no longer duplicates them
            occupancy_findings = _occ_module().doctor_findings(conn)
            occupancy_kinds = {f["kind"] for f in occupancy_findings}
            for moved in ("unknown-selection", "stale-pointer", "roster-error"):
                with self.subTest(moved=moved):
                    self.assertNotIn(moved, occupancy_kinds)
            self.assertIn("occupancy-seat-removed", occupancy_kinds)
            # AC24: occupancy keeps its context pointer findings (transcript/run-log/harness-ref) and the
            # seat-handoff read model, and adds no seat-handoff missing finding
            for kept in ("transcript-missing", "run-log-missing"):
                with self.subTest(kept=kept):
                    self.assertIn(kept, occupancy_kinds)
            # AC24: the seat-handoff pointer read model stays in occupancy and gains no missing finding
            self.assertEqual([p["kind"] for p in _occ_module().context_pointers(conn)],
                             ["transcript", "run-log", "seat-handoff"])
            self.assertNotIn("seat-handoff-missing", occupancy_kinds)
            by_kind = {}
            for finding in findings:
                by_kind.setdefault(finding["kind"], []).append(finding)
            self.assertEqual([f["detail"] for f in by_kind["unknown-selection"]],
                             ["actor gone-actor is not in the effective configuration; run `anjir config show`",
                              "seat gone-seat is not in the effective configuration; run `anjir config show`"])
            self.assertEqual([(f["project_id"], f["detail"]) for f in by_kind["base-changed"]],
                             [(None, "seat dev was overridden at default version 0.0.1; the shipped default "
                                     f"is now {version}; run `anjir config diff seat dev`, then "
                                     "`anjir config acknowledge seat dev` to keep the override")])
            self.assertEqual([(f["project_id"], f["detail"]) for f in by_kind["default-dropped"]],
                             [(None, "seat ghostseat overrides base ghostseat@0.0.1, but the shipped default "
                                     "no longer exists; run `anjir config rm seat ghostseat`")])
            self.assertIn("roster import skipped", by_kind["import-skipped"][0]["detail"])
            self.assertIn("anjir config import-roster", by_kind["import-skipped"][0]["detail"])
            self.assertEqual([f["project_id"] for f in by_kind["stale-pointer"]], ["p24bad", "p24gone"])
            self.assertIn("retired roster file is still present", by_kind["retired-roster"][0]["detail"])
            self.assertIn("anjir config show", by_kind["retired-roster"][0]["detail"])

            # the actual doctor output: configuration warnings beside the occupancy warning, no duplicates,
            # warning-only exit 0, and the ledger/config bytes unchanged
            config_before = self._read_bytes(config_path)
            state_before = self._state_snapshot(conn)
            with self._doctor_env():
                lines, rc = facade.doctor(conn, self.root, adapters={}, which=lambda _name: None)
            self.assertEqual(rc, 0, "\n".join(lines))
            self.assertEqual(self._read_bytes(config_path), config_before)
            self.assertEqual(self._state_snapshot(conn), state_before)
            config_lines = [line for line in lines if line.startswith("warn  config:")]
            so_lines = [line for line in lines if line.startswith("warn  so:")]
            self.assertEqual(len(config_lines), len(findings))
            self.assertEqual(len(so_lines), len(occupancy_findings))
            self.assertTrue(any("so:occupancy-seat-removed" in line for line in so_lines))
            self.assertTrue(any("so:transcript-missing" in line for line in so_lines), so_lines)
            self.assertTrue(any("so:run-log-missing" in line for line in so_lines), so_lines)
            self.assertEqual(len(set(config_lines)), len(config_lines))  # no duplicate warning line
            self.assertEqual([line.split("config:", 1)[1].split(" [", 1)[0] for line in config_lines],
                             sorted(kinds))
            self.assertTrue(any("config:import-skipped" in line and "anjir config import-roster" in line
                                for line in config_lines))
            self.assertTrue(any("config:base-changed" in line for line in config_lines))
            self.assertTrue(any("config:unknown-selection" in line for line in config_lines))
            self.assertFalse(any(line.startswith("fail") for line in lines), "\n".join(lines))

            # AC15: the retired roster is stat-only through the actual doctor, and the same prohibition holds
            # for effective, standup (cli/main.py standup_text -> views.standup_data) and the seat recorder's
            # configuration read after version 1
            reads = []
            with mock.patch.object(sessions_module, "project_id", return_value="p24"), \
                    mock.patch("builtins.open", side_effect=_watch_open([retired], reads)):
                with self._doctor_env():
                    facade.doctor(conn, self.root, adapters={}, which=lambda _name: None)
                config.effective(conn, "p24")
                facade.standup_text(conn, cwd=self.root, adapters={}, now=time.time())
                self.assertEqual(runner_module._resolve_run_actor(conn, "p24", "dev", None)[0], "a1")
            self.assertEqual(reads, [])

            # deleting the retired file removes only the stat finding and changes nothing else
            os.unlink(retired)
            after_delete = config.doctor_findings(conn)
            self.assertNotIn("retired-roster", {f["kind"] for f in after_delete})
            self.assertEqual(after_delete, [f for f in findings if f["kind"] != "retired-roster"])
        finally:
            conn.close()

        # an invalid bootstrap with an explicit served connection: a configuration finding that still uses
        # the connection's own sibling (no other database is read) and never raises
        bad_home = os.path.join(self.root, "home-bad-bootstrap")
        os.makedirs(os.path.join(bad_home, ".config", "anjir"))
        self._write(os.path.join(bad_home, ".config", "anjir", "bootstrap.toml"), "not toml [[[")
        conn = self._connect(served)
        try:
            with mock.patch.dict(os.environ, {"HOME": bad_home}):
                bootstrap_findings = [f for f in config.doctor_findings(conn) if f["kind"] == "bootstrap"]
                self.assertEqual(len(bootstrap_findings), 1)
                self.assertIn("bootstrap.toml", bootstrap_findings[0]["detail"])
                self.assertIn("malformed", bootstrap_findings[0]["detail"])
                self.assertIsNone(bootstrap_findings[0]["project_id"])
                lines, _rc = facade.doctor(conn, self.root, adapters={}, which=lambda _name: None)
                self.assertTrue(any(line.startswith("warn  config:bootstrap") for line in lines), lines)
                # the explicit connection's sibling is still the source: the user override is visible
                self.assertEqual(config.effective(conn, None)["seats"]["code-writer"]["position"], "User Dev")
        finally:
            conn.close()

        # without a connection the same problem is a named exit-2 diagnostic before the marker or any
        # connect: doctor never reports against a fallback home
        fallback = os.path.join(self.root, "fallback-state")
        os.makedirs(fallback)
        err, out = _io.StringIO(), _io.StringIO()
        with mock.patch.dict(os.environ, {"HOME": bad_home, "ANJIR_DB": os.path.join(fallback, "state.db")}), \
                mock.patch.object(_dbm(), "connect",
                                  side_effect=AssertionError("doctor connected despite the bad bootstrap")), \
                contextlib.redirect_stderr(err), contextlib.redirect_stdout(out):
            self.assertEqual(facade.main(["doctor"]), 2)
        self.assertEqual(out.getvalue(), "")
        self.assertEqual(err.getvalue().count("\n"), 1, err.getvalue())
        self.assertIn("bootstrap.toml", err.getvalue())
        self.assertIn("malformed", err.getvalue())
        self.assertEqual(os.listdir(fallback), [])
        self.assertFalse(os.path.exists(os.path.join(fallback, "venv_was_broken")))

        # an in-memory connection has no sibling store: the bootstrap finding alone, no store finding
        mem = sqlite3.connect(":memory:", isolation_level=None)
        try:
            with mock.patch.dict(os.environ, {"HOME": bad_home}):
                self.assertEqual([f["kind"] for f in config.doctor_findings(mem)], ["bootstrap"])
        finally:
            mem.close()


def _watch_open(paths, log, *, content_only=True):
    """A `builtins.open` spy recording every open of `paths` (realpath-compared) by mode (§3.6/AC15).

    `content_only` records read opens only, so a stat-style existence check is not confused with a
    content read; the spy always delegates to the real open.
    """
    real_open = builtins_open()
    wanted = {os.path.realpath(os.fspath(path)) for path in paths}

    def watched(file, mode="r", *args, **kwargs):
        try:
            candidate = os.path.realpath(os.fspath(file))
        except TypeError:
            candidate = None
        if candidate in wanted and not (content_only and not ("r" in mode and "w" not in mode
                                                             and "a" not in mode and "x" not in mode
                                                             and "+" not in mode)):
            log.append((candidate, mode))
        return real_open(file, mode, *args, **kwargs)

    return watched


def _occ_module():
    """Import the occupancy module at call time, like the other late-bound helpers here."""
    from anjirlib.core import occupancy
    return occupancy


def builtins_open():
    import builtins
    return builtins.open


if __name__ == "__main__":
    unittest.main()