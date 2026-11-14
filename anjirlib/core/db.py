"""SQLite ledger (foundation spec AD2): schema, migrations, connections, transactions, events."""
import contextlib, contextvars, datetime, json, math, os, re, sqlite3, sys, time, urllib.parse
from pathlib import Path

from .errors import AnjirError
from . import paths

SO_SCHEMA_0 = 0
SO_SCHEMA_1 = 1
SO_SCHEMA_2 = 2

# SO §3.9: the call-scoped installation-seat scope `handoffs._seat_of` reads. It lives here (not in
# occupancy) so `handoffs` can read it without importing occupancy (frozen F10 import rule).
party_scope = contextvars.ContextVar("anjir_party_scope", default=None)

_deferred_suppressed = 0


def occupancy_module():
    """SO §3.6 call-time occupancy seam for `sessions`: the frozen F6 import rule keeps sessions on
    stdlib + adapters/db/errors, and db already resolves the occupancy module at call time
    (`connect`, `_readonly_guard`), so `_bind_session`/`occupy` reach `occupancy.on_bind` through it."""
    from . import occupancy
    return occupancy


def suppress_deferred_warning():
    """Hook entry points bracket their connect in this: a hook never prints the deferred warning (D14)."""
    global _deferred_suppressed
    _deferred_suppressed += 1


def release_deferred_warning():
    global _deferred_suppressed
    _deferred_suppressed -= 1


def deferred_suppressed():
    return _deferred_suppressed > 0

PROJECTS_SCHEMA = """CREATE TABLE IF NOT EXISTS projects(
  project_id TEXT PRIMARY KEY, file TEXT, seen_at REAL NOT NULL, origin TEXT);"""

# SO §3.6/§3.13: the seat occupancy ledger, created by the 0→1 schema stage and ensured again by
# the 1→2 seat migration (a version-1 ledger copied by an earlier build lacks it).
OCCUPANCIES_SCHEMA = """
CREATE TABLE IF NOT EXISTS occupancies(
  id TEXT PRIMARY KEY, seat TEXT NOT NULL, project_id TEXT NOT NULL, actor TEXT,
  harness TEXT NOT NULL, native_id TEXT NOT NULL, model TEXT,
  state TEXT NOT NULL DEFAULT 'active', started_at REAL NOT NULL, started_by TEXT NOT NULL,
  ended_at REAL, ended_reason TEXT, config_hash TEXT);
CREATE INDEX IF NOT EXISTS occupancies_seat ON occupancies(seat, project_id, state);
CREATE INDEX IF NOT EXISTS occupancies_runtime ON occupancies(harness, native_id, state);
"""

