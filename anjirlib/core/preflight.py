"""PF action-point preflight decisions (spec R4/R5/R7/R10, plan Tasks 2-4).

This module holds deterministic decisions (`Reason`, `Check`, `one_line`, `lint_brief`, `parse_estimate`,
`resolve_lane_account`, `capacity_check`, `recheck_identity`) and explicit filesystem/subprocess adapters
(`inspect_external_directory`, `p1_check`, `read_capacity`, `read_brief`, `bind_brief_head`, `build_handoff`)
so the recorder can own input, log and process lifecycle. Nothing here prints, spawns a seat, assigns `TMPDIR`
or creates a directory.

Until Task 6 wires the recorder, these are callable adapters only: no launcher consults them yet.
"""
import datetime, hashlib, json, os, re, shlex, subprocess, time
from dataclasses import dataclass
from decimal import Decimal, InvalidOperation
from fractions import Fraction
from pathlib import Path

# R4: the literal policy tables. The order is binding: the first matching token/phrase on a line is the one
# reported, so a line never produces two reasons of the same category.
TEMP_TOKENS = ("TMPDIR", "tempfile", "mkdtemp", "dir=")
REFERENCE_PHRASES = ("still apply", "still holds", "except where", "as in brief", "same as round",
                     "same limits as round", "unchanged from brief")
# The only line that is exempt from the temporary-token check; allowed, never required.
EXEMPT_TMPDIR_LINE = "Temporary files go under the TMPDIR of your environment."

