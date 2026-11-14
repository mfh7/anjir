"""Caller context measurement and the PM refresh gate (PX2 spec §3.5; PX5 R1/R2).

`measure_context(conn, env, home)` is the shared measurement helper: it resolves the caller exactly like
`whoami`/`gate` (registered Codex first, then registered Claude, then registered Pi), derives the canonical
transcript path from the caller's recorded `sessions.cwd` and `native_id`, selects the last remaining
main-chain assistant JSONL usage object, sums its three token fields, and returns `(used, window, model)`
using the selected model's `context_window` in `MODEL_LIMITS`. Any missing/unsupported/unreadable condition
returns a short unavailable reason string instead. PI-N1 §5 adds one Pi-only branch: a Pi caller is measured
from the extension's validated facts (never a transcript or the session row), and valid facts without context
usage return `(None, None, model)` for the specified unavailable-usage line.

`pm_refresh_gate(conn, env)` is the PM refresh rule returning `(rc, lines)`: it refuses (`rc == 1`) a
registered Claude caller named `pm` whose `[seats.pm]` configuration seat exists and whose measured
percentage reaches the measured model's `gate_threshold`. A configuration without a pm seat and an
unavailable measurement fail open with their stated line. No other seat, terminal, unregistered, or Codex
caller is measured.
`protocol.gate` is unchanged and has zero PX2 diff; the `anjir gate` CLI runs it first, then this rule.
"""
import json
import os
import re

import anjirlib.core.adapters as adapters_module
import anjirlib.core.config as config
import anjirlib.core.paths as paths
import anjirlib.core.sessions as sessions
from anjirlib.core.seat_names import canonical as canonical_seat

# PX5 R1: the only measured per-model limits source. Ordered: field order is context_window,
# refresh_threshold, gate_threshold; `refresh_threshold` is declarative (the §2.11 refresh-number
# source, not a gate input).
MODEL_LIMITS = {
    "claude-opus-5-5": {"context_window": 1000000, "refresh_threshold": 20, "gate_threshold": 50},
    "Atria-Dawn-Preview": {"context_window": 256000, "refresh_threshold": 70, "gate_threshold": 80},
}
_ENCODE_RE = re.compile(r"[^A-Za-z0-9]")


def encode_cwd(cwd):
    """Spec §3.5: replace every character outside [A-Za-z0-9] with `-`.

    PX8 §5: the one public encoder shared by write-list expansion, transcript lookup and task-output lookup.
    Each caller passes `os.path.realpath(cwd)`; the private name is replaced, not kept alongside it.
    """
    return _ENCODE_RE.sub("-", cwd or "")


def default_home(env):
    """The Claude home for transcript lookup: the supplied env's `CLAUDE_HOME`, else the resolved
    installation Claude root (bootstrap-aware) with the process environment."""
    return env.get("CLAUDE_HOME") or paths.integration("claude_home")


def transcript_path(row, env):
    """Spec §3.5: `$CLAUDE_HOME/projects/<encoded sessions.cwd>/<native_id>.jsonl`.

    PX8 §5: the key is encoded from `os.path.realpath(cwd)`, the same value write-list expansion uses.
    """
    return os.path.join(default_home(env), "projects", encode_cwd(os.path.realpath(row["cwd"])),
                        f"{row['native_id']}.jsonl")


def _usage_record(path):
    """The last remaining main-chain assistant record in file order: `isSidechain` is not true,
    `message.usage` is an object, top-level `isApiErrorMessage` is not true, and a string model does
    not begin `<`. Returns (record, None) or (None, reason)."""
    try:
        with open(path, encoding="utf-8") as f:
            lines = f.readlines()
    except FileNotFoundError:
        return None, "transcript not found"
    except (OSError, UnicodeDecodeError, ValueError):
        return None, "transcript unreadable"
    found = None
    try:
        for line in lines:
            line = line.strip()
            if not line:
                continue
            obj = json.loads(line)
            if not isinstance(obj, dict) or obj.get("type") != "assistant":
                continue
            if obj.get("isSidechain") is True:
                continue
            if obj.get("isApiErrorMessage") is True:
                # a terminal synthetic/API-error record is skipped; the preceding real record is measured
                continue
            message = obj.get("message")
            if not isinstance(message, dict) or not isinstance(message.get("usage"), dict):
                continue
            model = message.get("model")
            if isinstance(model, str) and model.startswith("<"):
                continue
            found = obj
    except (json.JSONDecodeError, UnicodeDecodeError, ValueError):
        # any malformed/undecodable/wrongly typed content maps to unavailable (spec §3.5)
        return None, "transcript unreadable"
    if found is None:
        return None, "no main-chain usage record"
    return found, None


