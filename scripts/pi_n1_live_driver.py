#!/usr/bin/env python3
"""PI-N1 Task 11 (R1-R7, R9-R11; AC3/AC5/AC6/AC10): the one isolated live acceptance driver.

This is acceptance infrastructure, never a second domain engine. It observes Pi 1.4.0 under a PTY, the
shipped extension and the managed `anjir seat-run` path, records raw evidence under one new evidence
directory per invocation, and exits 0 only when every named assertion for the requested case holds *and*
cleanup completed. It never writes core state itself: rows and verdicts are read back out of the ledger.

Evidence directory files (new, never reused): `commands.jsonl` (every child argv this invocation ran),
`assertions.json` (the named case assertions), `stdout.log`, `stderr.log`, `environment-names.json`
(names only, never values) and `result.md` (ending `OK` or `blocked: <reason>`).

Offline safety: the four methods of `tests/test_pi_n1_live_driver.py` mock `subprocess`, the runner
endpoint, tmux and the clock; they never spawn anything. `--self-check` validates the planned fixtures and
commands and never launches a harness, model, runner or tmux. `--case` runs only on the VPS as `dev`
through PX8; `--cost` runs only under the PM's cost protocol (spec exception).

Pi 1.4.0 conformance: the reference copied under `.devrun/pi-n1/facts/pi-1.4.0-ref/` is the only Pi source
used. `CONFORMANCE` names every shape this driver relies on with its `file:line` source; a live case whose
required observation that reference does not settle blocks with the missing fact named, never a guess.
"""
import argparse
import hashlib
import json
import os
import pwd
import re
import shlex
import shutil
import signal
import sqlite3
import stat
import socket
import subprocess
import sys
import tempfile
import threading
import time
import uuid
from pathlib import Path
from types import SimpleNamespace

_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
if _ROOT not in sys.path:  # `python3 -B scripts/pi_n1_live_driver.py`: scripts/ is sys.path[0] when executed
    sys.path.insert(0, _ROOT)

from anjirlib.core import occupancy, preflight, seat_runner, seat_runs, seat_sandbox  # noqa: E402
from anjirlib.core.seat_names import canonical as canonical_seat  # noqa: E402

# The PM's AC10 model (plan line 49, D-20; `.devrun/pi-n1/facts/acceptance/host-preconditions.md`): its codex
# lane is decision-grade on the VPS. The plan's live commands carry no model option, so the driver holds it as
# this one named constant and its preflight re-reads that lane under the drill HOME.
MODEL = "openai/gpt-5.6-terra"
PI_BUILD = "1.4.0"
COST_PI_MODEL = "openai/gpt-6.1-sol"
COST_CLAUDE_MODEL = "claude-opus-5-5"
# `claude -p` denies an unapproved Bash call; the workflow needs exactly this one command (measured
# 2026-11-02: without it the call is refused and the earlier "OK" was a wrong PASS).
COST_CLAUDE_ALLOWED = "Bash(anjir operation:*)"
COST_ACCOUNT = "A"
COST_FIRST_PROMPT = "Reply with the single word READY. Do not call tools."
# `anjir register --harness pi --name <seat>` takes a seat only when NAME is an installation seat
# (`sessions.register_pi` -> `occupancy.is_installation_seat`, default roster `anjirlib/defaults/seats.toml`).
# The drill's seats are the canonical installation seat ids `project-manager` and `code-writer`. Explicit
# operands accept the old spellings `pm`/`dev` only while the compatibility window is open; stored rows may
# carry them forever and are read through `seat_names.canonical`.
# `developer` is a handle, so it never holds a seat.
PM_SEAT = "project-manager"
NON_PM_SEAT = "code-writer"
MODEL_PROOF_PROMPT = COST_FIRST_PROMPT
MODEL_PROOF_TIMEOUT = 180.0
COST_PI_WORKFLOW = ("Discover the anjir health tool with tool_search, call anjir_health once, and report "
                    "its result.")
COST_CLAUDE_WORKFLOW = ('Use Bash once to send {"api_version":1,"operation":"health","args":{}} on stdin '
                        'to anjir operation --request -, then report its result.')
DRILL_SESSION = "pi-n1-sender"
IDENTITY_TIMEOUT = 90
# rf9: pi-refresh prints its relay-started line before the detached relay has written its log.
RELAY_LOG_TIMEOUT = 30
DRILL_PANE = "%0"
# rf8: Pi's first-run dialog in the receiver pane; the relay wait answers it as an operator would.
TRUST_DIALOG = "Trust project folder?"
TRUST_SESSION_OPTION = "Trust (this session only)"
TRUST_OPTIONS = ("Trust", "Trust parent folder", TRUST_SESSION_OPTION,
                 "Do not trust", "Do not trust (this session only)")
PI_HOME_KEYS = seat_sandbox.HARNESS_HOME_ENV["pi"]
PF_FLAGS = ("--brief", "--head", "--estimate", "--basis")
ALLOWED_VERDICTS = tuple(seat_runs._VERDICTS)
MANAGED_VERDICTS = ("ok", "blocking", "blocked")
ANJIR_TOOLS = ("anjir_health", "anjir_roster", "anjir_sessions", "anjir_whoami", "anjir_handoffs_list",
               "anjir_wrap", "anjir_claim", "anjir_handover_offer", "anjir_handover_accept",
               "anjir_handover_cancel")
READ_TOOLS = frozenset({"anjir_health", "anjir_roster", "anjir_sessions", "anjir_whoami",
                        "anjir_handoffs_list"})
CASES = ("tools", "context", "refresh", "verdict", "seat-result")
COSTS = ("pi-first", "pi-workflow", "claude-first", "claude-workflow")
TRANSPORT_MODES = ("success-proxy", "exit-3", "exit-2", "exit-4", "malformed", "multiple", "none", "unicode", "spawn-fail")
COST_FIELDS = ("harness", "build", "account", "model", "provider", "prompt", "cwd", "revision", "loadout",
               "context_policy", "command", "requests", "wall_s", "activations", "raw_paths", "roots",
               "evidence_root", "flags_verified")
USAGE_FIELDS = ("input", "output", "cacheRead", "cacheWrite", "totalTokens")
CLAUDE_USAGE_FIELDS = ("input_tokens", "output_tokens", "cache_read_input_tokens",
                       "cache_creation_input_tokens")
# Where `usage_total` in cost.json comes from. Pi: the driver sums every assistant message's usage
# (`usage_per_request` keeps the list, `usage_last_request` the final one). Claude: the driver sums
# nothing; it takes the top-level `usage` of the last stream-json document that has one (the final
# `result` document, the whole run) and `usage_last_request` stays absent.
USAGE_SOURCE = {"pi": "sum of the usage of every assistant message in the fresh session files",
                "claude": "top-level usage of the last stream-json document that carries one (whole run)"}
REQUIRED_USAGE_FIELDS = {"pi": ("input", "output", "cacheRead", "cacheWrite"),
                         "claude": CLAUDE_USAGE_FIELDS}
PLANNED_ENV = ("ANJIR_DB", "ANJIR_PI_HOME", "HOME", "LANG", "LC_ALL", "PATH", "PI_CODING_AGENT_DIR",
               "TMPDIR")
NO_SERVER = "no server running on "

# Pi 1.4.0 shapes this driver relies on, each with its source in the permitted reference copy.
CONFORMANCE = (
    ("session-file-location", "session-format.md:10-16"),
    ("session-tool-declarations", "session-format.md:87-97"),
    ("model-change-entry", "session-format.md:120-125"),
    ("usage-fields", "session-format.md:150-160"),
    ("agent-settled", "json.md:40-52"),
    ("session-tool-results", "session-format.md:108-110"),
    ("tool-execution-events", "json.md:105-107"),
    ("typed-tool-result-hook", "types.d.ts:985-1000"),
    ("session-dir-override", "cli.md:96-97"),
    ("agent-dir-variable", "environment-variables.md:66-70"),
    ("project-approve-flag", "cli.md:290"),
    ("get-all-tools", "types.d.ts:1283-1284"),
    ("tool-info-shape", "types.d.ts:1577-1583"),
    ("context-usage-shape", "types.d.ts:197-203"),
    ("session-shutdown-hook", "extensions.md:54"),
)

REQUIRED_ASSERTIONS = {
    "tools": ("settings-tool-search", "schema-fetch-once", "deferred-allow-list", "no-register-tool",
              "first-request-absent-deferred-schemas", "tool-search-discovery", "typed-health-result",
              "annotations-and-namespace", "schema-start-failure-notice", "schema-start-failure-no-tools",
              "pi-usable-after-schema-failure", *("transport-" + mode for mode in TRANSPORT_MODES)),
    "context": ("live-model-read", "facts-schema2", "context-line-exact", "no-stale-fallback",
                "model-switch-recorded"),
    "refresh": ("private-socket", "global-home", "no-pi-home-keys", "keys-unset-after-each-case",
                "single-refresh-command", "prewrite-refusal-counts", "carrier-expansion", "nonpm-line",
                "receiver-cwd-db-homes", "session-start-registration", "ordered-gate-timestamps",
                "failure-branches", "no-double-occupancy", "sender-alive-until-accept", "resolver-path",
                "cleanup-ls-no-server", "cleanup-socket-absent", "drill-runner-stopped"),
    "verdict": ("managed-exit-zero", "verdict-normalized", "verdict-jsonl", "verdict-stderr", "verdict-row"),
    "seat-result": ("managed-exit-zero", "structured-result", "result-file", "result-row", "result-jsonl",
                    "result-stderr"),
    "self-check": ("fixtures-present", "conformance-recorded", "paths-isolated", "commands-planned",
                   "no-launch"),
}


class SetupError(RuntimeError):
    """The named setup is not isolated/authorized; the run is blocked before any launch."""


class Blocked(RuntimeError):
    """A live observation the Pi reference does not settle, or a failed live subcase: block, never guess."""


class CaseInterrupted(Blocked):
    """A terminating signal interrupted an owned live drill; cleanup must still retain and remove it."""


# Linux sockaddr_un.sun_path has 108 bytes including its terminating NUL.
EXTENSION_SOCKET_LIMIT = 107
EXTENSION_SOCKET_ID = "00000000-0000-0000-0000-000000000000"
EXTENSION_SESSION_ID = EXTENSION_SOCKET_ID
AGENT_END_MARKER = "PI_N1_AGENT_END"
# The tmux server picks its socket directory from this one-word variable, never from TMPDIR.
TMUX_SOCKET_VARIABLE = "TMUX_" + "TMPDIR"
SOCKET_PATH_LIMITS = {"darwin": 104, "linux": 108}
# The fixed tail of the child PATH; the pi directory and the operator's node directory precede it.
CHILD_PATH_TAIL = "/usr/local/bin:/usr/bin:/bin"


def one_line(value):
    """One physical line, so every evidence file stays line-oriented."""
    return " ".join(str(value).split())


def read_text(path):
    try:
        with open(path, encoding="utf-8", errors="replace") as handle:
            return handle.read()
    except OSError:
        return None


def write_json(path, payload):
    Path(path).parent.mkdir(parents=True, exist_ok=True)
    Path(path).write_text(json.dumps(payload, indent=2, sort_keys=True) + "\n", encoding="utf-8")


def read_json(path):
    try:
        with open(path, encoding="utf-8") as handle:
            return json.load(handle)
    except (OSError, ValueError):
        return None


def read_json_text(text):
    try:
        return json.loads(text)
    except (TypeError, ValueError):
        return None


class Evidence:
    """One new, non-overwritten evidence directory. Reuse is a setup refusal, never an overwrite."""

    FILES = ("commands.jsonl", "assertions.json", "stdout.log", "stderr.log", "environment-names.json",
             "result.md")

    def __init__(self, path):
        self.path = Path(path)
        self.records = []
        self.case = None

    def prepare(self):
        if self.path.exists():
            raise SetupError(f"evidence directory {self.path} already exists; every invocation needs a new one")
        self.path.mkdir(parents=True)
        for name in self.FILES:
            (self.path / name).write_text("", encoding="utf-8")
        write_json(self.path / "assertions.json", {"case": None, "assertions": []})
        write_json(self.path / "environment-names.json", {"names": []})

    def record(self, ident, ok, detail=""):
        self.records.append({"id": ident, "ok": bool(ok),
                             "detail": one_line(detail)[:400] if detail else ""})

    def command(self, entry):
        """Append one executed or planned child to `commands.jsonl` (never a secret or an env value)."""
        with open(self.path / "commands.jsonl", "a", encoding="utf-8") as handle:
            handle.write(json.dumps(entry, sort_keys=True) + "\n")

    def environment(self, env):
        write_json(self.path / "environment-names.json", {"names": sorted(env)})

    def stdout(self, text):
        with open(self.path / "stdout.log", "a", encoding="utf-8") as handle:
            handle.write(text)

    def stderr(self, text):
        with open(self.path / "stderr.log", "a", encoding="utf-8") as handle:
            handle.write(text)

    def finish(self, case, ok, problems):
        self.case = case
        write_json(self.path / "assertions.json", {"case": case, "assertions": self.records})
        lines = [f"# PI-N1 live driver: {case}", ""]
        for item in self.records:
            lines.append(f"- {'ok' if item['ok'] else 'FAILED'} `{item['id']}` {item['detail']}".rstrip())
        if problems:
            lines += ["", "## problems", ""] + [f"- {one_line(problem)}" for problem in problems]
        lines += ["", "OK" if ok else "blocked: " + one_line("; ".join(problems))]
        (self.path / "result.md").write_text("\n".join(lines) + "\n", encoding="utf-8")
        return 0 if ok else 1


class Setup:
    """The drill layout and the identities one case runs under."""

    def __init__(self, evidence, root, home, tmpdir, agent_dir, pi_home, db, project, pi_bin, tmux_bin,
                 tmux_name, user, platform, px8, revision, pi_version, model, operator_home):
        self.evidence = evidence
        self.root = os.path.realpath(root)
        self.home = os.path.realpath(home)
        self.tmpdir = os.path.realpath(tmpdir)
        self.agent_dir = os.path.realpath(agent_dir)
        self.pi_home = os.path.realpath(pi_home)
        self.db = os.path.realpath(db)
        self.project = os.path.realpath(project)
        self.pi_bin = pi_bin
        self.tmux_bin = tmux_bin
        self.tmux_name = tmux_name
        self.user = user
        self.platform = platform
        self.px8 = px8
        self.revision = revision
        self.pi_version = pi_version
        self.model = model
        self.operator_home = os.path.realpath(operator_home)


def drill_name(root):
    return "pi-n1-" + hashlib.sha256(os.fsencode(os.path.realpath(root))).hexdigest()[:12]


def drill_paths(root):
    root = os.path.realpath(root)
    home = os.path.join(root, "home")
    return {"root": root, "home": home, "tmpdir": os.path.join(home, ".anjir", "t"),
            "agent_dir": os.path.join(home, ".pi", "a"), "pi_home": os.path.join(home, ".anjir", "p"),
            "project": os.path.join(root, "project"), "db": os.path.join(home, ".anjir", "state.db"),
            "briefs": os.path.join(root, "briefs"), "logs": os.path.join(root, "logs"),
            "results": os.path.join(root, "results")}


def relay_log_dir(setup):
    """Core writes `pi-relay-<offer>.log` beside ANJIR_DB, which now lives in `<home>/.anjir`."""
    return os.path.dirname(os.path.abspath(setup.db))


def extension_socket_path(setup, session_id=EXTENSION_SESSION_ID):
    """Longest documented Pi extension socket path for this isolated PI home."""
    return os.path.join(setup.pi_home, "pi", session_id, "anjir.sock")


def socket_path_limit(platform=None):
    """sun_path bytes including the terminating NUL: 104 on macOS, 108 on Linux."""
    return SOCKET_PATH_LIMITS.get(platform, SOCKET_PATH_LIMITS["linux"])


def socket_path_problem(path, platform, label):
    """A path at or over the host sun_path limit can never connect; block before it is used."""
    limit = socket_path_limit(platform)
    length = len(os.fsencode(path))
    if length >= limit:
        return (f"{label} socket path is {length} bytes ({length + 1} with NUL), at or over the "
                f"{limit}-byte limit: {path}")
    return None


def tmux_env(setup, env=None):
    """The environment every drill tmux call carries so its socket lives under the drill TMPDIR."""
    child = dict(env or {})
    child[TMUX_SOCKET_VARIABLE] = setup.tmpdir
    return child


def unix_connect(path):
    """One host-side AF_UNIX connect; raises the socket's own errors for the caller to classify."""
    probe = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    try:
        probe.settimeout(2)
        probe.connect(path)
    finally:
        probe.close()


def sender_alive(setup, sender, connect=unix_connect, exists=os.path.exists):
    """A sender is alive only while its namespace-local extension socket accepts a host connection."""
    native = sender.get("native") if isinstance(sender, dict) else None
    if not native:
        return False
    path = extension_socket_path(setup, native)
    if not exists(path):
        return False
    try:
        connect(path)
        return True
    except (ConnectionRefusedError, FileNotFoundError, NotADirectoryError):
        return False
    except OSError as error:
        raise Blocked(f"cannot probe the sender extension socket {path}: {one_line(error)}")


def child_path(setup):
    """The child PATH: the pi directory, the operator's node directory, then the fixed system tail.

    The pnpm `pi` shim is a script whose interpreter is `node`, which a Mac keeps outside the fixed tail
    (for example `/opt/homebrew/opt/node@22/bin`), so the shim dies with `exec: node: not found`. The
    operator's own `node` directory is added once, after the pi directory, and only when it differs from
    an entry already present; with no `node` on the operator PATH today's PATH is kept unchanged.
    """
    tail = CHILD_PATH_TAIL.split(os.pathsep)
    entries = [os.path.dirname(setup.pi_bin)]
    node_dir = os.path.dirname(shutil.which("node") or "")
    if node_dir and node_dir not in entries + tail:
        entries.append(node_dir)
    return os.pathsep.join(entries + tail)


def build_child_env(setup, extra=None, *, drill_home=False):
    """Isolate DB, facts and agent state; reserve the dedicated HOME for the pm refresh drill."""
    env = {"HOME": setup.home if drill_home else setup.operator_home, "TMPDIR": setup.tmpdir, "ANJIR_DB": setup.db, "ANJIR_PI_HOME": setup.pi_home,
           "PI_CODING_AGENT_DIR": setup.agent_dir, "LANG": "C.UTF-8", "LC_ALL": "C.UTF-8",
           "PATH": child_path(setup)}
    if extra:
        env.update(extra)
    return env


def planned_commands():
    """The exact commands this driver would run, as named argv lists (recorded by `--self-check`)."""
    commands = [{"argv": [sys.executable, "-B", "scripts/pi_n1_live_driver.py", "--case", case,
                          "--evidence", f".devrun/pi-n1/facts/acceptance/live/{case}"]} for case in CASES]
    for cost in COSTS:
        commands.append({"argv": [sys.executable, "-B", "scripts/pi_n1_live_driver.py", "--cost", cost,
                                  "--evidence", f".devrun/pi-n1/facts/acceptance/cost/{cost}"]})
    return commands


# -------------------------------------------------------------------------------------------------------
# Assertion judging: only named assertions decide, never a captured `OK` string.
# -------------------------------------------------------------------------------------------------------
def judge(case, records):
    """`(ok, problems)` for one case's assertion records: complete, unique, known ids, each ok."""
    if case not in REQUIRED_ASSERTIONS:
        return False, [f"unknown case {case}"]
    required = REQUIRED_ASSERTIONS[case]
    problems, seen = [], {}
    for item in records:
        ident = item.get("id")
        if ident in seen:
            problems.append(f"duplicate assertion {ident}")
            continue
        seen[ident] = item
    for ident in required:
        if ident not in seen:
            problems.append(f"missing assertion {ident}")
    for ident in seen:
        if ident not in required:
            problems.append(f"unexpected assertion {ident}")
    for ident in required:
        item = seen.get(ident)
        if item is not None and not item.get("ok"):
            problems.append(f"assertion {ident} failed: {one_line(item.get('detail') or 'no detail')}")
    return not problems, problems


