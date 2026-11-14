"""PM-START: `anjir pm start [--harness claude|pi] [--model M] [-- extra harness argv]`.

One command from inside a repo: the project root is the git toplevel of the working directory, the worktrees
root is `~/work/worktrees/<repo name>`, and the rest is the existing `anjir pm-launch` path
(`pm_launcher.launch`), called unchanged.

Harness and model are never fixed per product. A `--harness` or `--model` that is given is remembered for the
project and reused by the next bare `anjir pm start`. Only when nothing is remembered and nothing is given does
the default apply, and only for Claude (`claude-opus-5-5`); Pi has no default model and refuses naming `--model`.
The defaults themselves are never written down, so a later change of the default reaches every project that
never chose one.

The remembered choice lives in a sidecar file `pm-start.json` beside the state database. It is not part of the
ledger: no `user_version`, no table, no column, so a runner of any older build neither reads nor trips on it.
"""
import json
import os
import sqlite3
import subprocess

from anjirlib.core import config, db, paths, pm_launcher, seat_runs, seat_sandbox, sessions
from anjirlib.core.errors import AnjirError

SEAT = "project-manager"
DEFAULT_HARNESS = "claude"
DEFAULT_MODELS = {"claude": "claude-opus-5-5"}  # Pi has none: it needs a remembered or given model
DEFAULT_PERMISSION_MODE = "auto"
# The initial prompt (last positional argv of both harnesses) that makes the new session take its seat.
INITIAL_PROMPTS = {"claude": "Run: anjir register --name project-manager",
                   "pi": "Run: anjir register --harness pi --name project-manager"}
STATE_NAME = "pm-start.json"
STATE_SCHEMA = 1


def _worktrees_base():
    """`~/work/worktrees`: the parent of every repo's worktrees root. A private seam: tests redirect it."""
    return os.path.join(os.path.expanduser("~"), "work", "worktrees")


def repo_name(root):
    """The main repository's folder name, also when ROOT is a linked worktree.

    The git common directory is the main repository's `.git` (shared by every linked worktree), so its parent's
    name is the repo name; a bare `name.git` common directory gives `name`. If git cannot say, the name of ROOT.
    """
    try:
        proc = subprocess.run(["git", "-C", root, "rev-parse", "--git-common-dir"], capture_output=True,
                              text=True, stdin=subprocess.DEVNULL, timeout=20)
        text = (proc.stdout or "").strip() if proc.returncode == 0 else ""
    except (OSError, subprocess.SubprocessError):
        text = ""
    if not text:
        return os.path.basename(root)
    common = os.path.realpath(os.path.join(root, text))  # relative output is relative to ROOT
    if os.path.basename(common) == ".git":
        return os.path.basename(os.path.dirname(common))
    name = os.path.basename(common)
    return name[:-4] if name.endswith(".git") and len(name) > 4 else name


def state_path():
    """The sidecar file beside the served state database."""
    return os.path.join(os.path.dirname(os.path.abspath(paths.state_file())), STATE_NAME)


def _read_state(path):
    """The remembered `{project_id: {harness, model}}` map; a missing, unreadable or invalid file is empty."""
    try:
        with open(path, encoding="utf-8") as handle:
            data = json.load(handle)
    except (OSError, ValueError):
        return {}
    if not isinstance(data, dict) or data.get("schema") != STATE_SCHEMA or not isinstance(data.get("projects"), dict):
        return {}
    out = {}
    for project, entry in data["projects"].items():
        if (isinstance(entry, dict) and entry.get("harness") in seat_sandbox.PM_HARNESSES
                and isinstance(entry.get("model"), str) and entry["model"]):
            out[project] = {"harness": entry["harness"], "model": entry["model"]}
    return out


def _write_state(path, state):
    """Replace the sidecar atomically (temporary file in the same directory, then `os.replace`)."""
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = f"{path}.{os.getpid()}.tmp"
    try:
        with open(tmp, "w", encoding="utf-8") as handle:
            json.dump({"schema": STATE_SCHEMA, "projects": state}, handle, indent=1, sort_keys=True)
            handle.write("\n")
        os.replace(tmp, path)
    except OSError as error:
        raise AnjirError(f"pm start: cannot remember the choice in {path}: {error}", 2) from error
    finally:
        if os.path.exists(tmp):
            os.unlink(tmp)


def resolve(project, *, harness, model, state):
    """`(harness, model)` from the flags, then the remembered choice, then the Claude default, or a refusal.

    A remembered model belongs to its remembered harness: asking for another harness drops it, so Pi never
    inherits a Claude model (and Claude never inherits a Pi one). With only `--model` given, the harness is
    derived from the model id (`claude-*` is Claude, `provider/model` is Pi), whatever is remembered. The final
    pair must fit (`check_pair`): a mismatched pair, given or remembered, is refused and never used.
    """
    remembered = state.get(project) or {}
    if harness is None and model is not None:
        harness = model_family(model)
    chosen = harness or remembered.get("harness") or DEFAULT_HARNESS
    if model is None:
        if remembered.get("harness") == chosen:
            model = remembered["model"]
        else:
            model = DEFAULT_MODELS.get(chosen)
    if not model:
        raise AnjirError(f"pm start: harness {chosen} has no default model; pass --model MODEL "
                         f"(it is remembered for this project)", 2)
    check_pair(chosen, model)
    return chosen, model


