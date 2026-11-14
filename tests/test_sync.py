"""SYNC Tasks 1-4: seat snapshot and codec round trip, hub spec and the ssh seam, wire record / pull / merge, the
sync run with its state file and age line.

Every ledger and config store is an isolated temp file; the hub is a fake behind the `run(argv, stdin, timeout)`
seam (`FakeHub`, an in-process lock) or, in the parity tests, the real remote command text run by a local POSIX
shell inside a temp directory (`LocalShell`). No test opens ssh, `~/.anjir` or a live ledger, and none pins a
shipped version.
"""
import hashlib
import io
import json
import os
import shutil
import sqlite3
import stat
import subprocess
import threading
import time
import unittest
from contextlib import redirect_stderr, redirect_stdout
from unittest import mock

import support  # noqa: F401  shared test isolation and the facade guard
import anjir
import anjirlib.cli.main as cli_main
import anjirlib.cli.competence as competence_cli
import anjirlib.cli.sync as sync_cli
from anjirlib.core import competence, config, config_codec, config_store, db, occupancy, protocol, sync
from anjirlib.core.errors import AnjirError
from support import Base

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
LIVE_ROSTER = os.path.join(REPO_ROOT, "tests", "fixtures", "live-roster.toml")
MACHINE = "a" * 32
OTHER = "b" * 32


def digest(path):
    with open(path, "rb") as handle:
        return hashlib.sha256(handle.read()).hexdigest()


def read_bytes(path):
    with open(path, "rb") as handle:
        return handle.read()


def mode(path):
    return stat.S_IMODE(os.stat(path).st_mode)


# -- records and events ------------------------------------------------------------------------------------

def seat_rec(seat_id, actors=(), **body):
    full = {"position": "P", "nickname": None, "character": None, "duties": None, "profile": None,
            "expertise": [], "actors": list(actors)}
    full.update(body)
    return {"kind": "seat", "id": seat_id, "body": full, "base": None, "legacy_seat": None}


def actor_rec(actor_id, model="claude-opus-5-5", name="Mine", persona="x"):
    return {"kind": "actor", "id": actor_id, "body": {"name": name, "model": model, "persona": persona},
            "base": None, "legacy_seat": None}


def setting_rec(value="Crew"):
    return {"kind": "setting", "id": "team.name", "body": {"value": value}, "base": None, "legacy_seat": None}


def ev(n, **over):
    """A valid calibration event with a deterministic id and `at`."""
    fields = dict(id=f"{n:032x}", machine="c" * 32, at=1000.0 + n, kind="calibration", actor="a1", model="m1",
                  stack="py", tier="mid", source="calibration", result="ok", by="user")
    fields.update(over)
    return competence.new_event(**fields)


def enc(obj):
    return json.dumps(obj, sort_keys=True, separators=(",", ":")).encode("utf-8")


def wire_obj(n, **over):
    obj = json.loads(sync.to_wire(ev(n)))
    obj.update(over)
    return obj


def frames(clock=5000, events=None, snapshots=None):
    """What the real read command prints."""
    out = b"anjir-hub-clock %d\n" % clock
    if events is not None:
        out += b"anjir-hub-file events.jsonl %d\n" % len(events) + events
    for name, raw in sorted((snapshots or {}).items()):
        out += b"anjir-hub-file seats/%s %d\n" % (name.encode(), len(raw)) + raw
    return out


def fixed_clock(*values):
    items = iter(values)
    return lambda: next(items)


# -- the two hubs ------------------------------------------------------------------------------------------

class FakeHub:
    """An in-process hub behind the transport seam. It recognises the read and push commands by their exact
    text, frames its answer like the real read command and parses the push payload with its own reader of
    the documented framing."""

    def __init__(self, spec="vps:hub", clock=5000):
        self.spec = spec
        self.path = spec.split(":", 1)[1]
        self.events = None          # None: no events.jsonl
        self.snapshots = {}         # file name -> bytes
        self.clock = clock
        self.calls = []
        self.pull_fail = None       # ("exit", n) | ("timeout",) | ("missing",)
        self.push_fail = None       # same, raised before anything is applied
        self.push_break_after = None  # append this many event bytes, then fail
        self.lock = threading.Lock()

    def hub(self):
        return sync.Hub(self.spec, run=self.run)

    def pulls(self):
        return [c for c in self.calls if c[0][-1] == sync.read_command(self.path)]

    def pushes(self):
        return [c for c in self.calls if c[0][-1] == sync.push_command(self.path)]

    @staticmethod
    def _fail(kind, argv, timeout):
        if kind[0] == "exit":
            return kind[1], b"", b"boom\x1b[31m"
        if kind[0] == "timeout":
            raise subprocess.TimeoutExpired(argv, timeout)
        raise FileNotFoundError(2, "No such file or directory", "ssh")

    def run(self, argv, stdin, timeout):
        self.calls.append((argv, stdin))
        command = argv[-1]
        if command == sync.read_command(self.path):
            if self.pull_fail:
                return self._fail(self.pull_fail, argv, timeout)
            clock = self.clock() if callable(self.clock) else self.clock
            return 0, frames(clock, self.events, self.snapshots), b""
        if command == sync.push_command(self.path):
            if self.push_fail:
                return self._fail(self.push_fail, argv, timeout)
            return self._push(stdin)
        raise AssertionError(f"unexpected command {command!r}")

    def _push(self, stdin):
        head, _, rest = stdin.partition(b"\n")
        tag, count, name, snapshot_count = head.decode("ascii").split(" ")
        count, snapshot_count = int(count), int(snapshot_count)
        assert tag == "anjir-push" and len(rest) == count + snapshot_count, head
        body = rest[:count]
        with self.lock:
            if self.push_break_after is not None:
                body = body[:self.push_break_after]
            if body:
                if self.events and not self.events.endswith(b"\n"):
                    self.events += b"\n"
                self.events = (self.events or b"") + body
            if self.push_break_after is not None:
                return 255, b"", b"connection lost"
            if name != "-":
                self.snapshots[name] = rest[count:]
        return 0, b"", b""

    def lines(self):
        return [line for line in (self.events or b"").split(b"\n") if line]

    def ids(self):
        return [json.loads(line)["id"] for line in self.lines()]


class LocalShell:
    """The real remote command text, run by a local POSIX shell with the hub home as its working directory.
    Where `flock` is absent a no-op stand-in is put on PATH: the lock itself is checked at the real hub (plan
    Task 8); this runs the framing, quoting, newline repair, size check and rename for real."""

    def __init__(self, test, name="remote-home"):
        self.home = os.path.join(test.tmp.name, name)
        os.makedirs(self.home)
        self.argvs = []
        self.env = dict(os.environ)
        if shutil.which("flock") is None:
            stub = os.path.join(test.tmp.name, "stub-bin")
            os.makedirs(stub, exist_ok=True)
            with open(os.path.join(stub, "flock"), "w") as handle:
                handle.write("#!/bin/sh\nexit 0\n")
            os.chmod(os.path.join(stub, "flock"), 0o755)
            self.env["PATH"] = stub + os.pathsep + self.env["PATH"]

    def run(self, argv, stdin, timeout):
        self.argvs.append(argv)
        done = subprocess.run(argv[-1], shell=True, cwd=self.home, capture_output=True, timeout=timeout,
                              input=b"" if stdin is None else stdin, env=self.env)
        return done.returncode, done.stdout, done.stderr

    def path(self, *parts):
        return os.path.join(self.home, *parts)


# -- cases -------------------------------------------------------------------------------------------------

class LedgerCase(Base):
    """`self.conn` is a ledger in its own temp directory; `ledger(name)` makes more."""

    def ledger(self, name):
        directory = os.path.join(self.tmp.name, name)
        os.makedirs(directory)
        with redirect_stderr(io.StringIO()):
            conn = db.connect(os.path.join(directory, "state.db"))
        self.addCleanup(conn.close)
        return conn

    def put(self, conn, *events):
        with db.tx(conn):
            for event in events:
                competence.insert_event(conn, event)

    def rows(self, conn):
        return [tuple(row) for row in conn.execute("SELECT * FROM competence_events ORDER BY id")]

    def home(self, conn):
        return os.path.dirname(competence.machine_path(conn))


class ConfigCase(Base):
    """A real served `config.db` beside its own ledger."""

    def served(self, name, fixture=None):
        directory = os.path.join(self.tmp.name, name)
        os.makedirs(directory)
        if fixture is not None:
            shutil.copyfile(fixture, os.path.join(directory, "roster.toml"))
        path = os.path.join(directory, "state.db")
        with mock.patch.dict(os.environ, {"ANJIR_DB": path}), redirect_stderr(io.StringIO()):
            conn = db.connect(path)
        self.addCleanup(conn.close)
        return conn

    def apply(self, conn, records):
        with mock.patch.object(protocol, "by_user_allowed", return_value=True):
            config_store.apply(conn, records, replace=False, event="config_import", detail={})

    def put(self, conn, *events):
        with db.tx(conn):
            for event in events:
                competence.insert_event(conn, event)

    def rows(self, conn):
        return [tuple(row) for row in conn.execute("SELECT * FROM competence_events ORDER BY id")]


# ---------------------------------------------------------------------------------------------------------
# Task 1: seat snapshot and codec round trip (AC10, snapshot part)
# ---------------------------------------------------------------------------------------------------------

class SnapshotRoundTripTest(ConfigCase):
    def round_trip(self, records):
        snapshot = sync.build_snapshot(records, MACHINE, 5.0)
        carried = snapshot["seats"] + snapshot["actors"]
        directory = os.path.join(self.tmp.name, "out-" + str(len(os.listdir(self.tmp.name))))
        config_codec.write_dir(directory, carried)
        self.assertEqual(config_codec.load_dir(directory),
                         config_codec.validate(carried, layer="expected", defaults=config_codec.load_defaults()))
        return snapshot

    def test_seats_and_actors(self):
        snapshot = self.round_trip([seat_rec("crew", ["mine"]), actor_rec("mine")])
        self.assertEqual((len(snapshot["seats"]), len(snapshot["actors"])), (1, 1))

    def test_seat_referencing_a_shipped_actor(self):
        shipped = next(r["id"] for r in config_codec.load_defaults()["entities"] if r["kind"] == "actor")
        snapshot = self.round_trip([seat_rec("crew", [shipped])])
        self.assertEqual((snapshot["seats"][0]["body"]["actors"], snapshot["actors"]), ([shipped], []))
        self.assertEqual(sync.check_snapshot(MACHINE + ".json", sync.snapshot_bytes(snapshot))[0], sync.VALID)

    def test_seat_only_and_actor_only(self):
        self.assertEqual(self.round_trip([seat_rec("crew")])["actors"], [])
        self.assertEqual(self.round_trip([actor_rec("mine")])["seats"], [])

    def test_a_store_snapshot_holds_only_the_user_layer_seats_and_actors(self):
        conn = self.served("live", fixture=LIVE_ROSTER)  # 12 retained imported seats and their legacy actors
        self.apply(conn, [seat_rec("crew", ["opus", "mine"]), actor_rec("mine"), setting_rec()])
        stored = config_store.read(conn)["entities"]
        self.assertIn(("seat", "arya"), {(r["kind"], r["id"]) for r in stored})  # retained row is stored ...
        self.assertIn(("setting", "team.name"), {(r["kind"], r["id"]) for r in stored})
        snapshot = sync.build_snapshot(config.export_records(config_store.read(conn)), MACHINE, 5.0)
        self.assertEqual([r["id"] for r in snapshot["seats"]], ["crew"])
        self.assertEqual([r["id"] for r in snapshot["actors"]], ["mine"])  # ... shipped "opus" is not exported
        raw = sync.snapshot_bytes(snapshot)
        for absent in (b"team.name", b"arya", b'"setting"'):
            self.assertNotIn(absent, raw)
        carried = snapshot["seats"] + snapshot["actors"]
        directory = os.path.join(self.tmp.name, "store-out")
        config_codec.write_dir(directory, carried)
        self.assertEqual(config_codec.load_dir(directory), carried)
        self.assertEqual(sync.check_snapshot(MACHINE + ".json", raw), (sync.VALID, None))

    def test_bytes_are_stable_for_equal_content_apart_from_at(self):
        records = [seat_rec("crew", ["mine"]), actor_rec("mine")]
        first = sync.build_snapshot(records, MACHINE, 5.0)
        again = sync.build_snapshot(list(records), MACHINE, 5.0)
        later = sync.build_snapshot(records, MACHINE, 99.0)
        self.assertEqual(sync.snapshot_bytes(first), sync.snapshot_bytes(again))
        self.assertNotEqual(sync.snapshot_bytes(first), sync.snapshot_bytes(later))
        self.assertTrue(sync.snapshot_equal(first, later))
        self.assertFalse(sync.snapshot_equal(first, sync.build_snapshot(records[:1], MACHINE, 5.0)))
        raw = sync.snapshot_bytes(first)
        self.assertEqual(raw, json.dumps(first, sort_keys=True, separators=(",", ":"),
                                         ensure_ascii=False).encode("utf-8"))
        self.assertEqual(list(first), ["v", "at", "machine", "seats", "actors"])

    def test_build_refuses_over_256_kib_and_a_bad_machine(self):
        with self.assertRaises(AnjirError):
            sync.build_snapshot([actor_rec("big", persona="x" * (256 * 1024))], MACHINE, 5.0)
        for machine in ("short", "A" * 32, 7):
            with self.assertRaises(AnjirError):
                sync.build_snapshot([], machine, 5.0)
        with self.assertRaises(AnjirError):
            sync.build_snapshot([], MACHINE, float("nan"))