SCHEMA = PROJECTS_SCHEMA + OCCUPANCIES_SCHEMA + """
CREATE TABLE IF NOT EXISTS sessions(
  name TEXT PRIMARY KEY, harness TEXT NOT NULL, native_id TEXT NOT NULL, socket TEXT, cwd TEXT,
  project_id TEXT, last_model TEXT, model_source TEXT, tier TEXT, last_seen REAL,
  UNIQUE(harness, native_id));
CREATE TABLE IF NOT EXISTS conversations(
  id TEXT PRIMARY KEY, project_id TEXT, cross_project INTEGER NOT NULL DEFAULT 0,
  max_hops INTEGER NOT NULL DEFAULT 6, peer_extensions INTEGER NOT NULL DEFAULT 1,
  hops_used INTEGER NOT NULL DEFAULT 0, batches_granted INTEGER NOT NULL DEFAULT 1,
  peer_extensions_used INTEGER NOT NULL DEFAULT 0, state TEXT NOT NULL DEFAULT 'open', created_at REAL, hops_auto INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS messages(
  msg_id TEXT NOT NULL, recipient TEXT NOT NULL, conv_id TEXT NOT NULL, sender TEXT NOT NULL,
  sender_model TEXT, sender_tier TEXT, reply_to TEXT, body TEXT NOT NULL, status TEXT NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0, error TEXT, answered_by TEXT, hop INTEGER, created_at REAL, updated_at REAL, resend_of TEXT, expects_reply INTEGER NOT NULL DEFAULT 1,
  deadline_at REAL, late INTEGER NOT NULL DEFAULT 0, recipient_log_offset INTEGER, kind TEXT NOT NULL DEFAULT 'message',
  asks_verdict INTEGER NOT NULL DEFAULT 0, verdict TEXT, verdict_superseded_by TEXT, verdict_waived INTEGER NOT NULL DEFAULT 0, verdict_adopted_by TEXT,
  sender_occupancy TEXT,
  PRIMARY KEY(msg_id, recipient));
CREATE TABLE IF NOT EXISTS events(
  id INTEGER PRIMARY KEY, at REAL, kind TEXT, conv_id TEXT, msg_id TEXT, project_id TEXT, detail TEXT);
CREATE TABLE IF NOT EXISTS notices(
  msg_id TEXT NOT NULL, recipient TEXT NOT NULL, condition TEXT NOT NULL, notice_msg_id TEXT, sent_at REAL,
  PRIMARY KEY(msg_id, recipient, condition));
CREATE TABLE IF NOT EXISTS handovers(
  id TEXT PRIMARY KEY, seat TEXT NOT NULL, from_name TEXT NOT NULL, from_harness TEXT NOT NULL,
  from_native TEXT NOT NULL, file TEXT NOT NULL, model TEXT, permission_mode TEXT NOT NULL DEFAULT 'auto',
  to_name TEXT, backup TEXT, state TEXT NOT NULL DEFAULT 'open', reason TEXT, accepted_by TEXT,
  created_at REAL NOT NULL, updated_at REAL NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS handovers_open_seat ON handovers(seat) WHERE state='open';
CREATE TABLE IF NOT EXISTS handover_notices(
  offer_id TEXT NOT NULL, condition TEXT NOT NULL, recipient TEXT, state TEXT NOT NULL, claimed_at REAL NOT NULL,
  PRIMARY KEY(offer_id, condition));
CREATE TABLE IF NOT EXISTS handoffs(
  id TEXT PRIMARY KEY, key TEXT, project_id TEXT, cwd TEXT,
  author_harness TEXT, author_native TEXT, author_name TEXT,
  title TEXT NOT NULL, body TEXT NOT NULL, state TEXT NOT NULL DEFAULT 'open',
  claimed_by TEXT, claimed_harness TEXT, claimed_native TEXT, created_at REAL NOT NULL, updated_at REAL NOT NULL,
  author_occupancy TEXT);
CREATE UNIQUE INDEX IF NOT EXISTS handoffs_open_key ON handoffs(key) WHERE state='open' AND key IS NOT NULL;
CREATE TABLE IF NOT EXISTS lineages(
  key TEXT PRIMARY KEY, harness TEXT NOT NULL, native_id TEXT NOT NULL, transcript TEXT, updated_at REAL NOT NULL);
CREATE TABLE IF NOT EXISTS seat_runs(
  id TEXT PRIMARY KEY, slice TEXT NOT NULL, phase TEXT NOT NULL, seat TEXT NOT NULL, model TEXT NOT NULL,
  project_id TEXT, command TEXT NOT NULL, cwd TEXT NOT NULL, log TEXT NOT NULL,
  started_at REAL NOT NULL, ended_at REAL, exit_code INTEGER, verdict TEXT, verdict_line TEXT, override_reason TEXT,
  actor TEXT, seat_address TEXT, harness_ref TEXT,
  kind TEXT, sandbox_backend TEXT, write_list_hash TEXT, write_list_json TEXT, self_test TEXT,
  self_test_detail TEXT, recorder_marker TEXT, recorder_peak_rate INTEGER, pi_session_dir TEXT,
  run_area TEXT, refusal_reason TEXT, host_platform TEXT, runner_pid INTEGER, leader_pid INTEGER,
  process_group INTEGER, leader_started_at REAL,
  pf_json TEXT, containment TEXT, containment_checked_at REAL,
  containment_detail TEXT);
CREATE INDEX IF NOT EXISTS seat_runs_slice ON seat_runs(slice, started_at);
CREATE TABLE IF NOT EXISTS seat_write_reports(
  id INTEGER PRIMARY KEY, run_id TEXT NOT NULL, project_id TEXT,
  class TEXT NOT NULL CHECK(class IN ('denied','expected-denied','allowed-shared','unresolved')),
  process TEXT, pid INTEGER, operation TEXT NOT NULL, path TEXT, at REAL NOT NULL,
  late INTEGER NOT NULL DEFAULT 0, count INTEGER NOT NULL DEFAULT 1, detail TEXT,
  source_key TEXT NOT NULL UNIQUE);
CREATE INDEX IF NOT EXISTS seat_write_reports_project ON seat_write_reports(project_id, run_id, at, id);
CREATE TABLE IF NOT EXISTS seat_recorder_cursors(
  source TEXT PRIMARY KEY, device INTEGER, inode INTEGER, generation TEXT NOT NULL,
  byte_offset INTEGER NOT NULL, updated_at REAL NOT NULL);
""" + """
CREATE TABLE IF NOT EXISTS competence_events(
  id TEXT PRIMARY KEY, machine TEXT NOT NULL, at REAL NOT NULL, kind TEXT NOT NULL, actor TEXT NOT NULL,
  model TEXT NOT NULL, stack TEXT, tier TEXT, project_id TEXT, source TEXT, result TEXT, slice TEXT, phase TEXT,
  seat TEXT, seat_run TEXT, subject_run TEXT, "by" TEXT, detail TEXT);
CREATE INDEX IF NOT EXISTS competence_events_cell ON competence_events(actor, stack, tier, at, id);
CREATE INDEX IF NOT EXISTS competence_events_run ON competence_events(seat_run);
CREATE UNIQUE INDEX IF NOT EXISTS competence_events_auto ON competence_events(kind, seat_run, COALESCE(subject_run, ''))
  WHERE seat_run IS NOT NULL;
CREATE TRIGGER IF NOT EXISTS competence_events_no_update BEFORE UPDATE ON competence_events
BEGIN SELECT RAISE(ABORT, 'competence_events is append-only'); END;
CREATE TRIGGER IF NOT EXISTS competence_events_no_delete BEFORE DELETE ON competence_events
BEGIN SELECT RAISE(ABORT, 'competence_events is append-only'); END;
"""