def model_family(model):
    """The harness a model id belongs to: `claude` for a `claude-*` id, `pi` for a `provider/model` id, else None."""
    if model.startswith("claude-"):
        return "claude"
    if "/" in model:
        return "pi"
    return None


def check_pair(harness, model):
    """Refuse (exit 2) a model that is not for the harness, e.g. `openai/gpt-6.1-sol` under Claude."""
    if model_family(model) != harness:
        raise AnjirError(f"pm start: model {model} is not for harness {harness} (claude takes claude-* ids, "
                         "pi takes provider/model ids); pass a fitting --model or --harness", 2)


def _check_model(project, model):
    """Refuse (exit 2) a model the project's effective seat project-manager does not allow, listing the
    allowed ones. The same pure policy `seat-run` applies, over the served configuration."""
    try:
        conn = db.connect()
        try:
            effective = config.effective(conn, project)
        finally:
            conn.close()
    except (OSError, sqlite3.Error) as error:  # fail closed, as the runner does
        raise AnjirError(f"pm start: seat-policy: the project configuration cannot be read: {error}", 2) from error
    _actor, reason = seat_runs.admit(effective, SEAT, model)
    if reason is not None:
        raise AnjirError(f"pm start: {reason}", 2)


def _harness_argv(harness, model, extra):
    """`claude --model M --permission-mode auto ...` or `pi --model M ...`, the extra argv last.

    The model is `pm start`'s own option, so a `--model` inside the extra argv would bypass the policy check
    and is refused. Claude's launcher rule needs an explicit permission mode: `auto` unless the extra argv
    names one.
    """
    for arg in extra:
        if arg == "--model" or arg.startswith("--model="):
            raise AnjirError("pm start: give the model with pm start --model, not in the harness argv", 2)
    argv = [harness, "--model", model]
    if harness == "claude" and not any(a == "--permission-mode" or a.startswith("--permission-mode=")
                                       for a in extra):
        argv += ["--permission-mode", DEFAULT_PERMISSION_MODE]
    argv += list(extra)
    if not _keeps_own_input(extra):  # the new session must take its seat: the initial prompt tells it how
        argv.append(INITIAL_PROMPTS[harness])
    return argv


# Options whose session is resumed or printed: the harness keeps its own input, so no seat prompt is added.
_OWN_INPUT_FLAGS = ("--resume", "-r", "--continue", "-c", "--print", "-p")


def _keeps_own_input(extra):
    """True when the extra argv carries its own input: a resume/continue/print option (exact token or the
    `--opt=value` form), or an initial prompt (see `_has_positional`)."""
    for arg in extra:
        if arg in _OWN_INPUT_FLAGS or (arg.startswith("--") and arg.split("=", 1)[0] in _OWN_INPUT_FLAGS):
            return True
    return _has_positional(extra)


def _has_positional(extra):
    """True when the extra argv already carries an initial prompt: a token that is not an option and not the
    value of the option just before it (`--opt value`; `--opt=value` and flags carry no separate value)."""
    previous_takes_value = False
    for arg in extra:
        if arg.startswith("-"):
            previous_takes_value = "=" not in arg
        elif previous_takes_value:
            previous_takes_value = False
        else:
            return True
    return False


def run(*, harness=None, model=None, extra=(), cwd=None):
    """Resolve the project, harness and model, check the policy, remember an explicit choice, then launch.

    Returns only on a failure `pm_launcher.launch` returns; every refusal here is an `AnjirError` with code 2.
    """
    root = seat_sandbox.git_root(cwd if cwd is not None else os.getcwd())
    if root is None:
        raise AnjirError("pm start: run it from inside a git repository", 2)
    project = sessions.project_id(root)
    if project is None:
        raise AnjirError(f"pm start: project root {root} has no project identity", 2)
    if model is not None and not model.strip():
        raise AnjirError("pm start: --model needs a nonempty value", 2)
    path = state_path()
    state = _read_state(path)
    given = harness is not None or model is not None  # only a given flag is remembered, never a default
    harness, model = resolve(project, harness=harness, model=model, state=state)
    argv = _harness_argv(harness, model, extra)
    _check_model(project, model)
    choice = {"harness": harness, "model": model}
    if given and state.get(project) != choice:
        state[project] = choice
        _write_state(path, state)
    worktrees = os.path.join(_worktrees_base(), repo_name(root))
    os.makedirs(worktrees, exist_ok=True)
    return pm_launcher.launch(argv, project_root=root, worktrees_root=worktrees, model=model)