class SnapshotCheckTest(unittest.TestCase):
    def snapshot(self):
        return {"v": 1, "at": 5.0, "machine": MACHINE, "seats": [seat_rec("crew", ["opus", "mine"])],
                "actors": [actor_rec("mine")]}

    def check(self, obj, name=MACHINE + ".json"):
        return sync.check_snapshot(name, obj if isinstance(obj, bytes) else enc(obj))

    def test_a_good_snapshot_is_valid(self):
        self.assertEqual(self.check(self.snapshot()), (sync.VALID, None))
        self.assertEqual(sync.read_snapshot(MACHINE + ".json", enc(self.snapshot())), self.snapshot())

    def test_bad_file_names_are_invalid(self):
        for name in ("crew.json", MACHINE, MACHINE + ".jsonl", MACHINE.upper() + ".json", "a" * 31 + ".json",
                     "a" * 33 + ".json", "x/" + MACHINE + ".json", MACHINE + ".json\n", None):
            with self.subTest(name=name):
                self.assertEqual(self.check(self.snapshot(), name)[0], sync.INVALID)

    def test_machine_must_equal_the_file_name(self):
        self.assertEqual(self.check(self.snapshot(), OTHER + ".json")[0], sync.INVALID)
        for machine in (OTHER, "zz", 5, None):
            obj = self.snapshot()
            obj["machine"] = machine
            self.assertEqual(self.check(obj)[0], sync.INVALID)

    def test_unknown_fields_are_invalid(self):
        for path in (("seats", 0, "body"), ("actors", 0, "body"), ("seats", 0), ("actors", 0)):
            with self.subTest(path=path):
                obj = self.snapshot()
                target = obj
                for step in path:
                    target = target[step]
                target["bogus"] = 1
                self.assertEqual(self.check(obj)[0], sync.INVALID)

    def test_a_sixth_key_and_a_higher_v_are_newer(self):
        obj = self.snapshot()
        obj["extra"] = 1
        self.assertEqual(self.check(obj)[0], sync.NEWER)
        obj = self.snapshot()
        obj["v"] = 2
        self.assertEqual(self.check(obj)[0], sync.NEWER)

    def test_other_damage_is_invalid(self):
        def mutate(change):
            obj = self.snapshot()
            change(obj)
            return obj
        cases = {
            "v zero": mutate(lambda o: o.update(v=0)),
            "v bool": mutate(lambda o: o.update(v=True)),
            "v string": mutate(lambda o: o.update(v="1")),
            "v missing": mutate(lambda o: o.pop("v")),
            "key missing": mutate(lambda o: o.pop("actors")),
            "at string": mutate(lambda o: o.update(at="now")),
            "seats not a list": mutate(lambda o: o.update(seats={})),
            "seat record is an actor": mutate(lambda o: o.update(seats=[actor_rec("mine")])),
            "actor record is a seat": mutate(lambda o: o.update(actors=[seat_rec("crew")])),
            "record not an object": mutate(lambda o: o.update(seats=["crew"])),
            "unknown actor reference": mutate(lambda o: o.update(actors=[])),
            "duplicate ids": mutate(lambda o: o.update(actors=[actor_rec("mine"), actor_rec("mine")])),
            "bad seat id": mutate(lambda o: o.update(seats=[seat_rec("Bad Id")])),
            "auto model": mutate(lambda o: o.update(actors=[actor_rec("mine", model="auto")])),
        }
        for label, obj in cases.items():
            with self.subTest(label):
                self.assertEqual(self.check(obj)[0], sync.INVALID)
        for raw in (b"", b"not json", b"[]", b"7", b'{"v":1,"at":NaN}', b"\xff\xfe", b"{" * 5000):
            with self.subTest(raw=raw[:20]):
                self.assertEqual(self.check(raw)[0], sync.INVALID)

    def test_size_limit_is_256_kib(self):
        raw = enc(self.snapshot())
        self.assertEqual(self.check(raw + b" " * (256 * 1024 - len(raw)))[0], sync.VALID)
        verdict, reason = self.check(raw + b" " * (256 * 1024 + 1 - len(raw)))
        self.assertEqual(verdict, sync.INVALID)
        self.assertIn("KiB", reason)


# ---------------------------------------------------------------------------------------------------------
# Task 2: hub spec, ssh vector, remote commands (AC1, library part)
# ---------------------------------------------------------------------------------------------------------

VALID_SPECS = ("vps-dev:.anjir-hub", "me@host.example:a/b/c", "h:x", "h:hub/", "h:.", "h:a..b", "h:./x",
               "10.0.0.1:hub-2", "a_b:Hub.v1/x_y")
INVALID_SPECS = ("-h:x", "h:-x", "h:/x", "h:a/../b", "h:..", "h:../x", "h:x/..", "h:a b", "h b:x", "h:a'b",
                 'h:a"b', "h:a;b", "h:a$b", "h:a`b`", "h:a\nb", "h:a\n", "h:a\r", ":x", "h:", "hx", "h:a:b",
                 "h:a|b", "h:a&b", "h:a(b)", "h:~", "h:a\\b", "h:\u00e9", "", "h:a*b", "h:a>b", "h:a<b",
                 "h:a\tb", "h:a\x00b", "-oProxyCommand=x:y", "x:-oProxyCommand=y", None, 7)


class SpecTest(LedgerCase):
    def test_valid_specs_parse_and_are_stored_byte_exact(self):
        for spec in VALID_SPECS:
            with self.subTest(spec=spec):
                target, path = sync.parse_spec(spec)
                self.assertEqual(f"{target}:{path}", spec)
                sync.write_spec(self.conn, spec)
                self.assertEqual(read_bytes(os.path.join(self.home(self.conn), "sync-hub")), spec.encode())
                self.assertEqual(sync.read_spec(self.conn), spec)
                self.assertEqual(mode(os.path.join(self.home(self.conn), "sync-hub")), 0o600)

    def test_invalid_specs_raise_exit_2_and_write_nothing(self):
        for spec in INVALID_SPECS:
            with self.subTest(spec=spec):
                with self.assertRaises(AnjirError) as caught:
                    sync.parse_spec(spec)
                self.assertEqual(caught.exception.code, 2)
                with self.assertRaises(AnjirError):
                    sync.write_spec(self.conn, spec)
                self.assertEqual(os.listdir(self.home(self.conn)).count("sync-hub"), 0)
                with self.assertRaises(AnjirError):
                    sync.Hub(spec)

    def test_an_invalid_spec_keeps_the_previous_one(self):
        sync.write_spec(self.conn, "h:old")
        with self.assertRaises(AnjirError):
            sync.write_spec(self.conn, "h:a;b")
        self.assertEqual(sync.read_spec(self.conn), "h:old")

    def test_a_tampered_spec_file_reads_as_no_hub(self):
        path = os.path.join(self.home(self.conn), "sync-hub")
        for text in ("h:a;b", "", "h:../x", "-h:x"):
            with open(path, "w") as handle:
                handle.write(text)
            self.assertIsNone(sync.read_spec(self.conn))
        with open(path, "w") as handle:
            handle.write("h:ok\n")  # a hand-edited trailing newline is tolerated
        self.assertEqual(sync.read_spec(self.conn), "h:ok")

    def test_clear_removes_both_files(self):
        sync.write_spec(self.conn, "h:x")
        sync.write_state(self.conn, "h:x", 10.0, 0.0)
        self.assertTrue(sync.clear_spec(self.conn))
        self.assertEqual({"sync-hub", "sync-state"} & set(os.listdir(self.home(self.conn))), set())
        self.assertFalse(sync.clear_spec(self.conn))
        self.assertIsNone(sync.read_spec(self.conn))

    def test_a_changed_spec_removes_the_state_and_the_same_spec_keeps_it(self):
        sync.write_spec(self.conn, "h:x")
        sync.write_state(self.conn, "h:x", 10.0, 0.0)
        sync.write_spec(self.conn, "h:x")
        self.assertIsNotNone(sync.read_state(self.conn))
        sync.write_spec(self.conn, "h:y")
        self.assertIsNone(sync.read_state(self.conn))
        self.assertNotIn("sync-state", os.listdir(self.home(self.conn)))

    def test_files_sit_beside_the_machine_id(self):
        sync.write_spec(self.conn, "h:x")
        self.assertEqual(os.path.dirname(competence.machine_path(self.conn)), self.home(self.conn))
        self.assertTrue(os.path.isfile(os.path.join(os.path.dirname(competence.machine_path(self.conn)),
                                                    "sync-hub")))


class CommandTest(unittest.TestCase):
    def test_ssh_argv_is_exact(self):
        self.assertEqual(sync.ssh_argv("vps", "cmd text"),
                         ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "--", "vps", "cmd text"])

    def test_the_path_is_only_ever_one_single_quoted_word_at_the_end(self):
        fixed_read, fixed_push = sync.read_command("x"), sync.push_command("x")
        for path in ("hub", ".anjir-hub", "a/b/c", "h-1_2.v3", "a..b", "./x"):
            with self.subTest(path=path):
                for build, fixed in ((sync.read_command, fixed_read), (sync.push_command, fixed_push)):
                    command = build(path)
                    self.assertTrue(command.endswith(" '" + path + "'"))
                    self.assertEqual(command[:-len(path) - 2], fixed[:-3])  # the rest is fixed text
                    self.assertEqual(command.count("'" + path + "'"), 1)
        # a hostile value that somehow reached the quoter still cannot break out of its word
        self.assertTrue(sync._quote("a'; rm -rf ~; '").startswith("'a'\\''; rm"))

    def test_the_script_is_one_single_quoted_word_without_a_quote_inside(self):
        for script in (sync._READ_SCRIPT, sync._PUSH_SCRIPT):
            self.assertNotIn("'", script)
        self.assertTrue(sync.read_command("x").startswith("sh -c '" + sync._READ_SCRIPT + "' anjir-hub "))
        self.assertTrue(sync.push_command("x").startswith("sh -c '" + sync._PUSH_SCRIPT + "' anjir-hub "))

    def test_push_payload_framing(self):
        self.assertEqual(sync.push_payload(b"ab\n"), b"anjir-push 3 - 0\nab\n")
        name = OTHER + ".json"
        self.assertEqual(sync.push_payload(b"", name, b"{}"), b"anjir-push 0 " + name.encode() + b" 2\n{}")
        for bad in ("x.json", "../" + name, name + "\n"):
            with self.assertRaises(AnjirError):
                sync.push_payload(b"", bad, b"{}")


class TransportTest(unittest.TestCase):
    def hub(self, run, **kwargs):
        return sync.Hub("vps:hub", run=run, **kwargs)

    def test_call_runs_the_vector_through_the_seam_with_a_30_s_limit(self):
        seen = []

        def run(argv, stdin, timeout):
            seen.append((argv, stdin, timeout))
            return 0, b"out", b""
        self.assertEqual(self.hub(run).call("cmd", b"in"), b"out")
        self.assertEqual(seen, [(sync.ssh_argv("vps", "cmd"), b"in", 30)])
        self.assertEqual(self.hub(run).pull(), b"out")
        self.assertEqual(seen[-1][0][-1], sync.read_command("hub"))
        self.hub(run).push(b"payload")
        self.assertEqual((seen[-1][0][-1], seen[-1][1]), (sync.push_command("hub"), b"payload"))

    def test_a_missing_ssh_a_non_zero_exit_and_a_timeout_are_one_transport_error(self):
        def missing(argv, stdin, timeout):
            raise FileNotFoundError(2, "No such file or directory", "ssh")

        def slow(argv, stdin, timeout):
            raise subprocess.TimeoutExpired(argv, timeout)

        def refused(argv, stdin, timeout):
            return 255, b"partial", b"Permission denied\x1b[31m (publickey)\n"

        def broken(argv, stdin, timeout):
            raise PermissionError(13, "Permission denied")
        for run, cause in ((missing, "not available"), (slow, "timed out after 30 s"),
                           (refused, "exited 255: Permission denied"), (broken, "could not run")):
            with self.subTest(cause=cause):
                with self.assertRaises(sync.TransportError) as caught:
                    self.hub(run).call("cmd")
                self.assertIn(cause, str(caught.exception))
                self.assertEqual(caught.exception.code, 1)
                self.assertNotIn("\x1b", str(caught.exception))

    def test_the_default_runner_reports_a_missing_binary(self):
        with mock.patch.object(subprocess, "run", side_effect=FileNotFoundError(2, "nope", "ssh")):
            with self.assertRaises(sync.TransportError):
                sync.Hub("vps:hub").call("cmd")


class RealShellTest(LedgerCase):
    """The fixed command text run for real (see LocalShell): framing, quoting, newline repair, size check."""

    def setUp(self):
        super().setUp()
        self.shell = LocalShell(self)
        self.hub = sync.Hub("vps:.hub-dir", run=self.shell.run)

    def test_reading_an_absent_hub_is_an_empty_pull(self):
        pulled = sync.parse_pull(self.hub.pull())
        self.assertEqual((pulled.events, pulled.snapshots), (b"", {}))
        self.assertIsInstance(pulled.clock, int)

    def test_push_then_read_round_trips_and_sets_modes(self):
        name = OTHER + ".json"
        self.hub.push(sync.push_payload(b'{"a":1}\n{"b":2}\n', name, b'{"s":1}'))
        pulled = sync.parse_pull(self.hub.pull())
        self.assertEqual((pulled.events, pulled.snapshots), (b'{"a":1}\n{"b":2}\n', {name: b'{"s":1}'}))
        hub_dir = self.shell.path(".hub-dir")
        self.assertEqual(mode(os.path.join(hub_dir, "events.jsonl")), 0o600)
        self.assertEqual(mode(hub_dir), 0o700)
        self.assertEqual(sorted(os.listdir(os.path.join(hub_dir, "seats"))), [name])  # no temporary name left
        self.hub.push(sync.push_payload(b"", name, b'{"s":2}'))
        self.assertEqual(sync.parse_pull(self.hub.pull()).snapshots, {name: b'{"s":2}'})

    def test_a_torn_last_line_gets_a_newline_before_the_next_append(self):
        self.hub.push(sync.push_payload(b'{"a":1}\n'))
        with open(self.shell.path(".hub-dir", "events.jsonl"), "ab") as handle:
            handle.write(b'{"torn')
        self.hub.push(sync.push_payload(b'{"c":3}\n'))
        self.assertEqual(sync.parse_pull(self.hub.pull()).events, b'{"a":1}\n{"torn\n{"c":3}\n')

    def test_a_short_payload_appends_nothing_and_fails(self):
        payload = sync.push_payload(b'{"a":1}\n')
        with self.assertRaises(sync.TransportError):
            self.hub.push(payload[:-3])
        self.assertFalse(os.path.exists(self.shell.path(".hub-dir", "events.jsonl")))

    def test_only_plain_safe_named_files_are_listed(self):
        self.hub.push(sync.push_payload(b'{"a":1}\n', OTHER + ".json", b"{}"))
        seats = self.shell.path(".hub-dir", "seats")
        with open(os.path.join(seats, "has space.json"), "w") as handle:
            handle.write("x")
        os.symlink(self.shell.path(".hub-dir", "events.jsonl"), os.path.join(seats, "link.json"))
        os.mkdir(os.path.join(seats, "dir.json"))
        self.assertEqual(sorted(sync.parse_pull(self.hub.pull()).snapshots), [OTHER + ".json"])

    def test_the_fake_hub_and_the_shell_agree_on_the_hub_bytes(self):
        fake = FakeHub("vps:.hub-dir")
        steps = [sync.push_payload(b'{"a":1}\n{"b":2}\n'), "torn", sync.push_payload(b'{"c":3}\n'),
                 sync.push_payload(b'{"d":4}\n', OTHER + ".json", b"{}")]
        for step in steps:
            for hub in (self.hub, fake.hub()):
                if step == "torn":
                    if hub is self.hub:
                        with open(self.shell.path(".hub-dir", "events.jsonl"), "ab") as handle:
                            handle.write(b'{"torn')
                    else:
                        fake.events += b'{"torn'
                else:
                    hub.push(step)
        real = sync.parse_pull(self.hub.pull())
        simulated = sync.parse_pull(fake.hub().pull())
        self.assertEqual((real.events, real.snapshots), (simulated.events, simulated.snapshots))


# ---------------------------------------------------------------------------------------------------------
# Task 3: wire record, pull parser, merge (AC2, AC3)
# ---------------------------------------------------------------------------------------------------------