def verify_evidence(case, folder):
    """Judge one evidence directory from disk; a `result.md` that says OK is never sufficient."""
    document = read_json(os.path.join(folder, "assertions.json"))
    if not isinstance(document, dict) or not isinstance(document.get("assertions"), list):
        return False, [f"cannot read assertions.json under {folder}"]
    problems = []
    if document.get("case") != case:
        problems.append(f"evidence names case {document.get('case')!r}, not {case!r}")
    ok, judged = judge(case, document["assertions"])
    return ok and not problems, problems + judged


def record_case(evidence, case, problems):
    """Record exactly the case's required assertion ids; a nonempty problem detail marks that one failed."""
    for ident in REQUIRED_ASSERTIONS[case]:
        detail = problems.get(ident, "")
        evidence.record(ident, not detail, detail)


def judge_tools(observations):
    """AC3 judgement over retained, per-run observations; absence is never a negative proof."""
    o = observations
    problems = {ident: "missing observation: " + ident for ident in REQUIRED_ASSERTIONS["tools"]}
    settings, calls, registered = o.get("settings"), o.get("calls"), o.get("registered")
    if isinstance(settings, dict) and "+tool_search" in settings.get("defaultTools", []):
        problems.pop("settings-tool-search")
    if isinstance(calls, list):
        n = sum("--schema" in line for line in calls)
        if n == 1:
            problems.pop("schema-fetch-once")
        else:
            problems["schema-fetch-once"] = f"the extension read `anjir serve --schema` {n} times, not once"
    if isinstance(registered, list):
        by_name = {item.get("name"): item for item in registered}
        if set(by_name) == set(ANJIR_TOOLS):
            problems.pop("deferred-allow-list")
        if "anjir_register" not in by_name:
            problems.pop("no-register-tool")
        wrong = []
        for name in ANJIR_TOOLS:
            item = by_name.get(name, {})
            if item.get("exposure") != "deferred":
                wrong.append(name + " exposure")
            if (item.get("namespace") or {}).get("name") != "anjir":
                wrong.append(name + " namespace")
            if (item.get("annotations") or {}).get("readOnlyHint") is not (name in READ_TOOLS):
                wrong.append(name + " readOnlyHint")
        if not wrong:
            problems.pop("annotations-and-namespace")
        else:
            problems["annotations-and-namespace"] = ", ".join(wrong)
    entries = o.get("entries")
    if isinstance(entries, list):
        systems = [e.get("message", {}) for e in entries if e.get("message", {}).get("role") == "system"]
        declared = first_request_tools(entries) if systems else None
        if isinstance(declared, list) and not any(n.startswith("anjir_") for n in declared):
            problems.pop("first-request-absent-deferred-schemas")
        elif systems and declared is None:
            problems["first-request-absent-deferred-schemas"] = (
                "the first request has no toolsAdded declaration to judge")
        names = [e.get("toolName") for e in tool_events(entries)]
        if "tool_search" in names and "anjir_health" in names and names.index("tool_search") < names.index("anjir_health"):
            problems.pop("tool-search-discovery")
    health = o.get("health")
    if isinstance(health, dict):
        data = health.get("structuredContent")
        text = read_json_text("".join(result_blocks({"result": health})))
        if isinstance(data, dict) and data == text and data.get("ok") is True and health.get("isError") is False:
            problems.pop("typed-health-result")
    failures = o.get("failures")
    if isinstance(failures, list) and failures:
        notices, hidden, usable = [], [], []
        for run in failures:
            transcript = re.sub(r"\x1b\][^\x07]*(?:\x07|\x1b\\\\)", "", run.get("transcript") or "")
            transcript = re.sub(r"\x1b\[[0-?]*[ -/]*[@-~]", "", transcript)
            texts = {" ".join(line[line.index("anjir tools unavailable:"):].split())
                     for line in transcript.replace("\r", "\n").splitlines()
                     if "anjir tools unavailable:" in line}
            shortest = min(texts, key=len) if texts else None
            notices.append(bool(shortest) and all(text.startswith(shortest) for text in texts))
            tools = run.get("registered")
            hidden.append(isinstance(tools, list) and all(t.get("exposure") == "hidden" for t in tools))
            usable.append(bool(assistant_texts(run.get("entries") or [])))
        if all(notices):
            problems.pop("schema-start-failure-notice")
        else:
            problems["schema-start-failure-notice"] = "schema failure showed 0 `anjir tools unavailable:` notices or duplicates"
        if all(hidden):
            problems.pop("schema-start-failure-no-tools")
        if all(usable):
            problems.pop("pi-usable-after-schema-failure")
    transport = o.get("transport")
    if transport is not None:
        for mode in TRANSPORT_MODES:
            ident = "transport-" + mode
            problem = judge_transport(transport).get(ident)
            if problem:
                problems[ident] = problem
            else:
                problems.pop(ident)
    return problems


def judge_transport(observations):
    problems = {}
    for mode in TRANSPORT_MODES:
        run = observations.get(mode) or {}
        ident = "transport-" + mode
        events, requests = run.get("events") or [], run.get("requests") or []
        results = [e for e in events if e.get("toolName") == "anjir_wrap" and "isError" in e]
        calls = [e for e in events if e.get("kind") == "call" and e.get("toolName") == "anjir_wrap"]
        children = [r for r in requests if r.get("argv", [])[:1] == ["operation"]]
        expected_children = 0 if mode == "spawn-fail" else len(calls)
        if not results or not calls or len(children) != expected_children:
            problems[ident] = "missing tool call/result or not exactly one child per call"
            continue
        if any(r.get("cwd") != call.get("cwd") or not call.get("environment_names") or
               sorted(r.get("environment_names") or []) != sorted(call["environment_names"]) or
               not (r.get("request") or "").endswith("\n") for r, call in zip(children, calls)):
            problems[ident] = "transport dropped inherited cwd/env, request or EOF completion"
            continue
        result = results[-1]
        structured = result.get("structuredContent")
        if mode == "success-proxy":
            valid = result.get("isError") is False and isinstance(structured, dict)
        elif mode in ("exit-3", "unicode"):
            error = structured.get("error", {}) if isinstance(structured, dict) else {}
            valid = result.get("isError") is True and error.get("code") == "DOMAIN_REFUSED"
            if mode == "unicode":
                valid = valid and error.get("message") == "refusé 🌿"
        else:
            valid = result.get("isError") is True and structured is None
        if not valid:
            problems[ident] = "wrong throw/refusal/typed structured result or Unicode bytes"
    return problems


def judge_context(observations):
    """AC5 compares extension facts and a fresh Python context read on both sides of a model switch."""
    o = observations
    problems = {ident: "missing observation: " + ident for ident in REQUIRED_ASSERTIONS["context"]}
    facts, after = o.get("facts"), o.get("switched_facts")
    if isinstance(facts, dict) and facts.get("schema") == 2 and isinstance(facts.get("model"), dict):
        problems.pop("facts-schema2")
        if facts["model"] == model_parts(o.get("model")):
            problems.pop("live-model-read")
    outputs = o.get("outputs")
    if outputs and context_matches(outputs[-1], o.get("model")):
        problems.pop("context-line-exact")
    changed = o.get("switch")
    if changed and changed != o.get("model") and isinstance(after, dict) and after.get("schema") == 2:
        if after.get("model") == model_parts(changed):
            problems.pop("model-switch-recorded")
            fresh = o.get("after_outputs")
            if outputs and context_matches(outputs[-1], o.get("model")) and fresh and context_matches(fresh[-1], changed):
                problems.pop("no-stale-fallback")
    return problems


def model_parts(model):
    parts = (model or "").split("/", 1)
    return dict(zip(("provider", "id"), parts)) if len(parts) == 2 and all(parts) else None


def context_matches(line, model):
    if not model or not isinstance(line, str):
        return False
    return bool(re.fullmatch(r"context: \d+% \(\d+/\d+\) model=" + re.escape(model), line) or
                line == "context: unavailable (Pi did not supply context usage) model=" + model)


def judge_managed_case(observations, case):
    problems = managed_problems(observations, case)
    prefix = "verdict" if case == "verdict" else "result"
    if not observations.get("row_retained"):
        problems[prefix + "-row"] = "the row query was not retained in evidence"
    if not observations.get("log_path") or not observations.get("log_bytes"):
        problems[prefix + "-jsonl"] = "no retained nonempty JSONL log"
    if case == "verdict" and not observations.get("row"):
        problems["verdict-normalized"] = "no executed verdict observation"
    if case == "seat-result":
        value = read_json_text(observations.get("structured_bytes"))
        if not isinstance(value, dict) or value.get("api_version") != 1 or value.get("ok") is not True:
            problems["structured-result"] = "the emitted bytes are not a structured success result"
        if not observations.get("result_retained"):
            problems["result-file"] = "the emitted result artifact was not retained"
    return problems


def judge_verdict(observations):
    runs = observations.get("runs") or []
    if len(runs) != 3:
        return {ident: "missing managed verdict subcase" for ident in REQUIRED_ASSERTIONS["verdict"]}
    problems = {}
    for run, expected in zip(runs, MANAGED_VERDICTS):
        problems.update(judge_managed_case({**run, "expected_verdict": expected}, "verdict"))
    return problems


def judge_seat_result(observations):
    return judge_managed_case(observations, "seat-result")


def judge_refresh_key_case(observations):
    o = observations
    problems = []
    key, value = o.get("key"), o.get("value")
    before, after, result = o.get("before") or {}, o.get("after") or [], o.get("result") or {}
    if before.get("rc") != 0 or (value is not None and not key_set(before.get("output"), key)):
        problems.append(f"{key} was not recorded as set before the case")
    if o.get("expect_refusal"):
        output = result.get("output") or ""
        if result.get("rc") in (None, 0):
            problems.append(f"pi-refresh did not refuse while {key} was set")
        if key not in output:
            problems.append(f"the refusal does not name {key}")
        if not re.search(r"anjir wrap.*anjir handover", output, re.S):
            problems.append("the refusal omits the `anjir wrap` then `anjir handover` manual path")
        if any(result.get(name) != 0 for name in ("handoffs", "offers")):
            problems.append("a refused refresh wrote handoffs or offers, or counts are absent")
        if result.get("relay") is not False or result.get("launch") not in (False, ""):
            problems.append("a refused refresh started a relay or printed a launch line")
    else:
        if result.get("rc") != 0:
            problems.append("a clean environment was refused: " + one_line(result.get("output")))
        if not result.get("handoffs") or not result.get("offers"):
            problems.append("a clean refresh left no handoff and offer")
        if not result.get("relay") or not result.get("launch"):
            problems.append("a clean refresh started no relay or printed no launch line")
    if len(after) != 2 or any(item.get("rc") != 0 or key_set(item.get("output"), key) for item in after):
        problems.append(f"{key} is still set after the case or its unset proof is unreadable")
    return problems


def judge_refresh(observations):
    """AC6: each field is an independent raw proof, not an inferred offer/model substitute."""
    o = observations
    problems = {ident: "missing observation: " + ident for ident in REQUIRED_ASSERTIONS["refresh"]}
    if o.get("socket") and o.get("socket") == o.get("expected_socket"):
        problems.pop("private-socket")
    elif o.get("socket"):
        problems["private-socket"] = f"private socket is {o['socket']!r}, not {o.get('expected_socket')!r}"
    if o.get("global_home") and o.get("global_home") == o.get("home"):
        problems.pop("global-home")
    keys = o.get("key_cases")
    expected_keys = {(key, value, glob, removed) for key in PI_HOME_KEYS
        for value, glob, removed in (("1", False, False), ("", False, False), ("1", True, False),
                                    (None, False, False), (None, False, True), ("1", True, True))}
    if keys and {(r.get("key"), r.get("value"), r.get("global"), r.get("removal")) for r in keys} == expected_keys:
        errors = [p for run in keys for p in judge_refresh_key_case(run)]
        errors += ["missing session removal marker" for run in keys if run.get("removal") and
                   "-" + run["key"] not in (run.get("session_output") or "").splitlines()]
        if not errors:
            for ident in ("no-pi-home-keys", "keys-unset-after-each-case", "prewrite-refusal-counts"):
                problems.pop(ident)
    calls = o.get("handler_calls")
    if calls and all(len(group) == 1 and group[0].startswith("pi-refresh ") for group in calls):
        problems.pop("single-refresh-command")
    for field, ident in (("pm_launch", "carrier-expansion"), ("nonpm_launch", "nonpm-line")):
        actual, expected = o.get(field), o.get("expected_" + field)
        if actual and expected and shlex.split(actual) == shlex.split(expected):
            problems.pop(ident)
    receivers = o.get("receivers")
    if receivers and {canonical_seat(r.get("seat")) for r in receivers} == {PM_SEAT, NON_PM_SEAT}:
        if all(r.get("cwd") == o.get("project") and r.get("db") == o.get("db") and
               r.get("home") == o.get("home") and r.get("facts_home") == o.get("facts_home") and
               r.get("agent") == (o.get("pm_agent") if canonical_seat(r.get("seat")) == PM_SEAT else o.get("agent"))
               for r in receivers):
            problems.pop("receiver-cwd-db-homes")
        if all(r.get("registered") is True for r in receivers):
            problems.pop("session-start-registration")
    gates = o.get("gates")
    if gates and all(gate_order_valid(g) for g in gates):
        problems.pop("ordered-gate-timestamps")
    branches = o.get("branches") or {}
    expected_branches = ("no-seat", "missing-carrier", "unknown-model", "outside-tmux", "launch-failure",
                         "recovery", "cancel")
    if all(branch_valid(name, branches.get(name)) for name in expected_branches):
        problems.pop("failure-branches")
    elif o.get("open_conformance"):
        problems["failure-branches"] = "blocked conformance: " + o["open_conformance"]
    occupancy = o.get("occupancy")
    if isinstance(occupancy, list) and occupancy and all(n <= 1 for n in occupancy):
        problems.pop("no-double-occupancy")
    life = o.get("sender_liveness")
    if life and all(r.get("alive_before_accept") is True and r.get("success_reason") == "sender gone" and
                    not ({"sender_dead", "handover_unowned"} & set(r.get("reasons", []))) for r in life):
        problems.pop("sender-alive-until-accept")
    if o.get("resolver") and os.path.isabs(o["resolver"]) and o.get("resolver_executable") is True:
        problems.pop("resolver-path")
    if not o.get("cleanup_errors") and o.get("cleanup_ls_rc") not in (None, 0) and o.get("cleanup_message") == NO_SERVER + o.get("expected_socket", ""):
        problems.pop("cleanup-ls-no-server")
    if o.get("socket_absent") is True:
        problems.pop("cleanup-socket-absent")
    if o.get("owned_runner") and o.get("pm_rows_closed") is True and o.get("runner_stopped") is True:
        problems.pop("drill-runner-stopped")
    return problems


def gate_order_valid(gate):
    stamps = [gate.get(name) for name in ("accept", "notice", "idle", "quit", "gone")]
    if any(not isinstance(n, (int, float)) or isinstance(n, bool) for n in stamps):
        return False
    a, n, i, q, g = stamps
    return a <= n < i <= q <= g and n - a <= 120 and i - n <= 120 and g - q <= 60


def preserves_unrelated_rows(observation):
    """Require snapshots and prove rows outside the observed offer/seat did not change."""
    if not isinstance(observation, dict):
        return False
    before, after, offer = (observation.get("core_before"), observation.get("core_after"),
                            observation.get("offer"))
    if not isinstance(before, dict) or not isinstance(after, dict) or not isinstance(offer, dict):
        return False
    offer_id, address = offer.get("id"), offer.get("seat")
    if not isinstance(offer_id, str) or not offer_id or not isinstance(address, str) or "@" not in address:
        return False
    seat, project = address.rsplit("@", 1)
    seat = canonical_seat(seat)
    for snapshot in (before, after):
        if not isinstance(snapshot.get("offers"), list) or not isinstance(snapshot.get("occupancy_rows"), list):
            return False
    other_offers = lambda rows: [row for row in rows if not isinstance(row, dict) or row.get("id") != offer_id]
    other_occupancy = lambda rows: [row for row in rows if not isinstance(row, dict) or
                                    (canonical_seat(row.get("seat")), row.get("project_id")) != (seat, project)]
    return (other_offers(before["offers"]) == other_offers(after["offers"]) and
            other_occupancy(before["occupancy_rows"]) == other_occupancy(after["occupancy_rows"]))


def branch_valid(name, observation):
    """Validate raw branch evidence; no expected text or state is treated as an observation."""
    if not isinstance(observation, dict):
        return False
    o = observation
    text = o.get("output") or ""
    command = o.get("command")
    if not isinstance(command, list) or not command or not isinstance(o.get("stderr"), str):
        return False
    prewrites = {"no-seat": "holds no seat", "missing-carrier": "no ANJIR_PI_REFRESH_COMMAND carrier",
                 "unknown-model": "current model unknown", "outside-tmux": "not inside tmux"}
    if name in prewrites:
        return (o.get("core_before") == o.get("core_after") and o.get("core_before") is not None
                and o.get("rc") not in (None, 0) and prewrites[name] in text
                and o.get("handoffs") == 0 and o.get("offers") == 0 and o.get("relay_lines") == 0
                and o.get("launch_lines") == 0 and "anjir wrap" in text and "anjir handover" in text)
    if name == "launch-failure":
        failures = o.get("failures")
        if not isinstance(failures, list) or {item.get("position") for item in failures if isinstance(item, dict)} != {
                "new-window", "send-keys-launch", "send-keys-command", "accept"}:
            return False
        def failure_valid(item):
            if not isinstance(item, dict) or not preserves_unrelated_rows(item):
                return False
            position = item.get("position")
            failing = item.get("failing_command")
            if (not isinstance(item.get("command"), list) or not isinstance(failing, dict) or
                    failing.get("selected") != position or item.get("sender_alive") is not True or
                    item.get("sender_alive_before") is not True or item.get("offer_state") != "open" or
                    not isinstance(item.get("relay_log"), str) or not item["relay_log"] or
                    not item.get("manual_launch") or item["manual_launch"] not in item["relay_log"] or
                    not isinstance(item.get("occupancy_before"), list) or
                    not isinstance(item.get("occupancy_after"), list) or
                    item["occupancy_before"] != item["occupancy_after"] or
                    not (item.get("manual_launch") and item["manual_launch"] in (item.get("output") or ""))):
                return False
            if position == "accept":
                refusal = item.get("accept_refusal")
                return (failing.get("rc") == 0 and isinstance(refusal, dict) and refusal.get("rc") not in (None, 0) and
                        "not registered" in (refusal.get("output") or "") and
                        refusal.get("offer_before") == "open" and refusal.get("offer_after") == "open" and
                        isinstance(refusal.get("occupancy_before"), list) and
                        refusal["occupancy_before"] == refusal.get("occupancy_after"))
            return failing.get("rc") not in (None, 0)
        return all(failure_valid(item) for item in failures)
    if name == "recovery":
        return (preserves_unrelated_rows(o) and o.get("rc") == 0 and o.get("sender_alive") is True and
                o.get("receiver_registered") is True and o.get("offer_before") == "open" and
                o.get("offer_after") == "accepted" and o.get("successor_occupancy_before") == 0 and
                o.get("successor_occupancy_after") == 1 and o.get("occupancy_after") == 1)
    if name == "cancel":
        subcases = o.get("subcases")
        required = {"sender-alive", "foreign-refused", "by-user-after-exit"}
        if not isinstance(subcases, list) or {item.get("kind") for item in subcases if isinstance(item, dict)} != required:
            return False
        def cancel_valid(item):
            if (not isinstance(item, dict) or not preserves_unrelated_rows(item) or
                    not isinstance(item.get("command"), list)):
                return False
            if item.get("kind") == "foreign-refused":
                refusal = item.get("refusal")
                return (item.get("offer_before") == "open" and item.get("offer_after") == "cancelled" and
                        isinstance(refusal, dict) and refusal.get("rc") not in (None, 0) and
                        refusal.get("offer_before") == "open" and refusal.get("offer_after") == "open" and
                        isinstance(refusal.get("occupancy_before"), list) and
                        refusal["occupancy_before"] == refusal.get("occupancy_after"))
            return (item.get("offer_before") == "open" and item.get("offer_after") == "cancelled" and
                    isinstance(item.get("occupancy_before"), list) and
                    item["occupancy_before"] == item.get("occupancy_after") and item.get("rc") == 0)
        return all(cancel_valid(item) for item in subcases) and any(
                       item.get("kind") == "sender-alive" and item.get("sender_alive") is True for item in subcases) and any(
                       item.get("kind") == "by-user-after-exit" and item.get("sender_alive") is False for item in subcases)
    return False


