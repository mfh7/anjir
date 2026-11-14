"""PX8 §13 (R14, AC11): the foreground PM launcher -- register the lifetime, then exec the sandbox in place.

`anjir pm-launch --project-root ROOT --worktrees-root DIR --model MODEL -- <claude|pi argv...>` runs this
module. It validates the git-root project, bootstraps the same-uid host runner **outside** any sandbox, asks it
to prepare the PM area/profile and register this process's kernel peer identity, and then `exec`s
`sandbox-exec -f <area>/seat.sb -- <argv...>` (Mac) or `bwrap ... strace ... -- <argv...>` (VPS) with the
launcher's own terminal. The PID is preserved across the exec, so the runner keeps the `pm-session` row open
while that pid lives and closes it when the pid ends.

Two deliberate properties of this module:

  * **No terminal proxying.** The launcher never sends stdin/stdout/stderr to the runner, never reads the
    terminal size, never spawns the backend and never duplicates a descriptor. tty, signal and window-size
    behaviour survive because the process image is replaced, not wrapped.
  * **No seat identity.** `ANJIR_SEAT_RUN` is never set for a PM: that tag belongs to seats and their control
    helpers only (spec §13). A tag inherited from an enclosing seat environment is removed here, so a PM
    launched from a seat-like environment is still a PM.

A refresh is a fresh launcher: a new pid, a new row and a new immutable profile. Nothing in this module edits a
live PM's profile or reuses its row, and the per-project values live in the quoted invocation carried by that
session (`ANJIR_CLAUDE_COMMAND`), never in a shared wrapper file that another project's launch overwrites.
"""
import os
import shlex
import sys

from anjirlib.core import account_guard, paths, seat_runner, seat_sandbox, sessions
from anjirlib.core.errors import AnjirError

# The two harnesses a PM session may run (spec §13). `seat_sandbox.validate_pm_harness` owns the exact rule and
# its refusal text; this alias exists so the CLI arm and this module name the same tuple.
PM_HARNESSES = seat_sandbox.PM_HARNESSES

# The stateless wrapper names spec §13 installs. A launcher invocation quotes the wrapper plus its own
# project/worktrees/model arguments, so no per-project state is baked into the shared wrapper file.
PM_WRAPPER_CLAUDE = "anjir-pm-claude"
PM_WRAPPER_PI = "anjir-pm-pi"
SEAT_TAG = "ANJIR_SEAT_RUN"


def _home():
    """The installation's home directory. A private seam: no test reads or writes the real one."""
    return os.path.expanduser("~")


def _anjir_home():
    """The installation's anjir home: the directory holding its default state database."""
    return os.path.join(_home(), ".anjir")


def _python():
    """The interpreter the runner daemon is started with: this one, by absolute path."""
    return sys.executable


def _launch_argv(project_root, worktrees_root, model, argv):
    """The launcher arguments a rendered wrapper forwards, in spec §13's order, before `-- <harness argv>`.

    The wrapper itself adds `anjir pm-launch` (Task 13 renders it); this list is only the per-project part, so
    the same helper produces the wrapper body and a session's quoted invocation with no duplicated spelling.
    """
    return ["--project-root", project_root, "--worktrees-root", worktrees_root, "--model", model, "--", *argv]


def _session_script(wrapper, run_id, project_root, worktrees_root, model, executable):
    """The per-session quoted invocation (spec §13): the stateless wrapper plus this session's values.

    `ANJIR_CLAUDE_COMMAND` names this file, so a Claude refresh types the same profile executable and the same
    project/worktrees/model values instead of substituting a literal `claude`. The file is per session
    (`<wrapper>-<run id>.sh`), never the shared wrapper itself: spec §13 requires that per-project values live in
    the invocation carried by the session and that no launch overwrites another project's wrapper. `"$@"`
    forwards whatever the refresh appends (its model, permission mode and prompt) unchanged.
    """
    directory = os.path.join(_anjir_home(), "bin")
    os.makedirs(directory, mode=0o700, exist_ok=True)
    path = os.path.join(directory, f"{wrapper}-{run_id}.sh")
    words = [os.path.join(directory, wrapper),
             *_launch_argv(project_root, worktrees_root, model, [executable])]
    body = "#!/bin/sh\n" + "exec " + " ".join(shlex.quote(word) for word in words) + ' "$@"\n'
    tmp = f"{path}.{os.getpid()}.tmp"
    fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o700)
    try:
        os.fchmod(fd, 0o700)
        os.write(fd, body.encode("utf-8"))
    finally:
        os.close(fd)
    os.replace(tmp, path)
    return path


def _check_project(project_root, worktrees_root):
    """Spec §4/§13: a canonical git-root project and an existing worktrees root, or a hard refusal."""
    root = os.path.realpath(project_root)
    if not os.path.isdir(root):
        raise AnjirError(f"pm-launch: project root {project_root} is not a directory", 2)
    top = seat_sandbox.git_root(root)
    if top is None or os.path.realpath(top) != root:
        raise AnjirError(f"pm-launch: project root {project_root} is not a git-root work tree; a plain export "
                         "or projectless checkout is refused", 2)
    project = sessions.project_id(root)
    if project is None:
        raise AnjirError(f"pm-launch: project root {root} has no project identity", 2)
    worktrees = os.path.realpath(worktrees_root)
    if not os.path.isdir(worktrees):
        raise AnjirError(f"pm-launch: worktrees root {worktrees_root} is not a directory", 2)
    return project, root, worktrees


def _env_for_pm(env):
    """The PM environment: the caller's, with the seat tag removed (spec §13: a PM is never a seat)."""
    out = dict(os.environ if env is None else env)
    out.pop(SEAT_TAG, None)
    return out