class WireTest(unittest.TestCase):
    def test_round_trip_has_exactly_19_sorted_compact_keys_and_a_newline(self):
        event = ev(1, detail=json.dumps({"minutes": 1.5}), subject_run="s", slice="x", phase="develop")
        line = sync.to_wire(event)
        self.assertTrue(line.endswith(b"\n"))
        self.assertEqual(line.count(b"\n"), 1)
        obj = json.loads(line)
        self.assertEqual(len(obj), 19)
        self.assertEqual(obj["v"], 1)
        self.assertEqual(set(obj), set(competence.EVENT_FIELDS) | {"v"})
        self.assertEqual(line, json.dumps(obj, sort_keys=True, separators=(",", ":")).encode() + b"\n")
        self.assertLess(len(line), 8 * 1024)
        self.assertEqual(sync.classify(line.rstrip(b"\n")), (sync.VALID, event))

    def test_a_19th_key_v_2_and_a_missing_v_are_not_valid(self):
        good = wire_obj(1)
        self.assertEqual(sync.classify(enc(good))[0], sync.VALID)
        self.assertEqual(sync.classify(enc(dict(good, extra=1)))[0], sync.NEWER)
        self.assertEqual(sync.classify(enc(dict(good, v=2)))[0], sync.NEWER)
        self.assertEqual(sync.classify(enc(dict(good, v=10**30)))[0], sync.NEWER)
        self.assertEqual(sync.classify(enc({k: v for k, v in good.items() if k != "v"}))[0], sync.INVALID)
        for v in (0, 1.0, True, "1", None, -1):
            self.assertEqual(sync.classify(enc(dict(good, v=v)))[0], sync.INVALID, v)

    def test_an_oversize_event_is_refused_on_the_wire(self):
        with self.assertRaises(AnjirError):
            sync.to_wire(ev(1, detail=json.dumps({"x": "y" * 9000})))

    def test_field_failures_are_invalid(self):
        cases = {
            "id not hex": dict(id="z" * 32), "id short": dict(id="a" * 31), "id upper": dict(id="A" * 32),
            "id int": dict(id=5), "machine bad": dict(machine="x"), "at string": dict(at="1"),
            "at null": dict(at=None), "at bool": dict(at=True), "kind unknown": dict(kind="boast"),
            "kind null": dict(kind=None), "actor empty": dict(actor=""), "actor null": dict(actor=None),
            "model empty": dict(model=""), "tier bad": dict(tier="top"), "stack bad": dict(stack="Py"),
            "stack long": dict(stack="a" * 21), "stack int": dict(stack=3), "result bad": dict(result="pass"),
            "detail array": dict(detail="[1]"), "detail text": dict(detail="nope"), "detail int": dict(detail=5),
            "detail nan": dict(detail='{"a":NaN}'), "source int": dict(source=3), "by list": dict(by=[]),
            "seat_run int": dict(seat_run=7), "surrogate": dict(actor="\ud800"),
        }
        for label, over in cases.items():
            with self.subTest(label):
                self.assertEqual(sync.classify(enc(wire_obj(1, **over)))[0], sync.INVALID)
        self.assertEqual(sync.classify(enc(wire_obj(1, at=float("nan"))))[0], sync.INVALID)
        self.assertEqual(sync.classify(enc(wire_obj(1, at=float("inf"))))[0], sync.INVALID)
        self.assertEqual(sync.classify(enc(wire_obj(1, at=10**500)))[0], sync.INVALID)
        missing = wire_obj(1)
        del missing["slice"]
        self.assertEqual(sync.classify(enc(missing))[0], sync.INVALID)

    def test_accepted_edge_values_are_valid(self):
        for over in (dict(tier=None, stack=None, result=None), dict(stack="*"), dict(stack="a" * 20),
                     dict(detail=None), dict(detail="{}"), dict(result="neutral"), dict(tier="low"),
                     dict(kind="reinstate"), dict(at=0), dict(at=-5.5), dict(project_id=None)):
            with self.subTest(over=over):
                self.assertEqual(sync.classify(enc(wire_obj(1, **over)))[0], sync.VALID)

    def test_binary_oversize_and_non_object_lines_are_invalid(self):
        self.assertEqual(sync.classify(b"\xff\xfe\x00")[0], sync.INVALID)
        self.assertEqual(sync.classify(b"")[0], sync.INVALID)
        self.assertEqual(sync.classify(b"[1,2]")[0], sync.INVALID)
        self.assertEqual(sync.classify(b'"text"')[0], sync.INVALID)
        big = enc(wire_obj(1, detail=json.dumps({"x": "y" * 9000})))
        self.assertEqual(sync.classify(big)[0], sync.INVALID)
        pad = 8 * 1024 - 1 - len(enc(wire_obj(1)))  # exactly 8 KiB with the newline
        self.assertEqual(sync.classify(enc(wire_obj(1)) + b" " * pad)[0], sync.VALID)
        self.assertEqual(sync.classify(enc(wire_obj(1)) + b" " * (pad + 1))[0], sync.INVALID)


class ParsePullTest(unittest.TestCase):
    def test_a_good_answer(self):
        snap = OTHER + ".json"
        pulled = sync.parse_pull(frames(77, b'{"a":1}\n', {snap: b"{}", "x.json": b"y"}))
        self.assertEqual((pulled.clock, pulled.events), (77, b'{"a":1}\n'))
        self.assertEqual(pulled.snapshots, {snap: b"{}", "x.json": b"y"})

    def test_an_absent_events_file_is_an_empty_pull(self):
        pulled = sync.parse_pull(frames(5, None))
        self.assertEqual((pulled.events, pulled.snapshots), (b"", {}))

    def test_a_body_without_a_trailing_newline_keeps_the_next_frame_intact(self):
        pulled = sync.parse_pull(frames(5, b"torn", {OTHER + ".json": b"{}"}))
        self.assertEqual((pulled.events, pulled.snapshots), (b"torn", {OTHER + ".json": b"{}"}))

    def test_refusals(self):
        too_many = {f"{n:032x}.json": b"{}" for n in range(65)}
        cases = {
            "no clock": b"hello\n", "empty": b"", "clock unterminated": b"anjir-hub-clock 5",
            "clock not a number": b"anjir-hub-clock x\n", "clock float": b"anjir-hub-clock 1.5\n",
            "garbage after clock": b"anjir-hub-clock 5\nstuff",
            "bad header": b"anjir-hub-clock 5\nanjir-hub-file events.jsonl x\n",
            "negative size": b"anjir-hub-clock 5\nanjir-hub-file events.jsonl -1\n",
            "no size": b"anjir-hub-clock 5\nanjir-hub-file events.jsonl\n",
            "short body": b"anjir-hub-clock 5\nanjir-hub-file events.jsonl 10\nabc",
            "trailing garbage": frames(5, b"ab") + b"junk",
            "unknown file": b"anjir-hub-clock 5\nanjir-hub-file other.txt 0\n",
            "nested seat path": b"anjir-hub-clock 5\nanjir-hub-file seats/a/b.json 0\n",
            "twice": frames(5, b"ab") + b"anjir-hub-file events.jsonl 0\n",
            "65 snapshots": frames(5, None, too_many),
        }
        for label, raw in cases.items():
            with self.subTest(label):
                with self.assertRaises(sync.TransportError):
                    sync.parse_pull(raw)

    def test_the_size_caps_refuse_a_complete_body_with_the_reason(self):
        with self.assertRaises(sync.TransportError) as caught:
            sync.parse_pull(frames(5, b"x" * (32 * 1024 * 1024 + 1)))
        self.assertIn("32 MiB", str(caught.exception))
        with self.assertRaises(sync.TransportError) as caught:
            sync.parse_pull(frames(5, None, {OTHER + ".json": b"x" * (256 * 1024 + 1)}))
        self.assertIn("256 KiB", str(caught.exception))
        with self.assertRaises(sync.TransportError) as caught:
            sync.parse_pull(frames(5, None, {f"{n:032x}.json": b"{}" for n in range(65)}))
        self.assertIn("64", str(caught.exception))

    def test_limits_themselves_are_allowed(self):
        edge = {f"{n:032x}.json": b"" for n in range(64)}
        self.assertEqual(len(sync.parse_pull(frames(5, None, edge)).snapshots), 64)
        self.assertEqual(len(sync.parse_pull(frames(5, b"x" * (32 * 1024 * 1024))).events), 32 * 1024 * 1024)
        big = b"x" * (256 * 1024)
        self.assertEqual(len(sync.parse_pull(frames(5, None, {OTHER + ".json": big})).snapshots[OTHER + ".json"]),
                         256 * 1024)

    def test_split_lines(self):
        self.assertEqual(sync.split_lines(b""), ([], 0))
        self.assertEqual(sync.split_lines(b"a\nb\n"), ([b"a", b"b"], 0))
        self.assertEqual(sync.split_lines(b"a\nb"), ([b"a"], 1))
        self.assertEqual(sync.split_lines(b"a\n\nb\n"), ([b"a", b"", b"b"], 0))


class MergeTest(LedgerCase):
    def lines(self, *events):
        return [sync.to_wire(e).rstrip(b"\n") for e in events]

    def test_valid_known_and_the_automatic_key(self):
        run = ev(1, kind="run", seat_run="r1", actor="a1")
        same_key = ev(2, kind="run", seat_run="r1", actor="a1")
        result = sync.merge(self.conn, self.lines(run))
        self.assertEqual((result.valid, result.known), (1, 0))
        again = sync.merge(self.conn, self.lines(run))
        self.assertEqual((again.valid, again.known), (0, 1))
        keyed = sync.merge(self.conn, self.lines(same_key))
        self.assertEqual((keyed.valid, keyed.known), (0, 1))
        self.assertEqual(keyed.ids, {same_key["id"]})
        self.assertEqual([e["id"] for e in competence.read_events(self.conn)], [run["id"]])

    def test_counts_line_numbers_and_ids(self):
        good = self.lines(ev(1), ev(2), ev(3))
        pulled = [good[0], b"junk", good[1], enc(wire_obj(9, v=2)), b"[]", good[2], enc(wire_obj(8, zz=1)),
                  b"\xff", enc(wire_obj(7, kind="x"))]
        result = sync.merge(self.conn, pulled, partial=1)
        self.assertEqual((result.valid, result.known, result.invalid, result.newer, result.partial),
                         (3, 0, 4, 2, 1))
        self.assertEqual(result.invalid_lines, [2, 5, 8])  # the first three of four
        self.assertEqual(result.newer_lines, [4, 7])
        self.assertEqual(result.ids, {ev(n)["id"] for n in (1, 2, 3)})
        self.assertEqual(len(competence.read_events(self.conn)), 3)

    def test_a_forged_retire_merges(self):
        forged = ev(1, kind="retire", actor="a1", by="somebody", source=None, result=None, tier=None, stack="*")
        self.assertEqual(sync.merge(self.conn, self.lines(forged)).valid, 1)
        self.assertEqual(competence.read_events(self.conn)[0]["kind"], "retire")

    def test_foreign_actor_events_are_inserted(self):
        self.assertEqual(sync.merge(self.conn, self.lines(ev(1, actor="nobody-here"))).valid, 1)

    def test_invalid_newer_and_partial_never_change_the_ledger(self):
        before = self.rows(self.conn)
        result = sync.merge(self.conn, [b"junk", enc(wire_obj(1, v=2)), b"", b"\xff"], partial=1)
        self.assertEqual((result.valid, result.known, result.invalid, result.newer), (0, 0, 3, 1))
        self.assertEqual(self.rows(self.conn), before)

    def test_a_forced_error_mid_merge_leaves_the_ledger_unchanged(self):
        self.put(self.conn, ev(99))
        before = self.rows(self.conn)
        real, calls = competence.insert_event, []

        def boom(conn, event, ignore=True):
            if len(calls) == 2:
                raise RuntimeError("disk")
            calls.append(event["id"])
            return real(conn, event, ignore=ignore)
        with mock.patch.object(competence, "insert_event", boom):
            with self.assertRaises(RuntimeError):
                sync.merge(self.conn, self.lines(ev(1), ev(2), ev(3), ev(4)))
        self.assertEqual(calls, [ev(1)["id"], ev(2)["id"]])
        self.assertEqual(self.rows(self.conn), before)
        self.assertFalse(self.conn.in_transaction)

    def test_events_pass_through_with_every_field(self):
        event = ev(1, detail=json.dumps({"minutes": 2}), project_id="p", slice="s", phase="develop", seat="code-writer",
                   seat_run="r", subject_run="u")
        sync.merge(self.conn, self.lines(event))
        self.assertEqual(competence.read_events(self.conn), [event])


# ---------------------------------------------------------------------------------------------------------
# Task 4: sync run, skew, state, age line (AC4, AC6, AC7 state part)
# ---------------------------------------------------------------------------------------------------------

NOW = lambda: 5000.0  # noqa: E731