# -------------------------------------------------------------------------------------------------------
# Managed-run artifacts: the executed `kind='seat'` row only, its normalized verdict, and retained bytes.
# -------------------------------------------------------------------------------------------------------
def jsonl_objects(raw):
    objects = []
    for line in raw.decode("utf-8", "replace").split("\n"):
        if not line.strip():
            continue
        try:
            value = json.loads(line)
        except ValueError:
            return None
        if not isinstance(value, dict):
            return None
        objects.append(value)
    return objects


def managed_problems(observation, case):
    """Every named artifact problem for `verdict`/`seat-result`; an empty dict means the case may pass."""
    problems = {}
    row_id = "verdict-row" if case == "verdict" else "result-row"
    if observation.get("exit") != 0:
        problems["managed-exit-zero"] = f"the managed child exited {observation.get('exit')!r}, not 0"
    row = observation.get("row")
    if row is None:
        problems[row_id] = "no executed seat_runs row was stored for this run"
    elif row.get("kind") != "seat":
        problems[row_id] = (f"the stored row kind is {row.get('kind')!r}; only an executed 'seat' row is a "
                            "managed run (a PF 'refusal' row never counts)")
    elif case == "verdict":
        verdict = row.get("verdict")
        if verdict not in ALLOWED_VERDICTS:
            problems["verdict-normalized"] = f"stored verdict {verdict!r} is outside the closed verdict set"
        elif verdict != observation.get("expected_verdict"):
            problems["verdict-normalized"] = (f"stored verdict {verdict!r} is not what the final text "
                                              f"{observation.get('expected_verdict')!r} dictates")
    elif row.get("verdict") not in MANAGED_VERDICTS:
        problems[row_id] = f"stored verdict {row.get('verdict')!r} is not settled ok/blocking/blocked"
    missing = [flag for flag in PF_FLAGS
               if not any(str(part).startswith(flag) for part in observation.get("command") or ())]
    if missing:
        detail = "the recorded command is missing PF input " + ", ".join(missing)
        problems[row_id] = f"{problems[row_id]}; {detail}" if row_id in problems else detail
    log_path = observation.get("log_path")
    log_problem = None
    if not observation.get("log_retained"):
        log_problem = f"the evaluated JSONL log {log_path!r} was not retained"
    elif observation.get("log_bytes") != observation.get("raw_stdout"):
        log_problem = "the retained log is not the child's raw stdout bytes (stderr must never be merged)"
    elif jsonl_objects(observation.get("log_bytes") or b"") is None:
        log_problem = "the retained log is not LF-framed JSON objects"
    elif row is not None and row.get("log") != log_path:
        log_problem = f"the retained log {log_path!r} is not the row's log {row.get('log')!r}"
    if log_problem:
        problems["verdict-jsonl" if case == "verdict" else "result-jsonl"] = log_problem
    stderr_id = "verdict-stderr" if case == "verdict" else "result-stderr"
    if not observation.get("stderr_retained"):
        problems[stderr_id] = f"the separate stderr artifact {observation.get('stderr_path')!r} was not retained"
    elif observation.get("stderr_path") != (log_path or "") + ".stderr":
        problems[stderr_id] = "stderr is not its own `<log>.stderr` artifact"
    if case == "seat-result":
        structured = observation.get("structured")
        if not isinstance(structured, dict):
            problems["structured-result"] = "the child emitted no structured JSON result"
        elif structured.get("api_version") != 1 or structured.get("ok") is not True:
            problems["structured-result"] = ("the structured result is not a success envelope: "
                                             + one_line(structured)[:120])
        if observation.get("result_supplied") and (not observation.get("result_retained")
                                                   or not observation.get("result_path")):
            problems["result-file"] = "the supplied result file was not retained in the evidence"
    return problems


def cost_problems(metadata):
    """Every cost-protocol field must be present or measurement is blocked; usage is never fabricated."""
    problems, missing = {}, []
    for field in COST_FIELDS:
        value = metadata.get(field)
        if field == "activations":
            if not isinstance(value, list):
                missing.append(field)
        elif field == "requests":
            # A measurement that recorded no request observed nothing to compare, so it is incomplete.
            if not isinstance(value, int) or isinstance(value, bool) or value < 1:
                missing.append(field)
        elif not value:
            missing.append(field)
    if missing:
        problems["cost-metadata"] = "cost metadata is incomplete: " + ", ".join(missing)
    usage = metadata.get("usage_total")
    if not isinstance(usage, dict):
        problems["cost-usage"] = "no raw provider usage was retained"
    else:
        harness = metadata.get("harness")
        required = REQUIRED_USAGE_FIELDS.get(harness, USAGE_FIELDS)
        absent = [field for field in required if not isinstance(usage.get(field), int)]
        for total in ("totalTokens", "total"):
            if total in usage and not isinstance(usage.get(total), int):
                absent.append(total)
        if absent:
            problems["cost-usage"] = "raw provider usage lacks " + ", ".join(absent)
    workflow = metadata.get("prompt")
    activations = metadata.get("activations")
    if workflow == COST_PI_WORKFLOW:
        if not (isinstance(activations, list) and activations[:2] == ["tool_search", "anjir_health"]):
            problems["cost-activations"] = ("the pi workflow did not activate tool_search then "
                                             "anjir_health in that order")
    elif workflow == COST_CLAUDE_WORKFLOW:
        commands = metadata.get("tool_commands") or []
        if not any("anjir operation" in str(command) for command in commands):
            problems["cost-activations"] = "the claude workflow made no Bash call containing `anjir operation`"
    roots = metadata.get("roots") or ()
    operator = os.path.realpath(metadata.get("operator_home") or os.sep)
    if not roots:
        problems["cost-roots"] = "no driver-created HOME/agent/project roots were recorded"
    elif any(not os.path.isabs(str(root)) or _within(os.path.realpath(str(root)), operator) for root in roots):
        problems["cost-roots"] = "a recorded cost root is inside the operator home"
    if metadata.get("flags_verified") is False:
        problems["cost-metadata"] = (problems.get("cost-metadata", "") + "; the documented output flags "
                                     "were not verified before measurement").strip("; ")
    return problems


# -------------------------------------------------------------------------------------------------------
# Setup preflight: isolation, host/authority, Pi build, the AC10 lane and operator runner quiescence.
# -------------------------------------------------------------------------------------------------------
def _within(path, root):
    """Whether PATH is ROOT or below it, after realpath (never a prefix string test)."""
    return path == root or path.startswith(root.rstrip(os.sep) + os.sep)


def pi_version_problem(text):
    match = re.search(r"(\d+)\.(\d+)\.(\d+)", text or "")
    wanted = tuple(int(part) for part in PI_BUILD.split("."))
    if match is None or tuple(int(part) for part in match.groups()) != wanted:
        return f"Pi build is not {PI_BUILD}: {one_line(text) or '<empty>'} (expected `pi {PI_BUILD}`)"
    return None


def runner_problem():
    """A live pre-existing uid-endpoint runner refuses the drill; a stale record or recycled pid does not."""
    endpoint = seat_runner.default_endpoint()
    record = seat_runner.read_runner_record(endpoint)
    if record is None:
        return None
    pid, start = record.get("pid"), record.get("start")
    if not seat_runner._alive(pid):
        return None
    try:
        live = seat_runner._start_epoch(pid)
    except OSError:
        return f"a live runner already serves {endpoint} (pid {pid}) and its start identity is unreadable"
    if not seat_runner._same_start(start, live):
        return None  # a recycled pid is not the recorded runner
    return f"a live runner already serves {endpoint} (pid {pid}, start {start})"


def lane_problem(setup, *, drill_home=False):
    """Read the AC10 lane with PF's reader under the HOME of the case being guarded."""
    env = build_child_env(setup, drill_home=drill_home)
    lane, account, child_env, reasons = preflight.resolve_lane_account(MODEL, env, setup.project)
    if reasons:
        return "the codex lane is unusable: " + "; ".join(reason.message for reason in reasons)
    raw = preflight.read_capacity(lane, account, child_env)
    estimate = preflight.parse_estimate("0pct")
    check, _metadata = preflight.capacity_check(raw, now=time.time(), lane=lane, account=account,
                                               estimate=estimate)
    if check.state != "pass":
        detail = "; ".join(reason.message for reason in check.reasons) or "no reason given"
        return f"the codex lane is not decision-grade under the drill HOME: {detail}"
    return None


def isolation_problems(setup, runner=None, lane=None, *, drill_home=False, host_required=True,
                       check_lane=True, require_tmux=True, seat_context="required", runner_state="absent"):
    """Every setup/isolation problem of one drill: a nonempty list blocks before any launch."""
    problems = []
    if os.path.lexists(setup.db):
        problems.append(f"drill DB {setup.db} already exists; a new one is required")
    for name in ("home", "tmpdir", "agent_dir", "pi_home", "project", "db"):
        if not _within(getattr(setup, name), setup.root):
            problems.append(f"drill path {name}={getattr(setup, name)} is outside the drill root {setup.root}")
    for name in ("root", "home"):
        value = getattr(setup, name)
        if _within(value, setup.operator_home) or _within(setup.operator_home, value):
            problems.append(f"the drill {name} {value} overlaps the operator home {setup.operator_home}")
            break
    if setup.tmux_name == "default":
        problems.append("the drill must use its own private tmux server name, never the operator 'default'")
    binaries = [("Pi", setup.pi_bin)]
    if require_tmux:
        binaries.append(("tmux", setup.tmux_bin))
    for name, value in binaries:
        if not os.path.isabs(value):
            problems.append(f"the {name} binary must be an absolute path, not {value!r}")
        elif not (os.path.isfile(value) and os.access(value, os.X_OK)):
            problems.append(f"the {name} binary {value} is not an existing executable")
    if host_required and setup.user != "dev":
        problems.append(f"live cases run as user 'dev' through PX8, not {setup.user!r}")
    if host_required and setup.platform != "linux":
        problems.append(f"live cases run on the VPS (linux), not platform {setup.platform!r}")
    if host_required and seat_context == "required" and not setup.px8:
        problems.append("no PX8 seat context (ANJIR_SEAT_RUN) is recorded for this run")
    elif host_required and seat_context == "absent" and setup.px8:
        problems.append("ANJIR_SEAT_RUN must be absent for this plain dev-shell case")
    socket_path = extension_socket_path(setup)
    problem = socket_path_problem(socket_path, setup.platform, "extension") \
        if getattr(setup, "created_root", False) else None
    if problem:
        problems.append(problem)
    build = pi_version_problem(setup.pi_version)
    if build:
        problems.append("Pi build: " + build)
    if runner_state != "unchecked":
        detail = (runner_problem if runner is None else runner)()
        if runner_state == "required" and not detail:
            problems.append("live runner: no live uid-endpoint runner is available to start anjir seat-run")
        elif runner_state == "absent" and detail:
            problems.append("live runner: " + detail)
    if check_lane:
        detail = (lambda: lane_problem(setup, drill_home=drill_home)) if lane is None else lane
        detail = detail()
        if detail:
            problems.append("codex lane: " + detail)
    return problems


def cost_isolation_problems(setup):
    problems = isolation_problems(setup, runner=lambda: None, lane=lambda: None, host_required=False,
                                  check_lane=False, require_tmux=False, drill_home=True)
    if setup.platform != "darwin":
        problems.append("cost measurements run on the Mac outside PX8")
    return problems


