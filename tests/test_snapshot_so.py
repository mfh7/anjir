"""SO version-zero safety copy contracts; all fixtures are disposable ledgers."""
import contextlib
import io
import json
import os
import time
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile
import threading
import unittest
from unittest import mock

import support  # noqa: F401 — required shared test isolation and facade guard
from anjirlib.core import db, protocol
from anjirlib.cli import main as cli
from anjirlib.core.errors import AnjirError

ROOT = Path(__file__).resolve().parents[1]


def legacy(path, wal=True):
    conn = sqlite3.connect(path, isolation_level=None)
    if wal:
        conn.execute('PRAGMA journal_mode=WAL')
    conn.execute('CREATE TABLE sessions(name TEXT PRIMARY KEY)')
    conn.execute("INSERT INTO sessions VALUES('original')")
    conn.execute('CREATE TABLE conversations(id TEXT PRIMARY KEY, batches_granted INTEGER, hops_used INTEGER, max_hops INTEGER)')
    conn.execute("INSERT INTO conversations VALUES('c',2,0,6)")
    return conn


def state(conn):
    return (conn.execute('PRAGMA user_version').fetchone()[0],
            conn.execute('SELECT * FROM sessions').fetchall(),
            conn.execute('SELECT * FROM conversations').fetchall(),
            conn.execute("SELECT type,name,sql FROM sqlite_master ORDER BY name").fetchall())


def restore_fixture(base):
    path, source = base / 'state.db', base / 'old.db'
    current = db.connect(path)
    current.execute("INSERT INTO sessions(name,harness,native_id) VALUES('current','claude','cur')")
    current.close()
    old = legacy(source)
    old.close()
    return path, source


def restore_call(path, source, **kwargs):
    err, out = io.StringIO(), io.StringIO()
    rc = db.restore(path, source, isatty=kwargs.pop('isatty', True),
                    env=kwargs.pop('env', {}), stderr=err, stdout=out, **kwargs)
    return rc, err.getvalue(), out.getvalue()


def ledger_files(base, pattern):
    return [path for path in base.glob(pattern) if not path.name.endswith(('-wal', '-shm'))]


def restore_peer_case(case, directory):
    """Run lock/reader cases only in an outer subprocess with a hard deadline."""
    check = unittest.TestCase()
    base = Path(directory)
    path, source = restore_fixture(base)
    with contextlib.ExitStack() as stack:
        peer = stack.enter_context(contextlib.closing(sqlite3.connect(path, isolation_level=None)))
        before = peer.execute('SELECT name FROM sessions').fetchall()
        if case == 'writer':
            backup = db._backup_with_deadline
            calls = []
            def raced(src, dst, deadline=2.0):
                calls.append(1)
                if len(calls) == 2:
                    peer.execute('BEGIN IMMEDIATE')
                return backup(src, dst, deadline)
            start = time.monotonic()
            with mock.patch.object(db, '_backup_with_deadline', side_effect=raced):
                rc, err, out = restore_call(path, source)
            elapsed = time.monotonic() - start
            check.assertLessEqual(elapsed, 2.5)
            check.assertEqual(rc, 2)
            check.assertIn('state.db is in use', err)
            check.assertEqual(out, '')
            peer.execute('ROLLBACK')
            check.assertEqual(peer.execute('SELECT name FROM sessions').fetchall(), before)
            check.assertEqual(peer.execute('PRAGMA integrity_check').fetchone()[0], 'ok')
            check.assertEqual(len(ledger_files(base, 'state.db.replaced-*')), 1)
            print('writer deadline', round(elapsed, 3), 'unchanged/integrity ok; replacement retained')
        elif case == 'exclusive':
            with contextlib.closing(sqlite3.connect(source, isolation_level=None)) as src:
                peer.execute('BEGIN EXCLUSIVE')
                with check.assertRaisesRegex(sqlite3.OperationalError, 'destination database is in use'):
                    db._backup_with_deadline(src, peer)
                peer.execute('ROLLBACK')
            backup = db._backup_with_deadline
            def no_transaction(src, dst, deadline=2.0):
                check.assertFalse(dst.in_transaction)
                return backup(src, dst, deadline)
            with mock.patch.object(db, '_backup_with_deadline', side_effect=no_transaction):
                check.assertEqual(restore_call(path, source)[0], 0)
            # The separate writer refusal must happen before a replacement is created.
            other = base / 'busy.db'
            db.connect(other).close()
            with contextlib.closing(sqlite3.connect(other, isolation_level=None)) as writer:
                writer.execute('BEGIN IMMEDIATE')
                rc, err, out = restore_call(other, source)
                check.assertEqual(rc, 2)
                check.assertIn('state.db is in use', err)
                check.assertEqual(out, '')
                check.assertFalse(list(base.glob('busy.db.replaced-*')))
                writer.execute('ROLLBACK')
            print('exclusive destination refused; actual restore transaction-free; initial writer refused')
        elif case == 'reader':
            peer.execute('BEGIN')
            check.assertEqual(peer.execute('SELECT name FROM sessions').fetchall(), before)
            start = time.monotonic()
            rc, err, out = restore_call(path, source)
            elapsed = time.monotonic() - start
            check.assertLessEqual(elapsed, 7.5)
            check.assertEqual(rc, 0)
            check.assertIn('restore complete; WAL checkpoint pending: a reader is active', err)
            check.assertIn('previous ledger saved as', out)
            check.assertEqual(peer.execute('SELECT name FROM sessions').fetchall(), before)
            peer.execute('COMMIT')
            check.assertEqual(peer.execute('SELECT name FROM sessions').fetchall(), [('original',)])
            check.assertEqual(peer.execute('PRAGMA journal_mode').fetchone()[0], 'wal')
            check.assertEqual(peer.execute('PRAGMA integrity_check').fetchone()[0], 'ok')
            # Avoid a new migration while testing the next-connect checkpoint retry.
            peer.execute('PRAGMA user_version=1')
            seen = []
            real_connect = sqlite3.connect
            class Trace(sqlite3.Connection):
                def execute(self, sql, *args, **kwargs):
                    if 'wal_checkpoint' in sql.lower():
                        seen.append(sql)
                    return super().execute(sql, *args, **kwargs)
            def traced(*args, **kwargs):
                kwargs['factory'] = Trace
                return real_connect(*args, **kwargs)
            with mock.patch.object(db.sqlite3, 'connect', side_effect=traced):
                conn = db.connect(path)
                check.assertTrue(seen, 'next writable connect must retry checkpoint')
                conn.close()
            check.assertEqual(peer.execute('PRAGMA wal_checkpoint(TRUNCATE)').fetchone(), (0, 0, 0))
            with contextlib.closing(real_connect(path.as_uri() + '?immutable=1', uri=True)) as immutable:
                check.assertEqual(immutable.execute('SELECT name FROM sessions').fetchall(), [('original',)])
            print('reader restore elapsed', round(elapsed, 3),
                  'retained old rows; pending restore succeeded; next connect retried checkpoint')
        else:
            raise AssertionError(case)