class SyncRunTest(LedgerCase):
    def setUp(self):
        super().setUp()
        self.fake = FakeHub()
        self.hub = self.fake.hub()
        self.b = self.ledger("b")

    def sync(self, conn=None, hub=None, now=NOW):
        return sync.sync_once(conn or self.conn, hub or self.hub, now)

    def hub_order(self):
        return [(json.loads(line)["at"], json.loads(line)["id"]) for line in self.fake.lines()]

    def test_a_fresh_hub_receives_every_event_in_at_id_order(self):
        events = [ev(5), ev(2), ev(9, at=1002.0), ev(1), ev(3, at=1002.0)]
        self.put(self.conn, *events)
        result = self.sync()
        self.assertEqual(result.pushed, 5)
        self.assertEqual(self.hub_order(), sorted((e["at"], e["id"]) for e in events))
        self.assertTrue(self.fake.events.endswith(b"\n"))

    def test_a_second_sync_pushes_nothing_and_a_later_event_alone(self):
        self.put(self.conn, ev(1), ev(2))
        self.sync()
        pushes = len(self.fake.pushes())
        result = self.sync()
        self.assertEqual((result.pushed, len(self.fake.pushes())), (0, pushes))
        self.put(self.conn, ev(3))
        result = self.sync()
        self.assertEqual(result.pushed, 1)
        self.assertEqual(self.fake.ids(), [ev(n)["id"] for n in (1, 2, 3)])

    def test_pulled_events_are_merged_not_resent_and_resent_when_the_hub_lost_them(self):
        self.put(self.conn, ev(1), ev(2))
        self.put(self.b, ev(3, machine=OTHER))
        self.sync()
        result = self.sync(self.b)
        self.assertEqual((result.merge.valid, result.pushed), (2, 1))
        self.assertEqual(sorted(self.fake.ids()), sorted(ev(n)["id"] for n in (1, 2, 3)))  # no duplicates
        self.sync()
        self.assertEqual(len(competence.read_events(self.conn)), 3)
        self.fake.events = None  # the hub is lost: any machine refills it, including events it pulled
        result = self.sync(self.b)
        self.assertEqual(result.pushed, 3)
        self.assertEqual(sorted(self.fake.ids()), sorted(ev(n)["id"] for n in (1, 2, 3)))

    def test_a_hub_file_without_a_trailing_newline_gets_one_first(self):
        self.fake.events = b'{"torn'
        self.put(self.conn, ev(1))
        self.sync()
        self.assertEqual(self.fake.events.split(b"\n")[0], b'{"torn')
        merged = sync.merge(self.b, sync.split_lines(self.fake.events)[0])
        self.assertEqual((merged.valid, merged.invalid), (1, 1))

    def test_a_partial_last_line_is_ignored_and_reported(self):
        self.put(self.b, ev(1))
        self.sync(self.b)
        self.fake.events += b'{"half'
        result = self.sync()
        self.assertEqual((result.merge.valid, result.merge.partial, result.lines), (1, 1, 2))

    def test_a_push_failure_keeps_the_merge_leaves_the_state_and_the_retry_adds_no_duplicates(self):
        self.put(self.b, ev(7, machine=OTHER))
        self.sync(self.b)
        self.put(self.conn, ev(1), ev(2))
        sync.write_state(self.conn, "vps:hub", 1.0, 0.0)
        state = read_bytes(os.path.join(self.home(self.conn), "sync-state"))
        self.fake.push_fail = ("exit", 255)
        with self.assertRaises(sync.TransportError):
            self.sync()
        self.assertIn(ev(7)["id"], [e["id"] for e in competence.read_events(self.conn)])  # merge kept
        self.assertEqual(read_bytes(os.path.join(self.home(self.conn), "sync-state")), state)
        self.assertEqual(self.fake.ids(), [ev(7)["id"]])  # nothing reached the hub
        self.fake.push_fail = None
        self.sync()
        self.assertEqual(sorted(self.fake.ids()), sorted(ev(n)["id"] for n in (1, 2, 7)))
        self.assertNotEqual(read_bytes(os.path.join(self.home(self.conn), "sync-state")), state)

    def test_a_push_broken_part_way_leaves_only_ignorable_leftovers(self):
        self.put(self.conn, ev(1), ev(2), ev(3))
        first = len(sync.to_wire(ev(1)))
        self.fake.push_break_after = first + 10  # line 1 whole, line 2 torn
        with self.assertRaises(sync.TransportError):
            self.sync()
        self.fake.push_break_after = None
        self.sync()
        fresh = self.ledger("fresh")
        merged = sync.merge(fresh, sync.split_lines(self.fake.events)[0])
        self.assertEqual(sorted(e["id"] for e in competence.read_events(fresh)),
                         sorted(ev(n)["id"] for n in (1, 2, 3)))
        self.assertEqual((merged.valid, merged.invalid), (3, 1))  # the torn fragment is one invalid line

    def test_pull_failures_leave_ledger_and_state_byte_equal(self):
        self.put(self.conn, ev(1))
        sync.write_state(self.conn, "vps:hub", 1.0, 0.0)
        state_file = os.path.join(self.home(self.conn), "sync-state")
        state, rows = read_bytes(state_file), self.rows(self.conn)
        self.fake.events = b"".join(sync.to_wire(ev(n)) for n in (5, 6))
        for fail in (("exit", 255), ("exit", 1), ("timeout",), ("missing",)):
            with self.subTest(fail=fail):
                self.fake.pull_fail = fail
                with self.assertRaises(sync.TransportError):
                    self.sync()
                self.assertEqual((self.rows(self.conn), read_bytes(state_file)), (rows, state))
        self.fake.pull_fail = None
        for bad in (b"junk", frames(5, b"ab")[:-1], b"anjir-hub-clock 5\nanjir-hub-file events.jsonl 99999999999\n"):
            with self.subTest(bad=bad[:20]):
                with mock.patch.object(sync.Hub, "pull", return_value=bad):
                    with self.assertRaises(sync.TransportError):
                        self.sync()
                self.assertEqual((self.rows(self.conn), read_bytes(state_file)), (rows, state))
        self.assertEqual(len(self.fake.pushes()), 0)

    def test_a_merge_error_leaves_ledger_and_state_alone_and_pushes_nothing(self):
        self.put(self.conn, ev(1))
        self.fake.events = sync.to_wire(ev(5))
        rows = self.rows(self.conn)
        with mock.patch.object(competence, "insert_event", side_effect=RuntimeError("disk")):
            with self.assertRaises(RuntimeError):
                self.sync()
        self.assertEqual(self.rows(self.conn), rows)
        self.assertNotIn("sync-state", os.listdir(self.home(self.conn)))
        self.assertEqual(self.fake.pushes(), [])

    def test_skew_is_the_hub_clock_minus_the_midpoint(self):
        for skew, warned in ((59, False), (60, False), (61, True), (-61, True), (-59, False), (0, False)):
            with self.subTest(skew=skew):
                self.fake.clock = 1002 + skew  # t0 1000, t1 1004: midpoint 1002
                result = self.sync(now=fixed_clock(1000.0, 1004.0, 1004.0))
                self.assertEqual(result.skew, skew)
                self.assertEqual(result.warning is not None, warned)
                if warned:
                    self.assertIn(f"{skew:+d} s", result.warning)
                self.assertEqual(sync.read_state(self.conn)["skew"], skew)

    def test_a_skewed_sync_completes_and_rewrites_no_at(self):
        a, b = ev(1, kind="declare", machine=MACHINE, at=2000.0), ev(2, kind="declare", machine=OTHER, at=2000.0)
        self.put(self.conn, a, b)
        before = [(e["id"], e["at"]) for e in competence.read_events(self.conn)]
        self.fake.clock = 1002 + 61
        result = self.sync(now=fixed_clock(1000.0, 1004.0, 1004.0))
        self.assertIsNotNone(result.warning)
        self.assertEqual([(e["id"], e["at"]) for e in competence.read_events(self.conn)], before)
        self.assertEqual(before, sorted(before, key=lambda pair: (pair[1], pair[0])))  # (at, id) order unchanged
        self.assertEqual(self.hub_order(), [(2000.0, a["id"]), (2000.0, b["id"])])

    def test_the_state_records_hub_epoch_and_skew_and_is_written_after_success(self):
        self.put(self.conn, ev(1))
        self.sync(now=fixed_clock(1000.0, 1000.0, 1234.0))
        state = sync.read_state(self.conn)
        self.assertEqual(state, {"at": 1234.0, "hub": "vps:hub", "skew": 4000.0})
        path = os.path.join(self.home(self.conn), "sync-state")
        self.assertEqual(mode(path), 0o600)
        self.assertEqual([n for n in os.listdir(self.home(self.conn)) if n.endswith(".tmp")], [])

    def test_state_is_replaced_atomically_and_a_failed_write_keeps_the_old_file(self):
        sync.write_state(self.conn, "vps:hub", 1.0, 0.0)
        path = os.path.join(self.home(self.conn), "sync-state")
        old = read_bytes(path)
        with mock.patch.object(os, "replace", side_effect=OSError("full")):
            with self.assertRaises(OSError):
                sync.write_state(self.conn, "vps:hub", 2.0, 0.0)
        self.assertEqual(read_bytes(path), old)
        self.assertEqual([n for n in os.listdir(self.home(self.conn)) if n.endswith(".tmp")], [])
        sync.write_state(self.conn, "vps:hub", 3.0, 0.5)
        self.assertEqual(sync.read_state(self.conn)["at"], 3.0)

    def test_a_missing_or_corrupt_state_reads_as_never_synced(self):
        self.assertIsNone(sync.read_state(self.conn))
        path = os.path.join(self.home(self.conn), "sync-state")
        for text in ("", "not json", "[]", "{}", '{"at":1,"hub":"h:x"}', '{"at":"x","hub":"h:x","skew":0}',
                     '{"at":1,"hub":5,"skew":0}', '{"at":NaN,"hub":"h:x","skew":0}',
                     '{"at":1,"hub":"h:x","skew":0,"more":1}', '{"at":true,"hub":"h:x","skew":0}'):
            with self.subTest(text=text):
                with open(path, "w") as handle:
                    handle.write(text)
                self.assertIsNone(sync.read_state(self.conn))
        with open(path, "wb") as handle:
            handle.write(b"\xff\xfe")
        self.assertIsNone(sync.read_state(self.conn))

    def test_the_three_age_lines_and_the_skew_suffix(self):
        spec, state = "vps:hub", {"hub": "vps:hub", "at": 1000.0, "skew": 0.0}
        self.assertEqual(sync.age_line(None, None, 5000), "events: local only (no hub)")
        self.assertEqual(sync.age_line(None, state, 5000), "events: local only (no hub)")
        self.assertEqual(sync.age_line(spec, None, 5000), "events: never synced with vps:hub")
        self.assertEqual(sync.age_line(spec, dict(state, hub="other:x"), 5000), "events: never synced with vps:hub")
        for now, text in ((1030, "30 s"), (1060, "1 min"), (1000 + 3599, "59 min"), (1000 + 3600, "1 h"),
                          (1000 + 86399, "23 h"), (1000 + 86400, "1 d"), (1000 + 3 * 86400, "3 d"), (900, "0 s")):
            self.assertEqual(sync.age_line(spec, state, now), f"events: synced {text} ago with vps:hub")
        self.assertEqual(sync.age_line(spec, dict(state, skew=60.0), 1030), "events: synced 30 s ago with vps:hub")
        self.assertEqual(sync.age_line(spec, dict(state, skew=75.4), 1030),
                         "events: synced 30 s ago with vps:hub (hub clock skew +75 s)")
        self.assertEqual(sync.age_line(spec, dict(state, skew=-61.0), 1030),
                         "events: synced 30 s ago with vps:hub (hub clock skew -61 s)")

    def test_status_data_is_read_only_and_opens_no_transport(self):
        self.put(self.conn, ev(1, machine=MACHINE), ev(2, machine=MACHINE), ev(3, machine=OTHER))
        sync.write_spec(self.conn, "vps:hub")
        sync.write_state(self.conn, "vps:hub", 10.0, 2.0)
        path = os.path.join(self.tmp.name, "state.db")
        self.conn.execute("PRAGMA wal_checkpoint(TRUNCATE)")
        files = {name: digest(os.path.join(self.tmp.name, name)) for name in os.listdir(self.tmp.name)
                 if os.path.isfile(os.path.join(self.tmp.name, name))}
        readonly = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
        self.addCleanup(readonly.close)
        with mock.patch.object(subprocess, "run", side_effect=AssertionError("network")), \
                mock.patch.object(sync, "default_run", side_effect=AssertionError("network")):
            data = sync.status_data(readonly)
        self.assertEqual(data, {"spec": "vps:hub", "state": {"at": 10.0, "hub": "vps:hub", "skew": 2.0},
                                "events": 3, "machines": {MACHINE: 2, OTHER: 1}})
        files_after = {name: digest(os.path.join(self.tmp.name, name)) for name in files}
        self.assertEqual(files_after, files)

    def test_status_data_without_hub_state_or_table(self):
        data = sync.status_data(self.conn)
        self.assertEqual(data, {"spec": None, "state": None, "events": 0, "machines": {}})
        bare = sqlite3.connect(os.path.join(self.tmp.name, "bare.db"))
        self.addCleanup(bare.close)
        self.assertEqual(sync.status_data(bare)["events"], 0)

    def test_unsendable_events_are_counted_and_do_not_stop_the_sync(self):
        self.put(self.conn, ev(1), ev(2, detail=json.dumps({"x": "y" * 9000})))
        result = self.sync()
        self.assertEqual((result.pushed, result.unsendable), (1, 1))
        self.assertEqual(self.fake.ids(), [ev(1)["id"]])

    def test_nothing_to_send_means_no_push_call(self):
        result = self.sync()
        self.assertEqual((result.pushed, len(self.fake.pushes()), len(self.fake.pulls())), (0, 0, 1))
        self.assertEqual(sync.read_state(self.conn)["hub"], "vps:hub")

    def test_every_call_uses_the_stated_ssh_vector(self):
        self.put(self.conn, ev(1))
        self.sync()
        for argv, _ in self.fake.calls:
            self.assertEqual(argv[:6], ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "--"])
            self.assertEqual((argv[6], len(argv)), ("vps", 8))


class SyncThroughTheRealShellTest(LedgerCase):
    """Two ledgers synced through the real command text (see LocalShell)."""

    def test_two_ledgers_converge_through_shell_scripts(self):
        shell = LocalShell(self)
        hub = sync.Hub("vps:.hub", run=shell.run)
        other = self.ledger("other")
        self.put(self.conn, ev(1), ev(3))
        self.put(other, ev(2, machine=OTHER), ev(4, machine=OTHER))
        for conn in (self.conn, other, self.conn, other):
            sync.sync_once(conn, hub, NOW)
        ids = lambda c: [e["id"] for e in competence.read_events(c)]  # noqa: E731
        self.assertEqual(ids(self.conn), ids(other))
        self.assertEqual(len(ids(self.conn)), 4)
        text = read_bytes(shell.path(".hub", "events.jsonl")).decode()
        self.assertEqual(len(text.splitlines()), 4)
        self.assertTrue(text.endswith("\n"))
        self.assertEqual(mode(shell.path(".hub", "events.jsonl")), 0o600)
        self.assertEqual(sorted(json.loads(line)["id"] for line in text.splitlines()), sorted(ids(other)))
        for argv in shell.argvs:
            self.assertEqual(argv[:6], ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "--"])


# ---------------------------------------------------------------------------------------------------------
# Task 5: the `anjir sync` commands (AC1 CLI part, AC5)
# ---------------------------------------------------------------------------------------------------------

def config_fingerprint(path):
    """Everything in a config store that a sync must not change: the file bytes, `user_version` and every row of
    every table."""
    conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
    try:
        tables = [r[0] for r in conn.execute("SELECT name FROM sqlite_master WHERE type='table' ORDER BY name")]
        rows = {t: [tuple(r) for r in conn.execute(f'SELECT * FROM "{t}" ORDER BY 1, 2')] for t in tables}
        return digest(path), conn.execute("PRAGMA user_version").fetchone()[0], rows
    finally:
        conn.close()


CLI_NOW = 100000


def sibling_config(conn_path):
    return os.path.join(os.path.dirname(conn_path), "config.db")


class CliCase(ConfigCase):
    """`anjir sync ...` through the real parser and handler, with the transport seam (`sync.default_run`) bound
    to a fake hub. The ledger is `self.db`; its config store sits beside it."""

    def setUp(self):
        super().setUp()
        self.fake = FakeHub(clock=CLI_NOW)  # the hub agrees with this machine's fixed clock
        transport = mock.patch.object(sync, "default_run", self.fake.run)
        clock = mock.patch.object(sync_cli, "CLOCK", lambda: CLI_NOW)
        for patch in (transport, clock):
            patch.start()
            self.addCleanup(patch.stop)
        self.home = os.path.dirname(self.db)

    def cli(self, *argv, terminal=True, env=None):
        out, err = io.StringIO(), io.StringIO()
        environ = {"CODEX_THREAD_ID": "", "CLAUDE_CODE_SESSION_ID": "", "PI_SESSION_ID": ""}
        environ.update(env or {})
        with mock.patch.object(protocol, "by_user_allowed", return_value=terminal), \
                mock.patch.dict(os.environ, environ), redirect_stdout(out), redirect_stderr(err):
            code = cli_main.main(["sync", *argv])
        return code, out.getvalue(), err.getvalue()

    def spec_file(self):
        return os.path.join(self.home, "sync-hub")

    def state_file(self):
        return os.path.join(self.home, "sync-state")

    def set_hub(self):
        self.assertEqual(self.cli("hub", "vps:hub")[0], 0)

    def register(self, name, harness, native, seat=None, project="p"):
        adapters = {"claude": support.Fake(), "codex": support.Fake()}
        anjir.upsert_session(self.conn, name, harness, native, None, "/w", None, "t", adapters=adapters)
        self.conn.execute("UPDATE sessions SET project_id=? WHERE name=?", (project, name))
        if seat:
            with anjir.tx(self.conn):
                occupancy.occupy(self.conn, anjir.get_session(self.conn, name), seat, None, "register")


