"""SO2a §3.1 — pure bootstrap and installation-path resolution.

This module is stdlib-only and importable by file path (the shell bridge is the `__main__` block below), so it
never imports the anjir package at module scope. Validation failures use the local
``_BootstrapError``; public functions convert it to ``AnjirError(..., 2)`` when imported as
``anjirlib.core.paths`` and let it through for file-path execution. No function here creates a
directory.
"""
import functools
import hashlib
import os
import sys

try:  # 3.11+; the product floor is 3.12 and the installer checks tomllib before any write
    import tomllib
except ModuleNotFoundError:  # pragma: no cover - only a pre-3.11 system interpreter
    tomllib = None

BOOTSTRAP_FILENAME = "bootstrap.toml"
_BOOTSTRAP_RELPATH = os.path.join(".config", "anjir", BOOTSTRAP_FILENAME)
_SCHEMA = 1
_TOP_KEYS = ("schema", "home", "stores", "integrations")
_STORE_KINDS = ("state", "memory", "backups", "cache")
_INTEGRATION_KINDS = ("venv", "claude_home", "codex_home")
_PACKAGE_MODE = __name__ != "__main__"


def _anjir_error(message):
    """The package AnjirError(2) when the package is importable, else None (file-path execution)."""
    try:
        from anjirlib.core.errors import AnjirError
    except Exception:  # no package on sys.path: the bridge runs by file path and handles the local error
        return None
    return AnjirError(message, 2)


class _BootstrapError(Exception):
    """Standalone validation error; converted to AnjirError only for package callers."""


def _fail(message):
    raise _BootstrapError(message)


def _package(fn):
    """Convert the local validation error at the public boundary, in package mode only."""
    @functools.wraps(fn)
    def wrapper(*args, **kwargs):
        try:
            return fn(*args, **kwargs)
        except _BootstrapError as error:
            if _PACKAGE_MODE:
                converted = _anjir_error(str(error))  # call-time: the bridge never imports the package
                if converted is not None:
                    raise converted from None
            raise
    return wrapper


def _env(env):
    return os.environ if env is None else env


def _process_home(env):
    """The process home used to expand ``~`` and to find the fixed bootstrap file."""
    return env.get("HOME") or os.path.expanduser("~")


def _expanduser(path, env):
    if path == "~":
        return _process_home(env)
    if path.startswith("~/"):
        return os.path.join(_process_home(env), path[2:])
    return os.path.expanduser(path)


def _check_path(value, label):
    """A nonempty absolute string with no NUL/CR/LF, normalized with abspath (never resolve)."""
    if not isinstance(value, str) or value == "":
        _fail(f"{label} must be a nonempty absolute path")
    if any(ch in value for ch in "\x00\r\n"):
        _fail(f"{label} must not contain NUL, CR or LF")
    if not os.path.isabs(value):
        _fail(f"{label} must be an absolute path")
    return os.path.abspath(value)


def _env_path(env, var, *, allow_empty=False):
    """A validated absolute location override; ``allow_empty`` keeps the unset semantics."""
    value = env.get(var)
    if value is None:
        return None
    if value == "" and allow_empty:
        return None
    return _check_path(value, var)


def _parse_bootstrap(raw):
    """Validate the complete file and return the normalized mapping (paths as abspath strings)."""
    if tomllib is None:
        _fail(f"{BOOTSTRAP_FILENAME}: <document> needs Python 3.11+ (tomllib)")
    try:
        doc = tomllib.loads(raw.decode("utf-8"))
    except (tomllib.TOMLDecodeError, UnicodeDecodeError) as error:
        _fail(f"{BOOTSTRAP_FILENAME}: <document> malformed: {error}")
    if not isinstance(doc, dict):
        _fail(f"{BOOTSTRAP_FILENAME}: <document> must be a table")
    for key in doc:
        if key not in _TOP_KEYS:
            _fail(f"{BOOTSTRAP_FILENAME}: unknown key {key!r}")
    if "schema" not in doc:
        _fail(f"{BOOTSTRAP_FILENAME}: schema is required")
    schema = doc["schema"]
    if isinstance(schema, bool) or not isinstance(schema, int) or schema != _SCHEMA:
        _fail(f"{BOOTSTRAP_FILENAME}: schema must be the integer {_SCHEMA}")
    normalized = {"schema": schema}
    if "home" in doc:
        normalized["home"] = _check_path(doc["home"], f"{BOOTSTRAP_FILENAME}: home")
    for table, kinds in (("stores", _STORE_KINDS), ("integrations", _INTEGRATION_KINDS)):
        if table not in doc:
            continue
        section = doc[table]
        if not isinstance(section, dict):
            _fail(f"{BOOTSTRAP_FILENAME}: {table} must be a table")
        normalized[table] = {}
        for key, value in section.items():
            if key not in kinds:
                _fail(f"{BOOTSTRAP_FILENAME}: unknown key {table}.{key}")
            normalized[table][key] = _check_path(value, f"{BOOTSTRAP_FILENAME}: {table}.{key}")
    return normalized


def _read_bootstrap(env):
    """One bytes read of the fixed bootstrap file; None when absent."""
    path = os.path.join(_process_home(env), _BOOTSTRAP_RELPATH)
    try:
        with open(path, "rb") as handle:
            raw = handle.read()
    except FileNotFoundError:
        return None
    except OSError as error:
        _fail(f"{BOOTSTRAP_FILENAME}: <document> unreadable: {error}")
    return {"path": path, "sha256": hashlib.sha256(raw).hexdigest(), "data": _parse_bootstrap(raw)}