class TestSnapshotSO(unittest.TestCase):
    def test_b01_busy_source_deadline(self):
        with tempfile.TemporaryDirectory() as tmp:
            script = '''
import json, sqlite3, sys, time
from pathlib import Path
from unittest import mock
from anjirlib.core import db
p = Path(sys.argv[1]) / 'state.db'
c = sqlite3.connect(p, isolation_level=None)
c.execute('CREATE TABLE sessions(name TEXT)')
c.execute("INSERT INTO sessions VALUES('original')")
c.execute('BEGIN IMMEDIATE')
original = db._backup_with_deadline
start = time.monotonic()
try:
    # Exercise case A through snapshot cleanup: use the busy first connection.
    with mock.patch.object(db, '_backup_with_deadline',
                           side_effect=lambda source, destination, deadline=2.0: original(c, destination, deadline)):
        db._snapshot_before_so(p, c)
except TimeoutError as e:
    elapsed = time.monotonic() - start
    assert elapsed <= 2.5, elapsed
    assert 'status=5' in str(e), str(e)
    assert not list(p.parent.glob('state.db.pre-so-*'))
    assert c.execute('PRAGMA user_version').fetchone()[0] == 0
    c.execute('ROLLBACK')
    assert c.execute('PRAGMA integrity_check').fetchone()[0] == 'ok'
    print(json.dumps({'elapsed': elapsed, 'error': str(e), 'partial_removed': True}))
else:
    raise AssertionError('busy source unexpectedly copied')
'''
            result = subprocess.run([sys.executable, '-B', '-c', script, tmp], cwd=ROOT,
                                    stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=3.0)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            evidence = json.loads(result.stdout)
            self.assertLessEqual(evidence['elapsed'], 2.5)
            self.assertIn('status=5', evidence['error'])
            self.assertTrue(evidence['partial_removed'])

    def test_b02_second_connection_lock(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'state.db'
            first = legacy(path)
            before = state(first)
            try:
                for commit in (False, True):
                    with self.subTest(commit=commit):
                        first.execute('BEGIN IMMEDIATE')
                        copy = db._snapshot_before_so(path, first)
                        with contextlib.closing(sqlite3.connect(copy)) as saved:
                            self.assertEqual(state(saved), before)
                            self.assertEqual(saved.execute('PRAGMA integrity_check').fetchone()[0], 'ok')
                            self.assertEqual(saved.execute('PRAGMA journal_mode').fetchone()[0], 'wal')
                        first.execute('CREATE TABLE new_schema(x)')
                        first.execute(f'PRAGMA user_version={db.SO_SCHEMA_1}')
                        first.execute('COMMIT' if commit else 'ROLLBACK')
                        self.assertEqual(first.execute('PRAGMA user_version').fetchone()[0], 1 if commit else 0)
                        if not commit:
                            self.assertEqual(state(first), before)
                self.assertEqual((db.SO_SCHEMA_0, db.SO_SCHEMA_1, db.SO_SCHEMA_2), (0, 1, 2))
            finally:
                first.close()

    def test_b07_before_first_change(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            # Every source mutation must roll back, including the legacy data backfill.
            targets = ('CREATE TABLE IF NOT EXISTS sessions', 'ALTER TABLE conversations',
                       'UPDATE conversations', 'CREATE INDEX IF NOT EXISTS messages_verdict',
                       'INSERT INTO events', 'PRAGMA user_version=1', 'COMMIT')
            real_connect = sqlite3.connect
            for number, target in enumerate(targets):
                with self.subTest(failure=target):
                    path = base / f'failure-{number}.db'
                    original = legacy(path, wal=False)
                    before = state(original)
                    original.close()

                    class FailConnection(sqlite3.Connection):
                        def execute(self, sql, *args, **kwargs):
                            if sql.startswith(target):
                                raise sqlite3.OperationalError('injected ' + target)
                            return super().execute(sql, *args, **kwargs)

                    def opener(filename, *args, **kwargs):
                        if str(filename) == str(path):
                            kwargs['factory'] = FailConnection
                        return real_connect(filename, *args, **kwargs)

                    with mock.patch.object(db.sqlite3, 'connect', side_effect=opener):
                        with self.assertRaises(AnjirError) as failed:
                            db.connect(path)
                    self.assertEqual(failed.exception.code, 2)
                    self.assertIn('no migration', str(failed.exception))
                    with contextlib.closing(real_connect(path)) as source:
                        self.assertEqual(state(source), before)
                        self.assertEqual(source.execute('PRAGMA integrity_check').fetchone()[0], 'ok')
                        self.assertEqual(source.execute('PRAGMA journal_mode').fetchone()[0], 'delete')
                    copies = list(base.glob(path.name + '.pre-so-*'))
                    self.assertEqual(len(copies), 1)
                    with contextlib.closing(real_connect(copies[0])) as saved:
                        self.assertEqual(state(saved), before)
                        self.assertEqual(saved.execute('PRAGMA integrity_check').fetchone()[0], 'ok')

            path = base / 'success.db'
            original = legacy(path)
            before = state(original)
            conn = db.connect(path)
            self.assertEqual(conn.execute('PRAGMA user_version').fetchone()[0], 2)  # 0->1 copy, then 1->2
            self.assertEqual(conn.execute('SELECT hops_auto FROM conversations').fetchone()[0], 0)
            events = conn.execute("SELECT detail FROM events WHERE kind='so_snapshot'").fetchall()
            self.assertEqual(len(events), 1)
            copy = json.loads(events[0][0])['path']
            with contextlib.closing(real_connect(copy)) as saved:
                self.assertEqual(state(saved), before)
            conn.close()
            original.close()
            db.connect(path).close()
            self.assertEqual(len(list(base.glob('success.db.pre-so-*'))), 1)
            for name in ('fresh.db', 'empty.db', 'no-sessions.db', ':memory:'):
                fresh = name if name == ':memory:' else base / name
                if name == 'empty.db':
                    fresh.touch()
                elif name == 'no-sessions.db':
                    with contextlib.closing(real_connect(fresh)) as raw:
                        raw.execute('CREATE TABLE unrelated(x)')
                conn = db.connect(fresh)
                self.assertEqual(conn.execute('PRAGMA user_version').fetchone()[0], 2)
                self.assertEqual(conn.execute("SELECT count(*) FROM events WHERE kind='so_snapshot'").fetchone()[0], 0)
                conn.close()
                self.assertFalse(list(base.glob(name + '.pre-so-*')))


class TestRestoreSO(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.base = Path(self.tmp.name)
        self.path, self.source = restore_fixture(self.base)

    def peer(self, case):
        script = ('import sys; sys.path.insert(0, "tests"); '
                  'from test_snapshot_so import restore_peer_case; '
                  'restore_peer_case(sys.argv[1], sys.argv[2])')
        with tempfile.TemporaryDirectory() as directory:
            result = subprocess.run([sys.executable, '-B', '-c', script, case, directory],
                                    cwd=ROOT, stdin=subprocess.DEVNULL, capture_output=True,
                                    text=True, timeout=9.0 if case == 'reader' else 3.0)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertTrue(result.stdout.strip())
        print(result.stdout, end='')

    def test_b03_restore_writer_deadline(self):
        self.peer('writer')

    def test_b04_wal_after_restore(self):
        real_connect = sqlite3.connect
        checkpoints = []
        class Observe(sqlite3.Connection):
            def execute(conn, sql, *args, **kwargs):
                if 'wal_checkpoint(TRUNCATE)' in sql:
                    self.assertEqual(conn.execute('PRAGMA journal_mode').fetchone()[0], 'wal')
                    self.assertGreater(Path(str(self.path) + '-wal').stat().st_size, 0)
                    result = super(Observe, conn).execute(sql, *args, **kwargs)
                    rows = result.fetchall()
                    checkpoints.extend(rows)
                    return iter_cursor(rows)
                return super(Observe, conn).execute(sql, *args, **kwargs)
        def opener(*args, **kwargs):
            kwargs['factory'] = Observe
            return real_connect(*args, **kwargs)
        with mock.patch.object(db.sqlite3, 'connect', side_effect=opener):
            self.assertEqual(restore_call(self.path, self.source)[0], 0)
        self.assertIn((0, 0, 0), checkpoints)
        with contextlib.closing(real_connect(self.path.as_uri() + '?immutable=1', uri=True)) as saved:
            self.assertEqual(saved.execute('SELECT name FROM sessions').fetchall(), [('original',)])
            self.assertEqual(saved.execute('PRAGMA integrity_check').fetchone()[0], 'ok')

    def test_b05_exclusive_destination(self):
        self.peer('exclusive')

    def test_b06_reader_restore(self):
        self.peer('reader')

    def test_b10_restore_authority_source(self):
        original = self.path.read_bytes()
        for isatty, env in [(False, {})] + [(True, {key: ''}) for key in protocol.HARNESS_ENV_MARKERS]:
            with self.subTest(isatty=isatty, env=env), mock.patch.object(
                    db.sqlite3, 'connect', side_effect=AssertionError('authority must precede DB access')):
                self.assertEqual(restore_call(self.path, self.source, isatty=isatty, env=env),
                                 (2, "restore needs the user's terminal (AD8)\n", ''))
            self.assertEqual(self.path.read_bytes(), original)
            self.assertFalse(list(self.base.glob('state.db.replaced-*')))
        bad = self.base / 'corrupt.db'
        bad.write_text('not sqlite')
        no_sessions = self.base / 'no-sessions.db'
        with contextlib.closing(sqlite3.connect(no_sessions)) as raw:
            raw.execute('CREATE TABLE other(x)')
        link = self.base / 'hardlink.db'
        os.link(self.path, link)
        symlink = self.base / 'link.db'
        symlink.symlink_to(self.path)
        candidates = [bad, no_sessions, self.base / 'absent.db', self.path, link, symlink,
                      Path(str(self.path) + '-wal'), Path(str(self.path) + '-shm')]
        for source in candidates:
            with self.subTest(source=source), mock.patch.object(db, 'connect', side_effect=AssertionError('no migrating connect')):
                rc, err, out = restore_call(self.path, source)
                self.assertEqual(rc, 2)
                self.assertIn('invalid restore source:', err)
                self.assertEqual(out, '')
                self.assertEqual(self.path.read_bytes(), original)
                self.assertFalse(list(self.base.glob('state.db.replaced-*')))
        self.assertEqual(restore_call(self.base / 'missing.db', self.source),
                         (2, 'state.db does not exist\n', ''))
        before = self.source.read_bytes()
        with mock.patch.object(db, 'connect', side_effect=AssertionError('no migrating connect')):
            self.assertEqual(restore_call(self.path, self.source)[0], 0)
        self.assertEqual(self.source.read_bytes(), before)
        self.assertIs(support.anjir.restore, db.restore)
        with mock.patch.object(db, 'restore', return_value=2) as call, mock.patch.object(
                cli, 'note_venv_was_broken', side_effect=AssertionError('restore must precede marker writes')):
            self.assertEqual(cli.main(['restore', str(self.source)]), 2)
            call.assert_called_once()
        for args in (['restore'], ['restore', str(self.source), '--force'], ['restore', str(self.source), 'extra']):
            with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as failure:
                cli.main(args)
            self.assertEqual(failure.exception.code, 2)

    def test_b11_restore_copy_failure(self):
        source_bytes, destination_bytes = self.source.read_bytes(), self.path.read_bytes()
        # Inject at the SQLite API boundary while asserting mandatory backup parameters.
        for snapshot in (False, True):
            for cleanup_fails in (False, True):
                with self.subTest(snapshot=snapshot, cleanup_fails=cleanup_fails):
                    path = self.base / f'failure-{snapshot}-{cleanup_fails}.db'
                    conn = legacy(path)
                    conn.close()
                    before = path.read_bytes()
                    real_connect = sqlite3.connect
                    class Fail(sqlite3.Connection):
                        def backup(conn, destination, **kwargs):
                            self.assertEqual(kwargs['pages'], 128)
                            self.assertEqual(kwargs['sleep'], 0.05)
                            self.assertTrue(callable(kwargs['progress']))
                            raise sqlite3.OperationalError('injected copy failure')
                    def failing(*args, **kwargs):
                        kwargs['factory'] = Fail
                        return real_connect(*args, **kwargs)
                    err = io.StringIO()
                    with contextlib.ExitStack() as stack:
                        stack.enter_context(mock.patch.object(db.sqlite3, 'connect', side_effect=failing))
                        if cleanup_fails:
                            stack.enter_context(mock.patch.object(db.os, 'unlink', side_effect=OSError('injected cleanup failure')))
                        if snapshot:
                            stack.enter_context(contextlib.redirect_stderr(err))
                            with self.assertRaises(AnjirError):
                                db.connect(path)
                        else:
                            rc = db.restore(path, self.source, isatty=True, env={}, stderr=err, stdout=io.StringIO())
                            self.assertEqual(rc, 2)
                            self.assertIn('restore copy failed: injected copy failure', err.getvalue())
                    partials = ledger_files(self.base, path.name + ('.pre-so-*' if snapshot else '.replaced-*'))
                    self.assertEqual(len(partials), 1 if cleanup_fails else 0)
                    if cleanup_fails:
                        self.assertIn(str(partials[0]), err.getvalue())
                    self.assertEqual(path.read_bytes(), before)
        self.assertEqual(self.source.read_bytes(), source_bytes)
        self.assertEqual(self.path.read_bytes(), destination_bytes)
        # Failure during restore write names the retained recovery copy.
        backup = db._backup_with_deadline
        calls = []
        def fail_write(src, dst, deadline=2.0):
            calls.append(1)
            if len(calls) == 2:
                raise sqlite3.DatabaseError('injected restore failure')
            return backup(src, dst, deadline)
        with mock.patch.object(db, '_backup_with_deadline', side_effect=fail_write):
            rc, err, out = restore_call(self.path, self.source)
        self.assertEqual(rc, 2)
        self.assertIn('restore failed: injected restore failure', err)
        copies = ledger_files(self.base, 'state.db.replaced-*')
        self.assertEqual(len(copies), 1)
        self.assertIn(str(copies[0]), err)
        self.assertEqual(out, '')

    def test_b12_restore_old_retry(self):
        with contextlib.closing(sqlite3.connect(self.source)) as src:
            original = state(src)
        source_bytes = self.source.read_bytes()
        backup = db._backup_with_deadline
        calls = []
        err, out = io.StringIO(), io.StringIO()
        def bounded(src, dst, deadline=2.0):
            self.assertIn('writes made between the replacement copy and restore write are in neither file', err.getvalue())
            calls.append(1)
            return backup(src, dst, deadline)
        with mock.patch.object(db, 'connect', side_effect=AssertionError('no migration in restore')), mock.patch.object(
                db.os, 'unlink', side_effect=AssertionError('do not unlink database/WAL/SHM')), mock.patch.object(
                db, '_backup_with_deadline', side_effect=bounded):
            rc = db.restore(self.path, self.source, isatty=True, env={}, stderr=err, stdout=out)
        self.assertEqual(rc, 0)
        self.assertEqual(len(calls), 2)
        copies = ledger_files(self.base, 'state.db.replaced-*')
        self.assertEqual(len(copies), 1)
        self.assertEqual(out.getvalue(), f'restored {self.source}; previous ledger saved as {copies[0]}\n')
        with contextlib.closing(sqlite3.connect(self.path)) as restored:
            self.assertEqual(state(restored), original)
        self.assertEqual(self.source.read_bytes(), source_bytes)
        conn = db.connect(self.path)
        self.assertEqual(conn.execute('PRAGMA user_version').fetchone()[0], 2)  # 0->1 copy, then 1->2
        conn.close()
        snapshots = ledger_files(self.base, 'state.db.pre-so-*')
        self.assertEqual(len(snapshots), 1)
        self.assertTrue(copies[0].exists())
        with contextlib.closing(sqlite3.connect(snapshots[0])) as saved:
            self.assertEqual(state(saved), original)

    def test_b13_restore_wal_conversion_waits_for_reserved_peer(self):
        """A peer's RESERVED lock during restore delays the WAL conversion; it does not fail it."""
        with contextlib.closing(sqlite3.connect(self.path, isolation_level=None)) as raw:
            self.assertEqual(raw.execute('PRAGMA journal_mode=DELETE').fetchone()[0], 'delete')
        take_lock, locked, attempted = (threading.Event() for _ in range(3))
        pragma_attempts, peer_errors = [], []
        real_connect = sqlite3.connect

        class Observe(sqlite3.Connection):
            def execute(self, sql, *args, **kwargs):
                if ' '.join(str(sql).split()).upper() == 'PRAGMA JOURNAL_MODE=WAL':
                    pragma_attempts.append(1)
                    attempted.set()
                return super().execute(sql, *args, **kwargs)

        def opener(*args, **kwargs):
            kwargs['factory'] = Observe
            return real_connect(*args, **kwargs)

        def peer():
            try:
                conn = sqlite3.connect(self.path, isolation_level=None, timeout=0)
                try:
                    self.assertTrue(take_lock.wait(10.0))
                    conn.execute('BEGIN IMMEDIATE')
                    locked.set()
                    self.assertTrue(attempted.wait(10.0))
                    time.sleep(.1)  # hold RESERVED across the first retries, then let the conversion in
                    conn.execute('ROLLBACK')
                finally:
                    conn.close()
            except BaseException as error:  # noqa: BLE001 - reported by the parent assertion
                peer_errors.append(error)

        real_replacement = db._replacement_before_restore

        def replacement(path, source, stderr):
            take_lock.set()
            self.assertTrue(locked.wait(10.0))
            return real_replacement(path, source, stderr)

        thread = threading.Thread(target=peer)
        thread.start()
        try:
            with mock.patch.object(db, '_replacement_before_restore', replacement), \
                    mock.patch.object(db.sqlite3, 'connect', side_effect=opener):
                rc, err, out = restore_call(self.path, self.source)
        finally:
            thread.join(20.0)
        self.assertFalse(thread.is_alive())
        self.assertEqual(peer_errors, [])
        self.assertEqual(rc, 0, err)
        self.assertGreaterEqual(len(pragma_attempts), 2)  # the first attempt met RESERVED and was retried
        self.assertIn('restored', out)
        with contextlib.closing(sqlite3.connect(self.path)) as restored:
            self.assertEqual(restored.execute('PRAGMA journal_mode').fetchone()[0], 'wal')
            self.assertEqual(restored.execute('SELECT name FROM sessions').fetchall(), [('original',)])


def iter_cursor(rows):
    """Minimal consumed-cursor stand-in for observing checkpoint result rows."""
    class Result:
        def fetchone(self):
            return rows[0] if rows else None
        def fetchall(self):
            return rows
    return Result()


class TestSeatMigrationConcurrency(unittest.TestCase):
    """AC62/AC63: S1 process-level evidence for concurrent connect and the post-copy/pre-commit kill."""

    def legacy(self, path, project=None):
        conn = sqlite3.connect(path, isolation_level=None)
        conn.execute('CREATE TABLE sessions(name TEXT PRIMARY KEY, harness TEXT NOT NULL, native_id TEXT NOT NULL,'
                     ' socket TEXT, cwd TEXT, project_id TEXT, last_model TEXT, model_source TEXT, tier TEXT,'
                     ' last_seen REAL, UNIQUE(harness, native_id))')
        conn.execute("INSERT INTO sessions(name,harness,native_id,project_id,last_model) VALUES('original',"
                     "'claude','orig1',?,'m')", (project,))
        conn.execute('CREATE TABLE conversations(id TEXT PRIMARY KEY, project_id TEXT, cross_project INTEGER,'
                     ' batches_granted INTEGER, hops_used INTEGER, max_hops INTEGER)')
        conn.execute("INSERT INTO conversations VALUES('c','proj',0,1,0,6)")
        conn.commit()
        conn.close()

    def test_b08_two_connects(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            path = base / 'state.db'
            self.legacy(path)
            (base / 'roster.toml').write_text('this is not toml [[[')
            script = '''
import sys
sys.path.insert(0, "tests")
from anjirlib.core import db
conn = db.connect(sys.argv[1])
assert conn.execute("PRAGMA user_version").fetchone()[0] == 2
conn.close()
'''
            processes = [subprocess.Popen([sys.executable, '-B', '-c', script, str(path)], cwd=ROOT,
                                          stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                          text=True) for _ in range(2)]
            outputs = []
            for process in processes:
                out, err = process.communicate(timeout=10)
                outputs.append((process.returncode, out, err))
            self.assertTrue(all(code == 0 for code, _, _ in outputs), outputs)
            self.assertTrue(all('duplicate column' not in err for _, _, err in outputs), outputs)
            # SO2a §3.4: an invalid roster no longer defers; each process skips the import once and the
            # seat migration completes with S empty. No deferred warning is printed.
            for _, _, err in outputs:
                self.assertEqual(err.count('seat migration deferred'), 0, err)
            self.assertGreaterEqual(sum(err.count('roster.toml not imported') for _, _, err in outputs), 1)
            self.assertEqual(len(list(base.glob('state.db.pre-so-*'))), 1)  # exactly one safety copy
            conn = sqlite3.connect(path)
            self.assertEqual(conn.execute('PRAGMA user_version').fetchone()[0], 2)
            self.assertEqual(conn.execute("SELECT COUNT(*) FROM events WHERE kind='so_snapshot'").fetchone()[0], 1)
            conn.close()
            db.connect(path).close()  # further connect writes no new copy
            self.assertEqual(len(list(base.glob('state.db.pre-so-*'))), 1)

    def _current_delete_ledger(self, path, version=2):
        """A fully initialized ledger forced back to rollback mode for WAL-conversion tests."""
        conn = db.connect(path)
        conn.close()
        raw = sqlite3.connect(path, isolation_level=None)
        try:
            raw.execute('PRAGMA journal_mode=DELETE')
            raw.execute(f'PRAGMA user_version={version}')
        finally:
            raw.close()

    def test_b08_wal_conversion_retries_reserved_peer(self):
        """The peer takes RESERVED after our schema COMMIT but before the WAL conversion."""
        with tempfile.TemporaryDirectory() as tmp:
            path = str(Path(tmp) / 'state.db')
            self._current_delete_ledger(path)
            gates = {'holder_pragma': threading.Event(), 'second_locked': threading.Event()}
            labels, errors = {}, {}
            case = self
            real_apply = db._apply_schema

            class Conn:
                def __init__(self, real):
                    object.__setattr__(self, '_real', real)
                    object.__setattr__(self, '_label', labels[threading.get_ident()])

                def __getattr__(self, name):
                    return getattr(object.__getattribute__(self, '_real'), name)

                def __setattr__(self, name, value):
                    object.__setattr__(object.__getattribute__(self, '_real'), name, value)

                def execute(self, sql, *args):
                    label = object.__getattribute__(self, '_label')
                    real = object.__getattribute__(self, '_real')
                    upper = ' '.join(str(sql).split()).upper()
                    if label == 'holder' and upper == 'PRAGMA JOURNAL_MODE=WAL':
                        gates['holder_pragma'].set()
                        # Only a real hang fails: on a loaded host the second thread may take a while.
                        case.assertTrue(gates['second_locked'].wait(10.0))
                    cursor = real.execute(sql, *args)
                    if label == 'second' and upper == 'BEGIN IMMEDIATE':
                        gates['second_locked'].set()
                    return cursor

            class Shim:
                def __getattr__(self, name):
                    return getattr(sqlite3, name)

                def connect(self, *args, **kwargs):
                    return Conn(sqlite3.connect(*args, **kwargs))

            def apply(conn):
                if getattr(conn, '_label') == 'second':
                    case.assertTrue(gates['holder_pragma'].wait(10.0))
                    time.sleep(.1)  # keep its BEGIN IMMEDIATE transaction open across holder's first try
                return real_apply(conn)

            def worker(label):
                labels[threading.get_ident()] = label
                try:
                    db.connect(path).close()
                except BaseException as error:  # noqa: BLE001 - reported by the parent assertion
                    errors[label] = error

            with mock.patch.object(db, '_apply_schema', apply), mock.patch.object(db, 'sqlite3', Shim()):
                holder = threading.Thread(target=worker, args=('holder',))
                holder.start()
                self.assertTrue(gates['holder_pragma'].wait(10.0))
                second = threading.Thread(target=worker, args=('second',))
                second.start()
                holder.join(20.0)
                second.join(20.0)
            self.assertFalse(holder.is_alive())
            self.assertFalse(second.is_alive())
            self.assertEqual(errors, {})

    def test_b08_wal_conversion_reraises_non_busy_without_retry(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = str(Path(tmp) / 'state.db')
            self._current_delete_ledger(path, version=-1)
            calls = []

            class Conn:
                def __init__(self, real):
                    object.__setattr__(self, '_real', real)

                def __getattr__(self, name):
                    return getattr(object.__getattribute__(self, '_real'), name)

                def __setattr__(self, name, value):
                    object.__setattr__(object.__getattribute__(self, '_real'), name, value)

                def execute(self, sql, *args):
                    if ' '.join(str(sql).split()).upper() == 'PRAGMA JOURNAL_MODE=WAL':
                        calls.append(sql)
                        raise sqlite3.OperationalError('injected malformed pragma')
                    return object.__getattribute__(self, '_real').execute(sql, *args)

            class Shim:
                def __getattr__(self, name):
                    return getattr(sqlite3, name)

                def connect(self, *args, **kwargs):
                    return Conn(sqlite3.connect(*args, **kwargs))

            with mock.patch.object(db, 'PROJECTS_SCHEMA', ''), mock.patch.object(db, 'sqlite3', Shim()), \
                    mock.patch.object(db.time, 'sleep') as sleeper:
                with self.assertRaisesRegex(sqlite3.OperationalError, 'injected malformed pragma'):
                    db.connect(path, timeout=.05)
            self.assertEqual(len(calls), 1)  # one attempt proves no retry, without a wall-clock bound
            sleeper.assert_not_called()

    def test_b08_wal_conversion_rejects_a_non_wal_result(self):
        """A pragma that returns without converting must fail, not pass for a WAL ledger."""
        with tempfile.TemporaryDirectory() as tmp:
            path = str(Path(tmp) / 'state.db')
            self._current_delete_ledger(path, version=-1)
            calls = []

            class Cursor:
                def fetchone(self):
                    return ('delete',)

            class Conn:
                def __init__(self, real):
                    object.__setattr__(self, '_real', real)

                def __getattr__(self, name):
                    return getattr(object.__getattribute__(self, '_real'), name)

                def __setattr__(self, name, value):
                    object.__setattr__(object.__getattribute__(self, '_real'), name, value)

                def execute(self, sql, *args):
                    if ' '.join(str(sql).split()).upper() == 'PRAGMA JOURNAL_MODE=WAL':
                        calls.append(sql)
                        return Cursor()  # a silent no-op: the ledger stays in rollback mode
                    return object.__getattribute__(self, '_real').execute(sql, *args)

            class Shim:
                def __getattr__(self, name):
                    return getattr(sqlite3, name)

                def connect(self, *args, **kwargs):
                    return Conn(sqlite3.connect(*args, **kwargs))

            with mock.patch.object(db, 'PROJECTS_SCHEMA', ''), mock.patch.object(db, 'sqlite3', Shim()):
                with self.assertRaisesRegex(sqlite3.OperationalError, 'was not applied'):
                    db.connect(path, timeout=.05)
            self.assertEqual(len(calls), 1)

    def test_b08_wal_conversion_gives_up_after_timeout(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = str(Path(tmp) / 'state.db')
            self._current_delete_ledger(path, version=-1)
            holder = sqlite3.connect(path, isolation_level=None)
            try:
                holder.execute('BEGIN IMMEDIATE')
                started = time.monotonic()
                # SO2a §3.4: `connect` proves the ledger writable (config_store.ensure) before the WAL
                # conversion, so a held write lock is first reported there as a named exit-2 diagnostic.
                with mock.patch.object(db, 'PROJECTS_SCHEMA', ''):
                    with self.assertRaisesRegex(AnjirError, 'not writable: database is locked'):
                        db.connect(path, timeout=.05)
                self.assertGreaterEqual(time.monotonic() - started, .04)
                # PX8 §11: with that readiness step out of the way, the WAL conversion itself gives up after
                # the connect timeout instead of hanging, with the sqlite lock error.
                started = time.monotonic()
                with mock.patch.object(db, 'PROJECTS_SCHEMA', ''), \
                        mock.patch('anjirlib.core.config_store.ensure', return_value=None):
                    with self.assertRaisesRegex(sqlite3.OperationalError, 'locked|busy'):
                        db.connect(path, timeout=.05)
                self.assertGreaterEqual(time.monotonic() - started, .04)
            finally:
                holder.execute('ROLLBACK')
                holder.close()

    def test_b09_crash_copy_commit(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            path = base / 'state.db'
            self.legacy(path, project='proj')
            (base / 'roster.toml').write_text('[seats.original]\nnickname="O"\nposition="P"\n')
            script = '''
import os, sqlite3, sys
from pathlib import Path
from anjirlib.core import db
p = Path(sys.argv[1])
real = db._backup_with_deadline
def kill_after_copy(source, destination, deadline=2.0):
    real(source, destination, deadline)
    os._exit(7)  # die after the complete copy, before the commit
import unittest.mock as mock
with mock.patch.object(db, "_backup_with_deadline", side_effect=kill_after_copy):
    db.connect(str(p))
raise SystemExit(3)  # unreachable
'''
            result = subprocess.run([sys.executable, '-B', '-c', script, str(path)], cwd=ROOT,
                                    stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=10)
            self.assertEqual(result.returncode, 7, result.stdout + result.stderr)
            copies = list(base.glob('state.db.pre-so-*'))
            self.assertEqual(len(copies), 1)
            conn = sqlite3.connect(path)
            self.assertEqual(conn.execute('PRAGMA user_version').fetchone()[0], 0)  # unchanged ledger
            self.assertEqual(conn.execute('SELECT name FROM sessions').fetchall(), [('original',)])
            self.assertEqual(conn.execute('PRAGMA integrity_check').fetchone()[0], 'ok')
            conn.close()
            with contextlib.closing(sqlite3.connect(copies[0])) as saved:
                self.assertEqual(saved.execute('SELECT name FROM sessions').fetchall(), [('original',)])
            db.connect(path).close()  # retry migrates (0->1 takes a second copy, then 1->2)
            conn = sqlite3.connect(path)
            self.assertEqual(conn.execute('PRAGMA user_version').fetchone()[0], 2)
            conn.close()
            self.assertEqual(len(list(base.glob('state.db.pre-so-*'))), 2)  # both complete copies remain