class HubCommandTest(CliCase):
    def test_set_print_and_clear(self):
        self.assertEqual(self.cli("hub"), (0, "no hub\n", ""))
        self.assertEqual(self.cli("hub", "vps-dev:.anjir-hub-test"), (0, "hub set: vps-dev:.anjir-hub-test\n", ""))
        self.assertEqual(read_bytes(self.spec_file()), b"vps-dev:.anjir-hub-test")
        self.assertEqual(mode(self.spec_file()), 0o600)
        self.assertEqual(self.cli("hub"), (0, "vps-dev:.anjir-hub-test\n", ""))
        self.assertEqual(self.cli("hub", "--clear"), (0, "hub cleared\n", ""))
        self.assertFalse(os.path.exists(self.spec_file()))
        self.assertEqual(self.cli("hub", "--clear"), (0, "no hub was set\n", ""))

    def test_clear_removes_the_state_and_a_changed_spec_removes_it_too(self):
        self.set_hub()
        sync.write_state(self.conn, "vps:hub", 1.0, 0.0)
        self.assertEqual(self.cli("hub", "vps:hub")[0], 0)  # the same spec keeps the state
        self.assertTrue(os.path.exists(self.state_file()))
        self.assertEqual(self.cli("hub", "other:hub")[0], 0)
        self.assertFalse(os.path.exists(self.state_file()))
        sync.write_state(self.conn, "other:hub", 1.0, 0.0)
        self.assertEqual(self.cli("hub", "--clear")[0], 0)
        self.assertEqual([n for n in ("sync-hub", "sync-state") if os.path.exists(os.path.join(self.home, n))], [])

    def test_a_harness_caller_cannot_set_or_clear_and_writes_nothing(self):
        self.set_hub()
        before = read_bytes(self.spec_file())
        for argv in (("hub", "other:hub"), ("hub", "--clear")):
            with self.subTest(argv=argv):
                code, out, err = self.cli(*argv, terminal=False)
                self.assertEqual((code, out), (2, ""))
                self.assertIn("terminal", err)
                self.assertEqual(read_bytes(self.spec_file()), before)
        code, out, _ = self.cli("hub", terminal=False)  # printing is a read
        self.assertEqual((code, out), (0, "vps:hub\n"))

    def test_invalid_specs_exit_2_and_write_nothing(self):
        for spec in ("-h:x", "h:-x", "h:/x", "h:a/../b", "h:a b", "h:a'b", "h:a;b", "h:a$b", "h:a`b`", "h:a\nb",
                     ":x", "h:", "hx", "-oProxyCommand=x:y", "x:-oProxyCommand=y"):
            with self.subTest(spec=spec):
                code, out, err = self.cli("hub", spec)
                self.assertEqual((code, out), (2, ""))
                self.assertTrue(err)
                self.assertFalse(os.path.exists(self.spec_file()))
        self.assertEqual(self.cli("hub", "h:x", "--clear")[0], 2)
        self.assertEqual(self.cli("hub", "a:b", "c:d")[0], 2)
        self.assertFalse(os.path.exists(self.spec_file()))


class SyncCommandTest(CliCase):
    def test_no_hub_exits_2_and_does_no_network_call(self):
        code, out, err = self.cli()
        self.assertEqual((code, out), (2, ""))
        self.assertIn("no hub is set", err)
        self.assertIn("nothing else is affected", err)
        self.assertEqual(self.fake.calls, [])
        self.assertFalse(os.path.exists(self.state_file()))

    def test_no_hub_on_a_fresh_home_creates_nothing(self):
        fresh = os.path.join(self.tmp.name, "fresh-home")
        with mock.patch.dict(os.environ, {"ANJIR_DB": os.path.join(fresh, "state.db")}):
            code, out, err = self.cli()
        self.assertEqual((code, out), (2, ""))
        self.assertIn("no hub is set", err)
        self.assertFalse(os.path.exists(fresh))
        self.assertEqual(self.fake.calls, [])

    def test_a_state_write_failure_after_the_push_exits_1_and_keeps_the_merge(self):
        self.set_hub()
        self.put(self.conn, ev(1))
        self.fake.events = sync.to_wire(ev(5, machine=OTHER))
        with mock.patch.object(sync, "write_state", side_effect=OSError(13, "Permission denied")):
            code, out, err = self.cli()
        self.assertEqual((code, out), (1, ""))
        self.assertIn("sync-state could not be written", err)
        self.assertIn("Permission denied", err)
        self.assertEqual(self.fake.events.count(ev(1)["id"].encode()), 1)  # pushed
        conn = db.connect(self.db)
        try:
            ids = {row[0] for row in conn.execute("SELECT id FROM competence_events")}
        finally:
            conn.close()
        self.assertIn(ev(5, machine=OTHER)["id"], ids)  # merged and kept
        self.assertFalse(os.path.exists(self.state_file()))

    def test_an_unreadable_machine_id_degrades_to_local_only_not_a_traceback(self):
        broken = mock.patch.object(competence, "machine_path", side_effect=competence.MachineIdError("no id"))
        with broken:
            self.assertIsNone(sync.read_spec(self.conn))
            self.assertIsNone(sync.read_state(self.conn))
            data = sync.status_data(self.conn)
        self.assertEqual((data["spec"], data["state"]), (None, None))
        with broken:
            code, out, err = self.cli("status")
        self.assertEqual((code, err), (0, ""))
        self.assertIn("hub: no hub", out)
        with broken:
            self.assertEqual(competence_cli._sync_line(self.conn), "events: local only (no hub)")  # fit and show
            with redirect_stdout(io.StringIO()) as shown, redirect_stderr(io.StringIO()) as shown_err:
                shown_code = cli_main.main(["competence", "show"])
        self.assertEqual((shown_code, shown_err.getvalue()), (0, ""))
        self.assertIn("events: local only (no hub)", shown.getvalue())

    def test_usage_errors_exit_2(self):
        self.set_hub()
        for argv in (("nope",), ("--help",), ("status", "x"), ("seats-export", "only-one")):
            with self.subTest(argv=argv):
                code, out, err = self.cli(*argv)
                self.assertEqual((code, out), (2, ""))
                self.assertTrue(err.startswith("anjir sync:"))
        self.assertEqual(self.fake.calls, [])

    def test_the_report_has_the_stated_fields(self):
        self.set_hub()
        self.put(self.conn, ev(1), ev(2))
        self.fake.events = sync.to_wire(ev(5, machine=OTHER)) + b"garbage\n" + sync.to_wire(ev(1))
        code, out, err = self.cli()
        self.assertEqual((code, err), (0, ""))
        lines = out.splitlines()
        self.assertEqual(len(lines), 1)
        self.assertEqual(lines[0], "sync: hub vps:hub; read 3 lines; added 1, known 1; "
                                   "invalid 1 (lines 2), newer 0, partial 0; pushed 1; skew +0 s")
        self.assertEqual(self.fake.events.count(ev(2)["id"].encode()), 1)  # pushed once
        self.assertEqual(self.fake.events.count(ev(1)["id"].encode()), 1)  # the hub already had it: not re-sent
        self.assertTrue(os.path.exists(self.state_file()))

    def test_skipped_lines_still_exit_0_and_a_skewed_hub_prints_the_warning(self):
        self.set_hub()
        self.fake.events = b"junk\n" + sync.to_wire(ev(7, machine=OTHER))[:-1]
        self.fake.clock = 1  # 1970: far from this machine
        code, out, err = self.cli()
        self.assertEqual((code, err), (0, ""))
        lines = out.splitlines()
        self.assertIn("invalid 1 (lines 1)", lines[0])
        self.assertIn("partial 1", lines[0])
        self.assertRegex(lines[0], r"skew -99999 s$")
        self.assertTrue(lines[1].startswith("warning: the hub clock differs"))

    def test_a_transport_failure_exits_1_with_the_cause(self):
        self.set_hub()
        for fail, cause in ((("exit", 255), "exited 255"), (("timeout",), "timed out"), (("missing",), "ssh is not available")):
            with self.subTest(fail=fail):
                self.fake.pull_fail = fail
                code, out, err = self.cli()
                self.assertEqual((code, out), (1, ""))
                self.assertIn(cause, err)
        self.assertFalse(os.path.exists(self.state_file()))
        self.fake.pull_fail = None
        self.fake.push_fail = ("exit", 255)
        self.put(self.conn, ev(1))
        self.assertEqual(self.cli()[0], 1)

    def test_the_caller_table(self):
        self.set_hub()
        self.register("pm", "claude", "sid-pm", seat="project-manager")
        self.register("advisor", "claude", "sid-adv", seat="senior-advisor")
        self.register("loose", "claude", "sid-loose")
        self.register("pm-codex", "codex", "t-pm", seat="project-manager", project="q")
        self.fake.events = sync.to_wire(ev(3, machine=OTHER))
        allowed = (dict(terminal=True), dict(terminal=False, env={"CLAUDE_CODE_SESSION_ID": "sid-pm"}),
                   dict(terminal=False, env={"CODEX_THREAD_ID": "t-pm"}))
        refused = (dict(terminal=False), dict(terminal=False, env={"CLAUDE_CODE_SESSION_ID": "sid-adv"}),
                   dict(terminal=False, env={"CLAUDE_CODE_SESSION_ID": "sid-loose"}),
                   dict(terminal=False, env={"CLAUDE_CODE_SESSION_ID": "unregistered"}),
                   dict(terminal=False, env={"PI_SESSION_ID": "unregistered"}))
        for caller in allowed:
            with self.subTest(allowed=caller):
                self.assertEqual(self.cli(**caller)[0], 0)
        calls = len(self.fake.calls)
        for caller in refused:
            for argv in ((), ("seats-export", OTHER[:8], os.path.join(self.tmp.name, "out"))):
                with self.subTest(refused=caller, argv=argv):
                    code, out, err = self.cli(*argv, **caller)
                    self.assertEqual((code, out), (2, ""))
                    self.assertIn("project-manager", err)
        self.assertEqual(len(self.fake.calls), calls)  # no network call from any refused caller
        self.assertFalse(os.path.exists(os.path.join(self.tmp.name, "out")))

    def test_other_commands_are_unchanged(self):
        out = io.StringIO()
        with mock.patch.dict(os.environ, {"CODEX_THREAD_ID": "", "CLAUDE_CODE_SESSION_ID": "", "PI_SESSION_ID": ""}), \
                redirect_stdout(out):
            self.assertEqual(cli_main.main(["config", "show", "--json"]), 0)
        self.assertIn('"hash"', out.getvalue())
        self.assertEqual(self.fake.calls, [])


class StatusCommandTest(CliCase):
    def test_status_fields_with_and_without_a_hub(self):
        code, out, _ = self.cli("status")
        self.assertEqual(out.splitlines(), ["hub: no hub", "last sync: never", "events: 0 from 0 machines"])
        self.set_hub()
        self.put(self.conn, ev(1), ev(2), ev(3, machine=OTHER))
        self.assertEqual(self.cli("status")[1].splitlines()[:3],
                         ["hub: vps:hub", "last sync: never", "events: 3 from 2 machines"])
        self.assertEqual(self.cli("status")[1].splitlines()[3:],
                         [f"machine {OTHER}: 1 events", f"machine {'c' * 32}: 2 events"])
        sync.write_state(self.conn, "vps:hub", CLI_NOW - 3 * 3600, 90.0)
        text = self.cli("status")[1]
        self.assertIn("last sync: 3 h ago, hub clock skew +90 s", text)
        sync.write_state(self.conn, "other:hub", CLI_NOW, 0.0)  # a state of another hub is not this hub's
        self.assertIn("last sync: never", self.cli("status")[1])
        self.assertEqual(self.fake.calls, [])

    def test_status_on_a_read_only_ledger_writes_nothing_and_opens_no_transport(self):
        self.set_hub()
        self.put(self.conn, ev(1))
        sync.write_state(self.conn, "vps:hub", CLI_NOW - 60, 0.0)
        real = db.connect

        def read_only(*args, **kwargs):
            if not kwargs.get("readonly"):
                raise sqlite3.OperationalError("attempt to write a readonly database")
            return real(*args, **kwargs)

        def listing():  # SQLite's own -shm/-wal sidecars of a read-only open are not files of this command
            return sorted(n for n in os.listdir(self.home) if not n.endswith(("-shm", "-wal")))

        before_listing = listing()
        files = {n: read_bytes(os.path.join(self.home, n)) for n in ("sync-hub", "sync-state")}
        rows = self.rows(self.conn)
        with mock.patch.object(db, "connect", side_effect=read_only):
            code, out, err = self.cli("status", terminal=False)
        self.assertEqual((code, err), (0, ""))
        self.assertIn("events: 1 from 1 machines", out)
        self.assertEqual(listing(), before_listing)
        self.assertEqual({n: read_bytes(os.path.join(self.home, n)) for n in files}, files)
        self.assertEqual(self.rows(self.conn), rows)
        self.assertEqual(self.fake.calls, [])


# ---------------------------------------------------------------------------------------------------------
# Task 6: seat differences and seats-export (AC10, hub part)
# ---------------------------------------------------------------------------------------------------------

def snapshot_of(machine, seats=(), actors=(), at=1.0):
    return {"v": 1, "at": at, "machine": machine, "seats": list(seats), "actors": list(actors)}


def snapshot_file(machine, **kwargs):
    return sync.snapshot_bytes(snapshot_of(machine, **kwargs))