# PF R3: the additive PF ledger stage. PX8 owns `seat_runs.kind` (NULL or `seat` executed, `refusal`, the PM
# kind; see MIGRATIONS), so PF adds no `kind` column of its own; the four nullable PF/containment columns are
# written only by the runner/`seat-run-check`. `pf_metadata` is a singleton row holding the immutable P4
# activation cutoff (Task 5); Task 1 creates the table and never inserts into it.
PF_COLUMNS = (("pf_json", "TEXT"), ("containment", "TEXT"),
              ("containment_checked_at", "REAL"), ("containment_detail", "TEXT"))
PF_METADATA_SCHEMA = """CREATE TABLE IF NOT EXISTS pf_metadata(
  singleton INTEGER PRIMARY KEY CHECK(singleton=1), p4_active_since REAL NOT NULL);
"""
MIGRATIONS = (("conversations", "hops_auto", "INTEGER NOT NULL DEFAULT 1"),  # spec §9
              ("conversations", "project_id", "TEXT"),  # SO §3.13: minimal legacy ledgers lack these
              ("conversations", "cross_project", "INTEGER NOT NULL DEFAULT 0"),
              ("sessions", "project_id", "TEXT"), ("sessions", "last_model", "TEXT"),
              ("sessions", "last_seen", "REAL"),
              ("messages", "resend_of", "TEXT"), ("messages", "expects_reply", "INTEGER NOT NULL DEFAULT 1"),
              ("messages", "deadline_at", "REAL"), ("messages", "late", "INTEGER NOT NULL DEFAULT 0"),  # B2a §7
              ("messages", "recipient_log_offset", "INTEGER"), ("messages", "kind", "TEXT NOT NULL DEFAULT 'message'"),
              ("messages", "asks_verdict", "INTEGER NOT NULL DEFAULT 0"), ("messages", "verdict", "TEXT"),  # B2b §8
              ("messages", "verdict_superseded_by", "TEXT"), ("messages", "verdict_waived", "INTEGER NOT NULL DEFAULT 0"),
              ("messages", "verdict_adopted_by", "TEXT"),
              ("seat_runs", "override_reason", "TEXT"),
              # SO §3.7: nullable run actor/address/context pointers; existing rows keep nulls.
              ("seat_runs", "actor", "TEXT"), ("seat_runs", "seat_address", "TEXT"),
              ("seat_runs", "harness_ref", "TEXT"),
              # SO §3.11: nullable occupancy provenance on new message/handoff writes; historical rows stay null.
              ("messages", "sender_occupancy", "TEXT"), ("handoffs", "author_occupancy", "TEXT"),
              # PX8 §11: additive containment ledger columns; no SO version bump and no backfill.
              ("seat_runs", "kind", "TEXT"), ("seat_runs", "sandbox_backend", "TEXT"),
              ("seat_runs", "write_list_hash", "TEXT"), ("seat_runs", "write_list_json", "TEXT"),
              ("seat_runs", "self_test", "TEXT"), ("seat_runs", "self_test_detail", "TEXT"),
              ("seat_runs", "recorder_marker", "TEXT"), ("seat_runs", "recorder_peak_rate", "INTEGER"),
              ("seat_runs", "pi_session_dir", "TEXT"), ("seat_runs", "run_area", "TEXT"),
              ("seat_runs", "refusal_reason", "TEXT"), ("seat_runs", "host_platform", "TEXT"),
              ("seat_runs", "runner_pid", "INTEGER"), ("seat_runs", "leader_pid", "INTEGER"),
              ("seat_runs", "process_group", "INTEGER"), ("seat_runs", "leader_started_at", "REAL"),
              # MP2 R1: additive, nullable event ownership; no SO version bump and no historical backfill.
              ("events", "project_id", "TEXT"),
              # COMPETENCE R2: nullable task labels on the executed row; no version bump and no backfill.
              ("seat_runs", "stack", "TEXT"), ("seat_runs", "tier", "TEXT"),
              # VERDICT-GUARD C1: the optional task id whose Claude review history is counted per task; additive
              # and nullable, so an old ledger gains the column and no existing row is rewritten.
              ("seat_runs", "task", "TEXT"))