def link_agent_auth(source, link):
    """One credential: link the pm copy to the provisioned file, else copy it for write-back scanning."""
    try:
        os.symlink(source, link)
        fd = os.open(source, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
        os.close(fd)
        return
    except OSError:
        try:
            os.unlink(link)
        except OSError:
            pass
    fd = os.open(link, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "wb") as handle:
        handle.write(Path(source).read_bytes())


def _read_credential(path):
    """Read one regular credential without following a symlink; None when it is not a regular file."""
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    try:
        if not stat.S_ISREG(os.fstat(fd).st_mode):
            return None
        with os.fdopen(fd, "rb", closefd=False) as handle:
            return handle.read()
    finally:
        os.close(fd)


def write_back_agent_auth(setup, source, provisioned):
    """Atomically retain a rotated authorized credential without exposing its bytes.

    The provisioned `<agent_dir>/auth.json` is read first with O_NOFOLLOW (a symlinked target is
    refused). A separate pm copy, newest mtime first, is the fallback when it holds the rotation.
    """
    if source is None or provisioned is None:
        return None
    target = os.path.join(setup.agent_dir, "auth.json")
    try:
        try:
            rotated = _read_credential(target)
        except OSError:
            return "agent auth write-back failed"
        if rotated is None:
            return "agent auth write-back failed"
        candidates = [target, os.path.join(setup.home, ".pi", "agent", "auth.json")]
        unique = {}
        for path in candidates:
            try:
                info = os.stat(path, follow_symlinks=True)
            except OSError:
                continue
            unique.setdefault((info.st_dev, info.st_ino), (info.st_mtime_ns, path))
        for _mtime, path in sorted(unique.values(), reverse=True):
            if path == target or os.path.realpath(path) == os.path.realpath(target):
                continue
            try:
                content = _read_credential(path)
            except OSError:
                continue
            if content is not None and content != provisioned:
                document = read_json_text(content)
                if isinstance(document, dict) and document:
                    rotated = content
                    break
        if rotated == provisioned or not isinstance(read_json_text(rotated), dict) or not read_json_text(rotated):
            return None
        directory = os.path.dirname(os.path.abspath(source))
        fd, temporary = tempfile.mkstemp(prefix=".anjir-auth-", dir=directory)
        try:
            os.fchmod(fd, 0o600)
            with os.fdopen(fd, "wb") as handle:
                handle.write(rotated)
                handle.flush()
                os.fsync(handle.fileno())
            os.replace(temporary, source)
        except OSError:
            try:
                os.unlink(temporary)
            except OSError:
                pass
            return "agent auth write-back failed"
    except OSError:
        return "agent auth write-back failed"
    return None


def provision_agent_auth(setup, source):
    """An explicit operator-authorized file only. Never follow a credential symlink or log its bytes."""
    if source is None:
        return
    fd = os.open(source, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    try:
        if not stat.S_ISREG(os.fstat(fd).st_mode):
            raise SetupError("model access unavailable: --agent-auth must be a regular file")
        with os.fdopen(fd, "rb", closefd=False) as handle:
            payload = handle.read()
        document = read_json_text(payload)
        if not isinstance(document, dict) or not document:
            raise SetupError("model access unavailable: --agent-auth is not a nonempty JSON object")
        target = os.path.join(setup.agent_dir, "auth.json")
        out = os.open(target, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
        with os.fdopen(out, "wb") as handle:
            handle.write(payload)
        return payload
    finally:
        os.close(fd)


def agent_access_problem(setup):
    path = os.path.join(setup.agent_dir, "auth.json")
    document = read_json(path) if os.path.isfile(path) and not os.path.islink(path) else None
    provider = (model_parts(setup.model) or {}).get("provider")
    if not isinstance(document, dict) or not document.get(provider):
        return "model access unavailable: supply PM-authorized --agent-auth FILE for the isolated Pi agent"
    return None


MODEL_ERROR_HINTS = ("oauth", "invalid_grant", "error", "failed", "unauthorized", "forbidden")


def pi_error_line(transcript):
    """One line naming the Pi turn's own error, else its last nonempty line; never a credential dump."""
    lines = [line.strip() for line in (transcript or "").splitlines() if line.strip()]
    for line in lines:
        if any(hint in line.lower() for hint in MODEL_ERROR_HINTS):
            return one_line(line)
    return one_line(lines[-1]) if lines else "Pi produced no model output"


def prove_model_access(setup, evidence, run=None):
    """One real model turn through the provisioned agent directory, before a case spends time on it.

    A settled turn that answers the fixed prompt proves access; any other outcome is a ``blocked:`` case
    naming the Pi error. The transcript is never retained (a provider error can echo request bytes).
    """
    probe = install_probe(evidence)
    events = Path(evidence.path) / "model-proof-events.jsonl"
    run = run or run_pty
    transcript, code = run(
        pi_argv(setup, probe, prompt=MODEL_PROOF_PROMPT),
        env={**tui_env(setup), "PI_N1_PROBE_OUT": str(evidence.path / "model-proof-tools.json"),
             "PI_N1_PROBE_EVENTS": str(events)},
        cwd=setup.project, deadline=MODEL_PROOF_TIMEOUT, agent_end=str(events))
    text = transcript or ""
    if code is not None and re.search(r"\bREADY\b", text):
        return
    if code is None and not any(hint in text.lower() for hint in MODEL_ERROR_HINTS):
        raise Blocked(f"model access unavailable: the Pi turn did not settle within {MODEL_PROOF_TIMEOUT:g} s")
    raise Blocked("model access unavailable: " + pi_error_line(text))


def retain_identity(setup, evidence):
    """No credential bytes, credential paths, provider keys or environment values are retained."""
    from anjirlib.core.refresh import resolve_tmux
    candidates = subprocess.run(["/bin/bash", "-c", "type -a tmux"], stdin=subprocess.DEVNULL,
                                capture_output=True, text=True, timeout=30)
    write_json(evidence.path / "identity.json", {
        "tmux_candidates": candidates.stdout, "ANJIR_SEAT_RUN": os.environ.get("ANJIR_SEAT_RUN"),
        "host": socket.gethostname(), "user": setup.user, "uid": os.getuid(), "platform": setup.platform,
        "revision": setup.revision, "pi_build": setup.pi_version, "pi": setup.pi_bin,
        "tmux": setup.tmux_bin, "resolve_tmux": resolve_tmux(), "px8_invocation_present": setup.px8,
        "anjir": os.path.join(_ROOT, "anjir.py"), "checkout": _ROOT})


# -------------------------------------------------------------------------------------------------------
# Private tmux drill: parser helpers, the only-server argv, key cases, cleanup.
# -------------------------------------------------------------------------------------------------------
def key_set(output, key):
    """Whether one `show-environment` output sets KEY (`KEY=`, even empty, counts; `-KEY` does not)."""
    return any(line.startswith(key + "=") for line in (output or "").splitlines())


def environment_value(output, key):
    for line in (output or "").splitlines():
        name, separator, value = line.partition("=")
        if separator and name == key:
            return value
    return None


class Tmux:
    """Every drill tmux call: the absolute binary with its private `-L <name> -f /dev/null` server."""

    def __init__(self, binary, name, run=subprocess.run, env=None):
        self.binary = binary
        self.name = name
        self.run = run
        self.env = env

    def argv(self, *args):
        return [self.binary, "-L", self.name, "-f", os.devnull] + [str(arg) for arg in args]

    def call(self, *args):
        options = {"env": self.env} if self.env is not None else {}
        return self.run(self.argv(*args), stdin=subprocess.DEVNULL, capture_output=True, text=True,
                        timeout=30, **options)

    def unset_key(self, key, global_=False):
        target = ["-g"] if global_ else ["-t", DRILL_SESSION]
        return self.call("set-environment", *target, "-u", key)

    def ls(self):
        return self.call("ls")


def private_socket(setup):
    """The private server's socket path, derived from the drill TMPDIR and server name (never from the
    server's own answer, so `#{socket_path}` is checked against an independent expectation)."""
    return os.path.join(setup.tmpdir, f"tmux-{os.getuid()}", setup.tmux_name)


def verify_private(tmux, socket_path, home):
    """Before any mutation: `#{socket_path}` is the private socket and global HOME is the drill HOME."""
    problems = []
    shown = tmux.call("display-message", "-p", "#{socket_path}")
    if shown.returncode != 0:
        problems.append(f"cannot read the tmux server's socket path: {one_line(shown.stderr)}")
    elif (shown.stdout or "").strip() != socket_path:
        problems.append(f"private socket is {(shown.stdout or '').strip()!r}, not the recorded drill socket "
                        f"{socket_path!r}")
    output = tmux.call("show-environment", "-g")
    if output.returncode != 0:
        problems.append(f"cannot read the tmux global environment: {one_line(output.stderr)}")
    elif environment_value(output.stdout, "HOME") != home:
        problems.append(f"tmux global HOME is {environment_value(output.stdout, 'HOME')!r}, not the drill "
                        f"HOME {home!r}")
    return problems


def observe_refresh_key_case(tmux, key, value, global_, sender, expect_refusal):
    """One of the five Pi home keys, in one place: observe the refusal and both unset proofs."""
    if value is not None:
        if global_:
            tmux.call("set-environment", "-g", key, value)
        else:
            tmux.call("set-environment", "-t", DRILL_SESSION, key, value)
    before = (tmux.call("show-environment", "-g") if global_ else
              tmux.call("show-environment", "-t", DRILL_SESSION))
    after_outputs = []
    try:
        result = sender()
    finally:
        tmux.unset_key(key)
        tmux.unset_key(key, global_=True)
        for target in (["-t", DRILL_SESSION], ["-g"]):
            after = tmux.call("show-environment", *target)
            after_outputs.append({"rc": after.returncode, "output": after.stdout})
    return {"key": key, "value": value, "global": global_, "expect_refusal": expect_refusal,
            "before": {"rc": before.returncode, "output": before.stdout},
            "after": after_outputs, "result": result}


def refresh_key_case(tmux, key, value, global_, sender, expect_refusal):
    return judge_refresh_key_case(observe_refresh_key_case(tmux, key, value, global_, sender, expect_refusal))


def tmux_cleanup(tmux, recorded_socket, sessions, exists=os.path.exists, unlink=os.unlink):
    """Only named drill sessions, one recorded non-answering `ls`, and one recorded socket path.

    Returns `(problems, listed)`; `listed` is the first and only `ls`, whose rc and message the caller
    records as `cleanup_ls_rc` and `cleanup_message`.
    """
    problems = []
    for name in sessions:
        killed = tmux.call("kill-session", "-t", name)
        if killed.returncode != 0:
            problems.append(f"kill-session {name} failed: {one_line(killed.stderr)}")
    listed = tmux.ls()
    if listed.returncode == 0:
        problems.append("the private tmux server still answers after its sessions were killed")
        return problems, listed
    messages = (listed.stderr or "").splitlines() + (listed.stdout or "").splitlines()
    if NO_SERVER + recorded_socket not in messages:
        problems.append(f"tmux did not report `{NO_SERVER}{recorded_socket}`: "
                        f"{one_line(listed.stderr or listed.stdout)}")
        return problems, listed
    if exists(recorded_socket):
        unlink(recorded_socket)
        if exists(recorded_socket):
            problems.append(f"the recorded private socket {recorded_socket} still exists after unlink")
    return problems, listed


def stop_runner(record, alive=seat_runner._alive, start=seat_runner._start_epoch,
                same=seat_runner._same_start, kill=os.kill, clock=time.monotonic, sleep=time.sleep,
                limit=10.0):
    """Stop exactly the recorded drill runner: identity check first, then one TERM, then the exit proof."""
    if not isinstance(record, dict):
        return ["no recorded drill runner identity to stop"]
    pid, started = record.get("pid"), record.get("start")
    if isinstance(pid, bool) or not isinstance(pid, int) or started is None:
        return [f"the recorded drill runner identity is incomplete: {one_line(record)[:120]}"]
    if not alive(pid):
        return []  # already exited: nothing to signal
    try:
        live = start(pid)
    except OSError as error:
        return [f"cannot read the recorded drill runner's start identity: {one_line(error)}"]
    if not same(started, live):
        return [f"the recorded drill runner identity does not match pid {pid}; refusing to signal"]
    kill(pid, signal.SIGTERM)
    deadline = clock() + limit
    while alive(pid) and clock() < deadline:
        sleep(0.1)
    if alive(pid):
        return [f"the recorded drill runner (pid {pid}) did not exit within {limit:g}s of TERM"]
    return []


def runner_start_proof(before, current, rows, home, project):
    if not isinstance(current, dict) or current == before:
        return False
    for row in rows:
        policy = read_json_text(row.get("write_list_json")) or {}
        grants = policy.get("grants", [])
        if row.get("kind") == "pm-session" and row.get("runner_pid") == current.get("pid") and row.get("cwd") == project:
            if any(g.get("id") == "pm-anjir-home" and g.get("path") == os.path.join(home, ".anjir") for g in grants):
                return True
    return False


def first_launch_runner(setup, endpoint, before, read=seat_runner.read_runner_record):
    """One poll of our first-launch proof; a stale record or a read error is not a success."""
    try:
        current = read(endpoint)
        if not os.path.isfile(setup.db):
            return None
        connection = sqlite3.connect("file:" + setup.db + "?mode=ro", uri=True, timeout=10)
        connection.row_factory = sqlite3.Row
        try:
            rows = [dict(row) for row in connection.execute(
                "SELECT * FROM seat_runs WHERE kind='pm-session'")]
        finally:
            connection.close()
    except sqlite3.Error:
        return None
    return current if runner_start_proof(before, current, rows, setup.home, setup.project) else None


def stop_owned_runner(owned, current, pm_rows_closed, **kwargs):
    """A live matching endpoint is not ownership: only our saved first-launch identity authorizes TERM."""
    if not isinstance(owned, dict) or current != owned or pm_rows_closed is not True:
        return ["runner not ours or drill PM rows are open; not signalled"]
    return stop_runner(owned, **kwargs)


# -------------------------------------------------------------------------------------------------------
# Child seams for the live cases: one recorded `subprocess.run`, one PTY runner, bounded waits.
# -------------------------------------------------------------------------------------------------------
class Recorder:
    """`subprocess.run` that records every argv in the evidence, with the suite's stdin convention."""

    def __init__(self, evidence=None, run=subprocess.run):
        self.evidence = evidence
        self.run = run

    def __call__(self, argv, **kwargs):
        argv = [str(part) for part in argv]
        kwargs.setdefault("stdin", subprocess.DEVNULL)
        kwargs.setdefault("capture_output", True)
        kwargs.setdefault("text", True)
        if self.evidence is not None:
            self.evidence.command({"argv": argv})
        return self.run(argv, **kwargs)


def wait_until(predicate, seconds, interval=0.2, clock=time.monotonic, sleep=time.sleep):
    """Poll PREDICATE for at most SECONDS; returns its last value."""
    deadline = clock() + seconds
    while True:
        value = predicate()
        if value or clock() >= deadline:
            return value
        sleep(interval)


def identity_document(path):
    """The probe document only when it carries the nonempty native session id it exists to publish."""
    identity = read_json(path)
    return identity if isinstance(identity, dict) and identity.get("native") else None


def wait_sender_identity(path, label):
    """Wait for one probe identity file, never reading a missing or native-less document as a sender."""
    identity = wait_until(lambda: identity_document(path), IDENTITY_TIMEOUT)
    if not identity:
        raise Blocked(f"{label} did not publish a nonempty native session id within {IDENTITY_TIMEOUT} s")
    return identity


def session_row_present(db_path, native, harness="pi"):
    if not native or not os.path.isfile(db_path):
        return False
    try:
        connection = sqlite3.connect("file:" + db_path + "?mode=ro", uri=True, timeout=10)
        try:
            return connection.execute("SELECT 1 FROM sessions WHERE harness=? AND native_id=? LIMIT 1",
                                      (harness, native)).fetchone() is not None
        finally:
            connection.close()
    except sqlite3.Error:
        return False


def register_session_seat(setup, evidence, identity, seat):
    """Give one already-registered drill sender its seat, after its session row exists."""
    native = identity.get("native") if isinstance(identity, dict) else None
    if not native:
        raise Blocked("cannot register a drill seat without a native session id")
    if not wait_until(lambda: session_row_present(setup.db, native), IDENTITY_TIMEOUT):
        raise Blocked(f"the drill session row for {native} did not appear within {IDENTITY_TIMEOUT} s")
    connection = sqlite3.connect("file:" + setup.db + "?mode=ro", uri=True, timeout=10)
    try:
        installed = occupancy.is_installation_seat(connection, seat)
    finally:
        connection.close()
    if not installed:
        raise Blocked(f"drill seat {seat!r} is not an installation seat of this ledger")
    argv = [sys.executable, os.path.join(_ROOT, "anjir.py"), "register", "--harness", "pi", "--name", seat]
    result = Recorder(evidence)(argv, cwd=setup.project, timeout=30,
                                env=build_child_env(setup, drill_home=True, extra={"PI_SESSION_ID": native}))
    if result.returncode:
        raise Blocked(f"drill seat registration for {seat} failed: {one_line(result.stderr)}")
    return result


def require_pty_exit(code):
    """A TUI deadline is an incomplete observation, never a successful agent run."""
    if code is None:
        raise Blocked("Pi prompt run reached its deadline before a settled agent_end marker and /quit")


def agent_end_ready(marker, offset=0):
    """Whether this PTY run observed a settled agent turn after its initial marker offset."""
    try:
        with open(marker, "rb") as handle:
            handle.seek(offset)
            text = handle.read().decode("utf-8", "replace")
    except OSError:
        text = ""
    for line in text.splitlines():
        if line.startswith(AGENT_END_MARKER + " "):
            event = read_json_text(line[len(AGENT_END_MARKER) + 1:])
            if isinstance(event, dict) and event.get("willRetry") is not True:
                return True
    return False


def cleanup_signal(child, signum, *, killpg=None):
    """Signal the drill-owned group, but never fail on a group that already ended.

    `poll()` may observe a live child that exits before this call: until it is reaped that leader is
    a zombie, and on macOS its group stays visible, so `killpg` refuses with EPERM instead of ESRCH
    (measured, see `DONE-t13a.md`). Both refusals mean "nothing left to signal"; a refusal for a
    child that is still live is a real failure and is raised.
    """
    killpg = killpg or os.killpg
    try:
        killpg(child.pid, signum)
        return True
    except ProcessLookupError:
        return False
    except PermissionError:
        if child.poll() is None:
            raise
        return False


def run_pty(argv, *, env, cwd, sends=(), deadline=240.0, agent_end=None, write=os.write, read=os.read, spawn=None):
    """Run one TUI child; after a settled probe marker, send `/quit`, never wait for TUI idleness.

    A deadline returns ``None`` as the code, distinct from a child exit after `/quit`.
    """
    import pty  # local: the offline tests never reach here
    import select
    spawn = spawn or (lambda *args, **kwargs: subprocess.Popen(*args, **kwargs))
    master, slave = pty.openpty()
    child = spawn(argv, stdin=slave, stdout=slave, stderr=slave, cwd=cwd, env=env, start_new_session=True)
    os.close(slave)
    chunks, pending, quit_sent, timed_out = [], list(sends), False, False
    try:
        marker_offset = os.path.getsize(agent_end) if agent_end else 0
    except OSError:
        marker_offset = 0
    started = time.monotonic()
    try:
        while True:
            if pending and time.monotonic() - started >= pending[0][0]:
                write(master, pending.pop(0)[1].encode("utf-8"))
            if agent_end and not quit_sent and agent_end_ready(agent_end, marker_offset):
                write(master, b"/quit\r")
                quit_sent = True
            if child.poll() is not None:
                break
            if time.monotonic() - started >= deadline:
                timed_out = True
                break
            if not select.select([master], [], [], 0.1)[0]:
                continue
            try:
                data = read(master, 65536)
            except OSError:
                break
            if not data:
                break
            chunks.append(data)
    finally:
        try:
            if child.poll() is None:
                # start_new_session makes this a drill-owned process group: terminate Pi and its
                # extension children. A group that died since the poll has nothing to signal.
                cleanup_signal(child, signal.SIGTERM)
            try:
                child.wait(timeout=30)
            except subprocess.TimeoutExpired:
                cleanup_signal(child, signal.SIGKILL)
                child.wait()
        finally:
            try:
                os.close(master)
            except OSError:
                pass
    return b"".join(chunks).decode("utf-8", "replace"), None if timed_out else child.returncode


def session_files(agent_dir):
    """Every JSONL session file under the drill agent directory (the documented grouping, nothing wider)."""
    found = []
    for base, _dirs, names in os.walk(os.path.join(agent_dir, "sessions")):
        for name in names:
            path = os.path.join(base, name)
            if name.endswith(".jsonl") and not os.path.islink(path) and _within(os.path.realpath(path), os.path.realpath(agent_dir)):
                found.append(path)
    return sorted(found)


def session_entries(path):
    entries = []
    for line in (read_text(path) or "").split("\n"):
        if not line.strip():
            continue
        value = read_json_text(line)
        if isinstance(value, dict):
            entries.append(value)
    return entries


def session_records(agent_dir):
    """Every record of every drill session file, oldest file first."""
    records = []
    for path in session_files(agent_dir):
        records.extend(session_entries(path))
    return records


def declared_tools(entries):
    """Replay Pi's persisted tool declarations: every `toolsAdded` minus every `toolsRemoved`."""
    names = []
    for entry in entries:
        message = entry.get("message") if isinstance(entry, dict) else None
        if not isinstance(message, dict) or message.get("role") != "system":
            continue
        for tool in message.get("toolsRemoved") or ():
            if isinstance(tool, dict) and tool.get("name") in names:
                names.remove(tool["name"])
        for tool in message.get("toolsAdded") or ():
            if isinstance(tool, dict) and tool.get("name") not in names:
                names.append(tool["name"])
    return names


def first_request_tools(entries):
    """The declared tools of a session's first request; `None` when the first system message has no key."""
    for entry in entries:
        message = entry.get("message") if isinstance(entry, dict) else None
        if isinstance(message, dict) and message.get("role") == "system":
            if "toolsAdded" in message or "toolsRemoved" in message:
                if "toolsAdded" not in message:
                    return None
                return [tool.get("name") for tool in message.get("toolsAdded") or ()
                        if isinstance(tool, dict)]
    return None


def tool_events(entries):
    """Session entries persist message.role=toolResult, not stream tool_execution_end events."""
    return [{"toolName": entry["message"].get("toolName"), "result": entry["message"]}
            for entry in entries if isinstance(entry, dict) and entry.get("type") == "message"
            and isinstance(entry.get("message"), dict) and entry["message"].get("role") == "toolResult"]


def finish_observed(evidence, case, problems):
    record_case(evidence, case, problems)
    ok, judged = judge(case, evidence.records)
    return evidence.finish(case, ok, judged)


def session_snapshot(agent_dir):
    return {path: len(session_entries(path)) for path in session_files(agent_dir)}


def fresh_session_records(agent_dir, before):
    return [entry for path in session_files(agent_dir) for entry in session_entries(path)[before.get(path, 0):]]


def fresh_session_files(agent_dir, before):
    """Session files that are new, or grew, since `session_snapshot` returned `before`."""
    return [path for path in session_files(agent_dir) if len(session_entries(path)) > before.get(path, 0)]


def read_latest_facts(pi_home):
    files = list(Path(pi_home).glob("pi/*/facts.json"))
    return read_json(max(files, key=lambda path: path.stat().st_mtime_ns)) if files else None


def probe_events(evidence):
    return session_entries(evidence.path / "probe-events.jsonl")


def assistant_texts(entries):
    texts = []
    for entry in entries:
        message = entry.get("message") if isinstance(entry, dict) else None
        if isinstance(message, dict) and message.get("role") == "assistant":
            for block in message.get("content") or ():
                if isinstance(block, dict) and block.get("type") == "text":
                    texts.append(block.get("text") or "")
    return texts


def assistant_usage(entries):
    """Every assistant message's raw provider usage, exactly as Pi persisted it (never synthesized)."""
    return [entry["message"]["usage"] for entry in entries
            if isinstance(entry, dict) and isinstance(entry.get("message"), dict)
            and entry["message"].get("role") == "assistant" and entry["message"].get("usage")]


def sum_usage(usages):
    """Field-wise sum of raw usage dicts; a field missing from any request is left out, never guessed."""
    usages = [usage for usage in usages if isinstance(usage, dict)]
    if not usages:
        return None
    total = {}
    for key in usages[0]:
        values = [usage.get(key) for usage in usages]
        if all(isinstance(value, dict) for value in values):
            total[key] = sum_usage(values)
        elif all(isinstance(value, (int, float)) and not isinstance(value, bool) for value in values):
            total[key] = sum(values)
    return total


def session_model(entries):
    """`provider/id` that Pi recorded: the last assistant message, else the last model_change entry."""
    answered, selected = None, None
    for entry in entries:
        if not isinstance(entry, dict):
            continue
        message = entry.get("message") if isinstance(entry.get("message"), dict) else {}
        if message.get("role") == "assistant" and message.get("provider") and message.get("model"):
            answered = f"{message['provider']}/{message['model']}"
        elif entry.get("type") == "model_change" and entry.get("provider") and entry.get("modelId"):
            selected = f"{entry['provider']}/{entry['modelId']}"
    return answered or selected


def result_blocks(entry):
    """The text blocks of one tool result payload."""
    payload = (entry or {}).get("result") or {}
    return [block.get("text") or "" for block in payload.get("content") or () if isinstance(block, dict)]


# -------------------------------------------------------------------------------------------------------
# Driver-emitted acceptance infrastructure: an `anjir` shim (one schema read, fault subcases) and a probe
# extension that records Pi's own registered-tool metadata. Neither is a production transport.
# -------------------------------------------------------------------------------------------------------
SHIM = r'''#!{python}
# Acceptance-only proxy: argv/cwd/env NAMES and one request, never environment values or credentials.
import json, os, pathlib, subprocess, sys, time
argv = sys.argv[1:]
with open({log!r}, "a", encoding="utf-8") as out:
    out.write(" ".join(argv) + "\n")
mode = pathlib.Path({fault!r}).read_text().strip() if pathlib.Path({fault!r}).is_file() else ""
request = sys.stdin.buffer.read() if argv[:1] == ["operation"] else b""
with open({log!r} + ".requests", "a", encoding="utf-8") as out:
    out.write(json.dumps(dict(argv=argv, cwd=os.getcwd(), environment_names=sorted(os.environ),
                             request=request.decode("utf-8", "replace"), parent_pid=os.getppid(), at=time.time())) + "\n")
code, stdout, stderr = 0, b"", b""
if "--schema" in argv and mode == "schema-invalid":
    stdout = b'{{"not":"a schema"}}\n'
elif argv[:1] == ["operation"] and mode.startswith("operation-"):
    kind = mode[len("operation-"):]
    if kind in ("exit-2", "exit-3", "exit-4", "unicode"):
        code = 3 if kind == "unicode" else int(kind[-1])
        name = {{2: "INVALID_REQUEST", 3: "DOMAIN_REFUSED", 4: "CORE_UNAVAILABLE"}}[code]
        message = "refusé 🌿" if kind == "unicode" else "shim"
        stdout = (json.dumps(dict(api_version=1, ok=False, error=dict(code=name, message=message, details={{}})),
                             ensure_ascii=False) + "\n").encode()
    elif kind == "malformed":
        stdout = b"not json\n"
    elif kind == "multiple":
        stdout = b'{{}}\n{{}}\n'
    elif kind == "none":
        stdout = b""
    elif kind == "spawn-fail":
        code, stderr = 127, b"acceptance injected executable failure\n"
    elif kind == "success-proxy":
        result = subprocess.run([{python!r}, {real!r}, *argv], input=request, capture_output=True)
        code, stdout, stderr = result.returncode, result.stdout, result.stderr
else:
    result = subprocess.run([{python!r}, {real!r}, *argv], input=request, capture_output=True)
    code, stdout, stderr = result.returncode, result.stdout, result.stderr
if "--schema" in argv and mode == "operation-spawn-fail":
    os.unlink(__file__)  # Registration succeeded; the subsequent operation really cannot spawn anjir.
sys.stdout.buffer.write(stdout)
sys.stderr.buffer.write(stderr)
with open({log!r} + ".responses", "a", encoding="utf-8") as out:
    out.write(json.dumps(dict(argv=argv, rc=code, stdout=stdout.decode("utf-8", "replace"),
                             stderr=stderr.decode("utf-8", "replace"), at=time.time())) + "\n")
sys.exit(code)
'''

PROBE = """// Driver acceptance probe. Snapshot before the model turn; never rely on TERM/shutdown.
import { writeFileSync, appendFileSync } from "node:fs";
export default function (pi: any) {
  const snapshot = () => {
    const tools = pi.getAllTools()
      .filter((tool: any) => String(tool.name || "").startsWith("anjir"))
      .map((tool: any) => ({ name: tool.name, exposure: tool.exposure, namespace: tool.namespace,
                             annotations: tool.annotations }));
    writeFileSync(process.env.PI_N1_PROBE_OUT || "/dev/null", JSON.stringify(tools));
  };
  pi.on("session_start", async (_event: any, ctx: any) => {
    if (process.env.PI_N1_IDENTITY_OUT) writeFileSync(process.env.PI_N1_IDENTITY_OUT, JSON.stringify({
      cwd: process.cwd(), namespace_pid: process.pid,
      native: ctx && ctx.sessionManager && ctx.sessionManager.getSessionId(),
      home: process.env.HOME, db: process.env.ANJIR_DB,
      facts_home: process.env.ANJIR_PI_HOME, agent: process.env.PI_CODING_AGENT_DIR || process.env.HOME + "/.pi/agent",
      seat: process.env.PI_N1_SEAT }));
  });
  pi.on("before_agent_start", snapshot);
  pi.on("agent_end", (event: any) => {
    appendFileSync(process.env.PI_N1_PROBE_EVENTS || "/dev/null", "PI_N1_AGENT_END " + JSON.stringify({
      willRetry: event.willRetry === true }) + "\\n");
  });
  pi.on("session_shutdown", snapshot);
  pi.on("tool_call", (event: any) => {
    appendFileSync(process.env.PI_N1_PROBE_EVENTS || "/dev/null", JSON.stringify({
      kind: "call", toolName: event.toolName, input: event.input,
      cwd: process.cwd(), environment_names: Object.keys(process.env).sort() }) + "\\n");
  });
  pi.on("tool_result", (event: any) => {
    appendFileSync(process.env.PI_N1_PROBE_EVENTS || "/dev/null", JSON.stringify({
      toolName: event.toolName, content: event.content, structuredContent: event.structuredContent,
      isError: event.isError, input: event.input }) + "\\n");
  });
}
"""


def install_shim(setup, evidence):
    """Write the isolated PATH shim; returns (shim dir, invocation log path, fault-file path)."""
    folder = os.path.join(str(evidence.path), "shim")
    os.makedirs(folder, exist_ok=True)
    log, fault = os.path.join(folder, "invocations.log"), os.path.join(folder, "fault")
    target = os.path.join(folder, "anjir")
    with open(target, "w", encoding="utf-8") as handle:
        handle.write(SHIM.format(log=log, fault=fault, real=os.path.join(_ROOT, "anjir.py"), python=sys.executable))
    os.chmod(target, 0o755)
    return folder, log, fault


def install_probe(evidence):
    path = os.path.abspath(os.path.join(str(evidence.path), "probe.ts"))
    with open(path, "w", encoding="utf-8") as handle:
        handle.write(PROBE)
    return path


def write_project(setup):
    """The trusted isolated project: `.pi/settings.json` keeps `+tool_search` beside the defaults."""
    settings_dir = os.path.join(setup.project, ".pi")
    os.makedirs(settings_dir, exist_ok=True)
    write_json(os.path.join(settings_dir, "settings.json"), {"defaultTools": ["+tool_search"]})
    return settings_dir


def tui_env(setup, extra=None):
    return build_child_env(setup, extra, drill_home=True)


def pi_argv(setup, probe, extra=(), prompt=None, model=None):
    """The TUI argv: the drill Pi build, the shipped extension, the probe and one prompt when given."""
    argv = [setup.pi_bin, "--approve", "-e", os.path.join(_ROOT, "pi-extension", "anjir.ts"),
            "-e", probe, "--model", model or setup.model]
    argv += list(extra)
    if prompt:
        argv.append(prompt)
    return argv


def read_row(db_path, log_path):
    """Read the row this run stored: a verifier read of core evidence, never a state transition."""
    connection = sqlite3.connect(db_path, timeout=10)
    try:
        connection.row_factory = sqlite3.Row
        rows = [dict(row) for row in connection.execute("SELECT * FROM seat_runs WHERE log=?", (log_path,))]
    finally:
        connection.close()
    return rows[-1] if rows else None


def git_head(cwd):
    proc = subprocess.run(["git", "-C", cwd, "rev-parse", "HEAD"], stdin=subprocess.DEVNULL,
                          capture_output=True, text=True)
    return (proc.stdout or "").strip() if proc.returncode == 0 else ""


# -------------------------------------------------------------------------------------------------------
# Live cases. None of these runs in the author seat; they run on the VPS as dev through PX8 (PM/QA).
# -------------------------------------------------------------------------------------------------------
def observe_tools(setup, evidence):
    """AC3: schema-generated deferred allow-list, discovery, a typed health result, schema-start failure."""
    problems, probe = {}, install_probe(evidence)
    write_project(setup)
    shim_dir, log, fault = install_shim(setup, evidence)
    env = tui_env(setup, {"PATH": shim_dir + os.pathsep + build_child_env(setup)["PATH"],
                          "PI_N1_PROBE_EVENTS": str(evidence.path / "probe-events.jsonl")})
    settings = read_json(os.path.join(setup.project, ".pi", "settings.json")) or {}
    registered = os.path.join(str(evidence.path), "registered-tools.json")
    healthy_snapshot = session_snapshot(setup.agent_dir)
    transcript, _code = run_pty(pi_argv(setup, probe, prompt=(
        "Use tool_search to discover the anjir health tool, call anjir_health once, then report its result.")),
        env={**env, "PI_N1_PROBE_OUT": registered}, cwd=setup.project, deadline=600.0,
        agent_end=str(evidence.path / "probe-events.jsonl"))
    evidence.stdout(transcript)
    require_pty_exit(_code)
    calls = [line for line in (read_text(log) or "").splitlines() if line.strip()]
    entries = fresh_session_records(setup.agent_dir, healthy_snapshot)
    # Schema-start failure: one visible notice, no tools registered, Pi still usable.
    Path(fault).write_text("schema-invalid", encoding="utf-8")
    failed = os.path.join(str(evidence.path), "registered-tools-failed.json")
    old_sessions = session_snapshot(setup.agent_dir)
    failed_transcript, _code = run_pty(pi_argv(setup, probe, prompt="Reply with the single word READY."),
                                      env={**env, "PI_N1_PROBE_OUT": failed}, cwd=setup.project,
                                      deadline=300.0, agent_end=str(evidence.path / "probe-events.jsonl"))
    Path(fault).unlink()
    require_pty_exit(_code)
    failed_entries = fresh_session_records(setup.agent_dir, old_sessions)
    evidence.stdout(failed_transcript)
    return {"settings": settings, "calls": calls, "registered": read_json(registered), "entries": entries,
            "health": next((item for item in reversed(probe_events(evidence))
                            if item.get("toolName") == "anjir_health"), None),
            "failures": [{"registered": read_json(failed), "entries": failed_entries,
                          "transcript": failed_transcript}],
            "transport": observe_transport(setup, evidence, env, probe, log, fault)}


def observe_transport(setup, evidence, env, probe, log, fault):
    observations = {}
    for mode in TRANSPORT_MODES:
        Path(fault).write_text("operation-" + mode, encoding="utf-8")
        before_events = len(probe_events(evidence))
        before_requests = len(session_entries(log + ".requests"))
        transcript, _rc = run_pty(pi_argv(setup, probe, prompt=(
            "Discover anjir_wrap with tool_search and call it once with title 'PI-N1 transport' and body "
            "'isolated synthetic payload'. Do not retry. Report its result, even on an error.")),
            env={**env, "PI_N1_PROBE_OUT": str(evidence.path / ("registered-" + mode + ".json"))},
            cwd=setup.project, deadline=300, agent_end=str(evidence.path / "probe-events.jsonl"))
        evidence.stdout(transcript)
        require_pty_exit(_rc)
        observations[mode] = {"events": probe_events(evidence)[before_events:],
            "requests": session_entries(log + ".requests")[before_requests:],
            "cwd": setup.project, "environment_names": sorted(env.keys() | {"PI_N1_PROBE_OUT"})}
    Path(fault).unlink()
    write_json(evidence.path / "transport-observations.json", observations)
    return observations


def case_tools(setup, evidence):
    return finish_observed(evidence, "tools", judge_tools(observe_tools(setup, evidence)))


def observe_context(setup, evidence):
    """AC5: the live Pi model and the exact context line, with no stale fallback."""
    problems, probe = {}, install_probe(evidence)
    write_project(setup)
    shim_dir, _log, _fault = install_shim(setup, evidence)
    env = tui_env(setup, {"PATH": shim_dir + os.pathsep + build_child_env(setup)["PATH"],
                          "PI_N1_PROBE_EVENTS": str(evidence.path / "probe-events.jsonl")})
    transcript, _code = run_pty(pi_argv(setup, probe, prompt=(
        "Run this exact bash command once and report its output verbatim: anjir context")),
        env={**env, "PI_N1_PROBE_OUT": os.path.join(str(evidence.path), "registered-tools.json")},
        cwd=setup.project, deadline=600.0, agent_end=str(evidence.path / "probe-events.jsonl"))
    evidence.stdout(transcript)
    require_pty_exit(_code)
    facts = None
    for base, _dirs, names in os.walk(os.path.join(setup.pi_home, "pi")):
        for name in names:
            if name == "facts.json":
                facts = read_json(os.path.join(base, name))
    if not isinstance(facts, dict):
        raise Blocked("no schema-2 Pi facts were published under the drill facts root")
    entries = session_records(setup.agent_dir)
    outputs = [text.strip() for entry in tool_events(entries) for text in result_blocks(entry)
               if text.strip().startswith("context: ")]
    if not outputs:
        raise Blocked("`anjir context` output was not captured from the Pi bash tool")
    switch = next(candidate for candidate in ("openai/gpt-5.6-luna", "kenari/deepseek-v4-1-flash")
                  if candidate != setup.model)
    old_sessions = session_snapshot(setup.agent_dir)
    switched, _code = run_pty(pi_argv(setup, probe), env={**env,
        "PI_N1_PROBE_OUT": os.path.join(str(evidence.path), "registered-tools-switch.json")},
        cwd=setup.project, sends=((10.0, f"/model {switch}\r"),
                                 (20.0, "Run anjir context using bash and report its exact output.\r")), deadline=180.0,
        agent_end=str(evidence.path / "probe-events.jsonl"))
    evidence.stdout(switched)
    require_pty_exit(_code)
    changes = [entry for entry in fresh_session_records(setup.agent_dir, old_sessions)
               if isinstance(entry, dict) and entry.get("type") == "model_change"]
    if not changes or changes[-1].get("provider", "") + "/" + changes[-1].get("modelId", "") != switch:
        raise Blocked(f"no model_change entry for `/model {switch}` was persisted; session-format.md:120-125 "
                      "does not settle slash-command model arguments, so the live switch cannot be recorded")
    problems["model-switch-recorded"] = ""
    return {"model": setup.model, "facts": facts, "outputs": outputs, "switch": switch,
            "switched_facts": read_latest_facts(setup.pi_home),
            "after_outputs": [text.strip() for event in tool_events(
                fresh_session_records(setup.agent_dir, old_sessions)) for text in result_blocks(event)
                if text.strip().startswith("context: ")]}


def case_context(setup, evidence):
    return finish_observed(evidence, "context", judge_context(observe_context(setup, evidence)))


def brief(setup, case, instruction):
    """One brief file under the drill briefs directory; PF appends only its own fixed prompt."""
    folder = os.path.join(setup.project, ".devrun", "pi-n1", "briefs")
    os.makedirs(folder, exist_ok=True)
    path = os.path.join(folder, case + ".md")
    Path(path).write_text("writable-root: " + setup.project + "\n\n" + instruction, encoding="utf-8")
    return path


def seat_run_argv(setup, brief_path, log, head, *, basis="first-of-kind", extra=()):
    """The recorded merged-tree AC10 shape: four PF inputs, no positional prompt."""
    return [sys.executable, os.path.join(_ROOT, "anjir.py"), "seat-run", "--slice=pi-n1",
            "--phase=develop", "--seat=developer", "--model=" + setup.model, "--log=" + log,
            "--brief=" + brief_path, "--head=" + head, "--estimate=0pct", "--basis=" + basis, *extra,
            "--", setup.pi_bin, "-p", "--mode", "json", "--model", setup.model, "--exclude-tools", "mcp__*"]


def observe_managed_case(setup, evidence, case, instruction, *, basis="first-of-kind", extra=(), expected="ok"):
    """Order: brief -> seat-run -> row read -> artifact judging (never a direct row write)."""
    prepare_managed_project(setup, evidence)
    brief_path = brief(setup, case, instruction)
    log = os.path.join(setup.project, ".devrun", "pi-n1", case + "-" + uuid.uuid4().hex[:6] + ".log")
    os.makedirs(os.path.dirname(log), exist_ok=True)
    head = git_head(setup.project)
    argv = seat_run_argv(setup, brief_path, log, head, basis=basis, extra=extra)
    result = Recorder(evidence)(argv, cwd=setup.project, env=managed_env(setup), timeout=1800)
    evidence.stdout(result.stdout or "")
    evidence.stderr(result.stderr or "")
    row = read_row(setup.db, log) if os.path.exists(setup.db) else None
    folder = evidence.path / "managed" / Path(log).stem
    folder.mkdir(parents=True)
    write_json(folder / "row-query.json", {"query": "SELECT * FROM seat_runs WHERE log=?",
                                           "parameters": [log], "row": row})
    artifacts = [log, log + ".stderr"] + [str(path) for path in Path(setup.project, "results").glob("*")]
    for source in artifacts:
        if os.path.isfile(source) and not os.path.islink(source):
            shutil.copyfile(source, folder / Path(source).name)
    retained_log = folder / Path(log).name
    retained_stderr = folder / (Path(log).name + ".stderr")
    retained_result = folder / "result.json"
    supplied_name = next((extra[index + 1] for index, part in enumerate(extra)
                          if part == "--result-file" and index + 1 < len(extra)), None)
    retained_supplied = folder / supplied_name if supplied_name else None
    retained_both = (retained_result.is_file() and retained_supplied is not None
                     and retained_supplied.is_file())
    if row is not None and row.get("kind") == "refusal":
        raise Blocked("PF refused the managed launch (kind='refusal'): "
                      + one_line(row.get("verdict_line") or "no reason"))
    retained_row = read_json(folder / "row-query.json")
    log_bytes = retained_log.read_bytes() if retained_log.is_file() else b""
    structured_bytes = retained_result.read_bytes() if retained_result.is_file() else None
    return {"exit": row.get("exit_code") if row else None, "row": retained_row["row"],
            "expected_verdict": expected, "log_path": log, "log_bytes": log_bytes,
            "raw_stdout": Path(log).read_bytes() if os.path.isfile(log) else None,
            "log_retained": retained_log.is_file(), "stderr_path": log + ".stderr",
            "stderr_retained": retained_stderr.is_file(), "retained_log": str(retained_log),
            "retained_stderr": str(retained_stderr), "result_path": str(retained_result),
            "result_supplied": case == "seat-result", "structured": read_json_text(structured_bytes),
            "structured_bytes": structured_bytes, "result_retained": retained_both,
            "result_file_path": str(retained_supplied) if retained_supplied else None,
            "row_path": str(folder / "row-query.json"), "row_retained": retained_row is not None,
            "command": argv}


def managed_case(setup, evidence, case, instruction, **kwargs):
    observation = observe_managed_case(setup, evidence, case, instruction, **kwargs)
    return judge_managed_case(observation, case), observation.get("row")


def managed_env(setup):
    env = build_child_env(setup)
    env.pop("PI_CODING_AGENT_DIR", None)
    return env


def prepare_managed_project(setup, evidence):
    """Only this driver-created project gets Git writes; never the checkout running the driver."""
    write_project(setup)
    if Path(setup.project, ".git").exists():
        return
    run = Recorder(evidence)
    for args in (("init",), ("add", ".pi/settings.json"),
                 ("-c", "user.name=PI-N1 drill", "-c", "user.email=pi-n1@example.invalid",
                  "-c", "commit.gpgsign=false", "commit", "-m", "PI-N1 isolated acceptance project")):
        result = run(["git", "-C", setup.project, *args], env=managed_env(setup), timeout=30)
        if result.returncode:
            raise Blocked("cannot create driver git-root project: " + one_line(result.stderr))


def case_verdict(setup, evidence):
    """AC10: managed Pi runs settle to the stored lowercase verdict their final text dictates."""
    runs, basis = [], "first-of-kind"
    for text, expected in (("OK", "ok"), ("blocking: the change is not safe", "blocking"),
                           ("blocked: host precondition missing", "blocked")):
        instruction = (f"End your final assistant message with exactly this line and nothing after it:\n\n"
                       f"{text}\n")
        observation = observe_managed_case(setup, evidence, "verdict", instruction, basis=basis,
                                           expected=expected)
        runs.append(observation)
        if observation.get("row"):
            basis = observation["row"].get("id") or basis
    return finish_observed(evidence, "verdict", judge_verdict({"runs": runs}))


def case_seat_result(setup, evidence):
    """AC10: one managed headless Pi run emits one structured JSON result and settles exit 0."""
    results = os.path.join(setup.project, "results")
    os.makedirs(results, exist_ok=True)
    path = os.path.join(results, "result.json")
    instruction = ("Write exactly {\"ok\":true,\"api_version\":1} to " + path +
                   ". Write the single word OK to " + os.path.join(results, "verdict.txt") +
                   ". End your final assistant message with the single word OK.")
    observation = observe_managed_case(setup, evidence, "seat-result", instruction,
                                      extra=["--result-root", results, "--result-file", "verdict.txt"])
    return finish_observed(evidence, "seat-result", judge_seat_result(observation))


def case_refresh(setup, evidence):
    return finish_observed(evidence, "refresh", judge_refresh(observe_refresh(setup, evidence)))


def observe_refresh(setup, evidence):
    """Start our private server before querying it. Retain raw proofs; never infer missing gates."""
    from anjirlib.core.refresh import resolve_tmux
    env = build_child_env(setup, drill_home=True)
    for key in PI_HOME_KEYS:
        env.pop(key, None)
    assets = SimpleNamespace(path=Path(setup.project) / ".devrun/pi-n1/driver")
    assets.path.mkdir(parents=True, exist_ok=True)
    shim_dir, shim_log, _fault = install_shim(setup, assets)
    env["PATH"] = shim_dir + os.pathsep + env["PATH"]
    env = tmux_env(setup, env)
    tmux = Tmux(setup.tmux_bin, setup.tmux_name, env=env)
    socket_path = private_socket(setup)
    too_long = socket_path_problem(socket_path, setup.platform, "tmux")
    if too_long:
        raise Blocked(too_long)
    sessions, owned = [], None
    endpoint = seat_runner.default_endpoint()
    before_runner = seat_runner.read_runner_record(endpoint)
    observations = {"expected_socket": socket_path, "home": setup.home, "project": setup.project,
                    "db": setup.db, "facts_home": setup.pi_home, "agent": setup.agent_dir,
                    "pm_agent": os.path.join(setup.home, ".pi", "agent"), "key_cases": [],
                    "handler_calls": [], "resolver": resolve_tmux()}
    observations["resolver_executable"] = bool(observations["resolver"] and
        os.path.isfile(observations["resolver"]) and os.access(observations["resolver"], os.X_OK))
    try:
        started = tmux.call("new-session", "-d", "-s", DRILL_SESSION, "-c", setup.project,
                            "-e", "PATH=" + env["PATH"], "-e", "HOME=" + setup.home,
                            "-e", "ANJIR_DB=" + setup.db, "-e", "ANJIR_PI_HOME=" + setup.pi_home,
                            "-e", TMUX_SOCKET_VARIABLE + "=" + setup.tmpdir,
                            "-e", "PI_N1_SEAT=" + PM_SEAT, "-e", "PI_N1_PROBE_OUT=" + str(assets.path / "tools.json"),
                            "-e", "PI_N1_IDENTITY_OUT=" + str(assets.path / "sender-identity.json"))
        if started.returncode:
            raise Blocked("the private drill session did not start: " + one_line(started.stderr))
        sessions.append(DRILL_SESSION)
        shown = tmux.call("display-message", "-p", "#{socket_path}")
        glob = tmux.call("show-environment", "-g")
        observations["socket"] = (shown.stdout or "").strip() if shown.returncode == 0 else None
        observations["global_home"] = environment_value(glob.stdout, "HOME") if glob.returncode == 0 else None
        if verify_private(tmux, socket_path, setup.home):
            return observations  # No mutation, launch or unlink on an unproved socket.
        # A pm-launch, rather than a naked Pi, is required to establish ownership of a runner.
        prepare_managed_project(setup, evidence)
        pm_agent = Path(observations["pm_agent"])
        pm_agent.mkdir(parents=True, exist_ok=True)
        auth = Path(setup.agent_dir) / "auth.json"
        if auth.is_file():
            link_agent_auth(auth, pm_agent / "auth.json")
        probe = install_probe(assets)
        for agent in (pm_agent, Path(setup.agent_dir)):
            extensions = agent / "extensions"
            extensions.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(os.path.join(_ROOT, "pi-extension/anjir.ts"), extensions / "anjir.ts")
            shutil.copyfile(probe, extensions / "acceptance-probe.ts")
        carrier = Path(setup.home) / ".anjir/bin/anjir-pm-pi"
        carrier.parent.mkdir(parents=True, exist_ok=True)
        carrier.write_text("#!/bin/sh\nexec " + shlex.join([sys.executable, os.path.join(_ROOT, "anjir.py"),
                           "pm-launch"]) + ' "$@"\n', encoding="utf-8")
        carrier.chmod(0o700)
        worktrees = os.path.join(setup.root, "worktrees")
        os.makedirs(worktrees, exist_ok=True)
        launch = [sys.executable, os.path.join(_ROOT, "anjir.py"), "pm-launch", "--project-root",
                  setup.project, "--worktrees-root", worktrees, "--model", setup.model, "--",
                  setup.pi_bin, "--approve", "--model", setup.model]
        evidence.command({"argv": launch})
        sent = tmux.call("send-keys", "-t", DRILL_SESSION, shlex.join(launch), "Enter")
        if sent.returncode:
            raise Blocked("the first drill pm-launch could not be typed")
        # Poll the proof itself: a stale endpoint record or `current == before` is never a success.
        proven = wait_until(lambda: first_launch_runner(setup, endpoint, before_runner), 30)
        if proven:
            owned = dict(proven)
        try:
            connection = sqlite3.connect("file:" + setup.db + "?mode=ro", uri=True, timeout=10)
            connection.row_factory = sqlite3.Row
            try:
                rows = [dict(row) for row in connection.execute(
                    "SELECT * FROM seat_runs WHERE kind='pm-session'")]
            finally:
                connection.close()
        except sqlite3.Error:
            rows = []
        observations["owned_runner"] = owned
        write_json(evidence.path / "drill-runner-start.json", {"identity": owned, "pm_rows": rows})
        # The remaining cases consume fresh senders; a clean refresh is never repeated on an open offer.
        # A missing live proof is left missing and the pure judge fails its assertion.
        observations.update(observe_refresh_session(setup, evidence, tmux, shim_log, launch, assets.path))
        return observations
    finally:
        for key in PI_HOME_KEYS:
            tmux.unset_key(key)
            tmux.unset_key(key, global_=True)
        try:
            cleanup, listed = tmux_cleanup(tmux, socket_path, sessions, unlink=lambda path: safe_unlink_socket(
                path, observations.get("socket"), socket_path))
            observations["cleanup_ls_rc"] = listed.returncode
            observations["cleanup_message"] = (listed.stderr or listed.stdout or "").strip()
            observations["socket_absent"] = not os.path.lexists(socket_path)
            observations["cleanup_errors"] = cleanup
        finally:
            closed = wait_until(lambda: drill_pm_rows_closed(setup.db), 30) if owned else False
            observations["pm_rows_closed"] = closed
            stopped = stop_owned_runner(owned, seat_runner.read_runner_record(endpoint), closed) if owned else [
                "no runner identity from our first pm-launch; not signalled"]
            observations["runner_stopped"] = not stopped
            shutil.copytree(assets.path, evidence.path / "refresh-assets", dirs_exist_ok=True,
                            ignore=ignore_sockets)
            write_json(evidence.path / "refresh-observations.json", observations)
            write_json(evidence.path / "drill-runner-stop.json", {"problems": stopped, "rows_closed": closed})


def safe_unlink_socket(path, shown, expected):
    if path != shown or path != expected:
        raise Blocked("private socket ownership not proved; refusing unlink")
    os.unlink(path)


def drill_pm_rows_closed(db_path):
    if not os.path.isfile(db_path):
        return False
    connection = sqlite3.connect("file:" + db_path + "?mode=ro", uri=True, timeout=10)
    try:
        return connection.execute("SELECT COUNT(*) FROM seat_runs WHERE kind='pm-session' AND ended_at IS NULL").fetchone()[0] == 0
    finally:
        connection.close()


def observe_refresh_session(setup, evidence, tmux, shim_log, launch, assets):
    """Fresh PM sender per key case. Every response is the real pi-refresh stdout/stderr/exit."""
    expected_prompts = {seat: f"Run anjir whoami, then run anjir handover accept --seat {seat}, then continue as {seat} from the handoff it prints."
                        for seat in (PM_SEAT, NON_PM_SEAT)}
    identity_path = assets / "sender-identity.json"
    identity = wait_sender_identity(identity_path, "Pi session_start probe")
    register_session_seat(setup, evidence, identity, PM_SEAT)
    result = {"key_cases": [], "handler_calls": [], "gates": [], "receivers": [], "occupancy": [],
              "sender_liveness": [], "branches": {}}
    for index, (key, value, global_, removal, refusal) in enumerate(
            (key, value, glob, removed, refuse) for key in PI_HOME_KEYS
            for value, glob, removed, refuse in (("1", False, False, True), ("", False, False, True),
                ("1", True, False, True), (None, False, False, False),
                (None, False, True, False), ("1", True, True, True))):
        if index:
            tmux.call("kill-session", "-t", DRILL_SESSION)
            if not wait_until(lambda: drill_pm_rows_closed(setup.db), 30):
                raise Blocked("drill PM rows did not close between fresh sender cases")
            identity_path.unlink(missing_ok=True)
            tmux.call("new-session", "-d", "-s", DRILL_SESSION, "-c", setup.project,
                      "-e", "PI_N1_SEAT=" + PM_SEAT, "-e", "PI_N1_IDENTITY_OUT=" + str(identity_path),
                      "-e", "PI_N1_PROBE_OUT=" + str(assets / "tools.json"))
            tmux.call("send-keys", "-t", DRILL_SESSION, shlex.join(launch), "Enter")
            identity = wait_sender_identity(identity_path, "fresh Pi sender")
            register_session_seat(setup, evidence, identity, PM_SEAT)
        if removal:
            tmux.call("set-environment", "-t", DRILL_SESSION, "-r", key)
        def sender():
            observed = trigger_refresh(setup, evidence, tmux, shim_log, identity)
            result["handler_calls"].append(observed.pop("calls"))
            return observed
        session_output = tmux.call("show-environment", "-t", DRILL_SESSION).stdout
        run = observe_refresh_key_case(tmux, key, value, global_, sender, refusal)
        run.update(removal=removal, session_output=session_output)
        result["key_cases"].append(run)
        if not refusal and run["result"].get("offer"):
            proofs = observe_relay_proofs(setup, evidence, run["result"]["offer"],
                {**identity, "alive_before_accept": run["result"].get("alive_before_accept"),
                 "liveness": run["result"].get("liveness")}, assets, tmux=tmux)
            for field in ("gates", "receivers", "occupancy", "sender_liveness"):
                result[field].extend(proofs.get(field, []))
            if proofs.get("launch"):
                words = shlex.split(proofs["launch"])
                script = read_text(words[0]) if words else None
                result["carrier_scripts"] = [script]
                if script:
                    exec_line = next((line[5:] for line in script.splitlines() if line.startswith("exec ")), "")
                    prefix = shlex.split(exec_line)
                    result["pm_launch"] = shlex.join(prefix[:-1] + words[1:])
                    result["expected_pm_launch"] = shlex.join([
                        os.path.join(setup.home, ".anjir/bin/anjir-pm-pi"), "--project-root", setup.project,
                        "--worktrees-root", os.path.join(setup.root, "worktrees"), "--model", setup.model,
                        "--", setup.pi_bin, "--model", setup.model, expected_prompts[PM_SEAT]])
    # The PM sender is still registered and seated here.  Run direct precheck controls before
    # replacing it with the non-PM sender, so each control can reach its own gate.
    result["branches"].update(observe_prewrite_refusal_branches(setup, evidence, tmux, identity))
    result["branches"].update(observe_launch_failure_branches(setup, evidence, tmux, identity, launch, assets))
    tmux.call("kill-session", "-t", DRILL_SESSION)
    if not wait_until(lambda: drill_pm_rows_closed(setup.db), 30):
        raise Blocked("PM rows did not close before non-pm drill")
    identity_path.unlink(missing_ok=True)
    tmux.call("new-session", "-d", "-s", DRILL_SESSION, "-c", setup.project,
              "-e", "PI_N1_SEAT=" + NON_PM_SEAT, "-e", "PI_CODING_AGENT_DIR=" + setup.agent_dir,
              "-e", "PI_N1_IDENTITY_OUT=" + str(identity_path),
              "-e", "PI_N1_PROBE_OUT=" + str(assets / "tools-nonpm.json"))
    tmux.call("send-keys", "-t", DRILL_SESSION,
              shlex.join([setup.pi_bin, "--approve", "--model", setup.model]), "Enter")
    identity = wait_sender_identity(identity_path, "non-pm Pi sender")
    register_session_seat(setup, evidence, identity, NON_PM_SEAT)
    nonpm = trigger_refresh(setup, evidence, tmux, shim_log, identity)
    result["handler_calls"].append(nonpm["calls"])
    if nonpm.get("offer"):
        proofs = observe_relay_proofs(setup, evidence, nonpm["offer"],
            {**identity, "alive_before_accept": nonpm.get("alive_before_accept"),
             "liveness": nonpm.get("liveness")}, assets, tmux=tmux)
        result["nonpm_launch"] = proofs.get("launch")
        result["expected_nonpm_launch"] = shlex.join(["pi", "--model", setup.model, expected_prompts[NON_PM_SEAT]])
        for field in ("gates", "receivers", "occupancy", "sender_liveness"):
            result[field].extend(proofs.get(field, []))
    # Moved timeout/quit and notice-byte cases are unit-only. Missing retained live proof still blocks.
    missing = [name for name in ("no-seat", "missing-carrier", "unknown-model", "outside-tmux",
                                 "launch-failure", "recovery", "cancel")
               if not branch_valid(name, result["branches"].get(name))]
    if missing:
        result["open_conformance"] = "missing retained live branch evidence: " + ", ".join(missing)
    write_json(evidence.path / "refresh-row-query.json", result)
    return result


def observe_prewrite_refusal_branches(setup, evidence, tmux, identity):
    """Run the four isolated CLI refusals and retain their unmodified command/ledger evidence.

    These probes deliberately do not use ``trigger_refresh``: that function drives the Pi handler and its
    one command belongs solely to the handler-call assertion.  Every invocation below is a fresh direct
    process with a case-specific environment, while the ledger snapshots make a refusal's no-write claim
    independently checkable.
    """
    cli = [sys.executable, os.path.join(_ROOT, "anjir.py")]
    command = cli + ["pi-refresh", "--title", "prewrite",
                     "--body", "prewrite refusal probe"]
    socket = tmux.call("display-message", "-p", "-t", DRILL_SESSION, "#{socket_path}")
    pane = tmux.call("display-message", "-p", "-t", DRILL_SESSION, "#{pane_id}")
    if socket.returncode or pane.returncode or not (socket.stdout or "").strip() or not (pane.stdout or "").strip():
        raise Blocked("cannot read the live PM sender tmux socket and pane for prewrite controls")
    base = build_child_env(setup, drill_home=True, extra={
        "PI_SESSION_ID": identity["native"], "TMUX": socket.stdout.strip(), "TMUX_PANE": pane.stdout.strip(),
        "ANJIR_PI_REFRESH_COMMAND": os.path.join(setup.home, ".anjir", "bin", "anjir-pm-pi")})
    sender = {key: identity.get(key) for key in ("pid", "native", "model") if key in identity}
    recorder = Recorder(evidence)
    # PI_N1_SEAT belongs only to the extension shim.  The CLI resolves its caller by PI_SESSION_ID,
    # so a separately registered identity is required to observe the held-seat refusal.
    fresh_native = "pi-n1-unoccupied-" + uuid.uuid4().hex
    registered = recorder(cli + ["register", "--harness", "pi",
                                 "--name", fresh_native], cwd=setup.project,
                          env={**base, "PI_SESSION_ID": fresh_native}, timeout=30)
    if registered.returncode:
        raise Blocked("fresh unoccupied Pi registration for no-seat control failed: " + one_line(registered.stderr))
    controls = {
        "no-seat": {**base, "PI_SESSION_ID": fresh_native},
        # PM refresh requires this carrier; remove it rather than substituting a false carrier command.
        "missing-carrier": {key: value for key, value in base.items() if key != "ANJIR_PI_REFRESH_COMMAND"},
        # Point only this isolated invocation at a facts root which contains no current-model publication.
        "unknown-model": {**base, "ANJIR_PI_HOME": os.path.join(setup.pi_home, "no-model-facts")},
        # Do not inherit either tmux identity variable for the outside-tmux precheck.
        "outside-tmux": {key: value for key, value in base.items() if key not in {"TMUX", "TMUX_PANE"}},
    }
    evidence.environment({key: "" for env in controls.values() for key in env})
    observations = {}
    for name, env in controls.items():
        change = {
            "no-seat": {"changed": "PI_SESSION_ID"},
            "missing-carrier": {"removed": "ANJIR_PI_REFRESH_COMMAND"},
            "unknown-model": {"changed": "ANJIR_PI_HOME"},
            "outside-tmux": {"removed": "TMUX,TMUX_PANE"},
        }[name]
        controlled = {"sender": sender, "environment": env, "environment_change": change,
                      "relay_log_dir": relay_log_dir(setup)}
        observations[name] = collect_refresh_branch(
            name, command, controlled, lambda argv, env=env: recorder(argv, cwd=setup.project, env=env, timeout=30),
            lambda: refresh_db_snapshot(setup.db), time.time)
    return observations


def fresh_branch_pi(setup, tmux, launch, assets, *, receiver=False, evidence=None, seated=None):
    """Replace only the named owned session, never an operator process/window."""
    session = DRILL_SESSION + "-receiver" if receiver else DRILL_SESSION
    tmux.call("kill-session", "-t", session)
    if not receiver and not wait_until(lambda: drill_pm_rows_closed(setup.db), 30):
        raise Blocked("PM rows did not close before branch sender")
    path = assets / ("branch-receiver.json" if receiver else "branch-sender.json")
    path.unlink(missing_ok=True)
    reply = tmux.call("new-session", "-d", "-s", session, "-c", setup.project,
                     "-e", "PI_N1_SEAT=" + (NON_PM_SEAT if receiver else PM_SEAT),
                     "-e", "PI_N1_IDENTITY_OUT=" + str(path),
                     "-e", "PI_N1_PROBE_OUT=" + str(assets / "branch-tools.json"))
    if reply.returncode:
        raise Blocked("cannot start isolated branch Pi session")
    # Both isolated agent homes already contain the shipped extension and identity probe.
    command = [setup.pi_bin, "--approve", "--model", setup.model] if receiver else launch
    tmux.call("send-keys", "-t", session, shlex.join(command), "Enter")
    identity = wait_sender_identity(path, "fresh branch Pi sender")
    # Every successor waits for its own session_start row before a snapshot reads it. The recovery
    # receiver holds no seat (rf9), while the foreign-cancel receiver is seated `dev` as in rf9.
    if receiver and not wait_until(lambda: session_row_present(setup.db, identity["native"]), IDENTITY_TIMEOUT):
        raise Blocked(f"the branch receiver session row for {identity['native']} did not appear "
                      f"within {IDENTITY_TIMEOUT} s")
    seat = seated if seated is not None else (PM_SEAT if not receiver else None)
    if evidence is not None and seat:
        register_session_seat(setup, evidence, identity, seat)
    return identity


def observe_launch_failure_branches(setup, evidence, tmux, identity, launch, assets):
    """Run unmodified CLI/core with a logged private tmux boundary.

    The wrapper fails detached relay scheduling explicitly, leaving the real offer
    open. The driver then executes the recovery relay CLI synchronously to retain
    its actual output and exit. No core function is patched. Resolver precedence
    and every selected fault are checked; a PATH wrapper alone proves nothing.
    """
    boundary = Path(setup.root) / "tmux-boundary"
    boundary.mkdir(mode=0o700, exist_ok=True)
    wrapper, journal, mode = boundary / "tmux", boundary / "commands.jsonl", boundary / "mode"
    wrapper.write_text("#!" + sys.executable + "\n" +
        "import json, pathlib, subprocess, sys\n"
        f"root = pathlib.Path({str(boundary)!r})\n"
        "args = sys.argv[1:]\n"
        "position = (root / 'mode').read_text() if (root / 'mode').exists() else ''\n"
        "selected = None\n"
        "if args == ['--anjir-pi-n1-wrapper-check']:\n"
        "    print('pi-n1-tmux-boundary'); rc = 0\n"
        "elif 'new-window' in args and '-n' in args:\n"
        "    selected = 'relay-scheduling'; rc = 74\n"
        "elif 'new-window' in args and position == 'new-window':\n"
        "    selected = position; rc = 73\n"
        "elif 'send-keys' in args and ((position == 'send-keys-launch' and '-l' in args) or\n"
        "        (position in ('send-keys-command', 'accept') and args[-1] == 'Enter')):\n"
        "    selected = position; rc = 0 if position == 'accept' else 73\n"
        "else:\n"
        f"    rc = subprocess.run([{setup.tmux_bin!r}] + args, stdin=subprocess.DEVNULL).returncode\n"
        "with (root / 'commands.jsonl').open('a') as out:\n"
        "    out.write(json.dumps({'argv': sys.argv, 'rc': rc, 'selected': selected}) + '\\n')\n"
        "sys.exit(rc)\n", encoding="utf-8")
    wrapper.chmod(0o700)
    recorder = Recorder(evidence)
    env = build_child_env(setup, drill_home=True)
    env["PATH"] = str(boundary) + os.pathsep + env["PATH"]
    cli = [sys.executable, os.path.join(_ROOT, "anjir.py")]

    def run(argv, child_env=None, timeout=30):
        if "--by-user" in argv:
            # Core deliberately requires a terminal, even after the owned sender exits.
            # Supply only an isolated PTY stdin; stdout/stderr remain independently recorded.
            import pty
            master, slave = pty.openpty()
            try:
                reply = recorder(argv, env=child_env or env, cwd=setup.project, timeout=timeout, stdin=slave)
            finally:
                os.close(slave)
                os.close(master)
        else:
            reply = recorder(argv, env=child_env or env, cwd=setup.project, timeout=timeout)
        return {"command": list(argv), "rc": reply.returncode, "stdout": reply.stdout or "",
                "stderr": reply.stderr or "", "output": (reply.stdout or "") + (reply.stderr or ""),
                "clock": time.time()}

    checked = run([str(wrapper), "--anjir-pi-n1-wrapper-check"])
    if checked["rc"] or checked["stdout"].strip() != "pi-n1-tmux-boundary":
        raise Blocked("driver tmux boundary wrapper host check failed")
    resolved = run([sys.executable, "-c", "import sys; sys.path.insert(0, " + repr(_ROOT) +
                    "); from anjirlib.core.refresh import resolve_tmux; print(resolve_tmux())"])
    write_json(evidence.path / "tmux-boundary-check.json", {"wrapper": checked, "resolver": resolved})
    evidence.environment(env)
    if resolved["rc"] or resolved["stdout"].strip() != str(wrapper):
        raise Blocked("production resolve_tmux bypasses driver wrapper: " + resolved["output"].strip())
    failures, cancels = [], []

    def state(offer):
        snap = refresh_db_snapshot(setup.db)
        row = next((row for row in snap["offers"] if row["id"] == offer["id"]), {})
        return snap, row.get("state")

    def alive(sender):
        return sender_alive(setup, sender)

    def transition(argv, child_env, offer, sender):
        before, before_state = state(offer)
        alive_before = alive(sender)
        observed = run(argv, child_env)
        after, after_state = state(offer)
        observed.update(core_before=before, core_after=after, offer=offer, offer_before=before_state,
                        offer_after=after_state, occupancy_before=before["holders"],
                        occupancy_after=after["holders"], sender_alive=alive(sender),
                        sender_alive_before=alive_before)
        return observed

    def offer_for(position):
        sender = fresh_branch_pi(setup, tmux, launch, assets, evidence=evidence)
        socket = tmux.call("display-message", "-p", "-t", DRILL_SESSION, "#{socket_path}")
        pane = tmux.call("display-message", "-p", "-t", DRILL_SESSION, "#{pane_id}")
        if socket.returncode or pane.returncode or not socket.stdout.strip() or not pane.stdout.strip():
            raise Blocked("branch sender has no private socket/pane")
        child_env = {**env, "PI_SESSION_ID": sender["native"], "TMUX": socket.stdout.strip(),
                     "TMUX_PANE": pane.stdout.strip(),
                     "ANJIR_PI_REFRESH_COMMAND": os.path.join(setup.home, ".anjir", "bin", "anjir-pm-pi")}
        mode.write_text(position, encoding="utf-8")
        journal.write_text("", encoding="utf-8")
        before = refresh_db_snapshot(setup.db)
        refresh = run(cli + ["pi-refresh", "--title", "branch " + position, "--body", "isolated fault"], child_env)
        after = refresh_db_snapshot(setup.db)
        offers = [row for row in after["offers"] if row["id"] not in {r["id"] for r in before["offers"]}]
        wrapped = session_entries(str(journal))
        scheduled = [entry for entry in wrapped if entry.get("selected") == "relay-scheduling" and entry.get("rc") == 74]
        if refresh["rc"] != 1 or len(offers) != 1 or not scheduled:
            raise Blocked("fresh fault sender did not create one scheduled relay offer: " + refresh["output"])
        return sender, child_env, offers[0], refresh

    receiver = None
    try:
        for position in ("new-window", "send-keys-launch", "send-keys-command", "accept"):
            sender, child_env, offer, refresh = offer_for(position)
            before, _ = state(offer)
            alive_before = alive(sender)
            accept_refusal = None
            if position == "accept":
                unregistered_native = "pi-n1-unregistered-" + uuid.uuid4().hex
                refusal_env = {**child_env, "PI_SESSION_ID": unregistered_native}
                accept_refusal = transition(cli + ["handover", "accept", "--seat", PM_SEAT], refusal_env, offer, sender)
                if (accept_refusal["rc"] in (None, 0) or accept_refusal["offer_after"] != "open" or
                        "not registered" not in accept_refusal["output"]):
                    raise Blocked("accept refusal did not leave the offer open")
            relay = run(cli + ["pi-refresh-relay", "--offer", offer["id"], "--pane", child_env["TMUX_PANE"],
                         "--tmux-socket", child_env["TMUX"], "--tmux-bin", str(wrapper),
                         "--launch-command", child_env["ANJIR_PI_REFRESH_COMMAND"]], child_env, timeout=150)
            wrapped = session_entries(str(journal))
            write_json(evidence.path / ("fault-raw-" + position + ".json"),
                       {**relay, "wrapper_commands": wrapped})
            selected = [entry for entry in wrapped if entry.get("selected") == position]
            if not selected or (position != "accept" and not any(entry.get("rc") for entry in selected)):
                raise Blocked("selected fault never reached tmux wrapper: " + position)
            log = read_text(Path(relay_log_dir(setup)) / ("pi-relay-" + offer["id"] + ".log")) or ""
            manual = next((line.split("launch: ", 1)[1] for line in log.splitlines() if "launch: " in line), None)
            after, offer_state = state(offer)
            relay.update(position=position, refresh=refresh, wrapper_commands=wrapped, failing_command=selected[-1],
                         relay_log=log, manual_launch=manual, offer=offer, offer_state=offer_state,
                         occupancy_before=before["holders"], occupancy_after=after["holders"],
                         core_before=before, core_after=after, sender=sender, sender_alive=alive(sender),
                         sender_alive_before=alive_before)
            if accept_refusal is not None:
                relay["accept_refusal"] = accept_refusal
            failures.append(relay)
            write_json(evidence.path / ("fault-" + position + ".json"), relay)
            if position != "accept":
                cleanup = transition(cli + ["handover", "cancel", "--seat", PM_SEAT], child_env, offer, sender)
                relay["cleanup"] = cleanup
                if cleanup["rc"] or cleanup["offer_after"] != "cancelled":
                    raise Blocked("cannot cancel fault offer before next sender")
            else:
                receiver = fresh_branch_pi(setup, tmux, launch, assets, receiver=True, evidence=evidence)
                receiver_env = {**child_env, "PI_SESSION_ID": receiver["native"]}
                registration = run(cli + ["register", "--harness", "pi"], receiver_env)
                recovery = transition(cli + ["handover", "accept", "--seat", PM_SEAT], receiver_env, offer, sender)
                seat, project = offer["seat"].rsplit("@", 1)
                seat = canonical_seat(seat)
                def successor(snap):
                    return sum(row.get("harness") == "pi" and row.get("native_id") == receiver["native"]
                               and canonical_seat(row.get("seat")) == seat and row.get("project_id") == project
                               for row in snap.get("occupancy_rows", []))
                recovery.update(receiver=receiver, registration=registration, receiver_registered=registration["rc"] == 0 and any(
                    row.get("harness") == "pi" and row.get("native_id") == receiver["native"]
                    for row in recovery["core_before"].get("sessions", [])),
                    successor_occupancy_before=successor(recovery["core_before"]),
                    successor_occupancy_after=successor(recovery["core_after"]),
                    occupancy_after=sum(canonical_seat(row.get("seat")) == seat and row.get("project_id") == project
                                        for row in recovery["core_after"].get("occupancy_rows", [])))
                tmux.call("kill-session", "-t", DRILL_SESSION + "-receiver")
                receiver = None
        for kind in ("sender-alive", "by-user-after-exit"):
            sender, child_env, offer, refresh = offer_for("new-window")
            if kind == "sender-alive":
                receiver = fresh_branch_pi(setup, tmux, launch, assets, receiver=True,
                                           seated=NON_PM_SEAT, evidence=evidence)
                foreign = transition(cli + ["handover", "cancel", "--seat", PM_SEAT],
                    {**child_env, "PI_SESSION_ID": receiver["native"]}, offer, sender)
                if foreign["rc"] in (None, 0) or foreign["offer_after"] != "open" or foreign["core_before"] != foreign["core_after"]:
                    raise Blocked("foreign cancel did not refuse without changing core")
                tmux.call("kill-session", "-t", DRILL_SESSION + "-receiver")
                receiver = None
                cancelled = transition(cli + ["handover", "cancel", "--seat", PM_SEAT], child_env, offer, sender)
                cancels.append({**cancelled, "kind": "foreign-refused", "refusal": foreign})
            else:
                tmux.call("kill-session", "-t", DRILL_SESSION)
                if not wait_until(lambda: not alive(sender), 30):
                    raise Blocked("owned sender did not exit before --by-user cancel")
                cancelled = transition(cli + ["handover", "cancel", "--seat", PM_SEAT, "--by-user"],
                    {key: value for key, value in child_env.items() if key != "PI_SESSION_ID"}, offer, sender)
            cancels.append({**cancelled, "kind": kind, "refresh": refresh})
        result = {"launch-failure": {**failures[0], "failures": failures}, "recovery": recovery,
                  "cancel": {**cancels[0], "subcases": cancels}}
        write_json(evidence.path / "retained-branches.json", result)
        return result
    finally:
        if receiver is not None:
            tmux.call("kill-session", "-t", DRILL_SESSION + "-receiver")


def collect_refresh_branch(name, argv, controlled_env, invoke, snapshot, clock):
    """Record one retained prewrite branch from injected command/DB/clock seams.

    The live observer supplies the same seams around a fresh sender.  Keeping the
    raw response here prevents a judge from accepting expected prose in place of
    the command that actually ran.
    """
    if name not in {"no-seat", "missing-carrier", "unknown-model", "outside-tmux"}:
        raise ValueError("not a prewrite refresh branch: " + name)
    before = snapshot()
    reply = invoke(list(argv))
    after = snapshot()
    stdout = getattr(reply, "stdout", "") or ""
    stderr = getattr(reply, "stderr", "") or ""
    new_offers = [row for row in after["offers"] if row.get("id") not in {row.get("id") for row in before["offers"]}]
    relay_text = "\n".join(read_text(os.path.join(controlled_env.get("relay_log_dir", ""),
                                                  "pi-relay-" + row["id"] + ".log")) or ""
                           for row in new_offers if controlled_env.get("relay_log_dir"))
    recorded = stdout + "\n" + stderr + "\n" + relay_text
    environment = controlled_env.get("environment", controlled_env)
    return {
        "controlled_input": {"argv": list(argv),
                             "environment_names": sorted(environment),
                             "environment_change": dict(controlled_env.get("environment_change", {}))},
        "command": list(argv), "clock": clock(), "rc": getattr(reply, "returncode", None),
        "stdout": stdout, "stderr": stderr, "output": stdout + stderr,
        "core_before": before, "core_after": after,
        "handoffs": after["handoffs"] - before["handoffs"],
        "offers": len(new_offers),
        # Output, logs for DB-created offers, and the before/after DB snapshot are retained separately.
        "relay_lines": sum("relay" in line.lower() for line in recorded.splitlines()),
        "launch_lines": sum("launch:" in line.lower() for line in recorded.splitlines()),
    }


def start_liveness_sampler(setup, sender, before, interval=0.1, limit=130.0, clock=time.monotonic,
                           sleep=time.sleep, snapshot=None, alive=None):
    """Record sender liveness with the offer state every interval until that state leaves open."""
    snapshot = snapshot or refresh_db_snapshot
    alive = alive or sender_alive
    sampler = {"samples": [], "stop": threading.Event(), "offer": None, "thread": None}
    known = {row.get("id") for row in before.get("offers") or ()}

    def loop():
        deadline = clock() + limit
        while not sampler["stop"].is_set() and clock() < deadline:
            try:
                snap = snapshot(setup.db)
            except sqlite3.Error:
                snap = None
            if snap is not None and sampler["offer"] is None:
                new = [row for row in snap.get("offers") or () if row.get("id") not in known]
                if new:
                    sampler["offer"] = new[-1].get("id")
            state = next((row.get("state") for row in (snap or {}).get("offers") or ()
                          if row.get("id") == sampler["offer"]), None)
            try:
                live = alive(setup, sender)
            except Blocked:
                live = None
            sampler["samples"].append({"alive": live, "state": state})
            if sampler["offer"] and state not in (None, "open"):
                break
            sleep(interval)

    sampler["thread"] = threading.Thread(target=loop, daemon=True)
    sampler["thread"].start()
    return sampler


class LivenessRecord(dict):
    """The recorded sampler view: JSON values only, the live handles stay off the view."""
    sampler = None


def liveness_record(sampler):
    """The JSON view of a live sampler: the samples are shared, the Event and Thread are not."""
    if not sampler:
        return None
    record = LivenessRecord(offer=sampler.get("offer"), samples=sampler.get("samples") or [])
    record.sampler = sampler
    return record


def finish_liveness_sampler(sampler, timeout=5.0):
    """The last sample while the offer was open; no such sample is None, never a guessed True."""
    live = getattr(sampler, "sampler", None) or sampler
    if not live:
        return None
    sampler = live
    sampler["stop"].set()
    thread = sampler.get("thread")
    if thread is not None:
        thread.join(timeout)
    for sample in reversed(sampler.get("samples") or []):
        if sample.get("state") == "open":
            return sample.get("alive")
    return None


def trigger_refresh(setup, evidence, tmux, shim_log, identity):
    before = refresh_db_snapshot(setup.db)
    response_marker = len(session_entries(shim_log + ".responses"))
    request_marker = len(session_entries(shim_log + ".requests"))
    liveness = start_liveness_sampler(setup, identity, before)
    tmux.call("send-keys", "-t", DRILL_SESSION,
              '/anjir-refresh {"title":"drill","body":"drill body"}', "Enter")
    def response():
        return [row for row in session_entries(shim_log + ".responses")[response_marker:]
                if row.get("argv", [])[:1] == ["pi-refresh"]]
    responses = wait_until(response, 120)
    after = refresh_db_snapshot(setup.db)
    parent = identity.get("namespace_pid", identity.get("pid"))
    calls = [" ".join(r["argv"]) for r in session_entries(shim_log + ".requests")[request_marker:]
             if r.get("parent_pid") == parent]
    rows = [row for row in after["offers"] if row["id"] not in {row["id"] for row in before["offers"]}]
    reply = responses[-1] if responses else {}
    output = (reply.get("stdout") or "") + (reply.get("stderr") or "")
    offer = rows[-1] if rows else None
    if offer:
        liveness["offer"] = offer["id"]
    relay = Path(relay_log_dir(setup)) / ("pi-relay-" + offer["id"] + ".log") if offer else None
    # rf9: the log belongs to the detached relay window and appears just after the handler's line.
    # A started relay is proved by that line plus the relay's own log file, never by an early stat.
    relay_started = bool(relay and "relay started in tmux window" in output and
                         wait_until(relay.is_file, RELAY_LOG_TIMEOUT))
    pane = tmux.call("capture-pane", "-p", "-t", DRILL_SESSION)
    evidence.stdout(pane.stdout or "")
    return {"rc": reply.get("rc"), "output": output,
            "handoffs": after["handoffs"] - before["handoffs"], "offers": len(rows),
            "relay": relay_started, "launch": bool(offer), "offer": offer,
            "alive_before_accept": finish_liveness_sampler(liveness) if liveness.get("thread") is None
            else None, "liveness": liveness_record(liveness), "calls": calls}


def refresh_db_snapshot(path):
    connection = sqlite3.connect("file:" + path + "?mode=ro", uri=True, timeout=10)
    connection.row_factory = sqlite3.Row
    try:
        return {"handoffs": connection.execute("SELECT COUNT(*) FROM handoffs").fetchone()[0],
                "offers": [dict(row) for row in connection.execute("SELECT * FROM handovers ORDER BY rowid")],
                "occupancy": [row[0] for row in connection.execute(
                    "SELECT COUNT(*) FROM occupancies WHERE state='active' GROUP BY seat, project_id")],
                "holders": [[row["seat"], row["project_id"], row["harness"], row["native_id"]]
                            for row in connection.execute("SELECT seat, project_id, harness, native_id FROM occupancies "
                                                          "WHERE state='active' ORDER BY seat, project_id, harness, native_id")],
                "occupancy_rows": [dict(row) for row in connection.execute(
                    "SELECT * FROM occupancies WHERE state='active' ORDER BY seat, project_id, harness, native_id")],
                "sessions": [dict(row) for row in connection.execute("SELECT * FROM sessions")]}
    finally:
        connection.close()


def relay_timeout_line(text):
    """The relay line that proves the successor was never accepted, or None."""
    return next((line.strip() for line in (text or "").splitlines()
                 if "not accepted after 120 s" in line), None)


def write_relay_timeout_panes(evidence, tmux):
    """rf7: retain every pane of the drill server before the 120 s timeout raises `Blocked`.

    The driver applies no scrubbing to its existing pane capture (`trigger_refresh` appends the raw
    `capture-pane` text to `stdout.log`), so this file receives the same treatment.  A listing or
    capture failure is recorded here and never replaces the timeout reason.
    """
    target = evidence.path / "relay-timeout-panes.txt"
    if tmux is None:
        target.write_text("pane capture failed: observe_relay_proofs has no tmux wrapper\n",
                          encoding="utf-8")
        return target
    lines = []
    panes = []
    try:
        listed = tmux.call("list-panes", "-a", "-F",
                           "#{pane_id}\t#{window_id}\t#{pane_current_command}")
    except Exception as error:  # a dead server is recorded, not raised over the timeout
        lines.append("pane listing failed: " + one_line(error))
    else:
        if listed.returncode:
            lines.append("pane listing failed: " + one_line(listed.stderr or ""))
        else:
            panes = [line.split("\t") for line in (listed.stdout or "").splitlines() if line.strip()]
    for fields in panes:
        pane = fields[0] if fields else ""
        window = fields[1] if len(fields) > 1 else ""
        command = fields[2] if len(fields) > 2 else ""
        lines.append(f"pane {pane} window {window} command {command}")
        try:
            captured = tmux.call("capture-pane", "-p", "-S", "-", "-t", pane)
        except Exception as error:
            lines.append("capture failed: " + one_line(error))
            continue
        if captured.returncode:
            lines.append("capture failed: " + one_line(captured.stderr or ""))
        else:
            lines.append(captured.stdout or "")
    target.write_text("\n".join(lines) + ("\n" if lines else ""), encoding="utf-8")
    return target


def relay_receiver_panes(text):
    """The receiver pane ids the relay log reports (`receiver window opened ... on pane %N`)."""
    panes = []
    for line in (text or "").splitlines():
        match = re.search(r"receiver window opened .*? on pane (%[^\s]+)", line)
        if match and match.group(1) not in panes:
            panes.append(match.group(1))
    return panes


def trust_key_sequence(text):
    """The keys that move Pi's dialog cursor from the offered option to `Trust (this session only)`."""
    options = [name for name in TRUST_OPTIONS if name in (text or "")]
    return ["Down"] * options.index(TRUST_SESSION_OPTION) + ["Enter"] if TRUST_SESSION_OPTION in options else []


def record_trust_answer(evidence, record):
    """Append one answer (or refusal) to the evidence directory's `trust-answers.jsonl`."""
    with open(evidence.path / "trust-answers.jsonl", "a", encoding="utf-8") as handle:
        handle.write(json.dumps(record, sort_keys=True) + "\n")


def answer_trust_dialog(pane, offer, evidence, tmux, answered, clock=time.time):
    """Answer Pi's `Trust project folder?` dialog once per pane, as an operator would (rf8).

    A refused capture or key send is recorded beside the answer and never replaces the timeout path.
    """
    if tmux is None or not pane or pane in answered:
        return False
    try:
        captured = tmux.call("capture-pane", "-p", "-S", "-", "-t", pane)
    except Exception as error:
        record_trust_answer(evidence, {"pane": pane, "offer": offer, "at": clock(),
                                       "result": "capture failed: " + one_line(error)})
        return False
    text = getattr(captured, "stdout", "") or ""
    if getattr(captured, "returncode", 0):
        record_trust_answer(evidence, {"pane": pane, "offer": offer, "at": clock(),
                                       "result": "capture failed: " + one_line(getattr(captured, "stderr", ""))})
        return False
    if TRUST_DIALOG not in text:
        return False
    answered.add(pane)
    keys = trust_key_sequence(text)
    result = "answered"
    try:
        for key in keys:
            sent = tmux.call("send-keys", "-t", pane, key)
            if getattr(sent, "returncode", 0):
                result = "send failed: " + one_line(getattr(sent, "stderr", ""))
                break
    except Exception as error:
        result = "send failed: " + one_line(error)
    record_trust_answer(evidence, {"pane": pane, "offer": offer, "at": clock(), "keys": keys, "result": result})
    return result == "answered"


def observe_relay_proofs(setup, evidence, offer, identity, assets, tmux=None):
    log = Path(relay_log_dir(setup)) / ("pi-relay-" + offer["id"] + ".log")
    answered = set()

    def relay_complete():
        text = read_text(log) or ""
        for pane in relay_receiver_panes(text):
            answer_trust_dialog(pane, offer["id"], evidence, tmux, answered)
        return "sender gone" in text or "after 120" in text

    wait_until(relay_complete, 430)
    text = read_text(log)
    if text is not None:
        (evidence.path / log.name).write_text(text, encoding="utf-8")
    timeout = relay_timeout_line(text)
    if timeout:
        write_relay_timeout_panes(evidence, tmux)
        raise Blocked(f"offer {offer['id']} relay logged: {timeout}")
    connection = sqlite3.connect("file:" + setup.db + "?mode=ro", uri=True, timeout=10)
    connection.row_factory = sqlite3.Row
    try:
        events = [dict(row) for row in connection.execute("SELECT * FROM events ORDER BY id")]
        notices = [dict(row) for row in connection.execute(
            "SELECT * FROM handover_notices WHERE offer_id=?", (offer["id"],))]
        receiver = read_json(assets / "sender-identity.json")  # the successor overwrites it at session_start
        receivers = []
        if receiver and receiver.get("native") != identity.get("native"):
            # rf9: a branch receiver's stale identity file shadowed this successor and its pid-namespace
            # parent check.  Registration is the receiver's own `sessions` row in this isolated ledger.
            registered = session_row_present(setup.db, receiver.get("native"))
            receivers.append({**receiver, "registered": registered})
        write_json(evidence.path / (offer["id"] + "-events.json"), events)
    finally:
        connection.close()
    stamps = {}
    for event in events:
        detail = read_json_text(event.get("detail")) or {}
        if detail.get("offer") == offer["id"] and event["kind"] == "pi_refresh_relay" and detail.get("result") == "ok":
            stamps[detail["step"]] = event["at"]
    launch = next((line.split("launch: ", 1)[1] for line in (text or "").splitlines() if "launch: " in line), None)
    reasons = []
    if any(row.get("condition") == "sender_dead" for row in notices):
        reasons.append("sender_dead")
    if any(event.get("kind") == "handover_unowned" and
           (read_json_text(event.get("detail")) or {}).get("offer") == offer["id"] for event in events):
        reasons.append("handover_unowned")
    alive_before = (finish_liveness_sampler(identity.get("liveness")) if identity.get("liveness") is not None
                    else identity.get("alive_before_accept"))
    return {"gates": [stamps] if stamps else [], "launch": launch, "receivers": receivers,
            "occupancy": refresh_db_snapshot(setup.db)["occupancy"],
            "sender_liveness": [{"alive_before_accept": alive_before,
                "success_reason": "sender gone" if "sender gone" in (text or "") else None,
                "reasons": reasons}]}


def cost_run(setup, evidence, mode):
    """AC7: one isolated cost measurement, raw usage only; unavailable usage stays unavailable."""
    write_project(setup)
    shim_dir, _log, _fault = install_shim(setup, evidence)
    child_env = build_child_env(setup, drill_home=True)
    child_env["PATH"] = shim_dir + os.pathsep + child_env["PATH"]
    if mode.startswith("pi"):
        probe = install_probe(evidence)
        prompt = COST_FIRST_PROMPT if mode == "pi-first" else COST_PI_WORKFLOW
        before = session_snapshot(setup.agent_dir)
        started = time.time()
        transcript, _code = run_pty(pi_argv(setup, probe, prompt=prompt, model=COST_PI_MODEL),
                                    env={**child_env, "PI_N1_PROBE_OUT": str(evidence.path / "registered-tools.json"),
                                         "PI_N1_PROBE_EVENTS": str(evidence.path / "probe-events.jsonl")},
                                    cwd=setup.project, deadline=900.0,
                                    agent_end=str(evidence.path / "probe-events.jsonl"))
        wall = time.time() - started
        evidence.stdout(transcript)
        require_pty_exit(_code)
        files = []
        # Only this run's sessions: the model proof turn in the same agent dir is not cost evidence.
        for index, source in enumerate(fresh_session_files(setup.agent_dir, before)):
            target = evidence.path / "raw-sessions" / f"{index}.jsonl"
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(source, target)
            files.append(str(target))
        entries = fresh_session_records(setup.agent_dir, before)
        usage = assistant_usage(entries)
        metadata = {"harness": "pi", "build": PI_BUILD, "account": COST_ACCOUNT,
                    "model": session_model(entries),
                    "provider": "openai", "prompt": prompt, "cwd": setup.project, "revision": setup.revision,
                    "loadout": "extension, deferred tools, trusted +tool_search", "context_policy": prompt,
                    "command": [setup.pi_bin, "--model", COST_PI_MODEL], "requests": len(usage),
                    "wall_s": wall, "activations": [entry.get("toolName") for entry in tool_events(entries)],
                    "raw_paths": files, "roots": [setup.home, setup.project],
                    "evidence_root": str(evidence.path), "usage_total": sum_usage(usage),
                    "usage_last_request": usage[-1] if usage else None, "usage_per_request": usage,
                    "usage_source": USAGE_SOURCE["pi"], "flags_verified": True, "operator_home": setup.operator_home, "home": setup.home}
    else:
        prompt = COST_FIRST_PROMPT if mode == "claude-first" else COST_CLAUDE_WORKFLOW
        operator_path = os.environ.get("PATH", "")
        claude_bin = shutil.which("claude", path=operator_path)
        if not claude_bin:
            raise Blocked("claude executable not found on the operator PATH for the cost run")
        claude_env = dict(os.environ)
        claude_env["HOME"] = setup.operator_home
        # The branch's anjir (the shim), not the operator's installed one, which may lack `operation`.
        claude_env["PATH"] = shim_dir + os.pathsep + operator_path
        command = [claude_bin, "-p", "--model", COST_CLAUDE_MODEL, "--output-format", "stream-json",
                   "--verbose", "--no-session-persistence", "--strict-mcp-config",
                   "--setting-sources", "project", "--allowedTools", COST_CLAUDE_ALLOWED, "--", prompt]
        started = time.time()
        result = Recorder(evidence)(command, cwd=setup.project, env=claude_env, timeout=1200)
        wall = time.time() - started
        evidence.stdout(result.stdout or "")
        evidence.stderr(result.stderr or "")
        usage, request_ids, activations, tool_commands = None, set(), [], []
        tool_uses, tool_results = [], {}
        for line in (result.stdout or "").splitlines():
            document = read_json_text(line)
            if not isinstance(document, dict):
                continue
            if document.get("type") == "assistant":
                message = document.get("message") if isinstance(document.get("message"), dict) else {}
                if message.get("id"):
                    request_ids.add(message["id"])
            if isinstance(document.get("usage"), dict):
                usage = document["usage"]
            message = document.get("message") if isinstance(document.get("message"), dict) else document
            for block in message.get("content") or ():
                if not isinstance(block, dict):
                    continue
                if block.get("type") == "tool_use":
                    tool_uses.append({"id": block.get("id"), "name": block.get("name"),
                                      "input": block.get("input")})
                elif block.get("type") == "tool_result":
                    tool_results[block.get("tool_use_id")] = bool(block.get("is_error"))
        for use in tool_uses:
            if tool_results.get(use["id"]):
                continue
            activations.append(use["name"])
            tool = use["input"] if isinstance(use["input"], dict) else {}
            if isinstance(tool.get("command"), str):
                tool_commands.append(tool["command"])
        requests = len(request_ids)
        metadata = {"harness": "claude", "build": "claude-code", "account": COST_ACCOUNT,
                    "model": COST_CLAUDE_MODEL, "provider": "anthropic", "prompt": prompt,
                    "cwd": setup.project, "revision": setup.revision, "loadout": "no MCP, Bash only",
                    "context_policy": prompt, "command": command, "requests": requests, "wall_s": wall,
                    "activations": activations, "tool_commands": tool_commands,
                    "raw_paths": [str(evidence.path / "stdout.log")],
                    "roots": [setup.home, setup.project],
                    "evidence_root": str(evidence.path), "usage_total": usage,
                    "usage_source": USAGE_SOURCE["claude"], "flags_verified": result.returncode == 0, "operator_home": setup.operator_home,
                    "home": setup.operator_home}
    write_json(str(evidence.path / "cost.json"), metadata)
    problems = cost_problems(metadata)
    evidence.environment(build_child_env(setup, drill_home=True))
    for ident, detail in sorted(problems.items()):
        evidence.record(ident, False, detail)
    return evidence.finish("cost-" + mode, not problems, list(problems.values()))


# -------------------------------------------------------------------------------------------------------
# Self-check: validate fixtures/setup/commands and never launch a model, harness, tmux or runner.
# -------------------------------------------------------------------------------------------------------
def self_check(evidence, spawn=None):
    """Validate the planned fixtures and commands without any launch; a spawn call is an assertion failure.

    The fixture check materialises the driver-emitted probe, shim, trusted project settings and drill layout
    in one scratch directory and re-reads them, so it validates the real fixtures without depending on where
    this module was loaded from (a mutation harness runs a relocated copy).
    """
    calls = []

    def spy(*args, **kwargs):
        calls.append((args, kwargs))
        raise AssertionError("--self-check must never spawn a harness, runner or tmux")

    spawn = spy if spawn is None else spawn
    evidence.prepare()
    for command in planned_commands():
        evidence.command(command)
    evidence.environment({name: "" for name in PLANNED_ENV})
    scratch = drill_paths(os.path.join(str(evidence.path), "scratch"))
    for name in ("home", "tmpdir", "agent_dir", "pi_home", "project", "briefs", "logs", "results"):
        os.makedirs(scratch[name])
    os.makedirs(os.path.dirname(scratch["db"]), exist_ok=True)
    layout = SimpleNamespace(root=scratch["root"], home=scratch["home"], project=scratch["project"],
                             pi_home=scratch["pi_home"], agent_dir=scratch["agent_dir"], pi_bin="/bin/false")
    probe = install_probe(evidence)
    shim_dir, shim_log, fault = install_shim(layout, evidence)
    settings = write_project(layout)
    fixtures = [(os.path.isfile(probe) and "session_shutdown" in (read_text(probe) or ""), "probe extension"),
                (os.access(os.path.join(shim_dir, "anjir"), os.X_OK), "anjir shim"),
                (os.path.isdir(os.path.dirname(fault)) and os.path.isdir(os.path.dirname(shim_log)), "shim log"),
                (read_json(os.path.join(settings, "settings.json")) == {"defaultTools": ["+tool_search"]},
                 "trusted project settings"),
                (jsonl_objects(b'{"a": 1}\n') == [{"a": 1}], "JSONL framing"),
                (jsonl_objects(b"not json\n") is None, "JSONL rejection")]
    evidence.record("fixtures-present", all(good for good, _what in fixtures),
                    ", ".join(what for good, what in fixtures if not good))
    evidence.record("conformance-recorded", bool(CONFORMANCE) and all(
        ":" in source for _ident, source in CONFORMANCE), "")
    # Exercise the same isolation predicate as main, after preparing the evidence and materializing
    # the layout. Identity/build values are planned fixtures, not claims about the current host.
    fixture = Setup(evidence=evidence, root=scratch["root"], home=scratch["home"],
                    tmpdir=scratch["tmpdir"], agent_dir=scratch["agent_dir"], pi_home=scratch["pi_home"],
                    db=scratch["db"], project=scratch["project"], pi_bin=sys.executable,
                    tmux_bin=sys.executable, tmux_name=drill_name(scratch["root"]), user="dev",
                    platform="linux", px8=True, revision="self-check-fixture", pi_version=PI_BUILD,
                    model=MODEL, operator_home=os.path.join(str(evidence.path), "operator-home"))
    isolation = isolation_problems(fixture, runner=lambda: None, lane=lambda: None)
    evidence.record("paths-isolated", not isolation, "; ".join(isolation))
    commands = planned_commands()
    evidence.record("commands-planned",
                    bool(commands) and all(isinstance(entry.get("argv"), list) and entry["argv"]
                                           and all(isinstance(part, str) and part for part in entry["argv"])
                                           for entry in commands),
                    "")
    evidence.record("no-launch", not calls, f"{len(calls)} child processes were spawned by --self-check")
    ok, problems = judge("self-check", evidence.records)
    return evidence.finish("self-check", ok, problems)

# -------------------------------------------------------------------------------------------------------
# CLI.
# -------------------------------------------------------------------------------------------------------
def build_parser():
    parser = argparse.ArgumentParser(description="PI-N1 isolated live acceptance driver")
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--case", choices=CASES)
    group.add_argument("--cost", choices=COSTS)
    group.add_argument("--self-check", action="store_true")
    parser.add_argument("--evidence", required=True)
    parser.add_argument("--agent-auth", metavar="FILE", help="PM-authorized Pi auth file; never retained in evidence")
    return parser


def live_setup(evidence, model):
    """Derive one fresh drill layout from TMPDIR; every path is created here and nowhere else."""
    temp = os.path.realpath(os.environ.get("TMPDIR") or tempfile.gettempdir())
    root = os.path.join(temp, "p" + uuid.uuid4().hex[:8])
    layout = drill_paths(root)
    for name in ("home", "tmpdir", "agent_dir", "pi_home", "project", "briefs", "logs", "results"):
        os.makedirs(layout[name], exist_ok=True)
    os.makedirs(os.path.dirname(layout["db"]), exist_ok=True)
    pi_bin = shutil.which("pi") or ""
    tmux_bin = shutil.which("tmux") or ""
    version = ""
    if pi_bin:
        proc = subprocess.run([pi_bin, "--version"], stdin=subprocess.DEVNULL, capture_output=True, text=True)
        version = (proc.stdout or proc.stderr or "").strip()
    setup = Setup(evidence=evidence, root=root, home=layout["home"], tmpdir=layout["tmpdir"],
                 agent_dir=layout["agent_dir"], pi_home=layout["pi_home"], db=layout["db"],
                 project=layout["project"], pi_bin=pi_bin, tmux_bin=tmux_bin,
                 tmux_name=drill_name(root), user=pwd.getpwuid(os.getuid()).pw_name, platform=sys.platform,
                 px8=bool(os.environ.get("ANJIR_SEAT_RUN")), revision=git_head(_ROOT),
                 pi_version=version, model=model, operator_home=os.path.expanduser("~"))
    setup.created_root = True
    return setup


LIVE_CASES = {"tools": case_tools, "context": case_context, "refresh": case_refresh, "verdict": case_verdict,
              "seat-result": case_seat_result}


def live_case(name, evidence, agent_auth=None):
    setup = live_setup(evidence, MODEL)
    previous_handlers = {}
    provisioned_auth = None

    def interrupted(signum, _frame):
        raise CaseInterrupted(f"received {signal.Signals(signum).name}; drill case failed")

    # Raising routes all three terminating signals through this function's finally block.  The PTY runner
    # also has a finally that terminates its process group leader before the drill root is removed.
    for signum in (signal.SIGTERM, signal.SIGINT, signal.SIGHUP):
        previous_handlers[signum] = signal.signal(signum, interrupted)
    try:
        drill_home = name == "refresh" or name in COSTS
        evidence.environment(build_child_env(setup, drill_home=drill_home))
        retain_identity(setup, evidence)
        if name in COSTS:
            problems = cost_isolation_problems(setup)
        else:
            seat_context, runner_state = {
                "tools": ("required", "unchecked"),
                "context": ("required", "unchecked"),
                "verdict": ("absent", "required"),
                "seat-result": ("absent", "required"),
                "refresh": ("absent", "absent"),
            }[name]
            problems = isolation_problems(setup, drill_home=False,
                                          check_lane=name in ("verdict", "seat-result"),
                                          seat_context=seat_context, runner_state=runner_state)
        if problems:
            return evidence.finish(name, False, problems)
        if name in ("tools", "context", "refresh", "pi-first", "pi-workflow"):
            provisioned_auth = provision_agent_auth(setup, agent_auth)
            problem = agent_access_problem(setup)
            if problem:
                return evidence.finish(name, False, [problem])
            if provisioned_auth is not None:
                try:
                    prove_model_access(setup, evidence)
                except Blocked as error:
                    return evidence.finish(name, False, [str(error)])
        if name in COSTS:
            return cost_run(setup, evidence, name)
        return LIVE_CASES[name](setup, evidence)
    finally:
        # Only live_setup may authorize deletion. Retain all non-secret artifacts before removing auth/root.
        write_back_problem = None
        if getattr(setup, "created_root", False):
            primary = sys.exc_info()[0] is not None
            try:
                retain_drill_artifacts(setup, evidence)
            except Exception as error:
                if not primary:
                    raise
                evidence.record("retention-failed", False, f"{type(error).__name__}: {one_line(error)}")
            finally:
                try:
                    write_back_problem = write_back_agent_auth(setup, agent_auth, provisioned_auth)
                finally:
                    shutil.rmtree(setup.root)
        if write_back_problem:
            raise SetupError(write_back_problem)
        for signum, handler in previous_handlers.items():
            signal.signal(signum, handler)


def ignore_sockets(directory, names):
    """copytree ignore: a live unix socket has no file content to retain and must never fail retention."""
    skipped = []
    for name in names:
        try:
            if stat.S_ISSOCK(os.lstat(os.path.join(directory, name)).st_mode):
                skipped.append(name)
        except OSError:
            continue
    return skipped


def retain_drill_artifacts(setup, evidence):
    for source, target in ((setup.pi_home, "facts"),
                           (os.path.join(setup.agent_dir, "sessions"), "sessions"),
                           (os.path.join(setup.project, "results"), "results")):
        if os.path.isdir(source):
            shutil.copytree(source, evidence.path / "retained" / target, dirs_exist_ok=True,
                            ignore=ignore_sockets)
    if os.path.isfile(setup.db):
        source = sqlite3.connect("file:" + setup.db + "?mode=ro", uri=True)
        try:
            destination = sqlite3.connect(evidence.path / "state.db")
            try:
                source.backup(destination)
            finally:
                destination.close()
        finally:
            source.close()


def main(argv=None):
    parser = build_parser()
    args = parser.parse_args(argv)
    # Pi resolves extensions from the child project cwd, not this driver's cwd.
    args.evidence = os.path.abspath(args.evidence)
    if args.self_check:
        return self_check(Evidence(args.evidence))
    if args.case is None and args.cost is None:
        parser.error("one of --case, --cost or --self-check is required")
    name = args.case or args.cost
    evidence = Evidence(args.evidence)
    try:
        evidence.prepare()
    except SetupError as error:
        sys.stderr.write(str(error) + "\n")
        return 2
    try:
        return live_case(name, evidence, args.agent_auth) if args.agent_auth is not None else live_case(name, evidence)
    except (SetupError, Blocked) as error:
        return evidence.finish(name, False, [str(error)])
    except Exception as error:
        return evidence.finish(name, False, [f"{type(error).__name__}: {one_line(error)}"])


if __name__ == "__main__":
    sys.exit(main())