class SeatSyncTest(CliCase):
    def setUp(self):
        super().setUp()
        self.machine = competence.machine_id(self.conn)
        self.name = self.machine + ".json"
        self.hub = self.fake.hub()

    def sync(self, now=NOW):
        return sync.sync_once(self.conn, self.hub, now)

    def mine(self, *records):
        self.apply(self.conn, list(records))

    def test_first_sync_writes_the_snapshot_a_second_writes_nothing_a_change_replaces_it(self):
        self.mine(seat_rec("crew", ["mine"]), actor_rec("mine"))
        first = self.sync()
        self.assertTrue(first.snapshot_sent)
        held = sync.read_snapshot(self.name, self.fake.snapshots[self.name])
        self.assertEqual((held["machine"], held["at"], [r["id"] for r in held["seats"]]), (self.machine, 5000.0, ["crew"]))
        self.assertEqual(len(self.fake.pushes()), 1)  # no event to send: the snapshot alone made the push
        second = self.sync(now=lambda: 9000.0)
        self.assertFalse(second.snapshot_sent)
        self.assertEqual(len(self.fake.pushes()), 1)
        self.assertEqual(sync.read_snapshot(self.name, self.fake.snapshots[self.name])["at"], 5000.0)  # `at` alone is no change
        self.mine(actor_rec("extra", name="Extra"))
        third = self.sync(now=lambda: 9500.0)
        self.assertTrue(third.snapshot_sent)
        replaced = sync.read_snapshot(self.name, self.fake.snapshots[self.name])
        self.assertEqual((sorted(r["id"] for r in replaced["actors"]), replaced["at"]), (["extra", "mine"], 9500.0))
        self.assertEqual(set(self.fake.snapshots), {self.name})  # it never writes another machine's file

    def test_events_and_a_snapshot_travel_in_one_push(self):
        self.mine(actor_rec("mine"))
        self.put(self.conn, ev(1))
        result = self.sync()
        self.assertEqual((result.pushed, result.snapshot_sent, len(self.fake.pushes())), (1, True, 1))
        self.assertEqual(self.fake.ids(), [ev(1)["id"]])

    def test_a_machine_with_no_seat_or_actor_record_sends_no_snapshot(self):
        self.mine(setting_rec())  # a setting is no seat or actor record
        result = self.sync()
        self.assertEqual((result.snapshot_sent, self.fake.snapshots, self.fake.calls[1:]), (False, {}, []))

    def test_a_damaged_own_file_is_replaced_and_a_newer_one_is_left_alone(self):
        self.mine(actor_rec("mine"))
        self.fake.snapshots[self.name] = b"not json"
        self.assertTrue(self.sync().snapshot_sent)
        self.assertEqual(sync.check_snapshot(self.name, self.fake.snapshots[self.name]), (sync.VALID, None))
        newer = json.dumps({**snapshot_of(self.machine), "v": 2}).encode()
        self.fake.snapshots[self.name] = newer
        self.assertFalse(self.sync().snapshot_sent)
        self.assertEqual(self.fake.snapshots[self.name], newer)

    def test_a_snapshot_over_256_kib_is_not_sent_and_does_not_stop_the_sync(self):
        self.mine(actor_rec("big", persona="x" * 100_000), actor_rec("big2", name="B2", persona="y" * 100_000),
                  actor_rec("big3", name="B3", persona="z" * 100_000))
        result = self.sync()
        self.assertFalse(result.snapshot_sent)
        self.assertTrue(any("not sent" in note for note in result.notes))
        self.assertTrue(os.path.exists(self.state_file()))

    def test_an_unreadable_configuration_skips_the_snapshot_only(self):
        self.put(self.conn, ev(1))
        with mock.patch.object(config_store, "read", side_effect=AnjirError("config.db: gone", 2)):
            result = self.sync()
        self.assertEqual((result.pushed, result.snapshot_sent, result.seat_lines), (1, False, []))
        self.assertEqual(result.notes, ["seat snapshot skipped: config.db: gone"])

    def test_a_foreign_snapshot_is_compared_and_nothing_is_applied(self):
        self.mine(seat_rec("crew", ["mine"], position="Mine"), actor_rec("mine"))
        there = seat_rec("crew", ["mine"], position="Theirs")
        self.fake.snapshots[OTHER + ".json"] = snapshot_file(OTHER, seats=[there, seat_rec("extra")],
                                                             actors=[actor_rec("mine"), actor_rec("only-there")])
        before = config_fingerprint(sibling_config(self.db))
        result = self.sync()
        self.assertEqual(result.snapshots, 1)
        self.assertEqual(result.seat_lines, [
            'seat crew position: machine bbbbbbbb "Theirs" here "Mine"',
            "seat extra *: machine bbbbbbbb present, here absent",
            "actor only-there *: machine bbbbbbbb present, here absent"])
        self.assertEqual(config_fingerprint(sibling_config(self.db)), before)

    def test_invalid_and_newer_snapshots_are_reported_and_used_for_nothing(self):
        self.mine(actor_rec("mine"))
        good = snapshot_of(OTHER, actors=[actor_rec("their")])
        mismatch = dict(good, machine="d" * 32)
        unknown_field = snapshot_of("e" * 32, seats=[seat_rec("crew", bogus=1)])
        sixth = dict(good, extra=1)
        v2 = dict(good, v=2)
        self.fake.snapshots.update({
            OTHER + ".json": sync.snapshot_bytes(good), "notahex.json": sync.snapshot_bytes(good),
            "f" * 32 + ".json": sync.snapshot_bytes(mismatch), "e" * 32 + ".json": sync.snapshot_bytes(unknown_field),
            "9" * 32 + ".json": sync.snapshot_bytes(dict(sixth, machine="9" * 32)),
            "8" * 32 + ".json": sync.snapshot_bytes(dict(v2, machine="8" * 32))})
        result = self.sync()
        self.assertEqual((result.snapshots, result.snapshot_invalid_count, result.snapshot_newer_count), (1, 3, 2))
        self.assertEqual(result.snapshot_invalid, sorted(["notahex.json", "f" * 32 + ".json", "e" * 32 + ".json"])[:3])
        self.assertEqual(result.snapshot_newer, ["8" * 32 + ".json", "9" * 32 + ".json"])
        self.assertEqual(result.seat_lines, ["actor mine *: machine bbbbbbbb absent, here present",
                                             "actor their *: machine bbbbbbbb present, here absent"])
        lines = sync_cli.report_lines(result)
        self.assertIn("seat snapshots invalid 3 (", lines[0])
        self.assertIn("newer 2 (", lines[0])

    def test_the_report_shortens_values_and_stops_at_40_lines(self):
        local = [actor_rec("mine", persona="a" * 200, name="N")]
        long_lines = sync.seat_differences(local, {OTHER: snapshot_of(OTHER, actors=[actor_rec("mine", persona="b" * 200, name="M")])})
        self.assertEqual(len(long_lines), 2)  # name and persona differ, model is equal
        persona = next(line for line in long_lines if line.startswith("actor mine persona:"))
        theirs, here = persona.split(": machine bbbbbbbb ")[1].split(" here ")
        self.assertEqual((len(theirs), len(here)), (60, 60))
        self.assertTrue(theirs.endswith("...") and here.endswith("..."))
        many = [actor_rec(f"a{n:02d}", name=f"A{n}") for n in range(50)]
        capped = sync.seat_differences([], {OTHER: snapshot_of(OTHER, actors=many)})
        self.assertEqual((len(capped), capped[-1]), (41, "+10 more"))
        self.assertEqual(sync.seat_differences(local, {OTHER: snapshot_of(OTHER, actors=local)}), [])
        # control and non-ASCII characters from a hub value reach the report only as JSON escapes
        evil = sync.seat_differences([actor_rec("mine")], {OTHER: snapshot_of(OTHER, actors=[actor_rec("mine", persona="\x1b[31m\u202e")])})
        self.assertTrue(all(line.isascii() and "\x1b" not in line for line in evil))

    def test_the_comparison_writes_no_file_under_the_ledger_directory(self):
        self.mine(actor_rec("mine"))
        self.fake.snapshots[OTHER + ".json"] = snapshot_file(OTHER, actors=[actor_rec("theirs")])
        self.sync()
        listing = sorted(os.listdir(self.home))
        sizes = {n: os.path.getsize(os.path.join(self.home, n)) for n in listing if n.startswith("sync-") or n == "machine-id"}
        self.sync()
        self.sync(now=lambda: 6000.0)
        self.assertEqual(sorted(os.listdir(self.home)), listing)
        self.assertEqual({n: os.path.getsize(os.path.join(self.home, n)) for n in sizes}, sizes)
        self.assertEqual([n for n in os.listdir(self.home) if "seat" in n or n.endswith(".json")], [])

    def test_sync_changes_nothing_in_the_configuration_store(self):
        self.mine(seat_rec("crew", ["mine"]), actor_rec("mine"), setting_rec())
        self.fake.snapshots[OTHER + ".json"] = snapshot_file(OTHER, actors=[actor_rec("theirs")])
        before = config_fingerprint(sibling_config(self.db))
        self.put(self.conn, ev(1))
        self.sync()
        self.sync()
        self.assertEqual(config_fingerprint(sibling_config(self.db)), before)
        self.set_hub()
        self.assertEqual(self.cli()[0], 0)
        self.assertEqual(config_fingerprint(sibling_config(self.db)), before)

    def test_the_cli_prints_the_seat_differences_after_the_report_line(self):
        self.set_hub()
        self.mine(actor_rec("mine"))
        self.fake.snapshots[OTHER + ".json"] = snapshot_file(OTHER, actors=[actor_rec("theirs")])
        code, out, err = self.cli()
        self.assertEqual((code, err), (0, ""))
        lines = out.splitlines()
        self.assertTrue(lines[0].startswith("sync: hub vps:hub;"))
        self.assertIn("seat snapshot sent", lines[0])
        self.assertEqual(lines[1:], ["actor mine *: machine bbbbbbbb absent, here present",
                                     "actor theirs *: machine bbbbbbbb present, here absent"])


class SnapshotRenameTest(LedgerCase):
    """The real push command text: a snapshot is replaced by rename, so a concurrent reader sees the old file or
    the new one, never half of one."""

    def test_a_reader_never_sees_a_torn_snapshot(self):
        shell = LocalShell(self)
        hub = sync.Hub("vps:.hub", run=shell.run)
        name = OTHER + ".json"
        old, new = snapshot_file(OTHER, actors=[actor_rec("a", persona="o" * 20000)]), \
            snapshot_file(OTHER, actors=[actor_rec("a", persona="n" * 20000)])
        hub.push(sync.push_payload(b"", name, old))
        target = shell.path(".hub", "seats", name)
        stop, seen = threading.Event(), set()

        def reader():
            while not stop.is_set():
                try:
                    seen.add(read_bytes(target))
                except FileNotFoundError:
                    seen.add(None)

        thread = threading.Thread(target=reader)
        thread.start()
        try:
            for index in range(25):
                hub.push(sync.push_payload(b"", name, new if index % 2 == 0 else old))
        finally:
            stop.set()
            thread.join()
        self.assertTrue(seen <= {old, new}, "a reader saw a torn or missing snapshot")
        self.assertEqual(os.listdir(shell.path(".hub", "seats")), [name])  # no temporary name left behind
        self.assertEqual(mode(target), 0o600)


class SeatsExportTest(CliCase):
    def setUp(self):
        super().setUp()
        self.set_hub()
        self.snapshot = snapshot_of(OTHER, seats=[seat_rec("crew", ["mine"])], actors=[actor_rec("mine")])
        self.fake.snapshots[OTHER + ".json"] = sync.snapshot_bytes(self.snapshot)
        self.out = os.path.join(self.tmp.name, "exported")

    def test_it_writes_a_loadable_directory_prints_the_import_command_and_imports_nothing(self):
        before = config_fingerprint(sibling_config(self.db))
        with mock.patch.object(config, "import_dir") as import_dir, \
                mock.patch.object(config_store, "apply") as apply:
            code, out, err = self.cli("seats-export", OTHER[:8], self.out)
        self.assertEqual((code, err), (0, ""))
        import_dir.assert_not_called()
        apply.assert_not_called()
        self.assertEqual(config_codec.load_dir(self.out), self.snapshot["seats"] + self.snapshot["actors"])
        self.assertIn(f"anjir config import {self.out}", out.splitlines()[-1])
        self.assertIn(f"machine {OTHER}", out)
        self.assertEqual(config_fingerprint(sibling_config(self.db)), before)
        self.assertEqual(len(self.fake.pulls()), 1)
        self.assertEqual(self.fake.pushes(), [])

    def test_the_full_id_and_an_existing_empty_directory_work(self):
        os.makedirs(self.out)
        self.assertEqual(self.cli("seats-export", OTHER, self.out)[0], 0)
        self.assertTrue(os.listdir(self.out))

    def test_a_non_empty_or_non_directory_destination_is_refused_before_the_network(self):
        os.makedirs(self.out)
        with open(os.path.join(self.out, "keep.txt"), "w") as handle:
            handle.write("mine")
        calls = len(self.fake.calls)
        code, out, err = self.cli("seats-export", OTHER[:8], self.out)
        self.assertEqual((code, out), (2, ""))
        self.assertEqual(os.listdir(self.out), ["keep.txt"])
        plain = os.path.join(self.tmp.name, "plain-file")
        with open(plain, "w") as handle:
            handle.write("x")
        self.assertEqual(self.cli("seats-export", OTHER[:8], plain)[0], 2)
        self.assertEqual(len(self.fake.calls), calls)

    def test_bad_machine_unknown_ambiguous_and_invalid_snapshots_exit_2_and_write_nothing(self):
        twin = OTHER[:8] + "c" * 24
        self.fake.snapshots[twin + ".json"] = snapshot_file(twin)
        self.fake.snapshots["a" * 32 + ".json"] = sync.snapshot_bytes(dict(self.snapshot, machine="9" * 32))
        self.fake.snapshots["7" * 32 + ".json"] = json.dumps({**self.snapshot, "machine": "7" * 32, "v": 2}).encode()
        for machine in ("abc", "ABCDEFGH", "zzzzzzzz", OTHER[:8], "1" * 8, "a" * 8, "7" * 8):
            with self.subTest(machine=machine):
                code, out, err = self.cli("seats-export", machine, self.out)
                self.assertEqual((code, out), (2, ""))
                self.assertTrue(err)
                self.assertFalse(os.path.exists(self.out))

    def test_without_a_hub_it_exits_2(self):
        self.cli("hub", "--clear")
        calls = len(self.fake.calls)
        code, _, err = self.cli("seats-export", OTHER[:8], self.out)
        self.assertEqual(code, 2)
        self.assertIn("no hub is set", err)
        self.assertEqual(len(self.fake.calls), calls)

    def test_a_transport_failure_exits_1(self):
        self.fake.pull_fail = ("exit", 255)
        code, out, err = self.cli("seats-export", OTHER[:8], self.out)
        self.assertEqual((code, out), (1, ""))
        self.assertFalse(os.path.exists(self.out))


# ---------------------------------------------------------------------------------------------------------
# Task 7: separation and recovery over whole sync runs (AC8)
# ---------------------------------------------------------------------------------------------------------
# Most of these tests compare event sets, which is what standing is computed from (COMPETENCE R8); the
# standing assertion over the same two-ledger scenario was added in Task 9, after the rebase onto master.

STANDING_NOW = 1000.0 + 30 * 86400.0