@_package
def read_bootstrap(*, env=None):
    """SO2a Fix 4: the plan-pinned public interface ``read_bootstrap(*, env=None)``.

    ``env`` is keyword-only and ``None`` means the process environment, exactly like the other public
    functions here; the ``_package`` error conversion of the internal reader is kept.
    """
    return _read_bootstrap(_env(env))


def _resolve_home(env, boot):
    override = _env_path(env, "ANJIR_HOME")
    if override is not None:
        return override
    if boot is not None and "home" in boot["data"]:
        return boot["data"]["home"]
    return os.path.abspath(_expanduser("~/.anjir", env))


def _store_dir_value(kind, env, boot):
    home = _resolve_home(env, boot)
    section = boot["data"].get("stores", {}) if boot else {}
    if kind in section:
        return section[kind]
    if kind in ("state", "cache"):
        return home
    return os.path.join(home, kind)


def _resolve_state(env, boot):
    raw = env.get("ANJIR_DB")
    if raw is not None:
        if raw == ":memory:":
            return ":memory:"
        return _check_path(raw, "ANJIR_DB")
    return os.path.join(_store_dir_value("state", env, boot), "state.db")


@_package
def home(*, env=None):
    """ANJIR_HOME when present, else the bootstrap home, else expanded ``~/.anjir``."""
    env = _env(env)
    return _resolve_home(env, _read_bootstrap(env))


@_package
def store_dir(kind, *, env=None):
    """The served sibling directory for ``state``/``memory``/``backups``/``cache``/``config``."""
    env = _env(env)
    boot = _read_bootstrap(env)
    if kind == "config":
        state = _resolve_state(env, boot)
        if state == ":memory:":
            _fail("config has no directory for ANJIR_DB=:memory:")
        return os.path.dirname(state)
    if kind not in _STORE_KINDS:
        _fail(f"store_dir: unknown kind {kind!r}")
    return _store_dir_value(kind, env, boot)


@_package
def state_file(*, env=None):
    """ANJIR_DB when present (``:memory:`` preserved), else store_dir(state)/state.db."""
    env = _env(env)
    return _resolve_state(env, _read_bootstrap(env))


@_package
def integration(kind, *, env=None):
    """A resolved integration location: env override, bootstrap value, then the default."""
    env = _env(env)
    boot = _read_bootstrap(env)
    if kind not in _INTEGRATION_KINDS:
        _fail(f"integration: unknown kind {kind!r}")
    section = boot["data"].get("integrations", {}) if boot else {}
    if kind == "venv":
        override = _env_path(env, "ANJIR_VENV")  # an empty ANJIR_VENV is invalid, not unset
        if override is not None:
            return override
        if "venv" in section:
            return section["venv"]
        return os.path.join(_resolve_home(env, boot), "venv")
    if kind == "claude_home":
        override = _env_path(env, "CLAUDE_HOME", allow_empty=True)
        if override is not None:
            return override
        if "claude_home" in section:
            return section["claude_home"]
        return os.path.abspath(_expanduser("~/.claude", env))
    override = _env_path(env, "CODEX_HOME", allow_empty=True)
    if override is not None:
        return override
    if "codex_home" in section:
        return section["codex_home"]
    return os.path.abspath(_expanduser("~/.codex", env))


@_package
def pi_home(*, env=None):
    """PI1's Pi root: nonempty ANJIR_PI_HOME verbatim (relative allowed), else expanded ``~/.anjir``.

    Never reads the bootstrap, so a malformed file cannot affect the Pi root.
    """
    env = _env(env)
    override = env.get("ANJIR_PI_HOME")
    if override:
        return override
    return _expanduser("~/.anjir", env)


def config_file(conn):
    """The sibling config.db of the connection's PRAGMA main filename, or None with no filename."""
    for row in conn.execute("PRAGMA database_list"):
        if row[1] == "main":
            filename = row[2]
            if not filename:
                return None
            return os.path.join(os.path.dirname(os.path.abspath(filename)), "config.db")
    return None


# ---------- executable shell bridge (§3.1) ----------
# `python3 anjirlib/core/paths.py home|state|venv` prints exactly one path plus a newline and exits 0,
# or one stderr diagnostic and exits 2. It works by file path with stdlib only: this module never imports
# the package at module scope and `_PACKAGE_MODE` is False under `__main__`, so validation raises the local
# `_BootstrapError` and the bridge converts it itself. Shell callers must not eval the output.
_BRIDGE_USAGE = "usage: paths.py home|state|venv"


def _bridge(argv):
    if len(argv) != 1 or argv[0] not in ("home", "state", "venv"):
        sys.stderr.write(_BRIDGE_USAGE + "\n")
        return 2
    try:
        if argv[0] == "home":
            value = home()
        elif argv[0] == "state":
            value = state_file()
        else:
            value = integration("venv")
    except _BootstrapError as error:
        sys.stderr.write(f"anjir: {error}\n")
        return 2
    sys.stdout.write(value + "\n")
    return 0


if __name__ == "__main__":
    sys.exit(_bridge(sys.argv[1:]))