def _token_count(usage, field):
    """A usage token field that is a non-bool int and >= 0, else None (spec §3.5)."""
    value = usage.get(field, 0)
    if isinstance(value, bool) or not isinstance(value, int) or value < 0:
        return None
    return value


def measure_context(conn, env, home=None):
    """Shared measurement helper (spec §3.5). Returns `(used, window, model)` when the caller's context can
    be measured, otherwise an unavailable reason string. `env` carries the identity variables and
    `CLAUDE_HOME`; `home` overrides the home directory when supplied.

    PI-N1 §5: a Pi caller is measured from the extension's validated schema-1/2 facts, not from a
    transcript or the session row. `used`/`window` are None when Pi supplied no context usage (the
    valid unavailable-usage line, exit 0); invalid facts return their reason (the exit-2 line)."""
    env = {} if env is None else env
    if home is not None:
        env = {**env, "CLAUDE_HOME": home}
    row = sessions._caller_row(conn, env)
    if row is None:
        return "no registered session for this caller"
    if row["harness"] == "pi":
        facts, reason = adapters_module.Pi.context_facts(row)
        if facts is None:
            return reason
        usage = facts["context"]
        if usage is None:
            return None, None, facts["model"]
        return usage["used"], usage["window"], facts["model"]
    if row["harness"] != "claude":
        return f"no context window for {row['harness']}"
    record, reason = _usage_record(transcript_path(row, env))
    if record is None:
        return reason
    model = record["message"].get("model")
    if not isinstance(model, str):
        # a wrongly typed model on the selected record is unmeasurable, not a crash (spec §3.5)
        return "transcript unreadable"
    if model == "":
        # a selected empty-string model is unreadable before the mapping lookup (PX5 R1)
        return "transcript unreadable"
    if model not in MODEL_LIMITS:
        return f"no context window for model {model}"
    usage = record["message"]["usage"]
    counts = [_token_count(usage, field)
              for field in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")]
    if any(count is None for count in counts):
        return "transcript unreadable"
    return sum(counts), MODEL_LIMITS[model]["context_window"], model


def context_line(conn, env):
    """The `anjir context` output line and exit code: the measured percentage (exit 0) or the unavailable
    line (exit 2). Printed on stdout. PI-N1 §5: a Pi caller whose valid facts carry no context usage gets
    `context: unavailable (Pi did not supply context usage) model=<provider>/<id>` with exit 0."""
    measured = measure_context(conn, env)
    if isinstance(measured, str):
        return 2, f"context: unavailable ({measured})"
    used, window, model = measured
    if used is None:
        return 0, f"context: unavailable (Pi did not supply context usage) model={model}"
    return 0, f"context: {100 * used // window}% ({used}/{window}) model={model}"


def pm_refresh_gate(conn, env):
    """The PM refresh rule (spec §3.5; PX5 R2; SO §3.2/§3.4): resolve the caller through the party view,
    require a registered Claude session whose active occupancy is `pm@<caller project>`, obtain the seats
    only through `config.effective(conn, caller_project)`, then refuse (`rc == 1`) at the measured model's
    `gate_threshold`. Returns `(rc, lines)`. A configuration without a pm seat, an
    unregistered/non-Claude/non-PM caller or no caller: `(0, [])`. An unavailable measurement: fail open
    with one stated line. It never reads the sessions name column or the raw roster loader."""
    env = {} if env is None else env
    row = sessions._caller_row(conn, env)
    # ROSTER compatibility seam: the PM is the canonical project-manager, whether the occupancy is stored
    # under the old `pm` spelling or the canonical one; effective seats are keyed by the canonical id.
    if row is None or row["harness"] != "claude" or canonical_seat(row["seat"]) != "project-manager":
        return 0, []
    effective = config.effective(conn, row["project_id"])
    if "project-manager" not in effective["seats"]:
        return 0, []
    measured = measure_context(conn, env)
    if isinstance(measured, str):
        return 0, ["anjir gate: context percentage unavailable; PM refresh gate not enforced"]
    used, window, model = measured
    if 100 * used // window >= MODEL_LIMITS[model]["gate_threshold"]:
        return 1, [f"anjir gate: pm context {100 * used // window}%: commits, pushes, and rebases are "
                   "refused until the pm seat is handed over; run anjir refresh"]
    return 0, []