GIT_TIMEOUT = 10
_NOT_A_REPOSITORY = "not a git repository"
# Supplied to every discovery call: no user/system config is consulted and no caller `GIT_*` value survives.
_GIT_ENV = {"GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_SYSTEM": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"}


@dataclass(frozen=True)
class PFInput:
    """Every raw occurrence of the four PF flags, in the order given (never only the last one).

    `None` from argparse means the flag was absent; a bare flag (`nargs='?'`, `const=''`) arrives as the empty
    string and is an input refusal, while an empty *file* is not an empty *value* (spec R2).
    """
    brief_values: tuple = ()
    head_values: tuple = ()
    estimate_values: tuple = ()
    basis_values: tuple = ()

    @classmethod
    def from_values(cls, brief=(), head=(), estimate=(), basis=()):
        """Build from argparse's four `append` lists."""
        return cls(tuple(brief or ()), tuple(head or ()), tuple(estimate or ()), tuple(basis or ()))


@dataclass(frozen=True)
class Reason:
    """One structured refusal reason: a stable code plus the exact one-line message."""
    code: str
    message: str


@dataclass(frozen=True)
class Check:
    """One named PF check; `as_dict` emits the exact R3 persisted shape."""
    id: str
    state: str
    reasons: tuple[Reason, ...] = ()

    def as_dict(self):
        return {"id": self.id, "state": self.state,
                "reasons": [{"code": reason.code, "message": reason.message} for reason in self.reasons]}


def one_line(value):
    """Escape CR/LF/NUL and every other control character, so dynamic diagnostics stay one physical line."""
    out = []
    for char in str(value):
        if char == "\n":
            out.append("\\n")
        elif char == "\r":
            out.append("\\r")
        elif char == "\t":
            out.append("\\t")
        elif char.isprintable():
            out.append(char)
        else:
            out.append(f"\\x{ord(char):02x}")
    return "".join(out)


def _git_env(env):
    """The caller's environment minus every `GIT_*` name, plus only the isolated config settings."""
    child = {name: value for name, value in (env or {}).items() if not name.upper().startswith("GIT_")}
    child.update(_GIT_ENV)
    return child


def _discover(path, env):
    """(is_repository, detail): the genuine not-a-repository outcome is the only non-zero exit accepted."""
    try:
        proc = subprocess.run(["git", "-C", path, "rev-parse", "--show-toplevel"], stdin=subprocess.DEVNULL,
                              capture_output=True, text=True, timeout=GIT_TIMEOUT, env=_git_env(env))
    except (OSError, subprocess.SubprocessError) as error:
        return None, one_line(error) or error.__class__.__name__
    stdout, stderr = (proc.stdout or "").strip(), (proc.stderr or "").strip()
    if proc.returncode == 0:
        if not stdout:
            return None, "git returned no work-tree root"
        return True, stdout
    if _NOT_A_REPOSITORY in stderr.lower():
        return False, stderr
    return None, one_line(stderr) or f"git exit {proc.returncode}"


def _nearest_existing(path):
    """The closest existing ancestor of `path`, or `path` itself when nothing above it exists."""
    current = path
    while not os.path.exists(current):
        parent = os.path.dirname(current)
        if parent == current:
            break
        current = parent
    return current


def inspect_external_directory(value, *, env):
    """R4: (resolved directory or None, ordered reasons) for a supplied temporary root.

    Shared by P1 and the Pi session directory (Task 4). It never creates a directory, never writes to the
    caller's environment and never assigns a fallback `TMPDIR`.
    """
    if value is None:
        return None, (Reason("tmpdir", "P1: TMPDIR <unset> is not an absolute writable directory"),)
    if value == "":
        return None, (Reason("tmpdir", "P1: TMPDIR <empty> is not an absolute writable directory"),)
    missing = Reason("tmpdir", f"P1: TMPDIR {one_line(value)} is not an absolute writable directory")
    if not os.path.isabs(value):
        return None, (missing,)
    resolved = os.path.realpath(value)
    if not os.path.isdir(value):
        # Always refuse the missing/non-directory path, but report its nearest parent's tree as a diagnostic.
        inside, _detail = _discover(_nearest_existing(resolved), env)
        if inside:
            return None, (missing, Reason("git-tree", f"P1: TMPDIR {one_line(resolved)} is inside a git tree"))
        return None, (missing,)
    if not (os.access(value, os.W_OK) and os.access(value, os.X_OK)):
        return None, (missing,)
    inside, detail = _discover(resolved, env)
    if inside:
        return None, (Reason("git-tree", f"P1: TMPDIR {one_line(resolved)} is inside a git tree"),)
    if inside is None:
        return None, (Reason("inspection", f"P1: cannot inspect TMPDIR {one_line(resolved)}: {detail}"),)
    return resolved, ()


def lint_brief(data):
    """R4: ordered brief-text reasons. Deterministic and IO-free; LF is the only physical line break."""
    try:
        text = data.decode("utf-8")
    except UnicodeDecodeError:
        return (Reason("encoding", "P1: brief is not UTF-8"),)
    reasons = []
    segments = text.split("\n")
    for number, line in enumerate(segments, start=1):
        # One terminal CR is the CRLF ending of a consumed LF, never a general strip. A final segment has no
        # following LF, so its CR is line content and the exemption must not match it (spec §2.1 R4).
        if number < len(segments) and line.endswith("\r"):
            line = line[:-1]
        if line != EXEMPT_TMPDIR_LINE:
            for token in TEMP_TOKENS:
                if token in line:
                    reasons.append(Reason("brief-token",
                                          f"P1: brief line {number} contains forbidden token {token}"))
                    break
        lowered = line.lower()
        for phrase in REFERENCE_PHRASES:
            if phrase in lowered:
                reasons.append(Reason("brief-reference",
                                      f"P1: brief line {number} contains forbidden token {phrase}"))
                break
    return tuple(reasons)


def p1_check(tmpdir, brief_bytes, *, env):
    """R4: the P1 check. Directory first, text second; unavailable text is `not_evaluated`, never a pass."""
    _path, directory_reasons = inspect_external_directory(tmpdir, env=env)
    text_reasons = () if brief_bytes is None else lint_brief(brief_bytes)
    reasons = tuple(directory_reasons) + tuple(text_reasons)
    if reasons:
        return Check("P1", "fail", reasons)
    if brief_bytes is None:
        return Check("P1", "not_evaluated", ())
    return Check("P1", "pass", ())


# -----------------------------------------------------------------------------------------------------------
# Task 3 (spec R2/R5, AC6/AC7): the contracted capacity reader, account binding and exact fit.
#
# The reader is a subprocess adapter over the product's own `scripts/capacity.sh --machine`; every decision
# (estimate grammar, lane/account mapping, framing, freshness, fit) is pure and takes the caller's clock, so
# tests never read credentials or the network. Until Task 6 wires the recorder, these are adapters only.
# -----------------------------------------------------------------------------------------------------------
# From `anjirlib/core/preflight.py` to the product root, never the seat cwd (packaging is source-based).
CAPACITY_SCRIPT = Path(__file__).resolve().parents[2] / "scripts" / "capacity.sh"
CAPACITY_DEADLINE = 60
READER_EXIT_CODES = (0, 3)          # 3 is a producer quality signal; the selected data decides
FRESHNESS_LIMIT = 1800             # seconds; age 1800 passes, 1801 does not
FIT_CEILING = Decimal(95)          # percent; usage plus estimate may equal 95, never exceed it
DETAIL_LIMIT = 200                 # persisted failure detail is bounded

LANE_PREFIXES = (("claude-", "claude"), ("openai/", "codex"), ("kenari/", "kenari"), ("zai/", "zai"))
LANE_ALIASES = {"claude": "claude", "codex": "codex", "chatgpt": "codex", "kenari": "kenari", "zai": "zai"}
# R5 minimum window sets; every additional printed window of the selected account is checked too.
REQUIRED_WINDOWS = {"claude": ("5h", "1wk"), "codex": ("5h", "1wk"), "kenari": ("1wk", "1mo"),
                    "zai": ("5h", "1wk")}
LANE_UNITS = {"claude": "pct", "codex": "pct", "kenari": "rp", "zai": "pct"}
NUMERIC_FIELDS = {"claude": ("used_pct",), "codex": ("used_pct",), "kenari": ("remaining_rp",),
                  "zai": ("used", "limit")}
REQUIRED_FIELDS = ("lane", "account", "window", "resets", "read_at", "source", "state")

_ESTIMATE_RE = re.compile(r"^(?P<value>[0-9]+(?:\.[0-9]{1,2})?)(?P<unit>pct)$")
_RP_ESTIMATE_RE = re.compile(r"^(?P<value>[0-9]+)(?P<unit>rp)$")
_PCT_RE = re.compile(r"^[0-9]+(?:\.[0-9]+)?$")
_INT_RE = re.compile(r"^[0-9]+$")
_TIMESTAMP_RE = re.compile(r"^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$")


@dataclass(frozen=True)
class Estimate:
    """A parsed `--estimate` value: an exact decimal and its unit (`pct` or `rp`)."""
    value: Decimal
    unit: str

    @property
    def text(self):
        return f"{self.value}{self.unit}"


@dataclass(frozen=True)
class CapacityRead:
    """One raw reader result. `error` carries a timeout/missing-script/execution failure, never a success."""
    returncode: int | None
    output: str
    error: str | None


class _Unreadable(Exception):
    """Internal: the reader output is not well-framed contracted output."""


def parse_estimate(text):
    """R2: `Npct` (at most two decimals, at most 100) or `Nrp` (a nonnegative integer), else ValueError."""
    if not isinstance(text, str):
        raise ValueError(f"estimate is not text: {text!r}")
    match = _ESTIMATE_RE.fullmatch(text) or _RP_ESTIMATE_RE.fullmatch(text)
    if match is None:
        raise ValueError(f"estimate {one_line(text)} is not Npct or Nrp")
    try:
        value = Decimal(match.group("value"))
    except InvalidOperation:
        raise ValueError(f"estimate {one_line(text)} is not a decimal")
    if not value.is_finite() or value < 0:
        raise ValueError(f"estimate {one_line(text)} is not a finite nonnegative number")
    if match.group("unit") == "pct" and value > 100:
        raise ValueError(f"estimate {one_line(text)} is above 100pct")
    return Estimate(value, match.group("unit"))


def _child_home(env):
    """R5: (resolved child HOME or None, Reason or None). A missing, empty, relative or non-directory HOME is a
    refusal for the Claude lane; the process HOME is never a fallback and no account is chosen without it."""
    home = env.get("HOME")
    shown = {None: "<unset>", "": "<empty>"}.get(home, one_line(home))
    if not home or not os.path.isabs(home) or not os.path.isdir(home):
        return None, Reason("account", f"P2: cannot resolve Claude child HOME {shown}")
    return os.path.realpath(home), None


def resolve_lane_account(model, child_env, cwd):
    """R5: (canonical lane, canonical account, normalized child env, reasons) from the exact recorded model.

    No fallback provider or account is invented: an unknown prefix, an unresolvable child HOME or any Claude
    config directory other than `<child-HOME>/.claude` / `<child-HOME>/.claude-b` refuses. The Claude child HOME
    is resolved before either account branch, so an unset or cleared config-dir cannot select account `a` on an
    invalid HOME (cr-2 finding 3).
    """
    env = dict(child_env or {})
    lane = next((name for prefix, name in LANE_PREFIXES if model.startswith(prefix)), None)
    if lane is None:
        return None, None, env, (Reason("lane", f"P2: no quota lane for model {one_line(model)}"),)
    if lane != "claude":
        return lane, "-", env, ()
    config = env.get("CLAUDE_CONFIG_DIR")
    if config == "":
        # An empty explicit override clears the child variable before both check and spawn.
        env.pop("CLAUDE_CONFIG_DIR", None)
        config = None
    home, home_reason = _child_home(env)
    if home_reason is not None:
        return None, None, env, (home_reason,)
    if config is None:
        return lane, "a", env, ()
    refusal = (Reason("account", f"P2: unsupported Claude account directory {one_line(config)}"),)
    if not os.path.isabs(config):
        return None, None, env, refusal
    try:
        resolved = os.path.realpath(config)
        default = os.path.realpath(os.path.join(home, ".claude"))
        second = os.path.realpath(os.path.join(home, ".claude-b"))
        if not os.path.isdir(resolved):
            # A filesystem/path error refuses; it never falls back to another configured account.
            return None, None, env, refusal
    except (OSError, ValueError):
        return None, None, env, refusal
    if resolved == default:
        env.pop("CLAUDE_CONFIG_DIR", None)   # account a: removed even for an explicit default path
        return lane, "a", env, ()
    if resolved == second:
        env["CLAUDE_CONFIG_DIR"] = resolved
        return lane, "b", env, ()
    return None, None, env, (Reason("account", f"P2: unsupported Claude account directory {one_line(resolved)}"),)


def read_capacity(lane, account, child_env):
    """R5: run the product's reader for exactly one lane/account and return its raw result.

    `child_env` is the final scrubbed child environment (HOME kept). `CAPACITY_SECTIONS` is forced to the
    canonical lane, an inherited filter is ignored, and account `a` removes `CLAUDE_CONFIG_DIR` entirely.
    """
    env = dict(child_env or {})
    env["CAPACITY_SECTIONS"] = lane
    if lane == "claude":
        if account == "a":
            env.pop("CLAUDE_CONFIG_DIR", None)
        elif not env.get("CLAUDE_CONFIG_DIR"):
            # Never read another account than the selected one: `b` without its resolved directory is a failure.
            return CapacityRead(None, "", f"account {account} has no resolved CLAUDE_CONFIG_DIR")
        else:
            env["CLAUDE_CONFIG_DIR"] = os.path.realpath(env["CLAUDE_CONFIG_DIR"])
    try:
        proc = subprocess.run(["sh", str(CAPACITY_SCRIPT), "--machine"], stdin=subprocess.DEVNULL,
                              capture_output=True, text=True, timeout=CAPACITY_DEADLINE, env=env)
    except FileNotFoundError:
        return CapacityRead(None, "", f"capacity reader not found: {CAPACITY_SCRIPT}")
    except subprocess.TimeoutExpired:
        return CapacityRead(None, "", f"capacity reader timed out after {CAPACITY_DEADLINE}s")
    except (OSError, subprocess.SubprocessError) as error:
        return CapacityRead(None, "", one_line(error) or error.__class__.__name__)
    return CapacityRead(proc.returncode, proc.stdout or "", (proc.stderr or "").strip() or None)


def _parse_rows(output, lane):
    """R5 framing: literal shell tokens, unique normalized keys/rows, required fields and the lane's numbers."""
    rows, seen = [], set()
    for line in output.split("\n"):
        if not line.strip():
            continue
        try:
            tokens = shlex.split(line, posix=True)
        except ValueError:
            raise _Unreadable()
        fields = {}
        for token in tokens:
            name, separator, value = token.partition("=")
            name = name.lower()
            if not separator or not name or name in fields:
                raise _Unreadable()
            fields[name] = value
        if any(field not in fields for field in REQUIRED_FIELDS):
            raise _Unreadable()
        row_lane = LANE_ALIASES.get(fields["lane"].lower())
        if row_lane is None or row_lane != lane:      # an unexpected lane anywhere refuses
            raise _Unreadable()
        if any(field not in fields for field in NUMERIC_FIELDS[row_lane]):
            raise _Unreadable()
        row = dict(fields)
        row["lane"] = row_lane
        row["account"] = fields["account"].lower()
        row["window"] = fields["window"].lower()
        key = (row_lane, row["account"], row["window"])
        if key in seen:                               # codex/chatgpt normalize to one lane
            raise _Unreadable()
        seen.add(key)
        rows.append(row)
    return rows


def _timestamp(value):
    """A strict UTC seconds timestamp as an epoch float, or None when the spelling is not valid."""
    if not _TIMESTAMP_RE.fullmatch(value or ""):
        return None
    try:
        return datetime.datetime.strptime(value, "%Y-%m-%dT%H:%M:%SZ").replace(
            tzinfo=datetime.timezone.utc).timestamp()
    except ValueError:
        return None


def _row_reasons(row, now):
    """R5 row quality in field order: state, source, read_at, resets. One reason per independent problem."""
    reasons = []
    if row["state"] != "ok":
        reasons.append(f"state is {row['state']}")
    if row["source"] != "api":
        reasons.append(f"source is {row['source']}")
    if row["read_at"] == "-":
        reasons.append("read_at is missing")
    else:
        read_at = _timestamp(row["read_at"])
        if read_at is None:
            reasons.append("read_at is not a UTC timestamp")
        elif read_at > now:
            reasons.append("read_at is in the future")
        elif now - read_at > FRESHNESS_LIMIT:
            reasons.append(f"read_at is {int(now - read_at)}s old")
    if row["resets"] != "-":
        resets = _timestamp(row["resets"])
        if resets is None:
            reasons.append("reset is not a UTC timestamp")
        elif resets <= now:
            reasons.append("reset is not after the evaluation time")
    return reasons


def _numeric_reasons(row, lane):
    """R5 numeric grammar and ranges; a `-` is never converted to zero."""
    if lane in ("claude", "codex"):
        raw = row.get("used_pct", "")
        if not _PCT_RE.fullmatch(raw):
            return [f"used_pct {one_line(raw)} is not a finite percentage"]
        if not (Decimal(0) <= Decimal(raw) <= Decimal(100)):
            return [f"used_pct {raw} is outside [0,100]"]
        return []
    if lane == "kenari":
        raw = row.get("remaining_rp", "")
        if not _INT_RE.fullmatch(raw):
            return [f"remaining_rp {one_line(raw)} is not a nonnegative integer"]
        return []
    reasons = []
    used, limit = row.get("used", ""), row.get("limit", "")
    if not _INT_RE.fullmatch(used):
        reasons.append(f"used {one_line(used)} is not a nonnegative integer")
    if not _INT_RE.fullmatch(limit):
        reasons.append(f"limit {one_line(limit)} is not a nonnegative integer")
    elif int(limit) == 0:
        reasons.append("limit must be greater than zero")
    elif _INT_RE.fullmatch(used) and int(used) > int(limit):
        reasons.append(f"used {used} exceeds limit {limit}")
    return reasons


def _fits(row, lane, estimate):
    """R5 exact fit: pct usage plus estimate at most 95 (equality allowed), rp remaining at least estimate.

    Every comparison is exact rational arithmetic (`Fraction` converts a `Decimal` losslessly), never an
    addition under the ambient `Decimal` context: R5 places no precision bound on a reader's `used_pct`, so
    `95.0000000000000000000000000001 + 0` must not round to 95 and authorize an over-ceiling launch.
    """
    if lane == "kenari":
        return Fraction(int(row["remaining_rp"])) >= Fraction(estimate.value)
    if lane == "zai":
        used, limit = int(row["used"]), int(row["limit"])
        return Fraction(100 * used) + Fraction(estimate.value) * limit <= Fraction(FIT_CEILING) * limit
    return Fraction(estimate.value) + Fraction(row["used_pct"]) <= Fraction(FIT_CEILING)


def _window_metadata(row):
    """The bounded selected-window metadata persisted in `pf_json`; never the raw reader output."""
    unit = row.get("unit") or LANE_UNITS.get(row["lane"], "")
    return {"lane": row["lane"], "account": row["account"], "window": row["window"],
            "used_pct": row.get("used_pct"), "remaining_rp": row.get("remaining_rp"),
            "resets": row["resets"], "read_at": row["read_at"], "source": row["source"],
            "state": row["state"], "unit": unit}


def _reader_failure(detail):
    detail = one_line(detail)[:DETAIL_LIMIT]
    return Check("P2", "fail", (Reason("reader", f"P2: capacity reader failed: {detail}"),)), []


def _unreadable():
    return Check("P2", "fail", (Reason("reading", "P2: unreadable capacity"),)), []


def capacity_check(raw, *, now, lane, account, estimate):
    """R5: the pure P2 decision over one raw reading. Returns (Check, selected window metadata).

    Reason order is reader/framing, unit, missing windows, row quality by window name, then fit. Every
    independently found row-quality reason is preserved; an unknown reading is a refusal, never a bypass.
    """
    expected_unit = LANE_UNITS.get(lane)
    if expected_unit is None:
        return _unreadable()
    if estimate.unit != expected_unit:
        return Check("P2", "fail", (Reason("unit", f"P2: estimate unit {estimate.unit} does not match lane {lane}"),)), []
    if raw.returncode not in READER_EXIT_CODES:
        return _reader_failure(raw.error or f"exit {raw.returncode}")
    if raw.error:
        return _reader_failure(raw.error)
    try:
        rows = _parse_rows(raw.output or "", lane)
    except _Unreadable:
        return _unreadable()
    account = (account or "").lower()
    selected = sorted((row for row in rows if row["account"] == account), key=lambda row: row["window"])
    metadata = [_window_metadata(row) for row in selected]
    reasons = []
    present = {row["window"] for row in selected}
    for window in sorted(set(REQUIRED_WINDOWS[lane]) - present):
        reasons.append(Reason("reading", f"P2: {lane}/{account}/{window} is not decision-grade: "
                                         f"missing required window"))
    fit_reasons = []
    for row in selected:
        # R5: a non-OK row already fails; its numeric fields may be `-` and never become zero.
        quality = _row_reasons(row, now)
        if row["state"] == "ok":
            quality += _numeric_reasons(row, lane)
        prefix = f"P2: {lane}/{account}/{row['window']} is not decision-grade: "
        reasons.extend(Reason("reading", prefix + detail) for detail in quality)
        if not quality and not _fits(row, lane, estimate):
            fit_reasons.append(Reason("fit", f"P2: estimate {estimate.text} does not fit "
                                             f"{lane}/{account}/{row['window']}"))
    reasons.extend(fit_reasons)
    if reasons:
        return Check("P2", "fail", tuple(reasons)), metadata
    return Check("P2", "pass", ()), metadata


# -----------------------------------------------------------------------------------------------------------
# Task 4 (spec R7, AC10/AC11): the stored brief snapshot, the slice-root/HEAD binding and the closed harness
# handoff. The snapshot bytes are held in memory only: they are the recorder-owned input, never `pf_json`.
# -----------------------------------------------------------------------------------------------------------
HEAD_RE = re.compile(r"^[0-9A-Fa-f]{7,40}$")
# The one fixed prompt Pi/Codex receive as a single argv element; Claude gets the brief bytes instead.
PROMPT = "Read {brief} and do exactly what it says. Work only in {cwd}."

# R7's closed invocation grammar, copied literally from the spec's table. The product tables are the binding
# interface, so a later harness form is a deliberate edit here, never a guess about an unknown option's arity.
HARNESS_MODES = {"claude": ("-p", "--print"), "pi": ("-p", "--print"), "codex": ("exec",)}
CLAUDE_VALUE_OPTIONS = ("--output-format", "--setting-sources", "--permission-mode", "--allowedTools",
                        "--disallowedTools", "--tools")
CLAUDE_SWITCHES = ("--verbose", "--safe-mode")
PI_VALUE_OPTIONS = ("--provider", "--mode", "--thinking", "--tools", "--exclude-tools", "--extension",
                    "--session-dir")
PI_SWITCHES = ("--no-session", "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-themes",
               "-c", "--continue")
CODEX_VALUE_OPTIONS = ("--sandbox", "--color", "--output-last-message", "-o")
CODEX_SWITCHES = ("--json", "--skip-git-repo-check", "--full-auto")
_VALUE_TABLE = {"claude": CLAUDE_VALUE_OPTIONS, "pi": PI_VALUE_OPTIONS, "codex": CODEX_VALUE_OPTIONS}
_SWITCH_TABLE = {"claude": CLAUDE_SWITCHES, "pi": PI_SWITCHES, "codex": CODEX_SWITCHES}
# Short aliases fold onto their one canonical option, so `-e` and `--extension` are the same single option.
# PX8 §6 requires Codex's explicit `-s danger-full-access`, so `-s` is the one alias PF adds for `--sandbox`.
OPTION_ALIASES = {"-e": "--extension", "-o": "--output-last-message", "-c": "--continue", "-s": "--sandbox"}
MODEL_OPTIONS = {"claude": ("--model",), "pi": ("--model",), "codex": ("--model", "-m")}


@dataclass(frozen=True)
class BriefSnapshot:
    """One supplied-byte read of the checked brief: its path, exact bytes and SHA-256 (memory only)."""
    path: str
    data: bytes
    sha256: str


@dataclass(frozen=True)
class Handoff:
    """The owned harness input. `stdin_bytes` null means DEVNULL; bytes (even b'') are the brief stream."""
    harness: str | None
    argv: tuple[str, ...]
    stdin_bytes: bytes | None
    pi_session_dir: str | None
    reasons: tuple[Reason, ...]


@dataclass(frozen=True)
class PiBinding:
    """PX8 §5 integration: the Pi session the host runner owns for this launch.

    `session_dir` is the runner's effective directory (a new run's `<area>/pi-session`, or the stored directory
    of the `--resume-run` row). `resume_run`/`resume_model` describe the continued row, when there is one; the
    runner has already required it to be an ended same-project/slice/seat Pi seat, and PF adds that its model is
    exactly this launch's model (R7).
    """
    session_dir: str
    resume_run: str | None = None
    resume_model: str | None = None


def read_brief(path):
    """R7: the single byte snapshot of the supplied brief; IO errors propagate to the caller."""
    with open(path, "rb") as handle:
        data = handle.read()
    return BriefSnapshot(path, data, hashlib.sha256(data).hexdigest())


def _within(path, root):
    return path == root or path.startswith(root + os.sep)


def _git_line(path, *args, env):
    """(stdout line or None, detail) for one Git query with every caller `GIT_*` name removed."""
    try:
        proc = subprocess.run(["git", "-C", path, *args], stdin=subprocess.DEVNULL, capture_output=True,
                              text=True, timeout=GIT_TIMEOUT, env=_git_env(env))
    except (OSError, subprocess.SubprocessError) as error:
        return None, one_line(error) or error.__class__.__name__
    if proc.returncode != 0:
        return None, one_line((proc.stderr or "").strip()) or f"git exit {proc.returncode}"
    return (proc.stdout or "").strip() or None, None


def _project_of(path):
    """(project id or None, detail) for a directory; a malformed project file is a diagnostic, not a raise."""
    try:
        import anjirlib.core.sessions as sessions
        return sessions.project_id(path), None
    except Exception as error:  # a malformed project file must not become a traceback in the recorder
        return None, one_line(error) or error.__class__.__name__


def _slice_root(log, env):
    """R7: (slice root or None, detail) by Git top-level discovery from the log's parent.

    The log is the recorder's existing input, so the root comes from the log, never from the seat's cwd: that
    is what lets a detached reviewer copy keep its log under the slice worktree. A path whose own directory is
    missing is inspected through its nearest existing ancestor, exactly as R4 does for a missing root.
    """
    directory = os.path.dirname(os.path.normpath(log))
    root, detail = _git_line(_nearest_existing(directory), "rev-parse", "--show-toplevel", env=env)
    return (os.path.realpath(root) if root is not None else None), detail


def _root_reasons(cwd, root, log, slice, project_id, detail=None):
    """R7: project identity first, then the lexical and resolved `<root>/.devrun/<slice>/` convention."""
    if not project_id:
        return [Reason("root", f"P3: cannot resolve slice worktree: no resolvable project for {one_line(cwd)}")]
    if root is None:
        return [Reason("root", f"P3: cannot resolve slice worktree: {one_line(log)} is not in a git worktree: "
                               f"{detail or 'git failed'}")]
    observed, project_detail = _project_of(root)
    if observed != project_id:
        return [Reason("root", f"P3: cannot resolve slice worktree: {one_line(root)} belongs to project "
                               f"{one_line(observed if observed is not None else project_detail)}, "
                               f"not {one_line(project_id)}")]
    if not os.path.isabs(log):
        return [Reason("root", f"P3: cannot resolve slice worktree: log path {one_line(log)} is not absolute")]
    directory = os.path.dirname(os.path.normpath(log))
    convention = os.path.join(root, ".devrun", slice)
    if not _within(os.path.abspath(directory), convention):
        return [Reason("root", f"P3: cannot resolve slice worktree: log directory {one_line(directory)} "
                               f"is not under {one_line(convention)}")]
    if not _within(os.path.realpath(directory), os.path.realpath(convention)):
        return [Reason("root", f"P3: cannot resolve slice worktree: log directory {one_line(directory)} "
                               f"resolves outside {one_line(convention)}")]
    if os.path.islink(log) and not _within(os.path.realpath(log), os.path.realpath(convention)):
        return [Reason("root", f"P3: cannot resolve slice worktree: log file {one_line(log)} resolves "
                               f"outside {one_line(convention)}")]
    return None


def _stored_copy(snapshot, directory):
    """R7: True when a regular file below `directory` holds exactly the supplied bytes.

    Only regular files are considered; a symlink whose target resolves outside the briefs directory is not a
    stored copy, and a symlinked directory is never descended into. Tracking is not required.
    """
    if not os.path.isdir(directory):
        return False
    real_directory = os.path.realpath(directory)
    for base, _dirs, files in os.walk(directory, followlinks=False):
        for name in sorted(files):
            path = os.path.join(base, name)
            if not os.path.isfile(path):
                continue
            if not _within(os.path.realpath(path), real_directory):
                continue
            try:
                with open(path, "rb") as handle:
                    data = handle.read()
            except OSError:
                continue
            if data == snapshot.data:
                return True
    return False


def bind_brief_head(*, snapshot, cwd, log, slice, project_id, expected_head, env):
    """R7: (P3 check, observed `slice_root`/`observed_head`) for the stored-brief/root/HEAD binding.

    Order is project identity, root convention, stored copy, then cwd HEAD: a project mismatch is reported
    before any convention or stored-copy diagnostic. The slice root is discovered from the log's parent and
    HEAD is always the actual cwd HEAD, never the log root's, so a detached cwd is compared against itself.
    """
    observed = {"slice_root": None, "observed_head": None}
    root, root_detail = _slice_root(log, env) if isinstance(log, str) else (None, "log path is not text")
    observed["slice_root"] = root
    head, head_error = _git_line(cwd, "rev-parse", "HEAD", env=env)
    if head is not None:
        observed["observed_head"] = head
    reasons = list(_root_reasons(cwd, root, log, slice, project_id, root_detail) or ())
    if reasons:
        return Check("P3", "fail", tuple(reasons)), observed
    directory = os.path.join(observed["slice_root"], ".devrun", slice, "briefs")
    if not _stored_copy(snapshot, directory):
        return Check("P3", "fail", (Reason("stored-brief", f"P3: brief {one_line(snapshot.path)} has no "
                                                          f"byte-equal stored copy under {one_line(directory)}"),)), observed
    if head is None:
        reasons.append(Reason("head", f"P3: HEAD <unknown> does not match {one_line(expected_head)}: "
                                      f"{head_error or head_detail or 'git failed'}"))
    elif not isinstance(expected_head, str) or not HEAD_RE.fullmatch(expected_head) \
            or not head.lower().startswith(expected_head.lower()):
        reasons.append(Reason("head", f"P3: HEAD {head} does not match {one_line(expected_head)}"))
    if reasons:
        return Check("P3", "fail", tuple(reasons)), observed
    return Check("P3", "pass", ()), observed


def recheck_identity(snapshot, cwd, observed_head, *, env):
    """R7/AC20: exact current bytes and full HEAD equality at the action point; any IO error counts as changed.

    The snapshot is never updated to the changed bytes, so a second recheck still sees the original input.
    """
    reasons = []
    try:
        with open(snapshot.path, "rb") as handle:
            data = handle.read()
    except OSError:
        data = None
    if data != snapshot.data:
        reasons.append(Reason("changed", "P3: checked input changed before spawn: brief"))
    head, _detail = _git_line(cwd, "rev-parse", "HEAD", env=env)
    if head is None or head != observed_head:
        reasons.append(Reason("changed", "P3: checked input changed before spawn: HEAD"))
    return tuple(reasons)


def _argv_reason(detail):
    return Reason("argv", f"P3: unsupported harness argv: {detail}")


def _model_reason(model):
    return Reason("model", f"P3: harness model must occur once and equal {one_line(model)}")


_PROMPT_REASON = Reason("prompt", "P3: harness argv already carries a positional prompt")


def _parse_options(tokens, harness, model):
    """R7: (values, switches) or one Reason. Diagnostics name the token as written; a duplicate names the
    spelling that created it, so `-e` plus `--extension` reports `-e occurs twice`."""
    values, switches, spellings, model_values = {}, {}, {}, []
    value_options, switch_options = _VALUE_TABLE[harness], _SWITCH_TABLE[harness]
    index = 0
    while index < len(tokens):
        token = tokens[index]
        index += 1
        if token == "--":
            return _argv_reason("a bare -- is not allowed")
        if not token.startswith("-") or token == "-":
            return _PROMPT_REASON
        name, separator, inline = token.partition("=")
        canonical = OPTION_ALIASES.get(name, name)
        if name in MODEL_OPTIONS[harness]:
            if separator and not name.startswith("--"):
                # Only a long option accepts `=VALUE`; Codex's `-m VALUE` is the short form's sole spelling.
                return _argv_reason(f"{name} does not accept =VALUE")
            if separator:
                value = inline
            else:
                if index >= len(tokens):
                    return _model_reason(model)
                value = tokens[index]
                index += 1
            model_values.append(value)
            continue
        if canonical in value_options:
            if separator and not name.startswith("--"):
                return _argv_reason(f"{name} does not accept =VALUE")
            if separator:
                if inline == "":
                    return _argv_reason(f"{name} needs a nonempty value")
                value = inline
            else:
                if index >= len(tokens):
                    return _argv_reason(f"{name} needs a value")
                value = tokens[index]
                index += 1
            if canonical in values:
                return _argv_reason(f"{spellings[canonical]} occurs twice")
            if value == "":
                return _argv_reason(f"{name} needs a nonempty value")
            values[canonical], spellings[canonical] = value, name
            continue
        if canonical in switch_options:
            if separator:
                return _argv_reason(f"{name} does not take a value")
            if canonical in switches:
                return _argv_reason(f"{spellings[canonical]} occurs twice")
            switches[canonical], spellings[canonical] = True, name
            continue
        return _argv_reason(f"unknown option {name}")
    if len(model_values) != 1 or model_values[0] != model:
        return _model_reason(model)
    return values, switches


def _pi_link(conn, project_id, slice, seat, model, pi_session_dir):
    """R7: the recorded Pi continuation link; null historical metadata never qualifies."""
    import anjirlib.core.seat_runs as seat_runs
    # ROSTER R3: the seat is compared canonically on both sides, so a run stored under an old spelling still
    # links a continuation; the stored spelling is never rewritten.
    from anjirlib.core.seat_names import canonical as canonical_seat
    rows = [row for row in conn.execute(
        "SELECT id, seat, pf_json FROM seat_runs WHERE project_id IS ? AND slice=? AND"
        " model=? AND ended_at IS NOT NULL AND " + seat_runs._executed(conn) +
        " ORDER BY started_at, id", (project_id, slice, model))
        if canonical_seat(row["seat"]) == canonical_seat(seat)]
    for row in rows:
        try:
            payload = json.loads(row["pf_json"] or "{}")
        except (TypeError, ValueError):
            continue
        if isinstance(payload, dict) and payload.get("pi_session_dir") == pi_session_dir:
            return None
    return _argv_reason(f"no ended executed Pi run of {one_line(model)} in this slice and seat records "
                        f"session directory {one_line(pi_session_dir)}")


def _prompt_reasons(snapshot, cwd):
    """R7: the fixed prompt needs an absolute checked brief path and the actual absolute cwd, both unambiguous."""
    if snapshot is None:
        return [Reason("prompt", "P3: no checked brief is available for the harness handoff")]
    reasons = []
    if not os.path.isabs(snapshot.path) or any(ch in snapshot.path for ch in "\x00\r\n"):
        reasons.append(Reason("prompt", "P3: harness prompt path "
                                        f"{one_line(snapshot.path)} is not an unambiguous absolute path"))
    if not os.path.isabs(cwd) or any(ch in cwd for ch in "\x00\r\n"):
        reasons.append(Reason("prompt", "P3: harness prompt working directory "
                                        f"{one_line(cwd)} is not an unambiguous absolute path"))
    return reasons


def build_handoff(argv, *, model, snapshot, cwd, env, conn, project_id, slice, seat, pi=None):
    """R7: the owned harness handoff for one launch, or the ordered reasons that refuse it.

    A refused handoff carries no runnable argv, no stdin stream and no session directory. Claude receives the
    checked brief bytes; Pi/Codex receive DEVNULL plus exactly one fixed prompt argument. No harness is run to
    learn its CLI: these are the specified supported forms.

    `pi` (a `PiBinding`) is the PX8 runner's own Pi session: the runner owns the session directory, so a
    `--session-dir` option is refused and `-c`/`--continue` is bound by the named `--resume-run` row instead of
    by a recorded `--session-dir` (PX8 §5 replaces PF's R7 directory link; `pi=None` keeps the standalone PF
    behavior used by the pure unit tests).
    """
    if not argv:
        return Handoff(None, (), None, None, (Reason("harness", "harness not supported"),))
    harness = os.path.basename(argv[0])
    if harness not in HARNESS_MODES:
        return Handoff(None, (), None, None, (Reason("harness", "harness not supported"),))
    rest = list(argv[1:])
    modes = HARNESS_MODES[harness]
    if not rest or rest[0] not in modes:
        return Handoff(harness, (), None, None,
                       (_argv_reason(f"{harness} needs {' or '.join(modes)} first"),))
    parsed = _parse_options(rest[1:], harness, model)
    if isinstance(parsed, Reason):
        return Handoff(harness, (), None, None, (parsed,))
    values, switches = parsed
    pi_session_dir = None
    if harness == "pi":
        provider = values.get("--provider")
        if provider is not None and not model.startswith(provider + "/"):
            return Handoff(harness, (), None, None,
                           (_argv_reason(f"provider {one_line(provider)} does not match model "
                                         f"{one_line(model)}"),))
        if pi is not None:
            if "--session-dir" in values:
                return Handoff(harness, (), None, None,
                               (_argv_reason("--session-dir is refused: the runner owns the Pi session directory"),))
            pi_session_dir = pi.session_dir
            if "--continue" in switches:
                if pi.resume_run is None:
                    return Handoff(harness, (), None, None, (_argv_reason("-c needs --resume-run"),))
                if pi.resume_model != model:
                    return Handoff(harness, (), None, None,
                                   (_argv_reason(f"resume run {one_line(pi.resume_run)} is not an ended "
                                                 f"executed Pi run of {one_line(model)}"),))
        elif "--session-dir" in values:
            directory, directory_reasons = inspect_external_directory(values["--session-dir"], env=env)
            if directory_reasons:
                return Handoff(harness, (), None, None,
                               (_argv_reason(f"session directory {one_line(values['--session-dir'])} is not an "
                                             "external directory"),))
            pi_session_dir = directory
        if pi is None and "--continue" in switches:
            if pi_session_dir is None:
                return Handoff(harness, (), None, None, (_argv_reason("-c needs --session-dir"),))
            if not project_id:
                return Handoff(harness, (), None, None,
                               (_argv_reason("no resolvable project for a continuation link"),))
            link = _pi_link(conn, project_id, slice, seat, model, pi_session_dir)
            if link is not None:
                return Handoff(harness, (), None, None, (link,))
    if harness == "claude":
        if snapshot is None:
            return Handoff(harness, (), None, None,
                           (Reason("prompt", "P3: no checked brief is available for the harness handoff"),))
        return Handoff(harness, tuple(argv), snapshot.data, None, ())
    reasons = _prompt_reasons(snapshot, cwd)
    if reasons:
        return Handoff(harness, (), None, None, tuple(reasons))
    prompt = PROMPT.format(brief=snapshot.path, cwd=os.path.abspath(cwd))
    return Handoff(harness, tuple(argv) + (prompt,), None, pi_session_dir, ())


# -----------------------------------------------------------------------------------------------------------
# Task 5 (spec R8/R9, AC13/AC14/AC19): inactive P4 and the named computed containment check.
#
# P4 ships inactive. `PX8_PF_CONTAINMENT_V1` is a code constant only: no environment variable, CLI flag or
# user-settable value may enable, disable or bypass it (R8), and tests patch it in-process. `ContainmentEvidence`
# and `query_px8_containment` are PF's *own* adapter contract for the future PX8 integration, not an alleged
# PX8 API: before integration the query raises `ContainmentUnavailable` rather than synthesizing a pass.
# -----------------------------------------------------------------------------------------------------------
PX8_PF_CONTAINMENT_V1 = False

P4_INACTIVE_NOTICE = "anjir: seat-run: pf: P4 inactive; manual containment check required"
P4_INACTIVE_STDERR = "anjir: seat-run-check: PX8 containment is inactive"
# R9: only these evidence shapes are recognized at all; a response lacking every one of them is an error.
EVIDENCE_FIELDS = ("enforcement", "self_test")


class ContainmentUnavailable(RuntimeError):
    """The PX8 containment query is not integrated in this build: a refusal, never a synthesized pass."""


@dataclass(frozen=True)
class ContainmentEvidence:
    """One named PX8 containment result. `None` for a flag means the response did not report it."""
    project_id: str
    slice: str
    run_id: str
    enforcement: bool | None
    self_test: bool | None
    detail: str


def query_px8_containment(target):
    """R9: the named PX8 containment query for exactly one ended run.

    PX8 is not in this copy (spec §1 "Evidence status": A1–A5 are integration assumptions), so this adapter has
    no authoritative source to call. It refuses explicitly; a caller that catches this and marks a pass would be
    inventing evidence, which R9 forbids.
    """
    raise ContainmentUnavailable(
        "PX8 containment query is unavailable in this build (capability stays false until AC15)")


def p4_check(*, capable, reasons=()):
    """R8: the P4 check for one launch, plus the one-time inactive notice (or None).

    Inactive is `inactive` with no reasons and never `pass`; a launch that is otherwise authorized prints the
    manual-containment notice once. Reasons are only rendered when capable code computed them.
    """
    if not capable:
        return Check("P4", "inactive", ()), P4_INACTIVE_NOTICE
    return Check("P4", "fail" if reasons else "pass", tuple(reasons)), None


def _bounded(text, limit=2000):
    return one_line(text)[:limit]


def containment_result(target, evidence):
    """R9: (`pass`|`fail`|`error`, bounded detail) from one named PX8 response; deterministic and pure.

    Identity is checked first: a response for another project/slice/run, an empty/transport failure (`None`) or
    one that reports no recognizable required field at all is `error`, never a vacuous pass. Positive enforcement
    with a *missing* self-test is a `fail` (missing required evidence), not an error. Report text, denials, tags
    and owner words are informational only: they never influence the state.
    """
    if evidence is None:
        return "error", "no containment response"
    if not isinstance(evidence, ContainmentEvidence):
        return "error", "unrecognized containment response"
    expected = (target.get("project_id"), target.get("slice"), target.get("id"))
    observed = (evidence.project_id, evidence.slice, evidence.run_id)
    if observed != expected:
        return "error", _bounded(f"containment response identity {observed[0]}/{observed[1]}/{observed[2]} "
                                 f"does not match {expected[0]}/{expected[1]}/{expected[2]}")
    if evidence.enforcement is None and evidence.self_test is None:
        return "error", _bounded(f"unrecognized containment response: {evidence.detail or 'no required field'}")
    if not isinstance(evidence.enforcement, bool) or not isinstance(evidence.self_test, bool):
        return "fail", _bounded(evidence.detail or "missing required enforcement/self-test evidence")
    if evidence.enforcement and evidence.self_test:
        return "pass", _bounded(evidence.detail or "enforcement and self-test passed")
    return "fail", _bounded(evidence.detail or "failed enforcement/self-test evidence")


def check_named_run(run_id, *, conn, project_id, stdout, stderr):
    """R9: `anjir seat-run-check RUN_ID`. Returns 0/pass, 1/fail, 2/error and prints the exact result line.

    Inactive code returns 2 with the exact diagnostic before resolving a target, querying or marking. Capable
    code resolves exactly one ended executed target in the served database and current project, asks the named
    PX8 query for that run only, and atomically replaces the mark. A persistence failure returns 2 with a
    diagnostic and never claims an updated mark. There is no owner/tag/report/force/verdict input.
    """
    if not PX8_PF_CONTAINMENT_V1:
        print(P4_INACTIVE_STDERR, file=stderr)
        return 2
    import anjirlib.core.seat_runs as seat_runs
    try:
        target = seat_runs.pf_check_target(conn, project_id, run_id)
    except ValueError as error:
        print(f"anjir: seat-run-check: {one_line(error)}", file=stderr)
        return 2
    except Exception as error:  # a ledger read error is an error, never a pass
        print(f"anjir: seat-run-check: cannot read run {one_line(run_id)}: {one_line(error)}", file=stderr)
        return 2
    try:
        evidence = query_px8_containment(target)
        state, detail = containment_result(target, evidence)
    except Exception as error:
        state, detail = "error", _bounded(one_line(error) or error.__class__.__name__)
    try:
        seat_runs.store_containment(conn, run_id, state, time.time(), detail)
    except Exception as error:
        print(f"anjir: seat-run-check: record error: {one_line(error)}", file=stderr)
        return 2
    print(f"seat-run-check {run_id} containment={state}: {detail}", file=stdout)
    return {"pass": 0, "fail": 1, "error": 2}[state]