def _send_registration(sock, payload):
    """Send one §13 register frame over the runner socket `ensure_runner` handed back, return the answer.

    No descriptor is attached (spec §13: "No descriptors"), and only `accepted`/`refused` are valid answers for
    a registration: anything else is a protocol failure, not a run. The socket is the launcher's own connection
    to the runner it just ensured; the caller closes it.
    """
    seat_runner.send_frame(sock, seat_runner.request_frame("run", payload))
    while True:
        reply, fds = seat_runner.recv_frame(sock, descriptors=0)
        seat_runner.close_fds(fds)
        kind = reply["response"]
        body = reply["payload"]
        if kind == "accepted":
            return body
        if kind == "refused":
            raise AnjirError(f"pm-launch: {body.get('reason') or 'refused'}", int(body.get("status", 2)))
        if kind == "diagnostic":
            print(str(body.get("text", "")), file=sys.stderr)
            continue
        raise AnjirError(f"pm-launch: unexpected frame {kind!r} for a PM registration", 2)


def launch(argv, *, project_root, worktrees_root, model, env=None):
    """Spec §13: validate, ensure the runner, register the PM lifetime, then exec the sandbox in place.

    Returns only on failure (an `exec` never returns). Every refusal is an `AnjirError(code=2)`; nothing here
    spawns a backend, reads the terminal or falls back to an unsandboxed harness.
    """
    argv = list(argv)
    if not argv:
        raise AnjirError("pm-launch: a harness argv is required after --", 2)
    if not model:
        raise AnjirError("pm-launch: --model needs a nonempty value", 2)
    project, root, worktrees = _check_project(project_root, worktrees_root)
    environment = _env_for_pm(env)
    harness = seat_sandbox.validate_pm_harness(argv, environment)
    if harness == "pi":
        # §13 gives Pi its own wrapper invocation; an inherited Claude refresh command is not Pi configuration.
        environment.pop("ANJIR_CLAUDE_COMMAND", None)
    # LANE-PRUNE R11: a PM launch on a not-usable Claude account refuses before the runner, registration or exec.
    account_guard.guard_launch(argv, environment)
    ledger = _ledger_path(environment)
    # Spec §13: the runner is bootstrapped *before* any sandbox is applied, and the Mac recorder is ensured by
    # `ensure_runner` itself on both its new and reuse branches.
    sock = seat_runner.ensure_runner(python=_python(), anjir_home=_anjir_home())
    notice = seat_runner.build_notice()
    if notice:  # MP2 revision 4: the runner keeps serving its own build; this is the operator's cue to restart
        print(notice, file=sys.stderr)
    payload = {"kind": seat_runner.PM_KIND, "mode": seat_runner.PM_MODE, "argv": argv, "model": model,
               "project_id": project, "cwd": os.getcwd(), "project_root": root,
               "worktrees_root": worktrees, "db_path": ledger, "env": environment}
    try:
        info = _send_registration(sock, payload)
    finally:
        sock.close()
    prefix = list(info["argv_prefix"])
    if harness == "claude":
        # Spec §13: a Claude refresh must type this session's profile invocation, never a literal `claude`.
        environment["ANJIR_CLAUDE_COMMAND"] = _session_script(
            PM_WRAPPER_CLAUDE, info["run_id"], root, worktrees, model, argv[0])
    if harness == "pi":
        # Spec §5: a Pi refresh types this session's profile invocation too, carried separately from Claude's.
        environment["ANJIR_PI_REFRESH_COMMAND"] = _session_script(
            PM_WRAPPER_PI, info["run_id"], root, worktrees, model, argv[0])
    exec_argv = prefix + argv
    os.execvpe(exec_argv[0], exec_argv, environment)
    return 0  # unreachable in production: `os.execvpe` replaces the process image


def _ledger_path(environment):
    """The served ledger path the launcher sends, resolved by the path service exactly as `seat-run` does.

    `paths.state_file(env=environment)` resolves, from the PM environment mapping (the bootstrap file lives under
    its own `HOME`): `ANJIR_DB`, then bootstrap `stores.state`, then `ANJIR_HOME`, then bootstrap `home`, then
    `~/.anjir`.
    """
    return paths.state_file(env=environment)


def main(argv=None):
    """The `anjir pm-launch` entrypoint: parse, then `launch`. Returns an exit status only on failure."""
    args = list(sys.argv[1:] if argv is None else argv)
    project_root = worktrees_root = model = None
    harness_argv = []
    i = 0
    while i < len(args):
        arg = args[i]
        if arg == "--":
            harness_argv = args[i + 1:]
            break
        if arg in ("--project-root", "--worktrees-root", "--model"):
            if i + 1 >= len(args):
                raise AnjirError(f"pm-launch: {arg} needs a value", 2)
            value = args[i + 1]
            i += 2
        elif arg.startswith(("--project-root=", "--worktrees-root=", "--model=")):
            name, value = arg.split("=", 1)
            arg = name
            i += 1
        else:
            raise AnjirError(f"pm-launch: unknown argument {arg!r}", 2)
        if arg == "--project-root":
            project_root = value
        elif arg == "--worktrees-root":
            worktrees_root = value
        else:
            model = value
    if not (project_root and worktrees_root and model):
        raise AnjirError("pm-launch: --project-root, --worktrees-root and --model are all required", 2)
    if not harness_argv:
        raise AnjirError("pm-launch: the harness argv must follow --", 2)
    return launch(harness_argv, project_root=project_root, worktrees_root=worktrees_root, model=model)