class SeparationTest(ConfigCase):
    def setUp(self):
        super().setUp()
        self.events = [ev(n, machine=MACHINE if n % 2 else OTHER, kind="calibration" if n < 7 else "declare",
                          detail=None) for n in range(1, 9)]
        self.fake = FakeHub()
        self.hub = self.fake.hub()

    def fresh(self, name, events):
        conn = self.served(name)
        with db.tx(conn):
            for event in events:
                competence.insert_event(conn, event)
        return conn

    def halves(self):
        return self.events[0::2], self.events[1::2]

    def ids(self, conn):
        return [e["id"] for e in competence.read_events(conn)]

    def non_event_state(self, conn):
        tables = [r[0] for r in conn.execute("SELECT name FROM sqlite_master WHERE type='table' AND name!=? ORDER BY name",
                                             (competence.TABLE,)) if not r[0].startswith("sqlite_")]
        return {t: [tuple(r) for r in conn.execute(f'SELECT * FROM "{t}" ORDER BY 1')] for t in tables}

    def test_both_ledgers_end_with_the_same_events_whichever_syncs_first_and_twice(self):
        everything = sorted(e["id"] for e in self.events)
        for index, order in enumerate(("abab", "baba", "aabb", "bbaa", "abba", "ab")):
            with self.subTest(order=order):
                self.fake = FakeHub()
                self.hub = self.fake.hub()
                first, second = self.halves()
                ledgers = {"a": self.fresh(f"a{index}", first), "b": self.fresh(f"b{index}", second)}
                for key in order:
                    sync.sync_once(ledgers[key], self.hub, NOW)
                for conn in ledgers.values():
                    sync.sync_once(conn, self.hub, NOW)
                    sync.sync_once(conn, self.hub, NOW)
                self.assertEqual(self.ids(ledgers["a"]), self.ids(ledgers["b"]))
                self.assertEqual(sorted(self.ids(ledgers["a"])), everything)
                self.assertEqual(sorted(self.fake.ids()), everything)  # the hub holds each event once

    def standing(self, conn):
        events = competence.read_events(conn)
        return (competence.standing(events, "a1", "m1", "py", "mid", STANDING_NOW),
                competence.show_report(events, {"a1": "m1"}, STANDING_NOW))

    def test_standing_is_identical_after_sync_in_either_order_and_equals_the_union(self):
        # The standing assertion Task 7 deferred until COMPETENCE Task 5 was on the base.
        union = self.fresh("union", self.events)
        expected = self.standing(union)
        for index, order in enumerate(("ab", "ba", "abab", "baba")):
            with self.subTest(order=order):
                self.fake = FakeHub()
                self.hub = self.fake.hub()
                first, second = self.halves()
                ledgers = {"a": self.fresh(f"sa{index}", first), "b": self.fresh(f"sb{index}", second)}
                before = self.standing(ledgers["a"])
                self.assertNotEqual(before, expected, "a half alone must differ, or the test proves nothing")
                for key in order:
                    sync.sync_once(ledgers[key], self.hub, NOW)
                for conn in ledgers.values():
                    sync.sync_once(conn, self.hub, NOW)
                self.assertEqual(self.standing(ledgers["a"]), expected)
                self.assertEqual(self.standing(ledgers["b"]), expected)

    def test_an_emptied_hub_is_refilled_by_one_machine(self):
        first, second = self.halves()
        a, b = self.fresh("a", first), self.fresh("b", second)
        for conn in (a, b, a):
            sync.sync_once(conn, self.hub, NOW)
        self.fake.events = None  # the hub is wiped
        sync.sync_once(a, self.hub, NOW)
        self.assertEqual(sorted(self.fake.ids()), sorted(e["id"] for e in self.events))
        self.assertEqual(len(self.fake.lines()), 8)

    def test_a_wiped_ledger_regains_all_its_events(self):
        first, second = self.halves()
        a, b = self.fresh("a", first), self.fresh("b", second)
        for conn in (a, b):
            sync.sync_once(conn, self.hub, NOW)
        wiped = self.fresh("wiped", [])
        result = sync.sync_once(wiped, self.hub, NOW)
        self.assertEqual((result.merge.valid, result.pushed), (8, 0))
        self.assertEqual(self.ids(wiped), [e["id"] for e in sorted(self.events, key=lambda e: (e["at"], e["id"]))])

    def test_no_sync_changes_the_configuration_or_any_other_ledger_row(self):
        first, second = self.halves()
        a, b = self.fresh("a", first), self.fresh("b", second)
        self.apply(a, [seat_rec("crew", ["mine"]), actor_rec("mine"), setting_rec()])
        path = a.execute("PRAGMA database_list").fetchone()[2]
        config_before = config_fingerprint(sibling_config(path))
        effective_before = config.effective(a, None)
        others_before = self.non_event_state(a)
        for conn in (a, b, a, b):
            sync.sync_once(conn, self.hub, NOW)
        self.assertEqual(config_fingerprint(sibling_config(path)), config_before)
        self.assertEqual(config.effective(a, None), effective_before)
        self.assertEqual(self.non_event_state(a), others_before)

    def test_two_homes_one_with_a_hub_and_one_without_are_independent(self):
        with_hub, without = self.fresh("with-hub", self.events[:4]), self.fresh("without", self.events[4:])
        sync.write_spec(with_hub, "vps:hub")
        self.assertIsNone(sync.read_spec(without))
        self.assertNotEqual(competence.machine_id(with_hub), competence.machine_id(without))
        before = self.rows(without)
        sync.sync_once(with_hub, self.hub, NOW)
        calls = len(self.fake.calls)
        self.assertEqual(self.rows(without), before)
        self.assertEqual(sync.status_data(without)["spec"], None)
        self.assertEqual(sync.age_line(sync.read_spec(without), sync.read_state(without), 5000.0), "events: local only (no hub)")
        # the home without a hub never calls the transport, through the command as well
        with mock.patch.object(sync, "default_run", side_effect=AssertionError("transport used")) as run, \
                mock.patch.dict(os.environ, {"ANJIR_DB": without.execute("PRAGMA database_list").fetchone()[2]}), \
                mock.patch.object(protocol, "by_user_allowed", return_value=True):
            err = io.StringIO()
            with redirect_stderr(err):
                code = cli_main.main(["sync"])
            self.assertEqual(code, 2)
            run.assert_not_called()
        self.assertEqual(len(self.fake.calls), calls)  # the home without a hub never reached the hub

    def rows(self, conn):
        return [tuple(row) for row in conn.execute("SELECT * FROM competence_events ORDER BY id")]


# ---------------------------------------------------------------------------------------------------------
# Task 9: the age line at the end of `competence fit` and `competence show` (AC7, line part), and the standing
# comparison deferred from Task 7
# ---------------------------------------------------------------------------------------------------------

import test_competence as tc  # noqa: E402  attribute use only: importing its classes would rediscover their tests


class AgeLineTest(tc.CliCase):
    """`fit` and `show` end with `sync.age_line`, read from the two files beside the ledger."""

    def setUp(self):
        super().setUp()
        self.add_event("run", "code-writer-mid", days=2)
        transport = mock.patch.object(sync, "default_run", side_effect=AssertionError("transport used"))
        self.transport = transport.start()
        self.addCleanup(transport.stop)

    def both(self, **kwargs):
        fit = self.competence("fit", "--seat", "code-writer", "--stack", "py", "--tier", "mid", **kwargs)
        show = self.competence("show", **kwargs)
        for code, out, err in (fit, show):
            self.assertEqual((code, err), (0, ""), out)
        return fit[1], show[1]

    def home_file(self, name):
        return os.path.join(os.path.dirname(self.db), name)

    def test_no_hub_prints_local_only_last(self):
        for out in self.both():
            self.assertEqual(out.splitlines()[-1], "events: local only (no hub)")

    def test_a_hub_that_never_synced(self):
        sync.write_spec(self.conn, "vps:hub")
        for out in self.both():
            self.assertEqual(out.splitlines()[-1], "events: never synced with vps:hub")

    def test_a_state_for_another_hub_reads_as_never_synced(self):
        sync.write_spec(self.conn, "vps:hub")
        sync.write_state(self.conn, "other:hub", time.time() - 10, 0.0)
        for out in self.both():
            self.assertEqual(out.splitlines()[-1], "events: never synced with vps:hub")

    def test_a_corrupt_state_reads_as_never_synced(self):
        sync.write_spec(self.conn, "vps:hub")
        with open(self.home_file("sync-state"), "w") as handle:
            handle.write("{not json")
        for out in self.both():
            self.assertEqual(out.splitlines()[-1], "events: never synced with vps:hub")

    def test_a_synced_hub_prints_the_age_and_the_skew_suffix_only_over_sixty_seconds(self):
        sync.write_spec(self.conn, "vps:hub")
        sync.write_state(self.conn, "vps:hub", time.time() - 7200, 0.0)
        for out in self.both():
            self.assertRegex(out.splitlines()[-1], r"^events: synced 2 h ago with vps:hub$")
        sync.write_state(self.conn, "vps:hub", time.time() - 7200, 60.0)
        for out in self.both():
            self.assertRegex(out.splitlines()[-1], r"^events: synced 2 h ago with vps:hub$")  # 60 s: no suffix
        sync.write_state(self.conn, "vps:hub", time.time() - 7200, 61.0)
        for out in self.both():
            self.assertRegex(out.splitlines()[-1], r"^events: synced 2 h ago with vps:hub \(hub clock skew \+61 s\)$")

    def test_only_the_last_line_is_added_and_nothing_is_written_or_sent(self):
        before_fit, before_show = self.both()
        sync.write_spec(self.conn, "vps:hub")
        sync.write_state(self.conn, "vps:hub", time.time() - 60, 0.0)
        state_before = read_bytes(self.home_file("sync-state"))
        after_fit, after_show = self.both()
        self.assertEqual(after_fit.splitlines()[:-1], before_fit.splitlines()[:-1])
        self.assertEqual(after_show.splitlines()[:-1], before_show.splitlines()[:-1])
        self.assertEqual(read_bytes(self.home_file("sync-state")), state_before)
        self.transport.assert_not_called()

    def test_both_run_on_a_read_only_ledger(self):
        sync.write_spec(self.conn, "vps:hub")
        real_connect = db.connect

        def read_only_only(path=None, readonly=False, timeout=10):
            if not readonly:
                raise OSError("read-only sandbox")
            return real_connect(path, readonly=True, timeout=timeout)

        files = {name: os.path.exists(self.home_file(name)) for name in ("sync-hub", "sync-state")}
        with mock.patch.object(db, "connect", side_effect=read_only_only):
            for out in self.both():
                self.assertEqual(out.splitlines()[-1], "events: never synced with vps:hub")
        self.assertEqual(files, {"sync-hub": True, "sync-state": False})
        self.assertFalse(os.path.exists(self.home_file("sync-state")))
        self.transport.assert_not_called()


# ---------------------------------------------------------------------------------------------------------
# Mutation-testing additions (mutmut 3.8.0 survivors of anjirlib/core/sync.py)
# ---------------------------------------------------------------------------------------------------------

def wire_base(n=1, **over):
    obj = json.loads(sync.to_wire(ev(n)))
    obj.update(over)
    return obj