def db_path():
    """SO2a §3.1: the served state filename from the path service (ANJIR_DB, then bootstrap, then home)."""
    return paths.state_file()


def _backup_with_deadline(source, destination, deadline=2.0):
    """Bound SQLite's busy retry loop; connection timeout alone does not bound backup."""
    end = time.monotonic() + deadline

    def progress(status, remaining, total):
        if time.monotonic() >= end:
            raise TimeoutError(f"backup deadline {deadline}s exceeded; status={status}")

    source.backup(destination, pages=128, sleep=0.05, progress=progress)


def _snapshot_before_so(path, conn):
    """Copy committed version-zero data while conn owns the migration write lock."""
    # Do not back up conn itself: its BEGIN IMMEDIATE makes that source busy forever.
    # An exclusive reservation also prevents overwriting a previous completed copy.
    while True:
        stamp = datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%S%fZ')
        output = f"{path}.pre-so-{stamp}-{os.getpid()}"
        try:
            fd = os.open(output, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        except FileExistsError:
            continue
        os.close(fd)
        break
    try:
        uri = Path(path).resolve().as_uri() + '?mode=ro'
        with contextlib.closing(sqlite3.connect(uri, uri=True, isolation_level=None)) as source:
            with contextlib.closing(sqlite3.connect(output, isolation_level=None)) as destination:
                _backup_with_deadline(source, destination)
        # Close the completed copy before validating it independently.
        with contextlib.closing(sqlite3.connect(Path(output).resolve().as_uri() + '?mode=ro',
                                               uri=True, isolation_level=None)) as saved:
            if saved.execute('PRAGMA integrity_check').fetchall() != [('ok',)]:
                raise sqlite3.DatabaseError('snapshot integrity check failed')
            saved.execute('SELECT * FROM sessions LIMIT 1')
            if saved.execute('PRAGMA user_version').fetchone()[0] != SO_SCHEMA_0:
                raise sqlite3.DatabaseError('snapshot is not version 0')
        return output
    except BaseException:
        try:
            os.unlink(output)
        except OSError as cleanup:
            print(f"SO snapshot partial file retained: {output}: {cleanup}", file=sys.stderr)
        raise


def _replacement_before_restore(path, source, stderr):
    """Save a complete recovery ledger without overwriting any earlier copy."""
    while True:
        stamp = datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%S%fZ')
        output = f'{path}.replaced-{stamp}-{os.getpid()}'
        try:
            fd = os.open(output, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        except FileExistsError:
            continue
        os.close(fd)
        break
    try:
        with contextlib.closing(sqlite3.connect(output, timeout=0, isolation_level=None)) as saved:
            _backup_with_deadline(source, saved)
        with contextlib.closing(sqlite3.connect(Path(output).resolve().as_uri() + '?mode=ro',
                                               uri=True, timeout=0, isolation_level=None)) as saved:
            _validate_restore_ledger(saved)
        return output
    except BaseException:
        try:
            os.unlink(output)
        except OSError as cleanup:
            print(f'restore partial file retained: {output}: {cleanup}', file=stderr)
        raise


def _validate_restore_ledger(conn):
    if conn.execute('PRAGMA integrity_check').fetchall() != [('ok',)]:
        raise sqlite3.DatabaseError('integrity check failed')
    conn.execute('SELECT * FROM sessions LIMIT 1')


def _restore_busy(error):
    code = getattr(error, 'sqlite_errorcode', 0) & 0xff
    return (isinstance(error, TimeoutError) or code in (sqlite3.SQLITE_BUSY, sqlite3.SQLITE_LOCKED)
            or 'in use' in str(error).lower())


def restore(path, source, *, isatty, env, stderr, stdout):
    """Terminal-only replacement using raw connections; never migrate either ledger."""
    from . import protocol  # protocol itself imports db; resolve authority at call time

    if not protocol.by_user_allowed(isatty=isatty, env=env):
        print("restore needs the user's terminal (AD8)", file=stderr)
        return 2
    if not os.path.isfile(path):
        print('state.db does not exist', file=stderr)
        return 2
    with contextlib.ExitStack() as stack:
        try:
            source_path = Path(source).resolve()
            for served in (Path(path), Path(str(path) + '-wal'), Path(str(path) + '-shm')):
                if source_path == served.resolve() or (served.exists() and source_path.exists()
                                                       and os.path.samefile(source_path, served)):
                    raise ValueError('source is the served database or its WAL/SHM')
            src = stack.enter_context(contextlib.closing(sqlite3.connect(
                source_path.as_uri() + '?mode=ro', uri=True, timeout=0, isolation_level=None)))
            _validate_restore_ledger(src)
        except (OSError, ValueError, sqlite3.Error) as error:
            print(f'invalid restore source: {error}', file=stderr)
            return 2
        print('restore: writes made between the replacement copy and restore write are in neither file', file=stderr)
        try:
            dst = stack.enter_context(contextlib.closing(sqlite3.connect(
                Path(path).resolve().as_uri() + '?mode=rw', uri=True, timeout=0, isolation_level=None)))
            dst.execute('BEGIN IMMEDIATE')
            dst.execute('ROLLBACK')
        except (OSError, sqlite3.Error):
            print('state.db is in use', file=stderr)
            return 2
        try:
            replacement = _replacement_before_restore(path, dst, stderr)
        except (OSError, sqlite3.Error, TimeoutError) as error:
            print(f'restore copy failed: {error}', file=stderr)
            return 2
        try:
            # WAL permits existing readers to finish on their old snapshot. A peer first connector
            # holding RESERVED bypasses the busy handler here too, so retry within the copy deadline.
            _set_wal_journal_mode(dst, 2.0)
            _backup_with_deadline(src, dst)
            _validate_restore_ledger(dst)
            dst.execute('PRAGMA busy_timeout=2000')
            pending = dst.execute('PRAGMA wal_checkpoint(TRUNCATE)').fetchone()[0] != 0
        except (OSError, sqlite3.Error, TimeoutError) as error:
            if _restore_busy(error):
                print(f'state.db is in use; previous ledger saved as {replacement}', file=stderr)
            else:
                print(f'restore failed: {error}; previous ledger saved as {replacement}', file=stderr)
            return 2
        if pending:
            print('restore complete; WAL checkpoint pending: a reader is active', file=stderr)
        print(f'restored {source}; previous ledger saved as {replacement}', file=stdout)
        return 0


def _split_statements(sql):
    """Split complete SQL statements without executescript's implicit COMMIT."""
    statement = ''
    for char in sql:
        statement += char
        if char == ';' and sqlite3.complete_statement(statement):
            yield statement.strip()
            statement = ''
    if statement.strip():
        raise sqlite3.DatabaseError('incomplete schema statement')


def normalize_v1_schema(conn):
    """A version-1 ledger copied by an earlier build may lack SO schema; make it whole before 1→2."""
    _apply_schema(conn)


def _schema_statements():
    """Split complete SQL statements without executescript's implicit COMMIT."""
    return _split_statements(SCHEMA)


def _apply_schema(conn):
    """Apply the SO schema, checked column migrations, indexes and the legacy hops_auto backfill.
    Idempotent: safe on a version-1 ledger copied by an earlier build that lacks some of it."""
    for statement in _schema_statements():
        conn.execute(statement)
    for table, col, decl in MIGRATIONS:
        columns = {row[1] for row in conn.execute(f'PRAGMA table_info({table})')}
        if col not in columns:
            conn.execute(f'ALTER TABLE {table} ADD COLUMN {col} {decl}')
            if col == 'hops_auto':
                # Legacy grants were at base 6; never multiply retroactively.
                conn.execute('UPDATE conversations SET hops_auto=0 WHERE batches_granted>1 OR hops_used>=max_hops')
    conn.execute('CREATE INDEX IF NOT EXISTS messages_verdict ON messages(verdict, conv_id)')
    conn.execute('CREATE INDEX IF NOT EXISTS messages_pair ON messages(conv_id, sender, recipient)')


_SCHEMA_OBJECT = re.compile(r'CREATE\s+(?:UNIQUE\s+)?(?:TABLE|INDEX)\s+IF NOT EXISTS\s+(\w+)')


def _schema_complete(conn):
    """PF F1 on PX8 §11: True when the ledger is already in WAL mode and has every SO/PX8 table, index and
    migrated column.

    This is the read-only probe that keeps an already-converted, complete version-2 ledger off the write path:
    the PX8 additive stage in `connect` takes `BEGIN IMMEDIATE` only when something is missing or the journal
    still has to be converted (the case its lock serializes between two first connectors), so a plain writable
    `connect` on a settled ledger never waits for another writer. It reads `PRAGMA journal_mode`,
    `sqlite_master` and `PRAGMA table_info` only; an unreadable probe reports incomplete and the stage runs the
    slow way.
    """
    try:
        if str(conn.execute('PRAGMA journal_mode').fetchone()[0]).lower() != 'wal':
            return False
        names = {row[0] for row in conn.execute("SELECT name FROM sqlite_master WHERE type IN ('table','index')")}
        wanted = set(_SCHEMA_OBJECT.findall(SCHEMA)) | {'messages_verdict', 'messages_pair'}
        if not wanted <= names:
            return False
        have = {}
        for table, col, _decl in MIGRATIONS:
            if table not in have:
                have[table] = {row[1] for row in conn.execute(f'PRAGMA table_info({table})')}
            if col not in have[table]:
                return False
        return True
    except sqlite3.Error:
        return False


def _stage_so_schema(path, conn):
    """Serialize the safety copy and every pre-SO schema/data change atomically."""
    try:
        conn.execute('BEGIN IMMEDIATE')
        # Re-read under the lock: a competing connector may have completed the stage.
        version = conn.execute('PRAGMA user_version').fetchone()[0]
        if version == SO_SCHEMA_0:
            has_sessions = conn.execute(
                "SELECT 1 FROM sqlite_master WHERE type='table' AND name='sessions'").fetchone()
            snapshot = _snapshot_before_so(path, conn) if has_sessions else None
            _apply_schema(conn)
            if snapshot is not None:
                event(conn, 'so_snapshot', path=snapshot)
            conn.execute('PRAGMA user_version=1')
        conn.execute('COMMIT')
    except Exception as error:
        if conn.in_transaction:
            conn.execute('ROLLBACK')
        raise AnjirError(f'SO snapshot failed: {error}; no migration', 2) from error
    except BaseException:
        if conn.in_transaction:
            conn.execute('ROLLBACK')
        raise


def _readonly_guard(conn):
    """§3.13/§3.4 read-only two-state: refuse version 0 and any pending version 1 without a retired-file
    probe; version 2 reads. Config readiness is checked separately, without writes."""
    from . import occupancy
    if occupancy.readonly_decision(conn) != 'refuse':
        return
    raise AnjirError(occupancy.PREDATES_SEAT_MIGRATION, 2)


def readonly_uri(path, *, immutable=False):
    """SO2a Fix 8 (finding 2): a read-only SQLite URI for a filesystem path.

    The lexical absolute pathname is percent-encoded before the read-only parameters are appended, so a
    valid installation directory whose name contains `#`, `?` or `%` stays a filename instead of URI syntax
    (SQLite would otherwise open a truncated name, or create it). `os.path.abspath` is lexical: it never
    resolves a symlink, so a symlinked served path keeps its existing handling.
    """
    target = os.fspath(path)
    if target != ':memory:':
        target = urllib.parse.quote(os.path.abspath(target), safe='/')
    return f"file:{target}?mode=ro" + ("&immutable=1" if immutable else "")


def _set_wal_journal_mode(conn, timeout):
    """Convert a rollback journal after a peer's RESERVED lock clears.

    SQLite bypasses its busy handler for this lock upgrade, so connect's timeout does not
    otherwise cover this particular PRAGMA. The mode the pragma reports is the only proof the
    conversion happened; a silent no-op (for example a database that cannot use WAL) must not
    pass for success.
    """
    deadline = time.monotonic() + timeout
    while True:
        try:
            row = conn.execute('PRAGMA journal_mode=WAL').fetchone()
        except sqlite3.OperationalError as error:
            code = getattr(error, 'sqlite_errorcode', None)
            message = str(error).lower()
            if code not in (sqlite3.SQLITE_BUSY, sqlite3.SQLITE_LOCKED) and \
                    'locked' not in message and 'busy' not in message:
                raise
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise
            time.sleep(min(.01, remaining))
            continue
        mode = row[0] if row else None
        if str(mode).lower() != 'wal':
            raise sqlite3.OperationalError(
                f'journal_mode=WAL was not applied; the ledger reports {mode!r}')
        return


def _pf_complete(conn):
    """F1: True when the ledger already has every PF column and the `pf_metadata` table.

    This is the read-only probe that keeps an already-migrated ledger off the write path: `ensure_pf_schema`
    returns before `db.tx` (`BEGIN IMMEDIATE`) when this holds, so a plain writable `connect` on a complete
    ledger never waits for another writer. It reads `PRAGMA table_info` and `sqlite_master` only.
    """
    try:
        columns = {row[1] for row in conn.execute('PRAGMA table_info(seat_runs)')}
        if not {name for name, _ in PF_COLUMNS} <= columns:
            return False
        return conn.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name='pf_metadata'").fetchone() is not None
    except sqlite3.Error:
        return False  # an unreadable probe migrates the slow way; the stage reports its own error


def ensure_pf_schema(conn):
    """PF R3: add the PF columns and `pf_metadata` table in one transaction; additive only.

    Runs on every writable connect after the SO stages succeed, including an already-version-2 ledger.
    It never touches `user_version`, never rewrites old rows and never inserts the activation row, so an
    existing SO ledger is not re-staged. Any failure rolls the whole stage back and propagates to the
    caller, which closes the connection. A PF-complete ledger returns before the transaction (F1), so the
    common path takes no write lock.
    """
    if _pf_complete(conn):
        return
    with tx(conn):
        columns = {row[1] for row in conn.execute('PRAGMA table_info(seat_runs)')}
        for name, decl in PF_COLUMNS:
            if name not in columns:
                conn.execute(f'ALTER TABLE seat_runs ADD COLUMN {name} {decl}')
        conn.execute(PF_METADATA_SCHEMA)


PF_ACTIVATION_UNAVAILABLE = "P4: PX8 containment capability unavailable"


def _pf_cutoff(conn):
    """The stored P4 cutoff as an epoch float, or None when the singleton row is absent.

    A non-numeric, non-finite or malformed value raises `ValueError`: unreadable metadata is never
    "inactive" success (R8), so the caller converts it to a refusal.
    """
    row = conn.execute("SELECT p4_active_since FROM pf_metadata WHERE singleton=1").fetchone()
    if row is None:
        return None
    value = row[0]
    if isinstance(value, bool) or not isinstance(value, (int, float)) or not math.isfinite(value):
        raise ValueError(f"p4_active_since is not a finite epoch: {value!r}")
    return float(value)


def pf_activation(conn, *, capable, now):
    """PF R8: read or atomically initialize the immutable per-database P4 activation cutoff.

    `capable=False` (pre-PX8 code) never writes and returns None; with a stored cutoff it fails closed, so
    removing capability cannot silently deactivate an installation. `capable=True` stores `now` once, inside
    a short `db.tx` that re-reads under the write lock, so simultaneous connectors keep one persistent epoch
    and restarts/upgrades never reset or backfill it. A missing row that cannot be initialized, a corrupt
    value and a read error all raise `AnjirError(..., 2)` instead of reporting inactive.
    """
    try:
        cutoff = _pf_cutoff(conn)
    except Exception as error:
        raise AnjirError(f"P4: cannot read containment activation: {error}", 2) from error
    if cutoff is not None:
        if not capable:
            raise AnjirError(PF_ACTIVATION_UNAVAILABLE, 2)
        return cutoff
    if not capable:
        return None
    try:
        with tx(conn):
            # Re-read under the write lock: a competing connector may have stored the epoch already.
            cutoff = _pf_cutoff(conn)
            if cutoff is not None:
                return cutoff
            conn.execute("INSERT INTO pf_metadata(singleton, p4_active_since) VALUES(1, ?)", (float(now),))
            return float(now)
    except (sqlite3.Error, ValueError) as error:
        raise AnjirError(f"P4: cannot initialize containment activation: {error}", 2) from error


def connect(path=None, readonly=False, timeout=10):
    path = path or db_path()
    if readonly:
        conn = sqlite3.connect(readonly_uri(path), uri=True, timeout=timeout, isolation_level=None)
        try:
            conn.execute("SELECT 1 FROM sqlite_master LIMIT 1")
        except sqlite3.OperationalError:  # WAL db in a dir we cannot write (Codex sandbox, U4)
            conn.close()
            conn = sqlite3.connect(readonly_uri(path, immutable=True), uri=True, timeout=timeout,
                                   isolation_level=None)
        except BaseException:
            # SO2a Fix 9 (finding 2): any other probe failure (for example `file is not a database`, a
            # `sqlite3.DatabaseError` the WAL fallback above does not handle) closes the connection this
            # function opened and re-raises the same exception unchanged: same type, same message.
            conn.close()
            raise
        try:
            _readonly_guard(conn)
            from . import config_store  # §3.4: readonly checks sibling readiness without initializing it
            config_store.ensure(conn, readonly=True)
        except BaseException:
            conn.close()
            raise
    else:
        if str(path) != ':memory:':
            os.makedirs(os.path.dirname(path) or '.', exist_ok=True)
        conn = sqlite3.connect(path, timeout=timeout, isolation_level=None)
        try:
            conn.row_factory = sqlite3.Row
            version = conn.execute('PRAGMA user_version').fetchone()[0]
            originally_pending = version == SO_SCHEMA_1
            if version == SO_SCHEMA_0:
                _stage_so_schema(path, conn)
                version = conn.execute('PRAGMA user_version').fetchone()[0]
            conn.execute(PROJECTS_SCHEMA)
            # §3.4: after the state safety/schema stage and outside any state transaction, ensure the
            # served sibling config store, then run the pending seat migration with the recorded S.
            from . import config_store  # call-time import: config_store imports db
            config_store.ensure(conn)
            if version == SO_SCHEMA_1:
                from . import occupancy  # call-time import: occupancy imports db
                # SO2a Fix 8 (finding 3): S and the recorded provenance come from the automatic import
                # only. A later explicit `import-roster` repair must never erase the automatic S for
                # another pending ledger sharing this config.db (§3.4); doctor keeps the latest outcome.
                automatic = config_store.automatic_import_outcome(conn)
                config_import_seats = None
                if automatic is not None and automatic.get('kind') == 'roster_imported':
                    config_import_seats = automatic['detail'].get('seats')
                occupancy.migrate_seats(conn, config_import_seats=config_import_seats,
                                        import_outcome=automatic, pending=originally_pending)
                occupancy.report_deferred()
            elif version >= SO_SCHEMA_2 and not _schema_complete(conn):
                # PX8 §11: additive schema for an already-migrated ledger. The lock makes two first
                # connectors serialize; _apply_schema's own per-column PRAGMA checks are the re-read. A ledger
                # that is already complete skips the lock (PF F1: no write wait on the common path).
                conn.execute('BEGIN IMMEDIATE')
                try:
                    if conn.execute('PRAGMA user_version').fetchone()[0] >= SO_SCHEMA_2:
                        _apply_schema(conn)
                    conn.execute('COMMIT')
                except BaseException:
                    if conn.in_transaction:
                        conn.execute('ROLLBACK')
                    raise
            # PF R3: additive PF storage on every writable connect, after the SO stages and before return.
            ensure_pf_schema(conn)
            # No journal-mode changes until the copy and schema transaction commit.
            if str(path) != ':memory:':  # WAL has no meaning for an in-memory ledger
                _set_wal_journal_mode(conn, timeout)
            _checkpoint(conn)
        except BaseException:
            conn.close()
            raise
    conn.row_factory = sqlite3.Row
    return conn


@contextlib.contextmanager
def tx(conn):
    conn.execute("BEGIN IMMEDIATE")
    try:
        yield
    except BaseException:
        conn.execute("ROLLBACK")
        raise
    conn.execute("COMMIT")


def event(conn, kind, conv_id=None, msg_id=None, *, event_project_id=None, **detail):
    if event_project_id is None:  # not naming project_id keeps an unstamped event writable on the older shape
        conn.execute("INSERT INTO events(at, kind, conv_id, msg_id, detail) VALUES(?,?,?,?,?)",
                     (time.time(), kind, conv_id, msg_id, json.dumps(detail, ensure_ascii=False)))
    else:
        conn.execute("INSERT INTO events(at, kind, conv_id, msg_id, project_id, detail) VALUES(?,?,?,?,?,?)",
                     (time.time(), kind, conv_id, msg_id, event_project_id,
                      json.dumps(detail, ensure_ascii=False)))


def _col(row, name):
    """A column added by a B1 migration; None on a database a read-only reader cannot migrate."""
    return row[name] if name in row.keys() else None


def _try_event(conn, kind, **detail):
    """An event from a reader that may hold a read-only connection (gate inside a sandbox): best effort."""
    try:
        with tx(conn):
            event(conn, kind, **detail)
    except sqlite3.Error:
        pass


def _checkpoint(conn):
    """Retry pending restore checkpoints without waiting on a reader or blocking commands."""
    timeout = None
    try:
        timeout = conn.execute('PRAGMA busy_timeout').fetchone()[0]
        conn.execute('PRAGMA busy_timeout=0')
        conn.execute('PRAGMA wal_checkpoint(TRUNCATE)')
    except sqlite3.Error:
        pass
    finally:
        if timeout is not None:
            conn.execute(f'PRAGMA busy_timeout={timeout}')