class MutantMessageTest(unittest.TestCase):
    def refused(self, call, message, code=2):
        with self.assertRaises(AnjirError) as caught:
            call()
        self.assertEqual((str(caught.exception), caught.exception.code), (message, code))

    def test_transport_error_exits_one(self):
        self.assertEqual(sync.TransportError("x").code, 1)

    def test_build_snapshot_refusals(self):
        self.refused(lambda: sync.build_snapshot([], "XYZ", 1.0), "snapshot machine must be 32 lowercase hex characters")
        self.refused(lambda: sync.build_snapshot([], MACHINE, float("nan")), "snapshot at must be a finite number")

    def test_build_snapshot_copies_deeply_and_allows_exactly_the_limit(self):
        records = [seat_rec("crew", ["opus"]), actor_rec("mine")]
        snapshot = sync.build_snapshot(records, MACHINE, 1.0)
        snapshot["seats"][0]["body"]["position"] = "changed"
        snapshot["actors"][0]["body"]["name"] = "changed"
        self.assertEqual(records[0]["body"]["position"], "P")
        self.assertEqual(records[1]["body"]["name"], "Mine")

        def padded(size):
            return [{"kind": "seat", "id": "s", "body": {"p": "x" * size}}]

        base = len(sync.snapshot_bytes(sync.build_snapshot(padded(0), MACHINE, 1.0)))
        sync.build_snapshot(padded(sync.MAX_SNAPSHOT - base), MACHINE, 1.0)
        self.refused(lambda: sync.build_snapshot(padded(sync.MAX_SNAPSHOT - base + 1), MACHINE, 1.0),
                     "the seat snapshot is over 256 KiB and is not sent", 1)

    def test_snapshot_class_reasons(self):
        name = MACHINE + ".json"
        good = {"v": 1, "at": 1.0, "machine": MACHINE, "seats": [], "actors": []}
        cases = (
            ("bad-name.json", enc(good), "file name is not <32 hex>.json"),
            (name, b"x" * (sync.MAX_SNAPSHOT + 1), "over 256 KiB"),
            (name, b"{", "not JSON"),
            (name, b"NaN", "not JSON"),
            (name, b"\xff", "not JSON"),
            (name, b"[]", "not a JSON object"),
            (name, b"{}", "v is missing or not an integer"),
            (name, enc({"v": 1}), "a top-level key is missing"),
            (name, enc(dict(good, at="x")), "at is not a finite number"),
            (name, enc(dict(good, machine=OTHER)), "machine does not equal the file name"),
        )
        for file_name, raw, reason in cases:
            with self.subTest(reason=reason):
                self.assertEqual(sync.check_snapshot(file_name, raw)[1], reason)
        self.assertEqual(sync.check_snapshot(name, enc(dict(good, v=2))),
                         (sync.NEWER, "written by a newer build (v or keys)"))
        self.assertEqual(sync.check_snapshot(name, enc(dict(good, v=1, extra=1))),
                         (sync.NEWER, "written by a newer build (v or keys)"))

    def test_snapshot_text_may_carry_a_lone_surrogate(self):
        self.assertEqual(sync.check_snapshot(MACHINE + ".json", '"\ud800"'), (sync.INVALID, "not JSON"))
        self.assertEqual(sync.check_snapshot(MACHINE + ".json", enc({"v": 1})),
                         (sync.INVALID, "a top-level key is missing"))

    def test_snapshot_record_errors_name_the_user_layer(self):
        bad = {"v": 1, "at": 1.0, "machine": MACHINE, "seats": [seat_rec("crew", bogus=1)], "actors": []}
        verdict, reason = sync.check_snapshot(MACHINE + ".json", enc(bad))
        self.assertEqual((verdict, reason), (sync.INVALID, "user: seat crew: unknown field 'bogus'"))

    def test_no_constant_names_the_constant(self):
        with self.assertRaises(ValueError) as caught:
            sync._no_constant("NaN")
        self.assertEqual(str(caught.exception), "NaN is not JSON")

    def test_parse_spec_refusals(self):
        spec = "hub spec must be TARGET:PATH (TARGET [A-Za-z0-9._@-]+, PATH [A-Za-z0-9._/-]+)"
        self.refused(lambda: sync.parse_spec(5), "hub spec must be text")
        self.refused(lambda: sync.parse_spec("no colon"), spec)
        self.refused(lambda: sync.parse_spec("-host:path"), "hub TARGET must not start with -")
        self.refused(lambda: sync.parse_spec("host:-path"), "hub PATH must not start with - or /")
        self.refused(lambda: sync.parse_spec("host:/path"), "hub PATH must not start with - or /")
        self.refused(lambda: sync.parse_spec("host:a/../b"), "hub PATH must not hold a .. segment")

    def test_push_payload_defaults_and_refusal(self):
        name = MACHINE + ".json"
        self.assertEqual(sync.push_payload(b"ab", name), f"anjir-push 2 {name} 0\n".encode() + b"ab")
        self.assertEqual(sync.push_payload(b"ab"), b"anjir-push 2 - 0\nab")
        self.refused(lambda: sync.push_payload(b"", "x.json"), "snapshot file name must be <32 hex>.json")

    def test_to_wire_is_ascii_refuses_nan_and_limits_the_line(self):
        line = sync.to_wire(ev(1, actor="é"))
        self.assertIn(b"\\u00e9", line)
        self.assertTrue(line.isascii())
        with self.assertRaises(ValueError):
            sync.to_wire(ev(1, at=float("nan")))
        base = len(sync.to_wire(ev(2, detail='{"p":""}')))
        pad = sync.MAX_LINE - base
        sync.to_wire(ev(2, detail='{"p":"' + "x" * pad + '"}'))
        event = ev(2, detail='{"p":"' + "x" * (pad + 1) + '"}')
        self.refused(lambda: sync.to_wire(event), f"event {event['id']} is over 8 KiB on the wire", 1)

    def test_problem_texts(self):
        cases = (
            (dict(at="x"), "at is not a finite number"),
            (dict(kind="zz"), "kind is not a known kind"),
            (dict(tier="zz"), "tier is not low, mid, high or null"),
            (dict(stack="Bad Stack"), "stack is not null, * or a stack name"),
            (dict(result="zz"), "result is not ok, fail, neutral or null"),
            (dict(slice=5), "slice is not a string or null"),
            (dict(detail=5), "detail is not a string or null"),
            (dict(detail="nope"), "detail is not JSON"),
            (dict(detail="[]"), "detail is not a JSON object"),
        )
        for over, reason in cases:
            with self.subTest(reason=reason):
                self.assertEqual(sync._problem(wire_base(**over)), reason)
        self.assertIsNone(sync._problem(wire_base()))

    def test_classify_reasons(self):
        wire = sync.to_wire(ev(1)).rstrip(b"\n")
        self.assertEqual(sync.classify(wire.decode())[0], sync.VALID)
        self.assertEqual(sync.classify("\ud800"), (sync.INVALID, "not UTF-8"))
        self.assertEqual(sync.classify(b"x" * sync.MAX_LINE), (sync.INVALID, "line over 8 KiB"))
        self.assertEqual(sync.classify(b"{"), (sync.INVALID, "not JSON"))
        self.assertEqual(sync.classify(b"NaN"), (sync.INVALID, "not JSON"))
        self.assertEqual(sync.classify(b"\xff"), (sync.INVALID, "not JSON"))
        self.assertEqual(sync.classify(b"[]"), (sync.INVALID, "not a JSON object"))
        self.assertEqual(sync.classify(enc(wire_base(v=2))), (sync.NEWER, "written by a newer build (v or keys)"))
        self.assertEqual(sync.classify(enc(wire_base(extra=1))),
                         (sync.NEWER, "written by a newer build (v or keys)"))
        self.assertEqual(sync.classify(enc(wire_base(v=0))), (sync.INVALID, "v is missing or not 1"))

    def test_printable(self):
        self.assertEqual(sync._printable("abc"), "abc")
        self.assertEqual(sync._printable(5), "5")
        self.assertEqual(sync._printable(b"\xffabc"), "abc")
        self.assertEqual(sync._printable("a\x1b[31mb"), "a [31mb")
        self.assertEqual(sync._printable(b"y" * 300), "y" * 200)

    def test_hub_call_messages(self):
        def hub_with(run):
            return sync.Hub("vps:hub", run=run)

        def missing(argv, stdin, timeout):
            raise FileNotFoundError(2, "No such file or directory", "ssh")

        def denied(argv, stdin, timeout):
            raise PermissionError(13, "Permission denied")

        self.refused(lambda: hub_with(missing).call("x"), "ssh is not available: No such file or directory", 1)
        self.refused(lambda: hub_with(denied).call("x"), "ssh could not run: Permission denied", 1)
        self.refused(lambda: hub_with(lambda a, i, t: (1, b"", b"")).call("x"), "ssh to vps exited 1", 1)
        self.refused(lambda: hub_with(lambda a, i, t: (1, b"", None)).call("x"), "ssh to vps exited 1", 1)
        self.refused(lambda: hub_with(lambda a, i, t: (4, b"", b"nope\x1b")).call("x"), "ssh to vps exited 4: nope", 1)

    def test_parse_pull_texts(self):
        malformed = "hub answer is malformed: "
        clock = b"anjir-hub-clock 5\n"
        cases = (
            (b"hello\n", malformed + "no anjir-hub-clock line"),
            (b"anjir-hub-clock 5", malformed + "unterminated clock line"),
            (b"anjir-hub-clock x\n", malformed + "bad clock value"),
            (clock + b"garbage", malformed + "expected an anjir-hub-file frame"),
            (clock + b"anjir-hub-file events.jsonl 3", malformed + "expected an anjir-hub-file frame"),
            (clock + b"anjir-hub-file events.jsonl x\n", malformed + "bad anjir-hub-file header"),
            (clock + b"anjir-hub-file  3\nabc", malformed + "bad anjir-hub-file header"),
            (clock + "anjir-hub-file events.jsonl ١\nx".encode("utf-8"), malformed + "bad anjir-hub-file header"),
            (clock + b"anjir-hub-file events.jsonl 1\na" + b"anjir-hub-file events.jsonl 1\na",
             malformed + "events.jsonl listed twice"),
            (clock + b"anjir-hub-file seats/x y.json 1\na", malformed + "unexpected file seats/x y.json"),
            (clock + b"anjir-hub-file events.jsonl 9\nabc", malformed + "events.jsonl is shorter than its header says"),
        )
        for stdout, message in cases:
            with self.subTest(message=message):
                with self.assertRaises(sync.TransportError) as caught:
                    sync.parse_pull(stdout)
                self.assertEqual(str(caught.exception), message)

    def test_find_snapshot_texts(self):
        first, second = "a" * 8 + "1" * 24, "a" * 8 + "2" * 24
        good = enc({"v": 1, "at": 1.0, "machine": first, "seats": [], "actors": []})
        pulled = sync.Pull(1, b"", {first + ".json": good, second + ".json": b"{"})
        prefix = "a" * 8
        message = "MACHINE must be a machine id or a prefix of at least 8 lowercase hex characters"
        self.refused(lambda: sync.find_snapshot(pulled, 5), message)
        self.refused(lambda: sync.find_snapshot(pulled, "abc"), message)
        self.refused(lambda: sync.find_snapshot(pulled, "b" * 8), "the hub holds no seat snapshot for machine bbbbbbbb")
        self.refused(lambda: sync.find_snapshot(pulled, prefix),
                     f"machine prefix {prefix} matches 2 snapshots; give more of the id")
        self.refused(lambda: sync.find_snapshot(pulled, "a" * 8 + "2"),
                     f"the seat snapshot of machine {'a' * 8}2 is invalid: not JSON")
        self.assertEqual(sync.find_snapshot(pulled, "a" * 8 + "1")["machine"], first)

    def test_short_and_fields(self):
        self.assertEqual(sync._short({"b": 1, "a": "é"}), '{"a":"\\u00e9","b":1}')
        exact = "x" * 58
        self.assertEqual(sync._short(exact), '"' + exact + '"')
        self.assertEqual(len(sync._short(exact)), 60)
        long = sync._short("x" * 80)
        self.assertEqual((len(long), long[-3:]), (60, "..."))
        record = {"body": {"position": "P"}, "base": "b", "legacy_seat": "l"}
        self.assertEqual(sync._fields(record), {"position": "P", "base": "b", "legacy_seat": "l"})

    def test_seat_differences_order_extra_fields_and_cap(self):
        def snap(machine, records):
            seats = [r for r in records if r["kind"] == "seat"]
            return {"v": 1, "at": 1.0, "machine": machine, "seats": seats,
                    "actors": [r for r in records if r["kind"] == "actor"]}

        local = [seat_rec("zeta"), actor_rec("alpha")]
        there = snap(OTHER, [])
        self.assertEqual(sync.seat_differences(local, {OTHER: there}),
                         ["seat zeta *: machine bbbbbbbb absent, here present",
                          "actor alpha *: machine bbbbbbbb absent, here present"])
        extra = seat_rec("zeta")
        extra["body"]["extra"] = 1
        self.assertEqual(sync.seat_differences([seat_rec("zeta")], {OTHER: snap(OTHER, [extra])}),
                         ["seat zeta extra: machine bbbbbbbb 1 here null"])
        many = [seat_rec(f"s{i:02d}") for i in range(41)]
        exact = sync.seat_differences(many[:40], {OTHER: snap(OTHER, [])})
        self.assertEqual((len(exact), exact[-1]), (40, "seat s39 *: machine bbbbbbbb absent, here present"))
        over = sync.seat_differences(many, {OTHER: snap(OTHER, [])})
        self.assertEqual((len(over), over[-1]), (41, "+1 more"))


class MutantFileTest(LedgerCase):
    def test_read_small_limit_and_symlinks(self):
        path = os.path.join(self.tmp.name, "big")
        with open(path, "wb") as handle:
            handle.write(b"z" * 5000)
        self.assertEqual(len(sync._read_small(path)), 4096)
        link = os.path.join(self.tmp.name, "link")
        os.symlink(path, link)
        with self.assertRaises(OSError):
            sync._read_small(link)

    def test_atomic_write_temporary_name(self):
        seen = []
        real = os.replace

        def spy(source, destination):
            seen.append(source)
            return real(source, destination)

        target = os.path.join(self.tmp.name, "out")
        with mock.patch.object(os, "replace", side_effect=spy):
            sync._atomic_write(target, b"data")
        self.assertRegex(seen[0], r"out\.\d+\.[0-9a-f]{8}\.tmp$")

    def test_read_spec_file_edges(self):
        path = os.path.join(self.tmp.name, "spec")

        def write(data):
            with open(path, "wb") as handle:
                handle.write(data)

        write(b"vps:hub \n")
        self.assertIsNone(sync.read_spec_file(path))
        write(b"vps:h\xffub\n")
        self.assertIsNone(sync.read_spec_file(path))
        write(b"vps:hubX\n")
        self.assertEqual(sync.read_spec_file(path), "vps:hubX")
        write(b"vps:" + b"a" * 600)
        self.assertEqual(len(sync.read_spec_file(path)), 512)

    def test_peek_machine_edges(self):
        path = competence.machine_path(self.conn)

        def write(data):
            with open(path, "wb") as handle:
                handle.write(data)

        write(MACHINE.encode() + b"\n")
        self.assertEqual(sync._peek_machine(self.conn), MACHINE)
        write(b"\xff" + MACHINE.encode())
        self.assertIsNone(sync._peek_machine(self.conn))
        write(b"not a machine id\n")
        self.assertIsNone(sync._peek_machine(self.conn))
        write(b"c" * 32 + b" " * 224 + b"0")
        self.assertEqual(sync._peek_machine(self.conn), "c" * 32)

    def test_write_state_bytes_and_nan(self):
        sync.write_state(self.conn, "vps:hub", 5, 0.5)
        self.assertEqual(read_bytes(sync.state_path(self.conn)), b'{"at":5,"hub":"vps:hub","skew":0.5}\n')
        with self.assertRaises(ValueError):
            sync.write_state(self.conn, "vps:hub", float("nan"), 0.5)

    def test_merge_counts_and_caps(self):
        self.assertEqual(sync.merge(self.conn, []).partial, 0)
        newer = [enc(wire_base(v=2)) for _ in range(5)]
        result = sync.merge(self.conn, newer)
        self.assertEqual((result.newer, result.newer_lines), (5, [1, 2, 3]))
        lines = [sync.to_wire(ev(1)).rstrip(b"\n"), sync.to_wire(ev(2)).rstrip(b"\n")]
        self.assertEqual(sync.merge(self.conn, lines).valid, 2)
        again = sync.merge(self.conn, lines)
        self.assertEqual((again.valid, again.known), (0, 2))


class MutantSyncRunTest(LedgerCase):
    def setUp(self):
        super().setUp()
        self.fake = FakeHub()
        self.hub = self.fake.hub()

    def sync(self):
        return sync.sync_once(self.conn, self.hub, NOW)

    def test_a_failing_machine_id_is_reported_as_the_error(self):
        with mock.patch.object(sync, "local_records", return_value=([seat_rec("crew")], None)), \
                mock.patch.object(competence, "machine_id", side_effect=competence.MachineIdError("boom")):
            with self.assertRaises(AnjirError) as caught:
                self.sync()
        self.assertEqual((str(caught.exception), caught.exception.code), ("boom", 1))

    def test_own_snapshot_is_not_compared_with_itself_when_there_are_no_records(self):
        with open(competence.machine_path(self.conn), "w", encoding="ascii") as handle:
            handle.write(MACHINE + "\n")
        self.fake.snapshots[MACHINE + ".json"] = sync.snapshot_bytes(sync.build_snapshot([], MACHINE, 1.0))
        self.assertEqual(self.sync().snapshots, 0)

    def test_oversized_events_are_counted_not_sent(self):
        big = '{"p":"' + "x" * 9000 + '"}'
        self.put(self.conn, ev(1, detail=big), ev(2, detail=big), ev(3))
        result = self.sync()
        self.assertEqual((result.unsendable, result.pushed), (2, 1))

    def test_events_and_snapshot_travel_together_without_separators(self):
        events = [ev(1), ev(2), ev(3)]
        self.put(self.conn, *events)
        with mock.patch.object(sync, "local_records", return_value=([seat_rec("crew")], None)):
            result = self.sync()
        self.assertTrue(result.snapshot_sent)
        self.assertEqual(self.fake.events, b"".join(sync.to_wire(e) for e in events))

    def test_state_write_failures_are_named(self):
        for error, text in ((OSError(13, "Permission denied"), "Permission denied"),
                            (competence.MachineIdError("id boom"), "id boom")):
            with self.subTest(text=text), mock.patch.object(sync, "write_state", side_effect=error):
                with self.assertRaises(AnjirError) as caught:
                    self.sync()
                self.assertEqual((str(caught.exception), caught.exception.code),
                                 ("sync-state could not be written after a successful sync: " + text, 1))

    def test_bad_snapshot_lists_hold_three_names(self):
        for index in range(4):
            self.fake.snapshots[f"{index:032x}.json"] = b"{"
            self.fake.snapshots[f"{index + 10:032x}.json"] = enc({"v": 2})
        result = self.sync()
        self.assertEqual((len(result.snapshot_invalid), result.snapshot_invalid_count), (3, 4))
        self.assertEqual((len(result.snapshot_newer), result.snapshot_newer_count), (3, 4))


class MutantProcessTest(unittest.TestCase):
    def test_default_run_passes_stdin_and_captures_both_streams(self):
        self.assertEqual(sync.default_run(["cat"], b"hi", 10), (0, b"hi", b""))
        self.assertEqual(sync.default_run(["cat"], None, 10), (0, b"", b""))
        self.assertEqual(sync.default_run(["sh", "-c", "echo out; echo err >&2; exit 3"], None, 10),
                         (3, b"out\n", b"err\n"))
        with self.assertRaises(subprocess.TimeoutExpired):
            sync.default_run(["sleep", "5"], None, 0.2)


if __name__ == "__main__":
    unittest.main()
